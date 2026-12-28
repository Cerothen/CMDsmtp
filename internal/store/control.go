package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Group is a chain of providers: the next one helps when the one before can't send.
type Group struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Default     bool    `json:"default"`
	Providers   []int64 `json:"providers"`
	SwitchAfter int     `json:"switchAfter"`
	OnPolicy    bool    `json:"onPolicy"`
	Uncertain   string  `json:"uncertain"`
	UpdatedAt   int64   `json:"updatedAt"`
	Version     int64   `json:"version"`
}

func (d *DB) Groups(ctx context.Context) ([]Group, error) {
	out, err := all(ctx, d, "SELECT id, name, is_default, switch_after, on_policy, uncertain, updated_at, version FROM failover_groups ORDER BY name",
		func(scan func(...any) error, g *Group) error {
			g.Providers = []int64{}
			return scan(&g.ID, &g.Name, &g.Default, &g.SwitchAfter, &g.OnPolicy, &g.Uncertain, &g.UpdatedAt, &g.Version)
		})
	if err != nil {
		return nil, err
	}
	type member struct{ group, provider int64 }
	ms, err := all(ctx, d, "SELECT group_id, provider_id FROM failover_members ORDER BY group_id, position",
		func(scan func(...any) error, m *member) error { return scan(&m.group, &m.provider) })
	for _, m := range ms {
		for i := range out {
			if out[i].ID == m.group {
				out[i].Providers = append(out[i].Providers, m.provider)
			}
		}
	}
	return out, err
}

func (d *DB) SaveGroup(ctx context.Context, g *Group) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		if g.Default {
			if _, err := tx.ExecContext(ctx, "UPDATE failover_groups SET is_default = 0 WHERE id <> ?", g.ID); err != nil {
				return err
			}
		}
		if err := save(ctx, tx, "failover_groups", &g.ID, g.Version, []string{"name", "is_default", "switch_after", "on_policy", "uncertain"}, []any{g.Name, g.Default, g.SwitchAfter, g.OnPolicy, g.Uncertain}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM failover_members WHERE group_id = ?", g.ID); err != nil {
			return err
		}
		for i, p := range g.Providers {
			if _, err := tx.ExecContext(ctx, "INSERT INTO failover_members (group_id, provider_id, position) VALUES (?, ?, ?)", g.ID, p, i); err != nil {
				if strings.Contains(err.Error(), "FOREIGN KEY") {
					return ErrNotFound
				}
				return err
			}
		}
		return nil
	})
}

func (d *DB) DeleteGroup(ctx context.Context, id int64) error {
	return remove(ctx, d, "failover_groups", id)
}

// Suppression is an address that gets no mail.
type Suppression struct {
	ID        int64  `json:"id"`
	Address   string `json:"address"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
	CreatedAt int64  `json:"createdAt"`
	ExpiresAt *int64 `json:"expiresAt"`
}

func (d *DB) Suppressions(ctx context.Context) ([]Suppression, error) {
	return all(ctx, d, "SELECT id, address, reason, source, created_at, expires_at FROM suppressions WHERE expires_at IS NULL OR expires_at > ? ORDER BY address",
		func(scan func(...any) error, s *Suppression) error {
			return scan(&s.ID, &s.Address, &s.Reason, &s.Source, &s.CreatedAt, &s.ExpiresAt)
		}, now())
}

// Suppress adds addresses or renews them. What a person entered is never replaced by an automatic entry.
func (d *DB) Suppress(ctx context.Context, reason, source string, expires *int64, addresses ...string) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		for _, a := range addresses {
			if _, err := tx.ExecContext(ctx, `INSERT INTO suppressions (address, reason, source, created_at, expires_at) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (address) DO UPDATE SET reason = excluded.reason, source = excluded.source, created_at = excluded.created_at, expires_at = excluded.expires_at
				WHERE excluded.source = 'manual' OR source = 'auto'`, strings.ToLower(a), reason, source, now(), expires); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *DB) DeleteSuppression(ctx context.Context, id int64) error {
	return remove(ctx, d, "suppressions", id)
}

func (d *DB) ExpireSuppressions(ctx context.Context) error {
	_, err := d.W.ExecContext(ctx, "DELETE FROM suppressions WHERE expires_at <= ?", now())
	return err
}

// Minute is how much went through in one minute, counted from 1970.
type Minute struct{ At, N int64 }

func minute(scan func(...any) error, m *Minute) error { return scan(&m.At, &m.N) }

// ClientMinutes counts recipients of the last day.
func (d *DB) ClientMinutes(ctx context.Context, client int64) ([]Minute, error) {
	return all(ctx, d, "SELECT received_at / 60000 AS at, sum(recipients) FROM messages WHERE client_id = ? AND received_at > ? GROUP BY at ORDER BY at", minute, client, now()-24*time.Hour.Milliseconds())
}

// ProviderMinutes counts attempts of the last day.
func (d *DB) ProviderMinutes(ctx context.Context, name string) ([]Minute, error) {
	return all(ctx, d, "SELECT at / 60000 AS m, count(*) FROM attempts WHERE provider_name = ? AND at > ? GROUP BY m ORDER BY m", minute, name, now()-24*time.Hour.Milliseconds())
}
