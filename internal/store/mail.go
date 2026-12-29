package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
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
	Captured   = "captured"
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
	// Policy: refused for a reason that says nothing about the address. Dead: there is no such mailbox.
	Policy bool `json:"-"`
	Dead   bool `json:"-"`
	// Delivery is only set in a Detail.
	Delivery int64 `json:"delivery"`
}

type Attempt struct {
	At         int64  `json:"at"`
	DurationMS int64  `json:"durationMs"`
	Provider   string `json:"provider"`
	Outcome    string `json:"outcome"`
	Reply      string `json:"reply"`
	TLS        string `json:"tls"`
	Delivery   int64  `json:"delivery"`
}

// Delivery is a part of the recipients with the same way and content.
type Delivery struct {
	ID       int64  `json:"id"`
	State    string `json:"state"`
	Provider string `json:"provider"`
	Reply    string `json:"reply"`
	NextAt   int64  `json:"nextAt"`
	Route    string `json:"route"`
	MailFrom string `json:"mailFrom"`
	Changed  bool   `json:"changed"`
	// Edits is JSON: what the transform rules did.
	Edits json.RawMessage `json:"edits"`
}

type Detail struct {
	Row
	Deliveries []Delivery  `json:"deliveries"`
	To         []Recipient `json:"to"`
	Attempts   []Attempt   `json:"attempts"`
	HasBody    bool        `json:"hasBody"`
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
	// Provider is the only one that may have it now, or 0. Group is the chain it belongs to, or 0.
	Provider, Group int64
	TriesHere       int
	Uncertain       int
	Stay            bool
	// OnUncertain is what the routing rule says: fallback, same or never.
	OnUncertain string
	// The client it came from; 0 and Own for what CMDsmtp wrote itself.
	ClientID   int64
	ClientName string
}

// Plan says who gets a delivery next: Provider only, or whoever's turn it is when that is 0.
type Plan struct {
	Provider             int64
	TriesHere, Uncertain int
	Stay                 bool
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
	// Next is what is stored for it.
	Next Plan
	// GiveUp makes this the last attempt.
	GiveUp bool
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

// Way says where a new mail goes for some of its recipients. Without a provider and a group, the default
// provider sends it.
type Way struct {
	To              []string
	State           string
	Provider, Group int64
	GiveUp          time.Duration
	// Refused are recipients who get nothing, with the reason.
	Refused map[string]string
	// MailFrom and Content are empty if rules left them as they were.
	MailFrom string
	Content  []byte
	// Route is the name of the routing rule, Edits what the others did, as JSON.
	Route, Edits, Uncertain string
	// Signature is a DKIM-Signature line that goes on top, or empty.
	Signature string
}

func orNull(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// AddMessage stores a mail and its place in the queue in one step. Only after it returns may the sender hear "250".
func (d *DB) AddMessage(ctx context.Context, m *Message, original []byte, ways ...Way) error {
	body, err := pack(original)
	if err != nil {
		return err
	}
	n := 0
	for _, w := range ways {
		n += len(w.To)
	}
	return d.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO messages (received_at, listener_name, client_id, client_name, client_ip, auth, helo, mail_from, header_from, subject, message_id, size, utf8, added, has_secrets, recipients)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, m.ReceivedAt, m.ListenerName, orNull(m.ClientID), m.ClientName, m.ClientIP, m.Auth, m.Helo, m.MailFrom, m.HeaderFrom, m.Subject, m.MessageID, m.Size, m.UTF8, m.Added, m.HasSecrets, n)
		if err != nil {
			return err
		}
		if m.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO bodies (message_id, original) VALUES (?, ?)", m.ID, body); err != nil {
			return err
		}
		for _, w := range ways {
			if err := addDelivery(ctx, tx, m, w); err != nil {
				return err
			}
		}
		return countArrival(ctx, tx, m, n, ways)
	})
}

