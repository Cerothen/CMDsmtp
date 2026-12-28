package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Cerothen/CMDsmtp/internal/backup"
	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

type BackupOptions struct {
	File, PassphraseFile, KeyFile string
	NoMail, WithKey, SendQueue    bool
}

func (b *BackupOptions) passphrase() (secret.Text, error) {
	if b.PassphraseFile == "" {
		return secret.Text(os.Getenv("CMDSMTP_PASSPHRASE")), nil
	}
	text, err := os.ReadFile(b.PassphraseFile)
	line, _, _ := strings.Cut(string(text), "\n")
	return secret.Text(strings.TrimRight(line, "\r")), err
}

// Backup writes a backup. The databases may be in use.
func Backup(ctx context.Context, o Options, b BackupOptions) (err error) {
	if b.File == "" {
		return errors.New("name the new file with --file")
	}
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
	pass, err := b.passphrase()
	if err != nil {
		return err
	}
	if n := utf8.RuneCountInString(pass.Reveal()); n > 0 && n < backup.MinPassphrase {
		return fmt.Errorf("use a passphrase of at least %d characters", backup.MinPassphrase)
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
	f, err := os.OpenFile(b.File, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = backup.Write(ctx, f, backup.Source{Core: core, Mail: mail, Config: cfg, Version: o.Version, WithMail: !b.NoMail, WithKey: b.WithKey, Passphrase: pass})
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(b.File)
		return err
	}
	fmt.Fprintf(o.Stderr, "Wrote %s.\n", b.File)
	if !b.WithKey {
		fmt.Fprintf(o.Stderr, "It doesn't include %s. Without that key, stored passwords and sign-ins can't be read.\n", cfg.MasterKey())
	}
	return nil
}

func Restore(ctx context.Context, o Options, b BackupOptions) error {
	if b.File == "" {
		return errors.New("name the backup with --file")
	}
	return backup.Restore(ctx, b.File, backup.Target{Dir: o.DataDir, ConfigPath: o.ConfigPath, KeyFile: b.KeyFile, SendQueue: b.SendQueue,
		Passphrase: func() (secret.Text, error) {
			p, err := b.passphrase()
			if err == nil && p == "" {
				err = errors.New("this backup needs its passphrase; use --passphrase-file or CMDSMTP_PASSPHRASE")
			}
			return p, err
		},
		Say: func(format string, a ...any) { fmt.Fprintf(o.Stderr, format+"\n", a...) },
	})
}
