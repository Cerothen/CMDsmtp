package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
)

// States of a delivery.
const (
	Held       = "held"
	Queued     = "queued"
	Sending    = "sending"
	Deferred   = "deferred"
	Sent       = "sent"
	Failed     = "failed"
	DeadLetter = "dead-letter"
)

// Outcomes of an attempt. Uncertain: the provider got everything but didn't answer.
const Uncertain = "uncertain"

type Message struct {
	ID           int64  `json:"id"`
	ReceivedAt   int64  `json:"receivedAt"`
	ListenerName string `json:"listenerName"`
	ClientID     int64  `json:"clientId"`
	ClientName   string `json:"clientName"`
	ClientIP     string `json:"clientIp"`
	Auth         string `json:"auth"`
	Helo         string `json:"helo"`
	MailFrom     string `json:"mailFrom"`
	HeaderFrom   string `json:"headerFrom"`
	Subject      string `json:"subject"`
	MessageID    string `json:"messageId"`
	Size         int64  `json:"size"`
	UTF8         bool   `json:"-"`
	Added        string `json:"-"`
	HasSecrets   bool   `json:"-"`
}

// Row is one line of the mail list: a message and how far its delivery is.
type Row struct {
	Message
	State      string `json:"state"`
	Recipients string `json:"recipients"`
	Provider   string `json:"provider"`
	Reply      string `json:"reply"`
	NextAt     int64  `json:"nextAt"`
}

type Recipient struct {
	Address string `json:"address"`
	State   string `json:"state"`
	Reply   string `json:"reply"`
}

type Attempt struct {
	At         int64  `json:"at"`
	DurationMS int64  `json:"durationMs"`
	Provider   string `json:"provider"`
	Outcome    string `json:"outcome"`
	Reply      string `json:"reply"`
	TLS        string `json:"tls"`
}

type Detail struct {
	Row
	To       []Recipient `json:"to"`
	Attempts []Attempt   `json:"attempts"`
	HasBody  bool        `json:"hasBody"`
}

// Job is a delivery that a worker has taken.
type Job struct {
	ID, MessageID   int64
	Tries           int
	GiveUpAt        int64
	MailFrom, Added string
	UTF8            bool
	Original        []byte
	To              []string
}

// Result is what came of one attempt. Recipients without an entry stay open.
type Result struct {
	Provider   string
	Outcome    string
	Reply, TLS string
	Start      time.Time
	Recipients map[string]Recipient
	// Wait is the time until the next attempt.
	Wait time.Duration
}

func pack(b []byte) ([]byte, error) {
	var out bytes.Buffer
	z, _ := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if _, err := z.Write(b); err != nil {
		return nil, err
	}
	err := z.Close()
	return out.Bytes(), err
}

func unpack(b []byte) ([]byte, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

// AddMessage stores a mail and its place in the queue in one step. Only after it returns may the sender hear "250".
func (d *DB) AddMessage(ctx context.Context, m *Message, original []byte, to []string, state string, provider int64, giveUp time.Duration) error {
	body, err := pack(original)
	if err != nil {
		return err
	}
	return d.Tx(ctx, func(tx *sql.Tx) error {
		var client any
		if m.ClientID != 0 {
			client = m.ClientID
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO messages (received_at, listener_name, client_id, client_name, client_ip, auth, helo, mail_from, header_from, subject, message_id, size, utf8, added, has_secrets)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, m.ReceivedAt, m.ListenerName, client, m.ClientName, m.ClientIP, m.Auth, m.Helo, m.MailFrom, m.HeaderFrom, m.Subject, m.MessageID, m.Size, m.UTF8, m.Added, m.HasSecrets)
		if err != nil {
			return err
		}
		if m.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO bodies (message_id, original) VALUES (?, ?)", m.ID, body); err != nil {
			return err
		}
		var via any
		if provider != 0 {
			via = provider
		}
		res, err = tx.ExecContext(ctx, "INSERT INTO deliveries (message_id, provider_id, provider_name, state, give_up_at, next_at, updated_at) VALUES (?, ?, '', ?, ?, ?, ?)",
			m.ID, via, state, m.ReceivedAt+giveUp.Milliseconds(), m.ReceivedAt, m.ReceivedAt)
		if err != nil {
			return err
		}
		delivery, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, a := range to {
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO delivery_recipients (delivery_id, address, state) VALUES (?, ?, 'open')", delivery, a); err != nil {
				return err
			}
		}
		return nil
	})
}

// HeldBy counts what waits for the approval of a client.
func (d *DB) HeldBy(ctx context.Context, client int64) (n int, err error) {
	err = d.R.QueryRowContext(ctx, "SELECT count(*) FROM deliveries d JOIN messages m ON m.id = d.message_id WHERE d.state = 'held' AND m.client_id = ?", client).Scan(&n)
	return
}

