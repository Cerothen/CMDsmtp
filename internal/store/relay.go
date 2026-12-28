package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	// ErrChanged means that somebody else saved in the meantime.
	ErrChanged = errors.New("changed in the meantime")
)

// Taken says that a value which must be unique is in use.
type Taken struct{ Field string }

func (t *Taken) Error() string { return t.Field + " is taken" }

// taken turns SQLite's answer into the field it is about.
func taken(err error) error {
	if err == nil {
		return nil
	}
	_, cols, ok := strings.Cut(err.Error(), "UNIQUE constraint failed: ")
	if !ok {
		return err
	}
	col := cols[strings.IndexByte(cols, '.')+1:]
	if i := strings.IndexAny(col, ", ("); i >= 0 {
		col = col[:i]
	}
	switch col {
	case "network":
		col = "networks"
	case "fingerprint":
		col = "certificates"
	case "mac":
		col = "macs"
	}
	return &Taken{col}
}

type Listener struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Enabled        bool   `json:"enabled"`
	Bind           string `json:"bind"`
	TLSMode        string `json:"tlsMode"`
	AuthMode       string `json:"authMode"`
	UnknownClients string `json:"unknownClients"`
	CertificateID  *int64 `json:"certificateId"`
	MaxSizeMB      int    `json:"maxSizeMb"`
	MaxRecipients  int    `json:"maxRecipients"`
	MaxConnections int    `json:"maxConnections"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
	// ClientCerts: none, optional or required. The certificate counts as a sign-in.
	ClientCerts string `json:"clientCerts"`
	// TrustedProxies are networks, separated by spaces, that must start each connection with a PROXY header.
	TrustedProxies string `json:"trustedProxies"`
	// Tag is a word that rules can ask for.
	Tag       string `json:"tag"`
	UpdatedAt int64  `json:"updatedAt"`
	Version   int64  `json:"version"`
}

type Certificate struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CertPEM   string `json:"certPem"`
	KeySealed []byte `json:"-"`
	SelfMade  bool   `json:"selfMade"`
	// AcmeNames, separated by spaces, are what CMDsmtp fetches the certificate for by itself. The rest is how that went.
	AcmeNames   string `json:"acmeNames"`
	AcmeIssued  bool   `json:"acmeIssued"`
	AcmeTriedAt int64  `json:"acmeTriedAt"`
	AcmeProblem string `json:"acmeProblem"`
	UpdatedAt   int64  `json:"updatedAt"`
	Version     int64  `json:"version"`
}

type Provider struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Enabled        bool   `json:"enabled"`
	Default        bool   `json:"default"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	TLSMode        string `json:"tlsMode"`
	CertSHA256     string `json:"certSha256"`
	Username       string `json:"username"`
	PasswordSealed []byte `json:"-"`
	// Kind is the service, which settles where to sign in with OAuth. Auth: none, password, oauth (as a person) or oauth_app.
	Kind         string `json:"kind"`
	Auth         string `json:"auth"`
	ClientID     string `json:"clientId"`
	SecretSealed []byte `json:"-"`
	Tenant       string `json:"tenant"`
	AuthURL      string `json:"authUrl"`
	TokenURL     string `json:"tokenUrl"`
	Scope        string `json:"scope"`
	// CertificateID is what CMDsmtp shows to a server that asks for a certificate.
	CertificateID *int64 `json:"certificateId"`
	PerMinute     int    `json:"perMinute"`
	PerDay        int    `json:"perDay"`
	// Senders are the addresses that the provider accepts, separated by spaces; only the test of a mail uses them.
	Senders        string `json:"senders"`
	MaxConnections int    `json:"maxConnections"`
	UpdatedAt      int64  `json:"updatedAt"`
	Version        int64  `json:"version"`
}

type Client struct {
	ID        int64            `json:"id"`
	Name      string           `json:"name"`
	State     string           `json:"state"`
	Username  string           `json:"username"`
	Networks  []string         `json:"networks"`
	Note      string           `json:"note"`
	Passwords []ClientPassword `json:"passwords"`
	// Certificates are SHA-256 fingerprints.
	Certificates []string `json:"certificates"`
	MACs         []string `json:"macs"`
	// Capture keeps the client's mail here instead of sending it.
	Capture    bool   `json:"capture"`
	PerMinute  int    `json:"perMinute"`
	PerHour    int    `json:"perHour"`
	PerDay     int    `json:"perDay"`
	LastSeenAt *int64 `json:"lastSeenAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	Version    int64  `json:"version"`
}

type ClientPassword struct {
	ID         int64  `json:"id"`
	Label      string `json:"label"`
	Hash       []byte `json:"-"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt *int64 `json:"lastUsedAt"`
}

func now() int64 { return time.Now().UnixMilli() }

