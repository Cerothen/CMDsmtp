// Package app starts and stops the parts of the program.
package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/Cerothen/CMDsmtp/internal/api"
	"github.com/Cerothen/CMDsmtp/internal/backup"
	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/guard"
	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/service"
	"github.com/Cerothen/CMDsmtp/internal/store"
	"github.com/Cerothen/CMDsmtp/web"
)

type Options struct {
	DataDir    string
	ConfigPath string // empty: config.yaml in the data directory
	UIBind     string // empty: as in the config
	LogFile    string // empty: only what the config names
	SMTPBind   string // where the first start listens for mail, instead of the usual ports
	Version    string
	Exe        string // the running program, for updates
	Stderr     io.Writer
	// Ready is called with the address of the web interface once it answers.
	Ready func(net.Addr)
}

const (
	passwordFile = "initial-password.txt"
	dataKeyMeta  = "data_key"
	stopTimeout  = 30 * time.Second
)

// run works until ctx ends, then finishes what is in progress.
func run(ctx context.Context, o Options) (err error) {
	dir := o.DataDir
	if o.ConfigPath == "" {
		o.ConfigPath = filepath.Join(dir, "config.yaml")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	cfg, err := loadOrCreate(ctx, dir, o)
	if err != nil {
		return err
	}
	if o.UIBind != "" {
		if err := config.CheckBind(o.UIBind); err != nil {
			return fmt.Errorf("--ui-bind: %w", err)
		}
		cfg.UI.Bind = o.UIBind
	}
	unlock, err := store.Lock(ctx, dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	if cfg.Log.File == "" {
		cfg.Log.File = o.LogFile
	}
	log, closeLog := newLogger(cfg, o.Stderr)
	defer closeLog()
	if left, _ := filepath.Glob(filepath.Join(dir, backup.WorkPrefix+"*")); len(left) > 0 {
		for _, f := range left { // the program ended while it made a backup
			os.RemoveAll(f)
		}
	}

	master, err := masterKey(cfg, dir)
	if err != nil {
		return err
	}
	core, err := store.Open(ctx, filepath.Join(dir, store.CoreFile), "core")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, core.Close()) }()
	mail, err := store.Open(ctx, filepath.Join(dir, store.MailFile), "mail")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, mail.Close()) }()
	// Mail isn't encrypted, so nobody else may read these files, however they were copied here.
	for _, f := range append(core.Files(), mail.Files()...) {
		if err := secret.Restrict(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn("other users of this computer may be able to read this file", "file", f, "error", err)
		}
	}
	box, err := openBox(ctx, core, master, cfg.MasterKey())
	if err != nil {
		return err
	}

	var server *api.Server
	restart := make(chan struct{}, 1)
	limiter := guard.New()
	mails, err := relay.New(ctx, relay.Options{Core: core, Mail: mail, Box: box, Log: log, Limiter: limiter, FirstListener: o.SMTPBind, Changed: func(kind string) { server.Changed(kind) }})
	if err != nil {
		return err
	}
	updates := newUpdates(o, cfg, core, mail, mails, log, func() { server.Changed("updates") }, func() { restart <- struct{}{} })
	server, err = api.New(api.Options{
		Updates: updates,
		Relay:   mails, Limiter: limiter,
		Config: cfg, Core: core, Mail: mail, Box: box, UI: web.Dist(), Log: log, Version: o.Version,
		PasswordChanged: func() {
			if err := os.Remove(filepath.Join(dir, passwordFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Warn("delete this file by hand", "file", filepath.Join(dir, passwordFile), "error", err)
			}
		},
	})
	if err != nil {
		return err
	}
	updatesCtx, stopUpdates := context.WithCancel(ctx)
	defer stopUpdates()
	go updates.Run(updatesCtx)
	return serve(ctx, cfg, server, mails, restart, log, o)
}