// Release lets held mail of a client go, or fails it.
func (d *DB) Release(ctx context.Context, client int64, approved bool, giveUp time.Duration) error {
	t := now()
	return d.Tx(ctx, func(tx *sql.Tx) error {
		const mine = " WHERE state = 'held' AND message_id IN (SELECT id FROM messages WHERE client_id = ?)"
		if approved {
			_, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = 'queued', next_at = ?, give_up_at = ?, updated_at = ?"+mine, t, t+giveUp.Milliseconds(), t, client)
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE delivery_recipients SET state = 'failed', reply = 'The client was denied.' WHERE state = 'open' AND delivery_id IN (SELECT id FROM deliveries"+mine+")", client); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = 'failed', reply = 'The client was denied.', updated_at = ?"+mine, t, client)
		return err
	})
}

// Recover puts back what was being sent when the program ended. Whether the provider got it can't be known.
func (d *DB) Recover(ctx context.Context) (n int64, err error) {
	t := now()
	err = d.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO attempts (delivery_id, at, duration_ms, provider_name, outcome, reply, tls)
			SELECT id, updated_at, 0, provider_name, 'uncertain', 'CMDsmtp stopped during this attempt.', '' FROM deliveries WHERE state = 'sending'`); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = 'queued', next_at = ?, updated_at = ? WHERE state = 'sending'", t, t)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return
}

// Take marks up to limit due deliveries of one provider as being sent. The default provider also gets
// everything whose own provider isn't in the list of those in use.
func (d *DB) Take(ctx context.Context, provider int64, name string, isDefault bool, inUse []int64, limit int) ([]int64, error) {
	cond, args := "provider_id = ?", []any{provider}
	if isDefault {
		cond = "(provider_id IS NULL OR provider_id = ? OR provider_id NOT IN (0" + strings.Repeat(", ?", len(inUse)) + "))"
		for _, id := range inUse {
			args = append(args, id)
		}
	}
	t := now()
	args = append([]any{t, name}, append(args, t, limit)...)
	rows, err := d.W.QueryContext(ctx, `UPDATE deliveries SET state = 'sending', updated_at = ?, attempts = attempts + 1, tries = tries + 1, provider_name = ?
		WHERE id IN (SELECT id FROM deliveries WHERE state IN ('queued', 'deferred') AND `+cond+` AND next_at <= ? ORDER BY next_at, id LIMIT ?) RETURNING id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, rows.Err()
}

// NextDue returns when the earliest waiting delivery is due, or 0.
func (d *DB) NextDue(ctx context.Context) (at int64, err error) {
	err = d.R.QueryRowContext(ctx, "SELECT coalesce(min(next_at), 0) FROM deliveries WHERE state IN ('queued', 'deferred')").Scan(&at)
	return
}

// LoadJob reads what a worker needs. Only recipients that are still open are included.
func (d *DB) LoadJob(ctx context.Context, id int64) (*Job, error) {
	j := &Job{ID: id}
	var body []byte
	err := d.R.QueryRowContext(ctx, `SELECT d.message_id, d.tries, d.give_up_at, m.mail_from, m.added, m.utf8, b.original
		FROM deliveries d JOIN messages m ON m.id = d.message_id JOIN bodies b ON b.message_id = m.id WHERE d.id = ?`, id).
		Scan(&j.MessageID, &j.Tries, &j.GiveUpAt, &j.MailFrom, &j.Added, &j.UTF8, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if j.Original, err = unpack(body); err != nil {
		return nil, err
	}
	j.To, err = all(ctx, d, "SELECT address FROM delivery_recipients WHERE delivery_id = ? AND state = 'open'",
		func(scan func(...any) error, s *string) error { return scan(s) }, id)
	return j, err
}

// Finish records an attempt and decides the next state. redact makes the archive copy once a mail is done.
func (d *DB) Finish(ctx context.Context, j *Job, r Result, redact func([]byte) []byte) (state string, err error) {
	t := now()
	err = d.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO attempts (delivery_id, at, duration_ms, provider_name, outcome, reply, tls) VALUES (?, ?, ?, ?, ?, ?, ?)",
			j.ID, r.Start.UnixMilli(), time.Since(r.Start).Milliseconds(), r.Provider, r.Outcome, r.Reply, r.TLS); err != nil {
			return err
		}
		for _, to := range r.Recipients {
			if _, err := tx.ExecContext(ctx, "UPDATE delivery_recipients SET state = ?, reply = ? WHERE delivery_id = ? AND address = ?", to.State, to.Reply, j.ID, to.Address); err != nil {
				return err
			}
		}
		var open, failed int
		if err := tx.QueryRowContext(ctx, "SELECT coalesce(sum(state = 'open'), 0), coalesce(sum(state = 'failed'), 0) FROM delivery_recipients WHERE delivery_id = ?", j.ID).Scan(&open, &failed); err != nil {
			return err
		}
		next := t + r.Wait.Milliseconds()
		switch {
		case open > 0 && next < j.GiveUpAt:
			state = Deferred
		case open > 0:
			state = DeadLetter
		case failed > 0:
			state = Failed
		default:
			state = Sent
		}
		if _, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = ?, next_at = ?, updated_at = ?, reply = ? WHERE id = ?", state, next, t, r.Reply, j.ID); err != nil {
			return err
		}
		if state == Sent {
			var secrets bool
			if err := tx.QueryRowContext(ctx, "SELECT has_secrets FROM messages WHERE id = ?", j.MessageID).Scan(&secrets); err != nil {
				return err
			}
			if secrets {
				return replaceBody(ctx, tx, j.MessageID, redact(j.Original))
			}
		}
		return nil
	})
	return
}

