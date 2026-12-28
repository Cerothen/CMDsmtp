package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Cerothen/CMDsmtp/internal/rules"
)

type Route struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	Enabled     bool             `json:"enabled"`
	Conditions  rules.Conditions `json:"conditions"`
	Destination string           `json:"destination"`
	ProviderID  *int64           `json:"providerId"`
	GroupID     *int64           `json:"groupId"`
	Uncertain   string           `json:"uncertain"`
	UpdatedAt   int64            `json:"updatedAt"`
	Version     int64            `json:"version"`
}

type Transform struct {
	ID         int64            `json:"id"`
	Name       string           `json:"name"`
	Enabled    bool             `json:"enabled"`
	Conditions rules.Conditions `json:"conditions"`
	Actions    []rules.Action   `json:"actions"`
	UpdatedAt  int64            `json:"updatedAt"`
	Version    int64            `json:"version"`
}

func toJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // plain structs always work
	}
	return string(b)
}

func (d *DB) Routes(ctx context.Context) ([]Route, error) {
	return all(ctx, d, "SELECT id, name, enabled, conditions, destination, provider_id, group_id, uncertain, updated_at, version FROM routing_rules ORDER BY position, id",
		func(scan func(...any) error, r *Route) error {
			var c string
			if err := scan(&r.ID, &r.Name, &r.Enabled, &c, &r.Destination, &r.ProviderID, &r.GroupID, &r.Uncertain, &r.UpdatedAt, &r.Version); err != nil {
				return err
			}
			return json.Unmarshal([]byte(c), &r.Conditions)
		})
}

func (d *DB) Transforms(ctx context.Context) ([]Transform, error) {
	return all(ctx, d, "SELECT id, name, enabled, conditions, actions, updated_at, version FROM transform_rules ORDER BY position, id",
		func(scan func(...any) error, r *Transform) error {
			var c, a string
			if err := scan(&r.ID, &r.Name, &r.Enabled, &c, &a, &r.UpdatedAt, &r.Version); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(c), &r.Conditions); err != nil {
				return err
			}
			return json.Unmarshal([]byte(a), &r.Actions)
		})
}

// saveRule puts a new rule at the end.
func (d *DB) saveRule(ctx context.Context, table string, id *int64, version int64, cols []string, vals []any) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		if *id == 0 {
			var at int64
			if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(position), 0) + 1 FROM "+table).Scan(&at); err != nil {
				return err
			}
			cols, vals = append(cols, "position"), append(vals, at)
		}
		err := save(ctx, tx, table, id, version, cols, vals)
		if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
			return ErrNotFound
		}
		return err
	})
}

func (d *DB) SaveRoute(ctx context.Context, r *Route) error {
	return d.saveRule(ctx, "routing_rules", &r.ID, r.Version, []string{"name", "enabled", "conditions", "destination", "provider_id", "group_id", "uncertain"},
		[]any{r.Name, r.Enabled, toJSON(r.Conditions), r.Destination, r.ProviderID, r.GroupID, r.Uncertain})
}

func (d *DB) SaveTransform(ctx context.Context, r *Transform) error {
	return d.saveRule(ctx, "transform_rules", &r.ID, r.Version, []string{"name", "enabled", "conditions", "actions"}, []any{r.Name, r.Enabled, toJSON(r.Conditions), toJSON(r.Actions)})
}

func (d *DB) DeleteRoute(ctx context.Context, id int64) error {
	return remove(ctx, d, "routing_rules", id)
}

func (d *DB) DeleteTransform(ctx context.Context, id int64) error {
	return remove(ctx, d, "transform_rules", id)
}

func (d *DB) OrderRoutes(ctx context.Context, ids []int64) error {
	return d.order(ctx, "routing_rules", ids)
}

func (d *DB) OrderTransforms(ctx context.Context, ids []int64) error {
	return d.order(ctx, "transform_rules", ids)
}

// order wants exactly the rules that exist. Otherwise somebody else added or deleted one in the meantime.
func (d *DB) order(ctx context.Context, table string, ids []int64) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			return err
		}
		sorted := slices.Compact(slices.Sorted(slices.Values(ids)))
		if n != len(ids) || n != len(sorted) {
			return ErrChanged
		}
		for i, id := range ids {
			res, err := tx.ExecContext(ctx, "UPDATE "+table+" SET position = ? WHERE id = ?", i+1, id)
			if err != nil {
				return err
			}
			if k, _ := res.RowsAffected(); k == 0 {
				return ErrChanged
			}
		}
		return nil
	})
}

// Content returns a mail as it came, what rules made of it for one delivery (nil if nothing), and the
// header lines that the relay added.
func (d *DB) Content(ctx context.Context, message, delivery int64) (original, changed []byte, added string, err error) {
	var a, b []byte
	err = d.R.QueryRowContext(ctx, `SELECT b.original, coalesce((SELECT signature FROM deliveries WHERE message_id = m.id AND (id = ?2 OR ?2 = 0) ORDER BY id LIMIT 1), '') || m.added, (SELECT v.content FROM deliveries d JOIN versions v ON v.id = d.version_id WHERE d.message_id = m.id AND (d.id = ?2 OR ?2 = 0) ORDER BY d.id LIMIT 1)
		FROM messages m JOIN bodies b ON b.message_id = m.id WHERE m.id = ?1`, message, delivery).Scan(&a, &added, &b)
	if err == sql.ErrNoRows {
		return nil, nil, "", ErrNotFound
	}
	if err != nil {
		return nil, nil, "", err
	}
	if original, err = unpack(a); err != nil {
		return nil, nil, "", fmt.Errorf("original: %w", err)
	}
	if b != nil {
		changed, err = unpack(b)
	}
	return original, changed, added, err
}