func addDelivery(ctx context.Context, tx *sql.Tx, m *Message, w Way) error {
	state, reply := w.State, ""
	if !slices.ContainsFunc(w.To, func(a string) bool { return w.Refused[a] == "" }) {
		state, reply = Failed, w.Refused[w.To[0]]
	}
	var version, from any
	if w.MailFrom != "" && w.MailFrom != m.MailFrom {
		from = w.MailFrom
	}
	if w.Content != nil {
		z, err := pack(w.Content)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO versions (message_id, content) VALUES (?, ?)", m.ID, z)
		if err != nil {
			return err
		}
		if version, err = res.LastInsertId(); err != nil {
			return err
		}
	}
	if w.Uncertain == "" {
		w.Uncertain = "same"
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO deliveries (message_id, provider_id, group_id, provider_name, state, reply, give_up_at, next_at, updated_at, version_id, mail_from, route, edits, on_uncertain, signature)
		VALUES (?, ?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, orNull(w.Provider), orNull(w.Group), state, reply, m.ReceivedAt+w.GiveUp.Milliseconds(), m.ReceivedAt, m.ReceivedAt, version, from, w.Route, w.Edits, w.Uncertain, w.Signature)
	if err != nil {
		return err
	}
	delivery, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, a := range w.To {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO delivery_recipients (delivery_id, address, state, reply) VALUES (?, ?, iif(?3 = '', 'open', 'failed'), ?3)", delivery, a, w.Refused[a]); err != nil {
			return err
		}
	}
	return nil
}

// HeldBy counts what waits for the approval of a client.
func (d *DB) HeldBy(ctx context.Context, client int64) (n int, err error) {
	err = d.R.QueryRowContext(ctx, "SELECT count(*) FROM deliveries d JOIN messages m ON m.id = d.message_id WHERE d.state = 'held' AND m.client_id = ?", client).Scan(&n)
	return
}

// StopQueue gives up on everything that waits to be sent, or was just being sent.
func (d *DB) StopQueue(ctx context.Context, why string) (n int64, err error) {
	const waiting = " WHERE state IN ('queued', 'sending', 'deferred')"
	err = d.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE delivery_recipients SET state = 'failed', reply = ? WHERE state = 'open' AND delivery_id IN (SELECT id FROM deliveries"+waiting+")", why); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = 'failed', reply = ?, updated_at = ?"+waiting, why, now())
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return
}

// Release lets held mail of a client go, or fails it. to is the state it gets: Queued, Captured or Failed.
func (d *DB) Release(ctx context.Context, client int64, to string, giveUp time.Duration) error {
	t := now()
	return d.Tx(ctx, func(tx *sql.Tx) error {
		const mine = " WHERE state = 'held' AND message_id IN (SELECT id FROM messages WHERE client_id = ?)"
		if to != Failed {
			_, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = ?, next_at = ?, give_up_at = ?, updated_at = ?"+mine, to, t, t+giveUp.Milliseconds(), t, client)
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE delivery_recipients SET state = 'failed', reply = 'The client was denied.' WHERE state = 'open' AND delivery_id IN (SELECT id FROM deliveries"+mine+")", client); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = 'failed', reply = 'The client was denied.', updated_at = ?"+mine, t, client)
		return err
	})
}