func serve(ctx context.Context, cfg *config.Config, server *api.Server, mails *relay.Relay, restart <-chan struct{}, log *slog.Logger, o Options) error {
	h := &http.Server{
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	scheme := "http"
	if cfg.UI.TLS.CertFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.Resolve(cfg.UI.TLS.CertFile), cfg.Resolve(cfg.UI.TLS.KeyFile))
		if err != nil {
			return fmt.Errorf("ui.tls: %w", err)
		}
		h.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		scheme = "https"
	} else if cfg.UI.TLS.SelfSigned() {
		own := &webCert{file: filepath.Join(o.DataDir, webCertFile), log: log}
		if _, err := own.get(nil); err != nil {
			return fmt.Errorf("certificate of the web interface: %w", err)
		}
		// Named here, because whichever Serve comes first prepares HTTP/2 for both, and only if it is named.
		h.TLSConfig = &tls.Config{GetCertificate: own.get, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}
		scheme = "https"
	}
	l, err := net.Listen("tcp", cfg.UI.Bind)
	if err != nil {
		return fmt.Errorf("web interface: %w", err)
	}
	failed := make(chan error, 2)
	encrypted, plain := l, l
	if cfg.UI.TLS.SelfSigned() {
		encrypted, plain = split(l) // old addresses and proxies come with plain HTTP
		go func() { failed <- h.Serve(plain) }()
	}
	go func() {
		if scheme == "https" {
			failed <- h.ServeTLS(encrypted, "", "")
		} else {
			failed <- h.Serve(plain)
		}
	}()
	relayCtx, stopRelay := context.WithCancel(ctx)
	defer stopRelay()
	relayDone := make(chan error, 1)
	go func() { relayDone <- mails.Run(relayCtx) }()
	log.Info("started", "version", o.Version, "web", scheme+"://"+l.Addr().String(), "data", o.DataDir)
	if o.Ready != nil {
		o.Ready(l.Addr())
	}
	var end error
	select {
	case err := <-failed:
		stopRelay()
		return errors.Join(err, <-relayDone)
	case err := <-relayDone:
		h.Close()
		return err
	case <-ctx.Done():
	case <-restart:
		end = service.ErrRestart
		stopRelay()
	}
	log.Info("stopping")
	stop, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	server.Close()
	if err := h.Shutdown(stop); err != nil {
		h.Close()
		log.Warn("some requests were cut off", "error", err)
	}
	// The databases stay open until nothing is being sent any more.
	if err := <-relayDone; err != nil {
		return err
	}
	log.Info("stopped")
	return end
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func loadOrCreate(ctx context.Context, dir string, o Options) (*config.Config, error) {
	cfg, err := config.Load(o.ConfigPath, dir)
	if !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	if exists(filepath.Join(dir, store.CoreFile)) {
		return nil, fmt.Errorf("%s is missing, but there is a database in %s; restore the file or give its place with --config", o.ConfigPath, dir)
	}
	bind := o.UIBind
	if bind == "" {
		bind = config.DefaultBind
	}
	if err := config.CheckBind(bind); err != nil {
		return nil, fmt.Errorf("--ui-bind: %w", err)
	}
	password := secret.GeneratePassword()
	hash, err := secret.HashPassword(ctx, password)
	if err != nil {
		return nil, err
	}
	// The password goes to disk first: a config whose password nobody knows would be of no use.
	file := filepath.Join(dir, passwordFile)
	os.Remove(file) // left over from a first start that didn't finish
	if err := secret.WritePrivateFile(file, password+"\n"); err != nil {
		return nil, err
	}
	cfg, err = config.Create(o.ConfigPath, dir, bind, "admin", hash)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(o.Stderr, "\n  First start. Sign in with\n\n    name      admin\n    password  %s\n\n  It is also in %s until you choose your own.\n\n", password, file)
	return cfg, nil
}

func masterKey(cfg *config.Config, dir string) ([]byte, error) {
	path := cfg.MasterKey()
	key, err := secret.ReadMasterKey(path)
	if !errors.Is(err, os.ErrNotExist) {
		return key, err
	}
	if exists(filepath.Join(dir, store.CoreFile)) {
		return nil, fmt.Errorf("%s is missing, and the stored credentials can't be read without it; restore it from your copy", path)
	}
	if err := secret.CreateMasterKey(path); err != nil {
		return nil, err
	}
	return secret.ReadMasterKey(path)
}

