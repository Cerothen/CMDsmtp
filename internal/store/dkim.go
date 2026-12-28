package store

import (
	"context"
	"database/sql"
)

// DKIMKey signs the mail of a domain.
type DKIMKey struct {
	ID       int64  `json:"id"`
	Domain   string `json:"name"`
	Selector string `json:"selector"`
	Enabled  bool   `json:"enabled"`
	// Public is the public key in Base64, as it stands in the DNS record.
	Public    string `json:"public"`
	KeySealed []byte `json:"-"`
	UpdatedAt int64  `json:"updatedAt"`
	Version   int64  `json:"version"`
}

func (d *DB) DKIMKeys(ctx context.Context) ([]DKIMKey, error) {
	return all(ctx, d, "SELECT id, name, selector, enabled, public, key_sealed, updated_at, version FROM dkim_keys ORDER BY name",
		func(scan func(...any) error, k *DKIMKey) error {
			return scan(&k.ID, &k.Domain, &k.Selector, &k.Enabled, &k.Public, &k.KeySealed, &k.UpdatedAt, &k.Version)
		})
}

// SaveDKIMKey works as SaveCertificate: a nil seal keeps the key.
func (d *DB) SaveDKIMKey(ctx context.Context, k *DKIMKey, seal func(id int64) []byte) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		cols, args := []string{"name", "selector", "enabled", "public"}, []any{k.Domain, k.Selector, k.Enabled, k.Public}
		if k.ID == 0 {
			cols, args = append(cols, "key_sealed"), append(args, []byte{})
		}
		if err := save(ctx, tx, "dkim_keys", &k.ID, k.Version, cols, args); err != nil || seal == nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE dkim_keys SET key_sealed = ? WHERE id = ?", seal(k.ID), k.ID)
		return err
	})
}

func (d *DB) DeleteDKIMKey(ctx context.Context, id int64) error {
	return remove(ctx, d, "dkim_keys", id)
}