// Recover puts back what was being sent when the program ended. Whether the provider got it can't be known,
// so the routing rule decides whether it is sent again, and by whom.
func (d *DB) Recover(ctx context.Context) (n int64, err error) {
	t := now()
	err = d.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO attempts (delivery_id, at, duration_ms, provider_name, outcome, reply, tls)
			SELECT id, updated_at, 0, provider_name, 'uncertain', 'CMDsmtp stopped during this attempt.', '' FROM deliveries WHERE state = 'sending'`); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "UPDATE deliveries SET next_at = ?, updated_at = ?, uncertain = uncertain + 1, state = iif(on_uncertain = 'never', 'dead-letter', 'queued'), stay = on_uncertain = 'same' AND group_id IS NOT NULL WHERE state = 'sending'", t, t)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return
}

// Claim says what a provider may take now.
type Claim struct {
	Provider int64
	Name     string
	// Turn lists the groups in which it is this provider's turn.
	Turn []int64
	// Default also gets what belongs to no known group and to no provider in use.
	Default       bool
	Groups, InUse []int64
	Limit         int
}

func oneOf(column string, ids []int64, args *[]any) string {
	for _, id := range ids {
		*args = append(*args, id)
	}
	return "coalesce(" + column + ", 0) IN (-1" + strings.Repeat(", ?", len(ids)) + ")"
}

// Take marks due deliveries of one provider as being sent.
func (d *DB) Take(ctx context.Context, c Claim) ([]int64, error) {
	t := now()
	args := []any{t, c.Name, c.Provider, c.Provider}
	cond := "(provider_id = ? OR provider_id IS NULL AND " + oneOf("group_id", c.Turn, &args)
	if c.Default {
		cond += " OR NOT " + oneOf("group_id", c.Groups, &args) + " AND NOT " + oneOf("provider_id", c.InUse, &args)
	}
	cond += ")"
	args = append(args, t, c.Limit)
	rows, err := d.W.QueryContext(ctx, `UPDATE deliveries SET state = 'sending', updated_at = ?, attempts = attempts + 1, tries = tries + 1, provider_name = ?, provider_id = iif(group_id IS NULL, provider_id, ?)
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
	err := d.R.QueryRowContext(ctx, `SELECT d.message_id, d.tries, d.give_up_at, coalesce(d.provider_id, 0), coalesce(d.group_id, 0), d.tries_here, d.uncertain, d.stay, d.on_uncertain, coalesce(d.mail_from, m.mail_from), d.signature || m.added, m.utf8, coalesce(m.client_id, 0), m.client_name, coalesce(v.content, b.original)
		FROM deliveries d JOIN messages m ON m.id = d.message_id JOIN bodies b ON b.message_id = m.id LEFT JOIN versions v ON v.id = d.version_id WHERE d.id = ?`, id).
		Scan(&j.MessageID, &j.Tries, &j.GiveUpAt, &j.Provider, &j.Group, &j.TriesHere, &j.Uncertain, &j.Stay, &j.OnUncertain, &j.MailFrom, &j.Added, &j.UTF8, &j.ClientID, &j.ClientName, &body)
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
	t, ms := now(), time.Since(r.Start).Milliseconds()
	err = d.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO attempts (delivery_id, at, duration_ms, provider_name, outcome, reply, tls) VALUES (?, ?, ?, ?, ?, ?, ?)",
			j.ID, r.Start.UnixMilli(), ms, r.Provider, r.Outcome, r.Reply, r.TLS); err != nil {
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
		case open > 0 && next < j.GiveUpAt && !r.GiveUp:
			state = Deferred
		case open > 0:
			state = DeadLetter
		case failed > 0:
			state = Failed
		default:
			state = Sent
		}
		if _, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = ?, next_at = ?, updated_at = ?, reply = ?, provider_id = ?, tries_here = ?, uncertain = ?, stay = ? WHERE id = ?",
			state, next, t, r.Reply, orNull(r.Next.Provider), r.Next.TriesHere, r.Next.Uncertain, r.Next.Stay, j.ID); err != nil {
			return err
		}
		if err := countAttempt(ctx, tx, j, r, state, t, ms, open); err != nil {
			return err
		}
		return redactEnded(ctx, tx, j.MessageID, redact)
	})
	return
}

