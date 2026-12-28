package relay

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/wneessen/go-mail"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// SendTest puts a test mail into the queue and returns its id. It takes the same way as any other mail.
func (r *Relay) SendTest(ctx context.Context, p store.Provider, from, to, actor, ip string) (int64, error) {
	return r.write(ctx, letter{from, to, "Test email from CMDsmtp", "This test email was sent with the provider \"" + p.Name + "\".\nIf you can read it, the provider works.", actor, ip},
		store.Way{Provider: p.ID})
}

func (r *Relay) mailNotice(ctx context.Context, c *store.Channel, title, text string) error {
	st := r.state.Load()
	if !st.ready() {
		return errors.New("no provider can send")
	}
	w := store.Way{}
	if g := st.defaultGroup(); g != nil {
		w.Group = g.ID
	}
	_, err := r.write(ctx, letter{c.Sender, c.Target, title, text, store.Own, "127.0.0.1"}, w)
	return err
}

// letter is a mail that CMDsmtp writes itself. by is who caused it.
type letter struct{ from, to, subject, text, by, ip string }

func (r *Relay) write(ctx context.Context, l letter, w store.Way) (int64, error) {
	m := mail.NewMsg()
	if err := m.From(l.from); err != nil {
		return 0, err
	}
	if err := m.To(l.to); err != nil {
		return 0, err
	}
	at := time.Now()
	m.Subject(l.subject)
	m.SetDateWithValue(at)
	m.SetGenHeader("Auto-Submitted", "auto-generated") // no answers from people who are away
	m.SetBodyString(mail.TypeTextPlain, l.text+"\n")
	var b bytes.Buffer
	if _, err := m.WriteTo(&b); err != nil {
		return 0, err
	}
	original := message.Normalize(b.Bytes())
	info := message.Inspect(original)
	added, id := message.Added(info, message.Hop{Helo: "web", IP: l.ip, Host: r.state.Load().host, Trace: r.instance, At: at})
	row := store.Message{ReceivedAt: at.UnixMilli(), ClientName: l.by, ClientIP: l.ip, Auth: "web", MailFrom: l.from, HeaderFrom: info.From, Subject: info.Subject, MessageID: id, Size: int64(len(original)), Added: added}
	w.To, w.State, w.GiveUp = []string{l.to}, store.Queued, GiveUp
	if err := r.Mail.AddMessage(ctx, &row, original, w); err != nil {
		return 0, err
	}
	r.queue.wake()
	r.Changed("mail")
	return row.ID, nil
}
