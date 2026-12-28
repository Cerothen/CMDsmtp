package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// Token is what a provider gave for the sign-in with OAuth.
type Token struct {
	Account       string
	RefreshSealed []byte
	AccessSealed  []byte
	ExpiresAt     int64
	RenewedAt     int64
	// Error says why the last renewal was refused.
	Error string
}

// Token returns nil if the provider isn't connected.
func (d *DB) Token(ctx context.Context, provider int64) (*Token, error) {
	var t Token
	err := d.R.QueryRowContext(ctx, "SELECT account, refresh_sealed, access_sealed, expires_at, renewed_at, error FROM oauth_tokens WHERE provider_id = ?", provider).
		Scan(&t.Account, &t.RefreshSealed, &t.AccessSealed, &t.ExpiresAt, &t.RenewedAt, &t.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

// SaveToken replaces what is stored. Settings that changed while the token was fetched make it worthless: ErrChanged.
func (d *DB) SaveToken(ctx context.Context, p *Provider, t Token) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		var now Provider
		err := tx.QueryRowContext(ctx, "SELECT kind, auth, client_id, tenant, auth_url, token_url, scope, secret_sealed FROM providers WHERE id = ?", p.ID).
			Scan(&now.Kind, &now.Auth, &now.ClientID, &now.Tenant, &now.AuthURL, &now.TokenURL, &now.Scope, &now.SecretSealed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !SameSignIn(&now, p) || !slices.Equal(now.SecretSealed, p.SecretSealed) {
			return ErrChanged
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO oauth_tokens (provider_id, account, refresh_sealed, access_sealed, expires_at, renewed_at, error) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (provider_id) DO UPDATE SET account = excluded.account, refresh_sealed = excluded.refresh_sealed, access_sealed = excluded.access_sealed,
			expires_at = excluded.expires_at, renewed_at = excluded.renewed_at, error = excluded.error`,
			p.ID, t.Account, t.RefreshSealed, t.AccessSealed, t.ExpiresAt, t.RenewedAt, t.Error)
		return err
	})
}

// SetProviderUser is for the address that a sign-in told.
func (d *DB) SetProviderUser(ctx context.Context, provider int64, user string) error {
	_, err := d.W.ExecContext(ctx, "UPDATE providers SET username = ?, updated_at = ?, version = version + 1 WHERE id = ?", user, now(), provider)
	return err
}

// SameSignIn says whether tokens of one also belong to the other.
func SameSignIn(a, b *Provider) bool {
	return a.Kind == b.Kind && a.Auth == b.Auth && a.ClientID == b.ClientID && a.Tenant == b.Tenant && a.AuthURL == b.AuthURL && a.TokenURL == b.TokenURL && a.Scope == b.Scope
}
