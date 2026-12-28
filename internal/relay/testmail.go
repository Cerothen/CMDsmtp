package relay

import (
	"bytes"
	"context"
	"time"

	"github.com/wneessen/go-mail"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// SendTest puts a test mail into the queue and returns its id. It takes the same way as any other mail.
func (r *Relay) SendTest(ctx context.Context, p store.Provider, from, to, actor, ip string) (int64, error) {
	m := mail.NewMsg()
	if err := m.From(from); err != nil {
		return 0, err
	}
	if err := m.To(to); err != nil {
		return 0, err
	}
	at := time.Now()
	m.Subject("Test email from CMDsmtp")
	m.SetDateWithValue(at)
	m.SetBodyString(mail.TypeTextPlain, "This test email was sent with the provider \""+p.Name+"\".\r\nIf you can read it, the provider works.\r\n")
	var b bytes.Buffer
	if _, err := m.WriteTo(&b); err != nil {
		return 0, err
	}
	info := message.Inspect(b.Bytes())
	added, id := message.Added(info, message.Hop{Helo: "web", IP: ip, Host: r.state.Load().host, Trace: r.instance, At: at})
	row := store.Message{ReceivedAt: at.UnixMilli(), ListenerName: "", ClientName: actor, ClientIP: ip, Auth: "web", MailFrom: from, HeaderFrom: info.From, Subject: info.Subject, MessageID: id, Size: int64(b.Len()), Added: added}
	if err := r.Mail.AddMessage(ctx, &row, b.Bytes(), store.Way{To: []string{to}, State: store.Queued, Provider: p.ID, GiveUp: GiveUp}); err != nil {
		return 0, err
	}
	r.queue.wake()
	r.Changed("mail")
	return row.ID, nil
}