// redactEnded takes the credentials out of a mail once nothing is left to send, or it was given up.
func redactEnded(ctx context.Context, tx *sql.Tx, message int64, redact func([]byte) []byte) error {
	var due bool
	if err := tx.QueryRowContext(ctx, "SELECT has_secrets AND "+finished+" FROM messages WHERE id = ?", message).Scan(&due); err != nil || !due {
		return err
	}
	for _, x := range [][2]string{{"SELECT message_id, original FROM bodies WHERE message_id = ?", "UPDATE bodies SET original = ? WHERE message_id = ?"},
		{"SELECT id, content FROM versions WHERE message_id = ?", "UPDATE versions SET content = ? WHERE id = ?"}} {
		rows, err := tx.QueryContext(ctx, x[0], message)
		if err != nil {
			return err
		}
		content := map[int64][]byte{}
		for rows.Next() {
			var id int64
			var b []byte
			if err := rows.Scan(&id, &b); err != nil {
				rows.Close()
				return err
			}
			content[id] = b
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for id, b := range content {
			if b, err = unpack(b); err != nil {
				return err
			}
			if b, err = pack(redact(b)); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, x[1], b, id); err != nil {
				return err
			}
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE messages SET has_secrets = 0 WHERE id = ?", message)
	return err
}

// Retry sends what isn't delivered yet once more, now. A provider other than 0 takes the place of the old way.
func (d *DB) Retry(ctx context.Context, message, provider int64, giveUp time.Duration) error {
	t := now()
	return d.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE deliveries SET state = 'queued', tries = 0, tries_here = 0, uncertain = 0, stay = 0, provider_id = CASE WHEN ?1 > 0 THEN ?1 WHEN group_id IS NULL THEN provider_id END, group_id = iif(?1 > 0, NULL, group_id), next_at = ?, give_up_at = ?, updated_at = ?
			WHERE message_id = ? AND state IN ('deferred', 'failed', 'dead-letter', 'captured') AND EXISTS (SELECT 1 FROM bodies WHERE message_id = deliveries.message_id)`, provider, t, t+giveUp.Milliseconds(), t, message)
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
	return d.stop(ctx, message, "Stopped by hand.")
}

func (d *DB) stop(ctx context.Context, message int64, why string) error {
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

// shown picks the delivery that stands for a mail in lists: the one that needs attention most.
func shown(only string) string {
	return "d.id = (SELECT id FROM deliveries WHERE message_id = m.id" + only + " ORDER BY instr('sending queued deferred held dead-letter failed captured sent', state), id LIMIT 1)"
}

const rowColumns = `m.id, m.received_at, m.listener_name, coalesce(m.client_id, 0), m.client_name, m.client_ip, m.auth, m.helo, m.mail_from, m.header_from, m.subject, m.message_id, m.size,
	d.state, d.provider_name, d.reply, d.next_at, (SELECT group_concat(DISTINCT address) FROM delivery_recipients r JOIN deliveries x ON x.id = r.delivery_id WHERE x.message_id = m.id)`

func scanRow(scan func(...any) error, r *Row) error {
	var to *string
	err := scan(&r.ID, &r.ReceivedAt, &r.ListenerName, &r.ClientID, &r.ClientName, &r.ClientIP, &r.Auth, &r.Helo, &r.MailFrom, &r.HeaderFrom, &r.Subject, &r.MessageID, &r.Size, &r.State, &r.Provider, &r.Reply, &r.NextAt, &to)
	if to != nil {
		r.Recipients = strings.ReplaceAll(*to, ",", ", ")
	}
	return err
}

func (d *DB) Mail(ctx context.Context, q MailQuery) (rows []Row, total int, err error) {
	where, args, only := []string{"1"}, []any{}, ""
	if len(q.States) > 0 {
		only = " AND state IN (?" + strings.Repeat(", ?", len(q.States)-1) + ")"
		for _, s := range q.States {
			args = append(args, s)
		}
	}
	if q.Text != "" {
		l := like(q.Text)
		where = append(where, `(m.subject LIKE ? ESCAPE '\' OR m.mail_from LIKE ? ESCAPE '\' OR m.header_from LIKE ? ESCAPE '\' OR m.client_name LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM delivery_recipients r JOIN deliveries x ON x.id = r.delivery_id WHERE x.message_id = m.id AND address LIKE ? ESCAPE '\'))`)
		args = append(args, l, l, l, l, l)
	}
	from := " FROM messages m JOIN deliveries d ON " + shown(only) + " WHERE " + strings.Join(where, " AND ")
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
	rows, err := all(ctx, d, "SELECT "+rowColumns+" FROM messages m JOIN deliveries d ON "+shown("")+" WHERE m.id = ?", scanRow, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	out := &Detail{Row: rows[0]}
	if out.Deliveries, err = all(ctx, d, `SELECT id, state, provider_name, reply, next_at, route, coalesce(mail_from, ''), version_id IS NOT NULL, iif(edits = '', 'null', edits) FROM deliveries WHERE message_id = ? ORDER BY id`,
		func(scan func(...any) error, x *Delivery) error {
			var edits string
			err := scan(&x.ID, &x.State, &x.Provider, &x.Reply, &x.NextAt, &x.Route, &x.MailFrom, &x.Changed, &edits)
			x.Edits = json.RawMessage(edits)
			return err
		}, id); err != nil {
		return nil, err
	}
	if out.To, err = all(ctx, d, "SELECT address, r.state, r.reply, r.delivery_id FROM delivery_recipients r JOIN deliveries d ON d.id = r.delivery_id WHERE d.message_id = ? ORDER BY r.delivery_id, address",
		func(scan func(...any) error, r *Recipient) error {
			return scan(&r.Address, &r.State, &r.Reply, &r.Delivery)
		}, id); err != nil {
		return nil, err
	}
	if out.Attempts, err = all(ctx, d, "SELECT a.at, a.duration_ms, a.provider_name, a.outcome, a.reply, a.tls, a.delivery_id FROM attempts a JOIN deliveries d ON d.id = a.delivery_id WHERE d.message_id = ? ORDER BY a.id DESC LIMIT 100",
		func(scan func(...any) error, a *Attempt) error {
			return scan(&a.At, &a.DurationMS, &a.Provider, &a.Outcome, &a.Reply, &a.TLS, &a.Delivery)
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
		UNION ALL SELECT state, count(*) FROM deliveries WHERE state IN ('sent', 'failed', 'dead-letter', 'captured') AND updated_at >= ? GROUP BY state`, since)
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
	if err = step("DELETE FROM versions WHERE id IN (SELECT v.id FROM versions v JOIN messages ON messages.id = v.message_id WHERE received_at < ? AND "+finished+" LIMIT 200)", bodiesBefore); err != nil {
		return
	}
	if err = step("DELETE FROM bodies WHERE message_id IN (SELECT messages.id FROM messages JOIN bodies ON bodies.message_id = messages.id WHERE (received_at < ? OR size > ? AND EXISTS (SELECT 1 FROM deliveries WHERE message_id = messages.id AND state = 'sent')) AND "+finished+" LIMIT 200)", bodiesBefore, maxBody); err != nil {
		return
	}
	if err = step("DELETE FROM stats WHERE (hour, about, name, metric) IN (SELECT hour, about, name, metric FROM stats WHERE hour < ? LIMIT 200)", now()/hourMS-3*366*24); err != nil {
		return
	}
	if n > 0 {
		_, err = d.W.ExecContext(ctx, "PRAGMA incremental_vacuum(5000)")
	}
	return
}

// ExpireHeld fails mail whose client nobody approved in time.
func (d *DB) ExpireHeld(ctx context.Context, before int64) error {
	ids, err := all(ctx, d, "SELECT DISTINCT d.message_id FROM deliveries d JOIN messages m ON m.id = d.message_id WHERE d.state = 'held' AND m.received_at < ?",
		func(scan func(...any) error, id *int64) error { return scan(id) }, before)
	for _, id := range ids {
		if err := d.stop(ctx, id, "Nobody approved the client in time."); err != nil && !errors.Is(err, ErrNotFound) {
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
	_ = d.R.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM deliveries WHERE state = 'sent')").Scan(&yes)
	return
}

// Free lets the other providers of these groups have what waits for one that is no longer in use or that
// rests. What a resting one may have sent already waits for it. What nobody else may have becomes a dead letter.
func (d *DB) Free(ctx context.Context, groups, inUse, resting []int64) error {
	t := now()
	return d.Tx(ctx, func(tx *sql.Tx) error {
		const waits = " WHERE provider_id IS NOT NULL AND state IN ('queued', 'deferred') AND "
		args := []any{t}
		_, err := tx.ExecContext(ctx, "UPDATE deliveries SET state = 'dead-letter', updated_at = ?, reply = 'The provider that may have sent this already is no longer in use.'"+waits+
			"stay = 1 AND NOT "+oneOf("provider_id", inUse, &args), args...)
		if err != nil {
			return err
		}
		args = []any{t}
		_, err = tx.ExecContext(ctx, "UPDATE deliveries SET provider_id = NULL, tries_here = 0, updated_at = ?"+waits+oneOf("group_id", groups, &args)+
			" AND (NOT "+oneOf("provider_id", inUse, &args)+" OR stay = 0 AND uncertain = 0 AND "+oneOf("provider_id", resting, &args)+")", args...)
		return err
	})
}