// save inserts when id is 0, otherwise it updates the row if the version still fits.
func save(ctx context.Context, tx *sql.Tx, table string, id *int64, version int64, cols []string, args []any) error {
	cols, args = append(cols, "updated_at"), append(args, now())
	if *id == 0 {
		res, err := tx.ExecContext(ctx, "INSERT INTO "+table+" ("+strings.Join(cols, ", ")+") VALUES (?"+strings.Repeat(", ?", len(cols)-1)+")", args...)
		if err != nil {
			return taken(err)
		}
		*id, err = res.LastInsertId()
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE "+table+" SET "+strings.Join(cols, " = ?, ")+" = ?, version = version + 1 WHERE id = ? AND version = ?", append(args, *id, version)...)
	if err != nil {
		return taken(err)
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	var one int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM "+table+" WHERE id = ?", *id).Scan(&one); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return ErrChanged
}

func remove(ctx context.Context, d *DB, table string, id int64) error {
	res, err := d.W.ExecContext(ctx, "DELETE FROM "+table+" WHERE id = ?", id)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
			return &Taken{"id"}
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func all[T any](ctx context.Context, d *DB, query string, scan func(func(...any) error, *T) error, args ...any) ([]T, error) {
	rows, err := d.R.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		if err := scan(rows.Scan, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (d *DB) Listeners(ctx context.Context) ([]Listener, error) {
	return all(ctx, d, "SELECT id, name, enabled, bind, tls_mode, auth_mode, unknown_clients, certificate_id, max_size_mb, max_recipients, max_connections, timeout_seconds, client_certs, trusted_proxies, tag, updated_at, version FROM listeners ORDER BY name",
		func(scan func(...any) error, l *Listener) error {
			return scan(&l.ID, &l.Name, &l.Enabled, &l.Bind, &l.TLSMode, &l.AuthMode, &l.UnknownClients, &l.CertificateID, &l.MaxSizeMB, &l.MaxRecipients, &l.MaxConnections, &l.TimeoutSeconds, &l.ClientCerts, &l.TrustedProxies, &l.Tag, &l.UpdatedAt, &l.Version)
		})
}

func (d *DB) SaveListener(ctx context.Context, l *Listener) error {
	if l.ClientCerts == "" {
		l.ClientCerts = "none"
	}
	return d.Tx(ctx, func(tx *sql.Tx) error {
		return save(ctx, tx, "listeners", &l.ID, l.Version,
			[]string{"name", "enabled", "bind", "tls_mode", "auth_mode", "unknown_clients", "certificate_id", "max_size_mb", "max_recipients", "max_connections", "timeout_seconds", "client_certs", "trusted_proxies", "tag"},
			[]any{l.Name, l.Enabled, l.Bind, l.TLSMode, l.AuthMode, l.UnknownClients, l.CertificateID, l.MaxSizeMB, l.MaxRecipients, l.MaxConnections, l.TimeoutSeconds, l.ClientCerts, l.TrustedProxies, l.Tag})
	})
}

func (d *DB) DeleteListener(ctx context.Context, id int64) error {
	return remove(ctx, d, "listeners", id)
}

func (d *DB) Certificates(ctx context.Context) ([]Certificate, error) {
	return all(ctx, d, "SELECT id, name, cert_pem, key_sealed, self_made, acme_names, acme_issued, acme_tried_at, acme_problem, updated_at, version FROM certificates ORDER BY name",
		func(scan func(...any) error, c *Certificate) error {
			return scan(&c.ID, &c.Name, &c.CertPEM, &c.KeySealed, &c.SelfMade, &c.AcmeNames, &c.AcmeIssued, &c.AcmeTriedAt, &c.AcmeProblem, &c.UpdatedAt, &c.Version)
		})
}

// SaveCertificate calls seal with the row's id, since a sealed value is bound to its row.
// A nil seal keeps the key.
func (d *DB) SaveCertificate(ctx context.Context, c *Certificate, seal func(id int64) []byte) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		cols, args := []string{"name", "cert_pem", "self_made", "acme_names", "acme_issued", "acme_tried_at", "acme_problem"}, []any{c.Name, c.CertPEM, c.SelfMade, c.AcmeNames, c.AcmeIssued, c.AcmeTriedAt, c.AcmeProblem}
		if c.ID == 0 {
			cols, args = append(cols, "key_sealed"), append(args, []byte{})
		}
		if err := save(ctx, tx, "certificates", &c.ID, c.Version, cols, args); err != nil {
			return err
		}
		if seal == nil {
			return nil
		}
		_, err := tx.ExecContext(ctx, "UPDATE certificates SET key_sealed = ? WHERE id = ?", seal(c.ID), c.ID)
		return err
	})
}

// AcmeTried notes a failed attempt. It is no change of the certificate, so the version stays.
func (d *DB) AcmeTried(ctx context.Context, id, at int64, problem string) error {
	_, err := d.W.ExecContext(ctx, "UPDATE certificates SET acme_tried_at = ?, acme_problem = ? WHERE id = ?", at, problem, id)
	return err
}

// DeleteCertificate answers with Taken if a listener uses it.
func (d *DB) DeleteCertificate(ctx context.Context, id int64) error {
	return remove(ctx, d, "certificates", id)
}

func (d *DB) Providers(ctx context.Context) ([]Provider, error) {
	return all(ctx, d, "SELECT id, name, enabled, is_default, host, port, tls_mode, cert_sha256, username, password_sealed, kind, auth, client_id, secret_sealed, tenant, auth_url, token_url, scope, certificate_id, per_minute, per_day, senders, max_connections, updated_at, version FROM providers ORDER BY name",
		func(scan func(...any) error, p *Provider) error {
			return scan(&p.ID, &p.Name, &p.Enabled, &p.Default, &p.Host, &p.Port, &p.TLSMode, &p.CertSHA256, &p.Username, &p.PasswordSealed, &p.Kind, &p.Auth, &p.ClientID, &p.SecretSealed, &p.Tenant, &p.AuthURL, &p.TokenURL, &p.Scope, &p.CertificateID, &p.PerMinute, &p.PerDay, &p.Senders, &p.MaxConnections, &p.UpdatedAt, &p.Version)
		})
}

// ProviderSecrets work as seal in SaveCertificate: nil keeps what is stored.
type ProviderSecrets struct {
	Password, Secret func(id int64) []byte
	// Disconnect forgets the tokens, since they belong to other settings.
	Disconnect bool
}

// SaveProvider keeps exactly one default as long as there are providers. Credentials that its way to sign in
// doesn't use are removed.
func (d *DB) SaveProvider(ctx context.Context, p *Provider, new ProviderSecrets) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		if p.Default {
			if _, err := tx.ExecContext(ctx, "UPDATE providers SET is_default = 0 WHERE id <> ?", p.ID); err != nil {
				return err
			}
		}
		if err := save(ctx, tx, "providers", &p.ID, p.Version,
			[]string{"name", "enabled", "is_default", "host", "port", "tls_mode", "cert_sha256", "username", "kind", "auth", "client_id", "tenant", "auth_url", "token_url", "scope", "certificate_id", "per_minute", "per_day", "senders", "max_connections"},
			[]any{p.Name, p.Enabled, p.Default, p.Host, p.Port, p.TLSMode, p.CertSHA256, p.Username, p.Kind, p.Auth, p.ClientID, p.Tenant, p.AuthURL, p.TokenURL, p.Scope, p.CertificateID, p.PerMinute, p.PerDay, p.Senders, p.MaxConnections}); err != nil {
			return err
		}
		oauth := p.Auth == "oauth" || p.Auth == "oauth_app"
		for _, x := range []struct {
			column string
			used   bool
			seal   func(int64) []byte
		}{{"password_sealed", p.Auth == "password", new.Password}, {"secret_sealed", oauth, new.Secret}} {
			if x.used && x.seal == nil {
				continue
			}
			var v any
			if x.used {
				v = x.seal(p.ID)
			}
			if _, err := tx.ExecContext(ctx, "UPDATE providers SET "+x.column+" = ? WHERE id = ?", v, p.ID); err != nil {
				return err
			}
		}
		if new.Disconnect || !oauth {
			if _, err := tx.ExecContext(ctx, "DELETE FROM oauth_tokens WHERE provider_id = ?", p.ID); err != nil {
				return err
			}
		}
		return ensureDefault(ctx, tx)
	})
}

