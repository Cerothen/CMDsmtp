// CMDsmtp is a self-hosted SMTP relay in one file.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"github.com/Cerothen/CMDsmtp/internal/app"
	"github.com/Cerothen/CMDsmtp/internal/service"
	"github.com/Cerothen/CMDsmtp/internal/updater"
)

// version is set by the build of a release.
var version = ""

const usage = `Usage: cmdsmtp [command] [options]

Commands:
  run             Start the relay and its web interface (the default)
  backup          Write a backup to the file given with --file, also while CMDsmtp runs
  restore         Put a backup back; CMDsmtp must be stopped
  install         Make CMDsmtp a service that starts with the computer, or update it
  update          Install the newest release and restart the service
  uninstall       Remove the service; the data stays
  reset-password  Give the superuser a new random password, and allow signing in with it
  healthcheck     Exit with 0 if a running CMDsmtp works
  version         Print the version

Options:
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cmdsmtp:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command, args := "run", service.Command(args)
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command, args = args[0], args[1:]
	}
	o := app.Options{Version: buildVersion(), Exe: updater.Executable(), Stderr: os.Stderr}
	f := flag.NewFlagSet("cmdsmtp", flag.ExitOnError)
	f.Usage = func() {
		fmt.Fprint(f.Output(), usage)
		f.PrintDefaults()
	}
	data := defaultDataDir()
	if command == "install" {
		data = service.DataDir()
	}
	f.StringVar(&o.DataDir, "data-dir", data, "`folder` for the config, key and databases")
	f.StringVar(&o.ConfigPath, "config", "", "config `file` (default config.yaml in the data folder)")
	f.StringVar(&o.UIBind, "ui-bind", "", "`address` of the web interface, instead of the one in the config")
	f.StringVar(&o.SMTPBind, "smtp-bind", "", "`address` of a single listener for the first start to make, instead of those on ports 25, 587 and 465")
	if command == "run" {
		f.StringVar(&o.LogFile, "log-file", "", "log `file` in the data folder, if the config names none")
	}
	var b app.BackupOptions
	if command == "backup" || command == "restore" {
		f.StringVar(&b.File, "file", "", "the backup `file`")
		f.StringVar(&b.PassphraseFile, "passphrase-file", "", "`file` whose first line is the passphrase (or set CMDSMTP_PASSPHRASE)")
	}
	if command == "backup" {
		f.BoolVar(&b.NoMail, "no-mail", false, "leave out the messages and the queue")
		f.BoolVar(&b.WithKey, "with-key", false, "include the master key; needs a passphrase")
	}
	if command == "restore" {
		f.StringVar(&b.KeyFile, "key-file", "", "your copy of the master key, if the backup doesn't include it")
		f.BoolVar(&b.SendQueue, "send-queue", false, "send the mail that was waiting when the backup was made")
	}
	var up app.UpdateOptions
	if command == "update" {
		f.BoolVar(&up.Check, "check", false, "only say whether there is a newer release")
		f.BoolVar(&up.Previews, "previews", false, "also releases marked as a preview")
		f.BoolVar(&up.Requested, "requested", false, "install what the web interface asked for; the update helper uses this")
	}
	f.Parse(args)
	if f.NArg() > 0 {
		return fmt.Errorf("unexpected %q; see cmdsmtp --help", f.Arg(0))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch command {
	case "run":
		err := service.Run(ctx, func(ctx context.Context) error { return app.Run(ctx, o) })
		if errors.Is(err, service.ErrRestart) {
			return updater.Restart(o.Exe)
		}
		return err
	case "update":
		return app.Update(ctx, o, up)
	case "install":
		return app.Install(ctx, o)
	case "uninstall":
		return service.Uninstall(o.Stderr)
	case "backup":
		return errors.Join(app.Backup(ctx, o, b), service.KeepOwner(o.DataDir))
	case "restore":
		return errors.Join(app.Restore(ctx, o, b), service.KeepOwner(o.DataDir))
	case "reset-password":
		return errors.Join(app.ResetPassword(ctx, o), service.KeepOwner(o.DataDir))
	case "healthcheck":
		return app.HealthCheck(ctx, o)
	case "version":
		fmt.Println(o.Version)
		return nil
	}
	return fmt.Errorf("unknown command %q; see cmdsmtp --help", command)
}

// defaultDataDir is beside the program, unless this computer has CMDsmtp as a service.
func defaultDataDir() string {
	beside := "data"
	if exe, err := os.Executable(); err == nil {
		beside = filepath.Join(filepath.Dir(exe), "data")
	}
	if _, err := os.Stat(beside); err != nil {
		if _, err := os.Stat(service.DataDir()); err == nil {
			return service.DataDir()
		}
	}
	return beside
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return "dev-" + s.Value[:7]
			}
		}
	}
	return "dev"
}
