package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Entry is one line of the audit log. Detail must not hold secrets.
type Entry struct {
	ID      int64           `json:"id"`
	At      int64           `json:"at"`
	Actor   string          `json:"actor"`
	IP      string          `json:"ip"`
	Action  string          `json:"action"`
	Summary string          `json:"summary"`
	Detail  json.RawMessage `json:"detail,omitempty"`
}

func (d *DB) AddAudit(ctx context.Context, e Entry) error {
	var detail any
	if len(e.Detail) > 0 {
		detail = string(e.Detail)
	}
	_, err := d.W.ExecContext(ctx, "INSERT INTO audit_log (at, actor, ip, action, summary, detail) VALUES (?, ?, ?, ?, ?, ?)",
		time.Now().UnixMilli(), e.Actor, e.IP, e.Action, e.Summary, detail)
	return err
}

// AuditQuery picks part of the audit log. Limit 0 means everything.
type AuditQuery struct {
	Action, Text  string
	From, To      int64
	Sort          string
	Asc           bool
	Limit, Offset int
}

// Only these reach the ORDER BY.
var auditColumns = map[string]string{"": "at", "at": "at", "actor": "actor", "ip": "ip", "action": "action"}

// like finds a text anywhere, with its % and _ taken literally.
func like(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s) + "%"
}

func (d *DB) Audit(ctx context.Context, q AuditQuery) (rows []Entry, total int, err error) {
	where, args := []string{"1"}, []any{}
	add := func(s string, v ...any) { where, args = append(where, s), append(args, v...) }
	if q.Action != "" {
		add("action = ?", q.Action)
	}
	if q.Text != "" {
		l := like(q.Text)
		add(`(actor LIKE ? ESCAPE '\' OR ip LIKE ? ESCAPE '\' OR summary LIKE ? ESCAPE '\')`, l, l, l)
	}
	if q.From > 0 {
		add("at >= ?", q.From)
	}
	if q.To > 0 {
		add("at < ?", q.To)
	}
	cond := strings.Join(where, " AND ")
	if err := d.R.QueryRowContext(ctx, "SELECT count(*) FROM audit_log WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	col, ok := auditColumns[q.Sort]
	if !ok {
		col = "at"
	}
	dir := " DESC"
	if q.Asc {
		dir = " ASC"
	}
	text := "SELECT id, at, actor, ip, action, summary, detail FROM audit_log WHERE " + cond + " ORDER BY " + col + dir + ", id" + dir
	if q.Limit > 0 {
		text += " LIMIT ? OFFSET ?"
		args = append(args, q.Limit, q.Offset)
	}
	res, err := d.R.QueryContext(ctx, text, args...)
	if err != nil {
		return nil, 0, err
	}
	defer res.Close()
	rows = []Entry{}
	for res.Next() {
		var e Entry
		var detail *string
		if err := res.Scan(&e.ID, &e.At, &e.Actor, &e.IP, &e.Action, &e.Summary, &detail); err != nil {
			return nil, 0, err
		}
		if detail != nil {
			e.Detail = json.RawMessage(*detail)
		}
		rows = append(rows, e)
	}
	return rows, total, res.Err()
}