func (d *DB) DeleteProvider(ctx context.Context, id int64) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM providers WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return ensureDefault(ctx, tx)
	})
}

func ensureDefault(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE providers SET is_default = 1
		WHERE NOT EXISTS (SELECT 1 FROM providers WHERE is_default = 1) AND id = (SELECT id FROM providers ORDER BY enabled DESC, id LIMIT 1)`)
	return err
}

func (d *DB) Clients(ctx context.Context) ([]Client, error) {
	out, err := all(ctx, d, "SELECT id, name, state, coalesce(username, ''), note, capture, per_minute, per_hour, per_day, last_seen_at, updated_at, version FROM clients ORDER BY name",
		func(scan func(...any) error, c *Client) error {
			c.Networks, c.Certificates, c.MACs, c.Passwords = []string{}, []string{}, []string{}, []ClientPassword{}
			return scan(&c.ID, &c.Name, &c.State, &c.Username, &c.Note, &c.Capture, &c.PerMinute, &c.PerHour, &c.PerDay, &c.LastSeenAt, &c.UpdatedAt, &c.Version)
		})
	if err != nil {
		return nil, err
	}
	at := make(map[int64]*Client, len(out))
	for i := range out {
		at[out[i].ID] = &out[i]
	}
	type network struct {
		client int64
		value  string
	}
	nets, err := all(ctx, d, "SELECT client_id, network FROM client_networks ORDER BY network",
		func(scan func(...any) error, n *network) error { return scan(&n.client, &n.value) })
	if err != nil {
		return nil, err
	}
	for _, n := range nets {
		if c := at[n.client]; c != nil {
			c.Networks = append(c.Networks, n.value)
		}
	}
	certs, err := all(ctx, d, "SELECT client_id, fingerprint FROM client_certificates ORDER BY fingerprint",
		func(scan func(...any) error, n *network) error { return scan(&n.client, &n.value) })
	if err != nil {
		return nil, err
	}
	for _, n := range certs {
		if c := at[n.client]; c != nil {
			c.Certificates = append(c.Certificates, n.value)
		}
	}
	macs, err := all(ctx, d, "SELECT client_id, mac FROM client_macs ORDER BY mac",
		func(scan func(...any) error, n *network) error { return scan(&n.client, &n.value) })
	if err != nil {
		return nil, err
	}
	for _, n := range macs {
		if c := at[n.client]; c != nil {
			c.MACs = append(c.MACs, n.value)
		}
	}
	type password struct {
		client int64
		ClientPassword
	}
	pws, err := all(ctx, d, "SELECT client_id, id, label, hash, created_at, last_used_at FROM client_passwords ORDER BY id",
		func(scan func(...any) error, p *password) error {
			return scan(&p.client, &p.ID, &p.Label, &p.Hash, &p.CreatedAt, &p.LastUsedAt)
		})
	if err != nil {
		return nil, err
	}
	for _, p := range pws {
		if c := at[p.client]; c != nil {
			c.Passwords = append(c.Passwords, p.ClientPassword)
		}
	}
	return out, nil
}

// SaveClient leaves the passwords alone.
func (d *DB) SaveClient(ctx context.Context, c *Client) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		var user any
		if c.Username != "" {
			user = c.Username
		}
		if err := save(ctx, tx, "clients", &c.ID, c.Version, []string{"name", "state", "username", "note", "capture", "per_minute", "per_hour", "per_day"}, []any{c.Name, c.State, user, c.Note, c.Capture, c.PerMinute, c.PerHour, c.PerDay}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM client_networks WHERE client_id = ?", c.ID); err != nil {
			return err
		}
		for _, n := range c.Networks {
			if _, err := tx.ExecContext(ctx, "INSERT INTO client_networks (network, client_id) VALUES (?, ?)", n, c.ID); err != nil {
				return taken(err)
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM client_certificates WHERE client_id = ?", c.ID); err != nil {
			return err
		}
		for _, f := range c.Certificates {
			if _, err := tx.ExecContext(ctx, "INSERT INTO client_certificates (fingerprint, client_id) VALUES (?, ?)", f, c.ID); err != nil {
				return taken(err)
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM client_macs WHERE client_id = ?", c.ID); err != nil {
			return err
		}
		for _, m := range c.MACs {
			if _, err := tx.ExecContext(ctx, "INSERT INTO client_macs (mac, client_id) VALUES (?, ?)", m, c.ID); err != nil {
				return taken(err)
			}
		}
		return nil
	})
}

func (d *DB) SetClientState(ctx context.Context, id int64, state string) error {
	res, err := d.W.ExecContext(ctx, "UPDATE clients SET state = ?, updated_at = ?, version = version + 1 WHERE id = ?", state, now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) DeleteClient(ctx context.Context, id int64) error {
	return remove(ctx, d, "clients", id)
}

func (d *DB) SeenClient(ctx context.Context, id int64, password int64) error {
	_, err := d.W.ExecContext(ctx, "UPDATE clients SET last_seen_at = ? WHERE id = ?", now(), id)
	if err == nil && password != 0 {
		_, err = d.W.ExecContext(ctx, "UPDATE client_passwords SET last_used_at = ? WHERE id = ?", now(), password)
	}
	return err
}

func (d *DB) AddClientPassword(ctx context.Context, client int64, label string, hash []byte) error {
	_, err := d.W.ExecContext(ctx, "INSERT INTO client_passwords (client_id, label, hash, created_at) VALUES (?, ?, ?, ?)", client, label, hash, now())
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return ErrNotFound
	}
	return err
}

func (d *DB) DeleteClientPassword(ctx context.Context, client, id int64) error {
	res, err := d.W.ExecContext(ctx, "DELETE FROM client_passwords WHERE id = ? AND client_id = ?", id, client)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
