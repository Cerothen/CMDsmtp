// CMDsmtp is a self-hosted SMTP relay in one file.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"github.com/Cerothen/CMDsmtp/internal/app"
)

// version is set by the build of a release.
var version = ""

const usage = `Usage: cmdsmtp [command] [options]

Commands:
  run             Start the relay and its web interface (the default)
  backup          Write a backup to the file given with --file, also while CMDsmtp runs
  restore         Put a backup back; CMDsmtp must be stopped
  reset-password  Give the superuser a new random password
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
	command := "run"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command, args = args[0], args[1:]
	}
	o := app.Options{Version: buildVersion(), Stderr: os.Stderr}
	f := flag.NewFlagSet("cmdsmtp", flag.ExitOnError)
	f.Usage = func() {
		fmt.Fprint(f.Output(), usage)
		f.PrintDefaults()
	}
	f.StringVar(&o.DataDir, "data-dir", defaultDataDir(), "`folder` for the config, key and databases")
	f.StringVar(&o.ConfigPath, "config", "", "config `file` (default config.yaml in the data folder)")
	f.StringVar(&o.UIBind, "ui-bind", "", "`address` of the web interface, instead of the one in the config")
	f.StringVar(&o.SMTPBind, "smtp-bind", "", "`address` of a single listener for the first start to make, instead of those on ports 25, 587 and 465")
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
	f.Parse(args)
	if f.NArg() > 0 {
		return fmt.Errorf("unexpected %q; see cmdsmtp --help", f.Arg(0))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch command {
	case "run":
		return app.Run(ctx, o)
	case "backup":
		return app.Backup(ctx, o, b)
	case "restore":
		return app.Restore(ctx, o, b)
	case "reset-password":
		return app.ResetPassword(ctx, o)
	case "healthcheck":
		return app.HealthCheck(ctx, o)
	case "version":
		fmt.Println(o.Version)
		return nil
	}
	return fmt.Errorf("unknown command %q; see cmdsmtp --help", command)
}

func defaultDataDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "data"
	}
	return filepath.Join(filepath.Dir(exe), "data")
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
