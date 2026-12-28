// Package backup packs the data of a running CMDsmtp into one file, and puts it back.
package backup

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"filippo.io/age"

	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

const (
	manifestName = "manifest.json"
	configName   = "config.yaml"
	keyName      = "master.key"
	format       = 1
	dataKeyMeta  = "data_key"
	// MinPassphrase protects a file that may lie around for years.
	MinPassphrase = 12
	// WorkPrefix starts the names of files and folders that are only needed for a moment.
	WorkPrefix = ".cmdsmtp-work-"
)

type manifest struct {
	Format  int               `json:"format"`
	Version string            `json:"version"`
	MadeAt  time.Time         `json:"madeAt"`
	Files   map[string]string `json:"files"` // SHA-256
}

type Source struct {
	Core, Mail *store.DB
	Config     *config.Config
	Version    string
	// WithMail includes the messages and the queue. WithKey includes the master key and needs a passphrase.
	WithMail, WithKey bool
	Passphrase        secret.Text
}

// Write makes a backup while everything goes on. With a passphrase, the whole of it is encrypted; the program
// "age" can open it too.
func Write(ctx context.Context, w io.Writer, s Source) error {
	if s.WithKey && s.Passphrase == "" {
		return errors.New("the master key is only included with a passphrase")
	}
	dir, err := os.MkdirTemp(filepath.Dir(s.Core.Path), WorkPrefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	out := io.WriteCloser(nopCloser{w})
	if s.Passphrase != "" {
		to, err := age.NewScryptRecipient(s.Passphrase.Reveal())
		if err != nil {
			return err
		}
		if out, err = age.Encrypt(w, to); err != nil {
			return err
		}
	}
	z := zip.NewWriter(out)
	m := manifest{Format: format, Version: s.Version, MadeAt: time.Now().UTC().Truncate(time.Second), Files: map[string]string{}}
	add := func(name, path string) error {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		e, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: m.MadeAt})
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(io.MultiWriter(e, h), f)
		m.Files[name] = sum(h)
		return err
	}
	if err := add(configName, s.Config.Path()); err != nil {
		return err
	}
	for name, db := range map[string]*store.DB{store.CoreFile: s.Core, store.MailFile: s.Mail} {
		if name == store.MailFile && !s.WithMail {
			continue
		}
		path := filepath.Join(dir, name)
		if err := store.SnapshotTo(ctx, db.R, path); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := add(name, path); err != nil {
			return err
		}
		os.Remove(path)
	}
	if s.WithKey {
		if err := add(keyName, s.Config.MasterKey()); err != nil {
			return err
		}
	}
	e, err := z.Create(manifestName)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(e).Encode(m); err != nil {
		return err
	}
	return errors.Join(z.Close(), out.Close())
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func sum(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil)) }

type Target struct {
	Dir        string // the data folder; nothing may use it
	ConfigPath string // empty: config.yaml in the data folder
	KeyFile    string // the master key, if the backup has none and the folder neither
	// Passphrase is asked for only if the backup is encrypted.
	Passphrase func() (secret.Text, error)
	// SendQueue lets mail that waited when the backup was made go out. Otherwise it is stopped, because the old
	// CMDsmtp has probably sent it.
	SendQueue bool
	Say       func(format string, a ...any)
}

