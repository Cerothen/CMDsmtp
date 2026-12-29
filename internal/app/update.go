package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/backup"
	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/service"
	"github.com/Cerothen/CMDsmtp/internal/store"
	"github.com/Cerothen/CMDsmtp/internal/updater"
)

// Run works until ctx ends. If this program came with an update and fails before it has proved itself, it puts the one
// before back and returns service.ErrRestart.
func Run(ctx context.Context, o Options) error {
	dir, err := filepath.Abs(o.DataDir)
	if err != nil {
		return err
	}
	o.DataDir = dir
	if updater.Starting(dir, o.Version) {
		err = errors.New("the new version stopped again and again")
	} else {
		err = run(ctx, o)
	}
	if err == nil || errors.Is(err, service.ErrRestart) || ctx.Err() != nil {
		return err
	}
	if updater.GoBack(dir, o.Exe, o.Version, err, func() []int { return steps(dir) }) {
		fmt.Fprintf(o.Stderr, "CMDsmtp %s doesn't work here, so the version before starts again: %v\n", o.Version, err)
		return service.ErrRestart
	}
	return err
}

func steps(dir string) []int {
	return []int{store.Step(context.Background(), filepath.Join(dir, store.CoreFile)), store.Step(context.Background(), filepath.Join(dir, store.MailFile))}
}

func newUpdates(o Options, cfg *config.Config, core, mail *store.DB, mails *relay.Relay, log *slog.Logger, changed, restart func()) *updater.Manager {
	return updater.New(updater.Options{
		Version: o.Version, Exe: o.Exe, DataDir: o.DataDir, Log: log, Changed: changed, Restart: restart,
		Settings: func(ctx context.Context) updater.Settings {
			s := updater.Defaults()
			if err := core.Setting(ctx, updater.SettingsKey, &s); err != nil {
				log.Error("the settings for updates can't be read", "error", err)
				s.Mode = "off"
			}
			return s
		},
		Steps: func() []int { return steps(o.DataDir) },
		Found: func(v string, auto bool) {
			text := "Install it under Settings, Updates."
			if auto {
				text = "It is installed by itself now."
			}
			mails.UpdateNotice(v, "Version "+v+" is available", text)
		},
		Failed: func(v, why string) { mails.UpdateNotice(v, "The update to "+v+" failed", why) },
		Before: func(ctx context.Context, v string) error {
			return settingsBackup(o.DataDir, o.Version, func(w io.Writer) error {
				return backup.Write(ctx, w, backup.Source{Core: core, Mail: mail, Config: cfg, Version: o.Version})
			})
		},
	})
}

// settingsBackup keeps a backup of the settings as this version wrote them. The two newest stay.
func settingsBackup(dir, version string, write func(io.Writer) error) error {
	path := filepath.Join(dir, "before-update-"+time.Now().UTC().Format("20060102-150405")+"-from-"+version+".zip")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(write(f), f.Sync(), f.Close()); err != nil {
		os.Remove(path)
		return err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "before-update-*.zip"))
	slices.Sort(old)
	for _, p := range old[:max(0, len(old)-2)] {
		os.Remove(p)
	}
	return nil
}

type UpdateOptions struct{ Check, Previews, Requested bool }

// Update installs the newest release from the command line, or for the helper the one that the service asked for.
func Update(ctx context.Context, o Options, u UpdateOptions) error {
	if !u.Requested {
		return update(ctx, o, "", u)
	}
	v, err := updater.Requested(updater.Spool)
	if v == "" && err == nil {
		return nil
	}
	if err == nil {
		err = update(ctx, o, v, u)
	}
	out := updater.Outcome{From: o.Version, Version: v, Done: err == nil, At: time.Now()}
	if err != nil {
		out.Error = err.Error()
	}
	return errors.Join(err, updater.Report(updater.Status, out))
}