func openBox(ctx context.Context, core *store.DB, master []byte, path string) (*secret.Box, error) {
	wrapped, err := core.Meta(ctx, dataKeyMeta)
	if err != nil {
		return nil, err
	}
	if wrapped == nil {
		if wrapped, err = secret.NewDataKey(master); err != nil {
			return nil, err
		}
		if err := core.SetMeta(ctx, dataKeyMeta, wrapped); err != nil {
			return nil, err
		}
	}
	box, err := secret.OpenBox(master, wrapped)
	if errors.Is(err, secret.ErrWrongKey) {
		return nil, fmt.Errorf("%s does not belong to this database; restore the right key from your copy", path)
	}
	return box, err
}

func newLogger(cfg *config.Config, stderr io.Writer) (*slog.Logger, func()) {
	out, done := stderr, func() {}
	if cfg.Log.File != "" {
		f := &lumberjack.Logger{Filename: cfg.Resolve(cfg.Log.File), MaxSize: cfg.Log.MaxSizeMB, MaxAge: cfg.Log.MaxAgeDays, MaxBackups: cfg.Log.MaxFiles}
		// The file is first: a service on Windows has no standard error, and MultiWriter stops where writing fails.
		out, done = io.MultiWriter(f, stderr), func() { f.Close() }
	}
	var level slog.Level
	level.UnmarshalText([]byte(cfg.Log.Level)) // checked when the config was read
	opts := &slog.HandlerOptions{Level: level}
	if cfg.Log.Format == "json" {
		return slog.New(slog.NewJSONHandler(out, opts)), done
	}
	return slog.New(slog.NewTextHandler(out, opts)), done
}

// ResetPassword sets a new random password for the superuser. Sessions end, and the next sign-in asks for another password.
func ResetPassword(ctx context.Context, o Options) error {
	dir, err := filepath.Abs(o.DataDir)
	if err != nil {
		return err
	}
	if o.ConfigPath == "" {
		o.ConfigPath = filepath.Join(dir, "config.yaml")
	}
	cfg, err := config.Load(o.ConfigPath, dir)
	if err != nil {
		return err
	}
	password := secret.GeneratePassword()
	hash, err := secret.HashPassword(ctx, password)
	if err != nil {
		return err
	}
	core, err := store.Open(ctx, filepath.Join(dir, store.CoreFile), "core")
	if err != nil {
		return err
	}
	defer core.Close()
	if err := cfg.SetPassword(hash, true); err != nil {
		return err
	}
	if _, err := core.W.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return err
	}
	// This is the way back in when the identity service doesn't work.
	summary := "Reset the superuser's password"
	if was, err := api.AllowPassword(ctx, core); err != nil {
		return err
	} else if was {
		summary += " and turned the sign-in with it on again"
	}
	if err := core.AddAudit(ctx, store.Entry{Actor: "command line", Action: "password.reset", Summary: summary}); err != nil {
		return err
	}
	fmt.Fprintf(o.Stderr, "\n  name      %s\n  password  %s\n\n  Restart CMDsmtp if it is running.\n\n", cfg.Admin.Username, password)
	return nil
}

// HealthCheck asks a running CMDsmtp whether it works. Containers use it, as their image has no other tool.
func HealthCheck(ctx context.Context, o Options) error {
	dir, err := filepath.Abs(o.DataDir)
	if err != nil {
		return err
	}
	if o.ConfigPath == "" {
		o.ConfigPath = filepath.Join(dir, "config.yaml")
	}
	cfg, err := config.Load(o.ConfigPath, dir)
	if err != nil {
		return err
	}
	if o.UIBind != "" {
		cfg.UI.Bind = o.UIBind
	}
	host, port, err := net.SplitHostPort(cfg.UI.Bind)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	scheme := "http"
	if cfg.UI.TLS.CertFile != "" {
		scheme = "https"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		return err
	}
	// It only asks this machine whether it is alive, and the certificate is for another name.
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %s", res.Status)
	}
	return nil
}
