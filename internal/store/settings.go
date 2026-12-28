package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Meta returns nil without an error if there is no such value.
func (d *DB) Meta(ctx context.Context, key string) ([]byte, error) {
	var v []byte
	err := d.R.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

func (d *DB) SetMeta(ctx context.Context, key string, v []byte) error {
	_, err := d.W.ExecContext(ctx, "INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT DO UPDATE SET value = excluded.value", key, v)
	return err
}

// Setting fills v, or leaves it as it is if the setting was never saved.
func (d *DB) Setting(ctx context.Context, key string, v any) error {
	return d.readJSON(ctx, v, "SELECT value FROM settings WHERE key = ?", key)
}

func (d *DB) SetSetting(ctx context.Context, key string, v any) error {
	return d.writeJSON(ctx, v, "INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT DO UPDATE SET value = excluded.value", key)
}

func (d *DB) Preferences(ctx context.Context, user string, v any) error {
	return d.readJSON(ctx, v, "SELECT value FROM preferences WHERE user = ?", user)
}

func (d *DB) SetPreferences(ctx context.Context, user string, v any) error {
	return d.writeJSON(ctx, v, "INSERT INTO preferences (user, value) VALUES (?, ?) ON CONFLICT DO UPDATE SET value = excluded.value", user)
}

func (d *DB) readJSON(ctx context.Context, v any, query, key string) error {
	var s string
	err := d.R.QueryRowContext(ctx, query, key).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(s), v)
}

func (d *DB) writeJSON(ctx context.Context, v any, query, key string) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = d.W.ExecContext(ctx, query, key, string(b))
	return err
}
