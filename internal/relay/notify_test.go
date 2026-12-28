package relay

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

type post struct{ path, title, body string }

func (w *world) channel(kind, target string, events ...string) (*store.Channel, chan post) {
	w.Helper()
	got := make(chan post, 50)
	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- post{r.URL.Path, r.Header.Get("Title"), string(b)}
	}))
	w.Cleanup(hook.Close)
	key := hook.URL + "/secret"
	if kind == "telegram" {
		telegramAPI, key = hook.URL, "12:abc"
	}
	c := &store.Channel{Name: "To " + kind, Kind: kind, Enabled: true, Target: target, Sender: "relay@example.com", Events: events}
	w.ok(w.Core.SaveChannel(w.Context(), c, func(id int64) []byte { return w.ChannelSecret(secret.Text(key), id) }))
	return c, got
}

func (w *world) news(c chan post) post {
	w.Helper()
	select {
	case p := <-c:
		return p
	case <-time.After(5 * time.Second):
		w.Fatal("no notification")
		return post{}
	}
}

func TestChannels(t *testing.T) {
	w := newWorld(t)
	for kind, want := range map[string]string{
		"discord": `"content":"CMDsmtp: A \u003cb\u003e\nmore"`, "slack": `A \u0026lt;b\u0026gt;\nmore`, "ntfy": "more", "webhook": `"text":"more"`,
		"telegram": `"chat_id":"-100"`, "teams": `"text":"CMDsmtp: A \u003cb\u003e"`,
	} {
		c, got := w.channel(kind, "-100")
		w.ok(w.SendNotice(t.Context(), c, "test", "A <b>", "more"))
		p := w.news(got)
		if !strings.Contains(p.body, want) {
			t.Errorf("%s: %s", kind, p.body)
		}
		if kind != "ntfy" && !json.Valid([]byte(p.body)) {
			t.Errorf("%s is no JSON", kind)
		}
		if kind == "telegram" && p.path != "/bot12:abc/sendMessage" {
			t.Error(p.path)
		}
	}
	c, _ := w.channel("email", "me@example.com")
	w.ok(w.SendNotice(t.Context(), c, "test", "Hello", "Line 1\nLine 2"))
	if d := w.state(store.Sent); d.Subject != "CMDsmtp: Hello" || d.ClientName != store.Own || !strings.Contains(w.up.got()[0].data, "Line 2") {
		t.Errorf("%+v", d)
	}
}

func TestErrorsHideTheAddress(t *testing.T) {
	w := newWorld(t)
	c := &store.Channel{Name: "x", Kind: "slack", Enabled: true, Events: []string{}}
	w.ok(w.Core.SaveChannel(t.Context(), c, func(id int64) []byte { return w.ChannelSecret("http://127.0.0.1:1/hush", id) }))
	list, _ := w.Core.Channels(t.Context())
	if err := w.SendNotice(t.Context(), &list[0], "test", "a", "b"); err == nil || strings.Contains(err.Error(), "hush") {
		t.Error(err)
	}
}

// An outage makes a few messages, not hundreds, and each channel hears only what it wants.
func TestNoticesAreGrouped(t *testing.T) {
	w := newWorld(t)
	w.notices.period = 300 * time.Millisecond
	_, got := w.channel("webhook", "", EventLimit)
	_, other := w.channel("ntfy", "", EventClient)
	for range 100 {
		w.notify(EventLimit, "k", "Limit", "reached")
	}
	w.notify(EventLimit, "another", "Limit 2", "reached")
	w.news(got)
	w.news(got)
	if p := w.news(got); !strings.Contains(p.body, "99 times") {
		t.Error(p.body)
	}
	time.Sleep(700 * time.Millisecond)
	if len(got) != 0 || len(other) != 0 {
		t.Error("too many:", len(got), len(other))
	}
	w.notices.mu.Lock()
	if len(w.notices.open) != 0 {
		t.Error("the list grows")
	}
	w.notices.mu.Unlock()
}

func TestEvents(t *testing.T) {
	w := newWorld(t)
	_, got := w.channel("webhook", "", Events...)
	want := func(text string) {
		t.Helper()
		if p := w.news(got); !strings.Contains(p.body, text) {
			t.Errorf("%q is not in %s", text, p.body)
		}
	}
	l := w.listener(func(*store.Listener) {})
	if send(w.dial(l), text, "b@example.com") == nil {
		t.Fatal("a stranger may send")
	}
	want("Somebody new")
	cs, _ := w.Core.Clients(t.Context())
	cs[0].PerMinute, cs[0].State = 1, "approved"
	w.ok(w.Core.SaveClient(t.Context(), &cs[0]))
	bad := w.add("Bad", failing(t, "MAIL", "550 5.7.1 no"), nil)
	w.group(store.Group{Providers: []int64{bad, w.state0().provider(0).ID}, OnPolicy: true})
	w.ok(send(w.dial(l), text, "b@example.com"))
	want("uses Up")
	send(w.dial(l), text, "b@example.com")
	want("reached its limit")

	rows, err := w.Mail.StatsByName(t.Context(), "provider", 0, time.Now().Add(time.Hour).UnixMilli())
	if err != nil || len(rows) != 2 || rows[0].Name != "Bad" || rows[0].Counts["deferred"] != 1 || rows[1].Counts["sent"] != 1 || rows[1].Counts["delivered"] != 1 {
		t.Errorf("%+v %v", rows, err)
	}
	rows, err = w.Mail.StatsByTime(t.Context(), 0, time.Now().Add(time.Hour).UnixMilli(), 24, 3600_000)
	if err != nil || len(rows) != 1 || rows[0].Counts["received"] != 1 || rows[0].Counts["delivered"] != 1 || (rows[0].At+3600_000)%(24*3600_000) != 0 {
		t.Errorf("%+v %v", rows, err)
	}
}

func TestFailedMailIsReported(t *testing.T) {
	w := newWorld(t)
	w.client("")
	_, got := w.channel("webhook", "", EventFailed)
	w.group(store.Group{Providers: []int64{w.add("Bad", failing(t, "RCPT", "550 5.1.1 nobody"), nil)}})
	w.ok(send(w.dial(w.listener(func(*store.Listener) {})), text, "b@example.com"))
	if p := w.news(got); !strings.Contains(p.body, "nobody") {
		t.Error(p.body)
	}
}