func replaceBody(ctx context.Context, tx *sql.Tx, message int64, b []byte) error {
	z, err := pack(b)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE bodies SET original = ? WHERE message_id = ?", z, message); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE messages SET has_secrets = 0 WHERE id = ?", message)
	return err
}

// Retry sends what isn't delivered yet once more, now.
func (d *DB) Retry(ctx context.Context, message int64, giveUp time.Duration) error {
	t := now()
	return d.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE deliveries SET state = 'queued', tries = 0, next_at = ?, give_up_at = ?, updated_at = ?
			WHERE message_id = ? AND state IN ('deferred', 'failed', 'dead-letter') AND EXISTS (SELECT 1 FROM bodies WHERE message_id = deliveries.message_id)`, t, t+giveUp.Milliseconds(), t, message)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = tx.ExecContext(ctx, "UPDATE delivery_recipients SET state = 'open' WHERE state = 'failed' AND delivery_id IN (SELECT id FROM deliveries WHERE message_id = ?)", message)
		return err
	})
}

// Stop gives up on what waits in the queue.
func (d *DB) Stop(ctx context.Context, message int64) error {
	const why = "Stopped by hand."
	return d.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = 'failed', reply = ?, updated_at = ? WHERE message_id = ? AND state IN ('held', 'queued', 'deferred')", why, now(), message)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = tx.ExecContext(ctx, "UPDATE delivery_recipients SET state = 'failed', reply = ? WHERE state = 'open' AND delivery_id IN (SELECT id FROM deliveries WHERE message_id = ?)", why, message)
		return err
	})
}

type MailQuery struct {
	States        []string
	Text          string
	Asc           bool
	Limit, Offset int
}

const rowColumns = `m.id, m.received_at, m.listener_name, coalesce(m.client_id, 0), m.client_name, m.client_ip, m.auth, m.helo, m.mail_from, m.header_from, m.subject, m.message_id, m.size,
	d.state, d.provider_name, d.reply, d.next_at, (SELECT group_concat(address, ', ') FROM delivery_recipients WHERE delivery_id = d.id)`

func scanRow(scan func(...any) error, r *Row) error {
	var to *string
	err := scan(&r.ID, &r.ReceivedAt, &r.ListenerName, &r.ClientID, &r.ClientName, &r.ClientIP, &r.Auth, &r.Helo, &r.MailFrom, &r.HeaderFrom, &r.Subject, &r.MessageID, &r.Size, &r.State, &r.Provider, &r.Reply, &r.NextAt, &to)
	if to != nil {
		r.Recipients = *to
	}
	return err
}

func (d *DB) Mail(ctx context.Context, q MailQuery) (rows []Row, total int, err error) {
	where, args := []string{"1"}, []any{}
	if len(q.States) > 0 {
		where = append(where, "d.state IN (?"+strings.Repeat(", ?", len(q.States)-1)+")")
		for _, s := range q.States {
			args = append(args, s)
		}
	}
	if q.Text != "" {
		l := like(q.Text)
		where = append(where, `(m.subject LIKE ? ESCAPE '\' OR m.mail_from LIKE ? ESCAPE '\' OR m.header_from LIKE ? ESCAPE '\' OR m.client_name LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM delivery_recipients WHERE delivery_id = d.id AND address LIKE ? ESCAPE '\'))`)
		args = append(args, l, l, l, l, l)
	}
	from := " FROM messages m JOIN deliveries d ON d.message_id = m.id WHERE " + strings.Join(where, " AND ")
	if err := d.R.QueryRowContext(ctx, "SELECT count(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	dir := " DESC"
	if q.Asc {
		dir = " ASC"
	}
	rows, err = all(ctx, d, "SELECT "+rowColumns+from+" ORDER BY m.received_at"+dir+", m.id"+dir+" LIMIT ? OFFSET ?", scanRow, append(args, q.Limit, q.Offset)...)
	return rows, total, err
}

func (d *DB) MailDetail(ctx context.Context, id int64) (*Detail, error) {
	rows, err := all(ctx, d, "SELECT "+rowColumns+" FROM messages m JOIN deliveries d ON d.message_id = m.id WHERE m.id = ?", scanRow, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	out := &Detail{Row: rows[0]}
	if out.To, err = all(ctx, d, "SELECT address, r.state, r.reply FROM delivery_recipients r JOIN deliveries d ON d.id = r.delivery_id WHERE d.message_id = ?",
		func(scan func(...any) error, r *Recipient) error { return scan(&r.Address, &r.State, &r.Reply) }, id); err != nil {
		return nil, err
	}
	if out.Attempts, err = all(ctx, d, "SELECT a.at, a.duration_ms, a.provider_name, a.outcome, a.reply, a.tls FROM attempts a JOIN deliveries d ON d.id = a.delivery_id WHERE d.message_id = ? ORDER BY a.id DESC LIMIT 100",
		func(scan func(...any) error, a *Attempt) error {
			return scan(&a.At, &a.DurationMS, &a.Provider, &a.Outcome, &a.Reply, &a.TLS)
		}, id); err != nil {
		return nil, err
	}
	err = d.R.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM bodies WHERE message_id = ?)", id).Scan(&out.HasBody)
	return out, err
}

// Counts are the numbers on the dashboard: finished ones since a time, waiting ones now.
func (d *DB) Counts(ctx context.Context, since int64) (map[string]int, error) {
	out := map[string]int{}
	rows, err := d.R.QueryContext(ctx, `SELECT state, count(*) FROM deliveries WHERE state IN ('held', 'queued', 'sending', 'deferred') GROUP BY state
		UNION ALL SELECT state, count(*) FROM deliveries WHERE state IN ('sent', 'failed', 'dead-letter') AND updated_at >= ? GROUP BY state`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			return nil, err
		}
		out[s] = n
	}
	return out, rows.Err()
}

