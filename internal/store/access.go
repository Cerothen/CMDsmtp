package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// Channel is a way to tell somebody that something happened.
type Channel struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Enabled   bool     `json:"enabled"`
	Secret    []byte   `json:"-"`
	Target    string   `json:"target"`
	Sender    string   `json:"sender"`
	Events    []string `json:"events"`
	UpdatedAt int64    `json:"updatedAt"`
	Version   int64    `json:"version"`
}

func (d *DB) Channels(ctx context.Context) ([]Channel, error) {
	return all(ctx, d, "SELECT id, name, kind, enabled, secret, target, sender, events, updated_at, version FROM channels ORDER BY name",
		func(scan func(...any) error, c *Channel) error {
			var events string
			if err := scan(&c.ID, &c.Name, &c.Kind, &c.Enabled, &c.Secret, &c.Target, &c.Sender, &events, &c.UpdatedAt, &c.Version); err != nil {
				return err
			}
			return json.Unmarshal([]byte(events), &c.Events)
		})
}

// SaveChannel keeps the stored secret if seal is nil.
func (d *DB) SaveChannel(ctx context.Context, c *Channel, seal func(id int64) []byte) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		if err := save(ctx, tx, "channels", &c.ID, c.Version, []string{"name", "kind", "enabled", "target", "sender", "events"}, []any{c.Name, c.Kind, c.Enabled, c.Target, c.Sender, toJSON(c.Events)}); err != nil {
			return err
		}
		if seal == nil {
			return nil
		}
		c.Secret = seal(c.ID)
		_, err := tx.ExecContext(ctx, "UPDATE channels SET secret = ? WHERE id = ?", c.Secret, c.ID)
		return err
	})
}

func (d *DB) DeleteChannel(ctx context.Context, id int64) error {
	return remove(ctx, d, "channels", id)
}

// APIToken lets a program use the API. The token itself is shown once and not stored.
type APIToken struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Hash       []byte   `json:"-"`
	Scopes     []string `json:"scopes"`
	Networks   []string `json:"networks"`
	CreatedBy  string   `json:"createdBy"`
	CreatedAt  int64    `json:"createdAt"`
	ExpiresAt  *int64   `json:"expiresAt"`
	LastUsedAt *int64   `json:"lastUsedAt"`
}

const tokenColumns = "id, name, hash, scopes, networks, created_by, created_at, expires_at, last_used_at"

func scanToken(scan func(...any) error, t *APIToken) error {
	var scopes, networks string
	err := scan(&t.ID, &t.Name, &t.Hash, &scopes, &networks, &t.CreatedBy, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt)
	t.Scopes, t.Networks = strings.Fields(scopes), strings.Fields(networks)
	return err
}

func (d *DB) APITokens(ctx context.Context) ([]APIToken, error) {
	return all(ctx, d, "SELECT "+tokenColumns+" FROM api_tokens ORDER BY name", scanToken)
}

// APIToken finds one by its hash, or returns ErrNotFound.
func (d *DB) APIToken(ctx context.Context, hash []byte) (*APIToken, error) {
	list, err := all(ctx, d, "SELECT "+tokenColumns+" FROM api_tokens WHERE hash = ?", scanToken, hash)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (d *DB) AddAPIToken(ctx context.Context, t *APIToken) error {
	res, err := d.W.ExecContext(ctx, "INSERT INTO api_tokens (name, hash, scopes, networks, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		t.Name, t.Hash, strings.Join(t.Scopes, " "), strings.Join(t.Networks, " "), t.CreatedBy, now(), t.ExpiresAt)
	if err != nil {
		return taken(err)
	}
	t.ID, err = res.LastInsertId()
	return err
}

func (d *DB) UsedAPIToken(ctx context.Context, id int64) error {
	_, err := d.W.ExecContext(ctx, "UPDATE api_tokens SET last_used_at = ? WHERE id = ?", now(), id)
	return err
}

func (d *DB) DeleteAPIToken(ctx context.Context, id int64) error {
	return remove(ctx, d, "api_tokens", id)
}
