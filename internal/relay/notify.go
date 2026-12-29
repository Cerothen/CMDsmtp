package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// ChannelKinds are the services that can take a notification.
var ChannelKinds = []string{"email", "telegram", "teams", "slack", "discord", "ntfy", "webhook"}

// What somebody can be told about.
const (
	EventProvider = "provider"       // it refuses the sign-in or can't be reached, and when it works again
	EventClient   = "client_waiting" // somebody new wants to send
	EventFailover = "failover"       // another provider than the first of a group sent
	EventFailed   = "mail_failed"    // more mail than the limit wasn't delivered
	EventLimit    = "client_limit"   // a client may not send more for now
	// EventCertificate: one that CMDsmtp fetches by itself didn't come.
	EventCertificate = "certificate"
	EventUpdate      = "update" // there is a newer version, or one couldn't be installed
)

var Events = []string{EventProvider, EventFailed, EventClient, EventLimit, EventFailover, EventCertificate, EventUpdate}

// telegramAPI is changed by tests only.
var telegramAPI = "https://api.telegram.org"

const (
	groupFor = 30 * time.Minute
	maxLines = 10
)

// notices groups repeats: the first is sent at once, and what follows within a while becomes one message.
type notices struct {
	mu     sync.Mutex
	open   map[string]*notice
	period time.Duration
}

type notice struct {
	event, title string
	lines        []string
	more         int
}

// UpdateNotice tells about a new version of CMDsmtp.
func (r *Relay) UpdateNotice(version, title, text string) {
	r.notify(EventUpdate, EventUpdate+title+version, title, text)
}

// notify tells everybody who wants to know about an event. Repeats with the same key are grouped.
func (r *Relay) notify(event, key, title, text string) {
	n := &r.notices
	n.mu.Lock()
	defer n.mu.Unlock()
	if x, ok := n.open[key]; ok {
		x.title = title
		if x.more++; len(x.lines) < maxLines && !slices.Contains(x.lines, text) {
			x.lines = append(x.lines, text)
		}
		return
	}
	n.open[key] = &notice{event: event}
	time.AfterFunc(n.period, func() { r.endNotice(key) })
	go r.tell(event, title, text)
}

func (r *Relay) endNotice(key string) {
	n := &r.notices
	n.mu.Lock()
	defer n.mu.Unlock()
	x := n.open[key]
	if x == nil || x.more == 0 {
		delete(n.open, key)
		return
	}
	text := strings.Join(x.lines, "\n")
	if x.more > 1 {
		text = fmt.Sprintf("%d times in the last %d minutes:\n%s", x.more, int(n.period.Minutes()), text)
	}
	go r.tell(x.event, x.title, text)
	n.open[key] = &notice{event: x.event}
	time.AfterFunc(n.period, func() { r.endNotice(key) })
}

// tell sends in the background and tries again for a while.
func (r *Relay) tell(event, title, text string) {
	list, err := r.Core.Channels(context.Background())
	if err != nil {
		r.Log.Error("notification channels can't be read", "error", err)
		return
	}
	for _, c := range list {
		if !c.Enabled || !slices.Contains(c.Events, event) {
			continue
		}
		go func() {
			for wait := 10 * time.Second; ; wait *= 6 {
				err := r.SendNotice(context.Background(), &c, event, title, text)
				if err == nil {
					return
				}
				r.Log.Warn("notification not sent", "channel", c.Name, "title", title, "error", err)
				if wait > 10*time.Minute {
					return
				}
				time.Sleep(wait)
			}
		}()
	}
}

// ChannelSecret seals what a channel posts with.
func (r *Relay) ChannelSecret(v secret.Text, id int64) []byte {
	return r.Box.Seal(v, "channels", fmt.Sprint(id), "secret")
}

func clipText(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// SendNotice sends one message and says what went wrong, without the address.
func (r *Relay) SendNotice(ctx context.Context, c *store.Channel, event, title, text string) error {
	title = "CMDsmtp: " + title
	if c.Kind == "email" {
		return r.mailNotice(ctx, c, title, text)
	}
	key, err := r.Box.Open(c.Secret, "channels", fmt.Sprint(c.ID), "secret")
	if err != nil {
		return err
	}
	to, kind, body := key.Reveal(), "application/json", any(nil)
	both := title + "\n" + text
	switch c.Kind {
	case "ntfy":
		kind = "text/plain; charset=utf-8"
	case "discord":
		body = map[string]any{"content": clipText(both, 2000), "allowed_mentions": map[string]any{"parse": []string{}}}
	case "slack":
		body = map[string]string{"text": strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(both)}
	case "telegram":
		to = telegramAPI + "/bot" + to + "/sendMessage"
		body = map[string]any{"chat_id": c.Target, "text": clipText(both, 4000)}
	case "teams":
		block := func(s, weight string) map[string]any {
			return map[string]any{"type": "TextBlock", "text": plainCard(s), "weight": weight, "wrap": true}
		}
		body = map[string]any{"type": "message", "attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive", "contentUrl": nil,
			"content": map[string]any{"$schema": "http://adaptivecards.io/schemas/adaptive-card.json", "type": "AdaptiveCard", "version": "1.2",
				"body": []any{block(title, "bolder"), block(clipText(text, 4000), "default")}},
		}}}
	default:
		body = map[string]any{"event": event, "title": title, "text": text, "at": time.Now().UTC().Format(time.RFC3339)}
	}
	b := []byte(clipText(text, 3000))
	if body != nil {
		if b, err = json.Marshal(body); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, bytes.NewReader(b))
	if err != nil {
		return errors.New("the address can't be used")
	}
	req.Header.Set("Content-Type", kind)
	if c.Kind == "ntfy" {
		req.Header.Set("Title", strings.Map(func(r rune) rune {
			if r < ' ' || r > '~' {
				return '?'
			}
			return r
		}, title))
	}
	res, err := r.tokens.http.Do(req)
	if err != nil {
		var u *url.Error // its text holds the address
		if errors.As(err, &u) {
			err = u.Err
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("the service answered %s", res.Status)
	}
	// Teams says some errors only in words.
	if answer, _ := io.ReadAll(io.LimitReader(res.Body, 4096)); c.Kind == "teams" && bytes.Contains(answer, []byte("HTTP error")) {
		return errors.New("Teams didn't take the message")
	}
	return nil
}

// plainCard keeps a card from reading names and addresses as Markdown.
func plainCard(s string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "*", `\*`, "_", `\_`, "\n", "\n\n").Replace(s)
}

// oldAlert turns the single alert address of earlier versions into a channel.
func (r *Relay) oldAlert(ctx context.Context) error {
	var a struct {
		Kind string `json:"kind"`
		URL  []byte `json:"url"`
	}
	if err := r.Core.Setting(ctx, "alert", &a); err != nil || a.Kind == "" {
		return err
	}
	to, err := r.Box.Open(a.URL, "settings", "alert", "url")
	if err != nil {
		return err
	}
	c := store.Channel{Name: "Alerts", Kind: a.Kind, Enabled: true, Events: []string{EventProvider}}
	var t *store.Taken
	if err := r.Core.SaveChannel(ctx, &c, func(id int64) []byte { return r.ChannelSecret(to, id) }); err != nil && !errors.As(err, &t) {
		return err
	}
	return r.Core.SetSetting(ctx, "alert", struct{}{})
}