// Restore checks a backup completely before it touches the data folder. What was there is moved aside, not deleted.
func Restore(ctx context.Context, path string, t Target) (err error) {
	dir, err := filepath.Abs(t.Dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if t.ConfigPath == "" {
		t.ConfigPath = filepath.Join(dir, configName)
	}
	unlock, err := store.Lock(ctx, dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	work, err := os.MkdirTemp(dir, WorkPrefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	plain, err := decrypt(path, work, t.Passphrase)
	if err != nil {
		return err
	}
	m, err := unpack(plain, work)
	if err != nil {
		return err
	}
	cfg, err := config.Load(filepath.Join(work, configName), dir)
	if err != nil {
		return err
	}
	master, err := findKey(work, cfg.MasterKey(), t.KeyFile)
	if err != nil {
		return err
	}
	if err := checkData(ctx, work, m, master, t); err != nil {
		return err
	}

	// From here on, every step only moves files.
	aside := filepath.Join(dir, "before-restore-"+time.Now().Format("20060102-150405"))
	if err := os.Mkdir(aside, 0o700); err != nil {
		return err
	}
	type move struct{ from, to string }
	var undo []move
	rename := func(from, to string) error {
		if err := os.Rename(from, to); err != nil {
			return err
		}
		undo = append(undo, move{to, from})
		return nil
	}
	defer func() {
		if err == nil {
			return
		}
		for _, x := range slices.Backward(undo) {
			err = errors.Join(err, os.Rename(x.from, x.to))
		}
		os.Remove(aside)
	}()
	put := func(name, to string) error {
		if err := rename(to, filepath.Join(aside, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if _, err := os.Stat(filepath.Join(work, name)); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return rename(filepath.Join(work, name), to)
	}
	for _, name := range []string{store.CoreFile, store.MailFile} {
		for _, more := range []string{"-wal", "-shm"} {
			if err := put(name+more, filepath.Join(dir, name+more)); err != nil {
				return err
			}
		}
	}
	// Without mail in the backup, a mail.db of another CMDsmtp must not stay: its clients aren't ours.
	for name, to := range map[string]string{store.CoreFile: filepath.Join(dir, store.CoreFile), store.MailFile: filepath.Join(dir, store.MailFile), configName: t.ConfigPath, keyName: cfg.MasterKey(), "initial-password.txt": filepath.Join(dir, "initial-password.txt")} {
		if err := put(name, to); err != nil {
			return err
		}
	}
	if os.Remove(aside) != nil { // fails unless it is empty
		t.Say("What was here before is in %s.", aside)
	}
	t.Say("Restored the backup of %s, made by CMDsmtp %s.", m.MadeAt.Local().Format("2006-01-02 15:04"), m.Version)
	if cfg.UI.TLS.CertFile != "" {
		t.Say("The certificate of the web interface is not in a backup. config.yaml expects it at %s.", cfg.Resolve(cfg.UI.TLS.CertFile))
	}
	if _, ok := m.Files[store.MailFile]; !ok {
		t.Say("It holds no mail, so the list of mail starts empty.")
	}
	return nil
}

func decrypt(path, work string, passphrase func() (secret.Text, error)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	const start = "age-encryption.org/"
	if b, _ := r.Peek(len(start)); string(b) != start {
		return path, nil
	}
	p, err := passphrase()
	if err != nil {
		return "", err
	}
	id, err := age.NewScryptIdentity(p.Reveal())
	if err != nil {
		return "", err
	}
	in, err := age.Decrypt(r, id)
	if err != nil {
		var no *age.NoIdentityMatchError
		if errors.As(err, &no) {
			return "", errors.New("the passphrase is wrong")
		}
		return "", err
	}
	plain := filepath.Join(work, "backup.zip")
	return plain, write(plain, in)
}

func write(path string, r io.Reader) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Sync(), f.Close())
}

// unpack takes only the files it knows, so a made-up name can't lead out of the folder.
func unpack(path, work string) (*manifest, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, errors.New("this is no backup made by CMDsmtp, or it is damaged")
	}
	defer z.Close()
	e, err := z.Open(manifestName)
	if err != nil {
		return nil, errors.New("this is no backup made by CMDsmtp")
	}
	defer e.Close()
	var m manifest
	if err := json.NewDecoder(io.LimitReader(e, 1<<20)).Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestName, err)
	}
	if m.Format > format {
		return nil, errors.New("this backup was made by a newer version of CMDsmtp")
	}
	for _, name := range []string{configName, store.CoreFile, store.MailFile, keyName} {
		want, ok := m.Files[name]
		if !ok && (name == configName || name == store.CoreFile) {
			return nil, fmt.Errorf("the backup has no %s", name)
		}
		if !ok {
			continue
		}
		f, err := z.Open(name)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		err = write(filepath.Join(work, name), io.TeeReader(f, h))
		f.Close()
		if err != nil {
			return nil, err
		}
		if sum(h) != want {
			return nil, fmt.Errorf("%s in the backup is damaged", name)
		}
	}
	return &m, nil
}

// findKey takes the key from the backup, the given file, or the data folder, in this order, and puts it with the
// other files to restore.
func findKey(work, here, given string) ([]byte, error) {
	inBackup := filepath.Join(work, keyName)
	if _, err := os.Stat(inBackup); err == nil {
		return secret.ReadMasterKey(inBackup)
	}
	from := here
	if given != "" {
		from = given
	}
	key, err := secret.ReadMasterKey(from)
	if errors.Is(err, os.ErrNotExist) && given == "" {
		return nil, errors.New("the backup doesn't include the master key; name your copy of it with --key-file")
	}
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(from)
	if err != nil {
		return nil, err
	}
	return key, secret.WritePrivateFile(inBackup, string(b))
}

// checkData opens the databases, which also brings those of an older version up to date.
func checkData(ctx context.Context, work string, m *manifest, master []byte, t Target) error {
	open := func(name, kind string, f func(*store.DB) error) (err error) {
		db, err := store.Open(ctx, filepath.Join(work, name), kind)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, db.Close()) }()
		var state string
		if err := db.R.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&state); err != nil || state != "ok" {
			return errors.Join(fmt.Errorf("%s in the backup is damaged: %s", name, state), err)
		}
		return f(db)
	}
	err := open(store.CoreFile, "core", func(db *store.DB) error {
		wrapped, err := db.Meta(ctx, dataKeyMeta)
		if err != nil {
			return err
		}
		if _, err := secret.OpenBox(master, wrapped); err != nil {
			return errors.New("the master key doesn't belong to this backup; name the right one with --key-file")
		}
		_, err = db.W.ExecContext(ctx, "DELETE FROM sessions")
		return err
	})
	if _, ok := m.Files[store.MailFile]; err != nil || !ok {
		return err
	}
	return open(store.MailFile, "mail", func(db *store.DB) error {
		if t.SendQueue {
			return nil
		}
		n, err := db.StopQueue(ctx, "Was in the queue when the backup was made.")
		if n > 0 {
			t.Say("Stopped %d mails that were waiting in the queue, because the old CMDsmtp has probably sent them. You find them under Mail as failed.", n)
		}
		return err
	})
}
