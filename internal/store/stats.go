package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Own is the name under which the mail that CMDsmtp writes itself is listed.
const Own = "CMDsmtp"

const hourMS = 3600_000

type bump struct {
	about, name, metric string
	n                   int64
}

func count(ctx context.Context, tx *sql.Tx, at int64, list ...bump) error {
	for _, b := range list {
		if b.n == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO stats (hour, about, name, metric, n) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO UPDATE SET n = n + excluded.n", at/hourMS, b.about, b.name, b.metric, b.n); err != nil {
			return err
		}
	}
	return nil
}

func countArrival(ctx context.Context, tx *sql.Tx, m *Message, recipients int, ways []Way) error {
	list := []bump{}
	for _, x := range [][2]string{{"all", ""}, {"client", statName(m.ClientID, m.ClientName)}} {
		list = append(list, bump{x[0], x[1], "received", 1}, bump{x[0], x[1], "recipients", int64(recipients)}, bump{x[0], x[1], "bytes", m.Size})
	}
	for _, w := range ways {
		if w.Route != "" {
			list = append(list, bump{"route", w.Route, "recipients", int64(len(w.To))})
		}
		if w.Edits == "" {
			continue
		}
		var did struct {
			Edits []struct {
				Rule string
				Same bool
			}
		}
		if err := json.Unmarshal([]byte(w.Edits), &did); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, e := range did.Edits {
			if !e.Same && !seen[e.Rule] {
				seen[e.Rule] = true
				list = append(list, bump{"transform", e.Rule, "recipients", int64(len(w.To))})
			}
		}
	}
	return count(ctx, tx, m.ReceivedAt, list...)
}

// statName: test mail carries the name of the person who sent it.
func statName(client int64, name string) string {
	if client == 0 {
		return Own
	}
	return name
}

func countAttempt(ctx context.Context, tx *sql.Tx, j *Job, r Result, state string, at, ms int64, open int) error {
	list := []bump{{"provider", r.Provider, r.Outcome, 1}, {"provider", r.Provider, "attempts", 1}, {"provider", r.Provider, "ms", ms}}
	var sent, failed int64
	for _, to := range r.Recipients {
		switch to.State {
		case "sent":
			sent++
		case "failed":
			failed++
		}
	}
	if state == DeadLetter {
		failed += int64(open)
	}
	for _, x := range [][2]string{{"all", ""}, {"client", statName(j.ClientID, j.ClientName)}} {
		list = append(list, bump{x[0], x[1], "delivered", sent}, bump{x[0], x[1], "failed", failed})
	}
	list = append(list, bump{"provider", r.Provider, "delivered", sent})
	return count(ctx, tx, at, list...)
}

// StatRow has the counts of one name, or of one stretch of time starting At.
type StatRow struct {
	Name   string           `json:"name"`
	At     int64            `json:"at"`
	Counts map[string]int64 `json:"counts"`
}

// StatsByName sums up everything of one kind.
func (d *DB) StatsByName(ctx context.Context, about string, from, to int64) ([]StatRow, error) {
	return d.stats(ctx, "SELECT name, 0, metric, sum(n) FROM stats WHERE about = ? AND hour >= ? AND hour < ? GROUP BY name, metric ORDER BY name", about, from/hourMS, to/hourMS)
}

// StatsByTime has a row for each stretch of so many hours in which something happened, newest first. shift is the
// distance to UTC in milliseconds, so that a day starts at midnight where the reader is.
func (d *DB) StatsByTime(ctx context.Context, from, to, hours, shift int64) ([]StatRow, error) {
	size := hours * hourMS
	return d.stats(ctx, "SELECT '', (hour * 3600000 + ?1) / ?2 * ?2 - ?1 AS at, metric, sum(n) FROM stats WHERE about = 'all' AND hour >= ?3 AND hour < ?4 GROUP BY at, metric ORDER BY at DESC", shift, size, from/hourMS, to/hourMS)
}

func (d *DB) stats(ctx context.Context, query string, args ...any) ([]StatRow, error) {
	type one struct {
		StatRow
		metric string
		n      int64
	}
	list, err := all(ctx, d, query, func(scan func(...any) error, x *one) error { return scan(&x.Name, &x.At, &x.metric, &x.n) }, args...)
	out := []StatRow{}
	for _, x := range list {
		if k := len(out); k == 0 || out[k-1].Name != x.Name || out[k-1].At != x.At {
			x.Counts = map[string]int64{}
			out = append(out, x.StatRow)
		}
		out[len(out)-1].Counts[x.metric] = x.n
	}
	return out, err
}

// Troubled counts deliveries that ended without success since a time.
func (d *DB) Troubled(ctx context.Context, since int64) (n int, err error) {
	err = d.R.QueryRowContext(ctx, "SELECT count(*) FROM deliveries WHERE state IN ('failed', 'dead-letter') AND attempts > 0 AND updated_at >= ?", since).Scan(&n)
	return
}