func update(ctx context.Context, o Options, v string, u UpdateOptions) error {
	list, err := updater.Fetch(ctx)
	if err != nil {
		return err
	}
	r := updater.Pick(list, v, u.Previews)
	if r == nil && v != "" {
		return fmt.Errorf("there is no release %s", v)
	}
	if r == nil || !r.Newer(o.Version) {
		if v != "" {
			return updater.ErrNewest
		}
		fmt.Fprintf(o.Stderr, "%s is the newest version.\n", o.Version)
		return nil
	}
	if u.Check {
		fmt.Fprintf(o.Stderr, "%s is available; this is %s.\n", r.Version, o.Version)
		return nil
	}
	if !u.Requested { // the service has made one already
		if _, err := os.Stat(filepath.Join(o.DataDir, store.CoreFile)); err == nil {
			err := settingsBackup(o.DataDir, o.Version, func(w io.Writer) error { return backupSettings(ctx, o, w) })
			if err = errors.Join(err, service.KeepOwner(o.DataDir)); err != nil {
				return fmt.Errorf("the backup before the update: %w", err)
			}
		}
	}
	if p, err := updater.GetPackage(ctx, list, r, o.Exe, o.Version); err != nil {
		return err
	} else if p != nil {
		defer p.Close()
		return updatePackage(ctx, o, p, r.Version)
	}
	if err := updater.Replace(ctx, r, o.Exe); err != nil {
		return err
	}
	isService, err := service.Restart(o.Exe)
	if !isService && err == nil {
		updater.Clean(o.Exe)
		fmt.Fprintf(o.Stderr, "Updated to %s. Restart CMDsmtp if it is running.\n", r.Version)
		return nil
	}
	if err == nil {
		err = lasting(ctx, o)
	}
	if err == nil {
		updater.Clean(o.Exe)
		fmt.Fprintf(o.Stderr, "Updated to %s.\n", r.Version)
		return nil
	}
	fmt.Fprintf(o.Stderr, "%s doesn't work here: %v\n", r.Version, err)
	return goBack(ctx, o, r.Version)
}

// updatePackage does with the package manager what update does with files.
func updatePackage(ctx context.Context, o Options, p *updater.Package, v string) error {
	running := HealthCheck(ctx, o) == nil
	err := p.Install(ctx)
	if err == nil && running {
		err = lasting(ctx, o)
	}
	if err == nil {
		fmt.Fprintf(o.Stderr, "Updated to %s.\n", v)
		return nil
	}
	fmt.Fprintf(o.Stderr, "%s doesn't work here: %v\n", v, err)
	back := p.GoBack(ctx)
	if back == nil && running {
		if back = lasting(ctx, o); back != nil {
			// The databases have probably changed, and they belong to the new version now.
			back = errors.Join(back, p.Install(ctx))
		}
	}
	if back != nil {
		return errors.Join(fmt.Errorf("version %s didn't work, and going back to %s didn't either; the log of the service says why", v, o.Version), err, back)
	}
	return fmt.Errorf("version %s didn't work on this computer, so %s is installed again: %w", v, o.Version, err)
}

// goBack starts the version before again. If that one doesn't work either, the databases have probably changed, and
// they belong to the new version now.
func goBack(ctx context.Context, o Options, v string) error {
	if err := updater.Swap(o.Exe); err != nil {
		return err
	}
	_, err := service.Restart(o.Exe)
	if err == nil {
		err = lasting(ctx, o)
	}
	if err == nil {
		updater.Clean(o.Exe)
		return fmt.Errorf("version %s didn't work on this computer, so %s runs again; the log of the service says why", v, o.Version)
	}
	err = updater.Swap(o.Exe)
	if err == nil {
		_, err = service.Restart(o.Exe)
	}
	return errors.Join(fmt.Errorf("neither version %s nor %s works; the log of the service says why", v, o.Version), err)
}

// lasting waits until the restarted service answers, and makes sure that it still does a little later.
func lasting(ctx context.Context, o Options) error {
	const pause = 2 * time.Second
	good := 0
	var err error
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		if err = HealthCheck(ctx, o); err != nil {
			good = 0
		} else if good++; good == 5 {
			return nil
		}
	}
	var n *net.OpError
	if err == nil || errors.As(err, &n) {
		return errors.New("it doesn't answer")
	}
	return err
}

func backupSettings(ctx context.Context, o Options, w io.Writer) error {
	dir := o.DataDir
	if o.ConfigPath == "" {
		o.ConfigPath = filepath.Join(dir, "config.yaml")
	}
	cfg, err := config.Load(o.ConfigPath, dir)
	if err != nil {
		return err
	}
	core, err := store.OpenExisting(filepath.Join(dir, store.CoreFile))
	if err != nil {
		return err
	}
	defer core.Close()
	mail, err := store.OpenExisting(filepath.Join(dir, store.MailFile))
	if err != nil {
		return err
	}
	defer mail.Close()
	return backup.Write(ctx, w, backup.Source{Core: core, Mail: mail, Config: cfg, Version: o.Version})
}