const finished = "NOT EXISTS (SELECT 1 FROM deliveries WHERE message_id = messages.id AND state IN ('held', 'queued', 'sending', 'deferred'))"

// Prune deletes old bodies and messages in small steps, so that new mail never waits long. It never
// touches mail that is still in the queue.
func (d *DB) Prune(ctx context.Context, bodiesBefore, messagesBefore int64, maxBody int64) (n int64, err error) {
	step := func(query string, args ...any) error {
		for {
			res, err := d.W.ExecContext(ctx, query, args...)
			if err != nil {
				return err
			}
			k, _ := res.RowsAffected()
			n += k
			if k < 200 {
				return nil
			}
		}
	}
	if err = step("DELETE FROM messages WHERE id IN (SELECT id FROM messages WHERE received_at < ? AND "+finished+" LIMIT 200)", messagesBefore); err != nil {
		return
	}
	if err = step("DELETE FROM bodies WHERE message_id IN (SELECT messages.id FROM messages JOIN bodies ON bodies.message_id = messages.id WHERE (received_at < ? OR size > ? AND EXISTS (SELECT 1 FROM deliveries WHERE message_id = messages.id AND state = 'sent')) AND "+finished+" LIMIT 200)", bodiesBefore, maxBody); err != nil {
		return
	}
	if n > 0 {
		_, err = d.W.ExecContext(ctx, "PRAGMA incremental_vacuum(5000)")
	}
	return
}

// ExpireHeld fails mail whose client nobody approved in time.
func (d *DB) ExpireHeld(ctx context.Context, before int64) error {
	ids, err := all(ctx, d, "SELECT message_id FROM deliveries JOIN messages m ON m.id = message_id WHERE state = 'held' AND m.received_at < ?",
		func(scan func(...any) error, id *int64) error { return scan(id) }, before)
	for _, id := range ids {
		if err := d.Stop(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return err
}

// PutBack returns a delivery to the queue without an attempt.
func (d *DB) PutBack(ctx context.Context, id int64, wait time.Duration) error {
	t := now()
	_, err := d.W.ExecContext(ctx, "UPDATE deliveries SET state = 'deferred', next_at = ?, updated_at = ? WHERE id = ? AND state = 'sending'", t+wait.Milliseconds(), t, id)
	return err
}

// HasSent says whether any mail was ever sent.
func (d *DB) HasSent(ctx context.Context) (yes bool) {
	d.R.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM deliveries WHERE state = 'sent')").Scan(&yes)
	return
}
