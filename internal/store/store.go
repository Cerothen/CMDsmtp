// Package store opens the SQLite databases: core.db for settings, mail.db for messages and the queue.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migrations
var migrations embed.FS

// DB is one database: a single connection for writing and several for reading.
type DB struct {
	W, R *sql.DB
	Path string
}

const (
	CoreFile = "core.db"
	MailFile = "mail.db"
)

// Open opens or creates a database and brings its tables up to date. kind is "core" or "mail".
func Open(ctx context.Context, path, kind string) (*DB, error) {
	// SQLite gives its own files the rights of the database, so that one is made first.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()

	const base = "?_txlock=immediate&_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=journal_size_limit(67108864)"
	w, err := sql.Open("sqlite", path+base)
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	if kind == "mail" {
		if err := giveBackSpace(ctx, w); err != nil {
			w.Close()
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if err := migrate(ctx, w, path, kind); err != nil {
		w.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	r, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(10000)&_pragma=query_only(1)")
	if err != nil {
		w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(4)
	return &DB{W: w, R: r, Path: path}, nil
}

// OpenExisting opens a database that another CMDsmtp may be using, for reading. It changes nothing.
func OpenExisting(path string) (*DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	r, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(10000)&_pragma=query_only(1)")
	if err != nil {
		return nil, err
	}
	return &DB{W: r, R: r, Path: path}, nil
}

// Step tells how far the tables of a database are, also while it is in use. -1: it can't be read.
func Step(ctx context.Context, path string) int {
	d, err := OpenExisting(path)
	if err != nil {
		return -1
	}
	defer d.R.Close()
	step := -1
	if d.R.QueryRowContext(ctx, "PRAGMA user_version").Scan(&step) != nil {
		return -1
	}
	return step
}

// Files are the database and what SQLite keeps beside it while it is open.
func (d *DB) Files() []string { return []string{d.Path, d.Path + "-wal", d.Path + "-shm"} }

// Close moves everything from the write-ahead log into the database.
func (d *DB) Close() error {
	err := d.R.Close()
	_, e := d.W.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return errors.Join(err, e, d.W.Close())
}

// Size is the space on disk, with the write-ahead log.
func (d *DB) Size() int64 {
	var n int64
	for _, p := range []string{d.Path, d.Path + "-wal"} {
		if st, err := os.Stat(p); err == nil {
			n += st.Size()
		}
	}
	return n
}

// Tx runs f in a transaction for writing.
func (d *DB) Tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// giveBackSpace lets deleted mail make the file smaller. For a database made without it, that takes one rewrite.
func giveBackSpace(ctx context.Context, w *sql.DB) error {
	var mode int
	if err := w.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&mode); err != nil || mode == 2 {
		return err
	}
	_, err := w.ExecContext(ctx, "PRAGMA auto_vacuum = 2; VACUUM")
	return err
}

// Lock keeps a second CMDsmtp away from the same data folder. The system frees it when the program ends.
func Lock(ctx context.Context, dir string) (unlock func() error, err error) {
	path := filepath.Join(dir, "lock.db")
	// An existing file isn't opened here: closing it would drop the lock of this process.
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600); err == nil {
		f.Close()
	} else if os.IsExist(err) {
		os.Chmod(path, 0o600)
	}
	db, err := sql.Open("sqlite", path+"?_txlock=exclusive&_pragma=busy_timeout(2000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("%s is in use by another CMDsmtp", dir)
	}
	return func() error { tx.Rollback(); return db.Close() }, nil
}

func migrate(ctx context.Context, db *sql.DB, path, kind string) error {
	files, err := fs.Glob(migrations, "migrations/"+kind+"/*.sql")
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no migrations for %q", kind)
	}
	var have int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&have); err != nil {
		return err
	}
	if have > len(files) {
		return fmt.Errorf("the database was made by a newer version of CMDsmtp (step %d, this one knows %d)", have, len(files))
	}
	if have > 0 && have < len(files) && kind == "core" {
		copyTo := fmt.Sprintf("%s.before-step-%d", path, have+1)
		if _, err := os.Stat(copyTo); errors.Is(err, os.ErrNotExist) {
			if err := SnapshotTo(ctx, db, copyTo); err != nil {
				return fmt.Errorf("copy before the update: %w", err)
			}
		}
	}
	for i := have; i < len(files); i++ {
		text, err := migrations.ReadFile(files[i])
		if err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, string(text)+fmt.Sprintf("\n;PRAGMA user_version = %d;", i+1))
		if err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
		if err != nil {
			return fmt.Errorf("step %s: %w", strings.TrimSuffix(filepath.Base(files[i]), ".sql"), err)
		}
	}
	return nil
}

// SnapshotTo writes a consistent copy of a database in use. The target must not exist.
func SnapshotTo(ctx context.Context, db *sql.DB, target string) error {
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	// A connection for reading refuses even to write another file.
	var reads bool
	if err := c.QueryRowContext(ctx, "PRAGMA query_only").Scan(&reads); err != nil {
		return err
	}
	if reads {
		if _, err := c.ExecContext(ctx, "PRAGMA query_only = 0"); err != nil {
			return err
		}
		defer c.ExecContext(context.WithoutCancel(ctx), "PRAGMA query_only = 1")
	}
	if _, err := c.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
		return err
	}
	return os.Chmod(target, 0o600)
}
