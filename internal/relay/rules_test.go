package relay

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/rules"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

func only(field, op, value string) rules.Conditions {
	return rules.Conditions{List: []rules.Condition{{Field: field, Op: op, Value: value}}}
}

func (w *world) transform(name string, c rules.Conditions, a ...rules.Action) {
	w.Helper()
	w.ok(w.Core.SaveTransform(w.Context(), &store.Transform{Name: name, Enabled: true, Conditions: c, Actions: a}))
	w.ok(w.Reload(w.Context()))
}

func (w *world) wait(what string, f func() bool) {
	w.Helper()
	for range 200 {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.Fatal("never:", what)
}

// The test of a mail and its delivery give the same bytes, for every recipient.
func TestTryIsLikeSending(t *testing.T) {
	w := newWorld(t)
	at := time.Now()
	w.now = func() time.Time { return at }
	w.client("")
	other := startUpstream(t)
	side := w.add("Side", other.port, nil)
	w.route(store.Route{Name: "One", Conditions: only("recipient", "wildcard", "*@one.example"), Destination: "provider", ProviderID: &side})
	w.route(store.Route{Name: "Keep", Conditions: only("recipient", "is", "kept@two.example"), Destination: "capture"})
	w.transform("Mark", only("recipient", "contains", "b@"), rules.Action{Kind: "subject_prefix", Value: "[Ü] "}, rules.Action{Kind: "body_append", Value: "Bye"}, rules.Action{Kind: "sender", Value: "bounces@example.com"})
	w.transform("Copy", only("recipient", "is", "a@two.example"), rules.Action{Kind: "bcc", Value: "archive@three.example"})
	mail := "Message-ID: <1@example.com>\r\n" + text
	to := []string{"a@one.example", "b@one.example", "a@two.example", "kept@two.example"}

	out, err := w.Try(Sample{Listener: 0, IP: netip.MustParseAddr("127.0.0.1"), Auth: "address", MailFrom: "a@example.com", To: to, Original: []byte(mail)})
	w.ok(err)
	if len(out) != 4 || out[0].Provider != "Side" || out[0].Route != "One" || out[3].State != store.Captured || !slices.Contains(out[2].To, "archive@three.example") {
		t.Fatalf("%+v", out)
	}
	c := w.dial(w.listener(func(*store.Listener) {}))
	w.ok(c.Hello("test"))
	w.ok(send(c, mail, to...))
	w.wait("three mails", func() bool { return len(w.up.got())+len(other.got()) == 3 })
	for _, m := range append(w.up.got(), other.got()...) {
		i := slices.IndexFunc(out, func(o Outcome) bool { return slices.Contains(o.To, m.to[0]) })
		if got := []byte(m.data); !bytes.Equal(got, bytes.ReplaceAll(out[i].Bytes, []byte("\r\n"), []byte("\n"))) && !bytes.Equal(got, out[i].Bytes) {
			t.Errorf("%v\n--- sent\n%q\n--- tested\n%q", m.to, m.data, out[i].Bytes)
		}
		if m.from != out[i].MailFrom || len(m.to) != len(out[i].To) {
			t.Errorf("%+v is not %+v", m, out[i])
		}
	}
	rows, total, err := w.Mail.Mail(t.Context(), store.MailQuery{Limit: 10})
	if err != nil || total != 1 || len(rows) != 1 || !strings.Contains(rows[0].Recipients, "archive@three.example") {
		t.Fatal(rows, total, err)
	}
	d, err := w.Mail.MailDetail(t.Context(), rows[0].ID)
	w.ok(err)
	var rec record
	if len(d.Deliveries) != 4 || !d.Deliveries[1].Changed || json.Unmarshal(d.Deliveries[1].Edits, &rec) != nil || len(rec.Edits) != 4 {
		t.Fatalf("%+v", d.Deliveries)
	}
	// The original is untouched.
	original, changed, _, err := w.Mail.Content(t.Context(), d.ID, d.Deliveries[1].ID)
	if err != nil || string(original) != mail || !strings.Contains(string(changed), "Bye") {
		t.Errorf("%q %q %v", original, changed, err)
	}
	if rows, _, _ = w.Mail.Mail(t.Context(), store.MailQuery{States: []string{store.Captured}, Limit: 10}); len(rows) != 1 || rows[0].State != store.Captured {
		t.Error("the captured part isn't found:", rows)
	}
	// Send the captured part by hand with another provider.
	before := len(other.got())
	w.ok(w.Mail.Retry(t.Context(), d.ID, side, GiveUp))
	w.Wake()
	w.wait("sent with the other provider", func() bool { return len(other.got()) == before+1 })
	if m := other.got()[before]; len(m.to) != 1 || m.to[0] != "kept@two.example" {
		t.Error(m.to)
	}
}

func TestGmailRewritesFrom(t *testing.T) {
	for _, x := range []struct {
		host, senders, from string
		want                bool
	}{{"smtp.gmail.com", "", "x@y.example", true}, {"smtp.gmail.com", "", "Me@gmail.com", false}, {"smtp.gmail.com", "x@y.example", "x@y.example", false}, {"smtp.example.com", "", "x@y.example", false}} {
		if rewrites(&store.Provider{Host: x.host, Username: "me@gmail.com", Senders: x.senders}, x.from) != x.want {
			t.Error(x)
		}
	}
}

func TestSecretsLeaveAllVersions(t *testing.T) {
	w := newWorld(t)
	w.client("")
	w.transform("Mark", rules.Conditions{}, rules.Action{Kind: "subject_prefix", Value: "x "})
	w.ok(send(w.dial(w.listener(func(*store.Listener) {})), "Authorization: Bearer hush\r\n"+text, "b@example.com"))
	d := w.state(store.Sent)
	original, changed, _, err := w.Mail.Content(t.Context(), d.ID, 0)
	if err != nil || changed == nil || bytes.Contains(original, []byte("hush")) || bytes.Contains(changed, []byte("hush")) {
		t.Errorf("%q %q %v", original, changed, err)
	}
	if !strings.Contains(w.up.got()[0].data, "hush") {
		t.Error("the provider must get the mail as it was")
	}
}

func TestNeverTwice(t *testing.T) {
	w := newWorld(t)
	w.client("")
	w.route(store.Route{Uncertain: "never"})
	w.up.hangUp = true
	w.ok(send(w.dial(w.listener(func(*store.Listener) {})), text, "b@example.com"))
	if d := w.state(store.DeadLetter); len(d.Attempts) != 1 {
		t.Error(d.Attempts)
	}
}

func TestAccepts(t *testing.T) {
	for _, x := range []struct {
		list, from string
		want       bool
	}{{"", "a@b.c", true}, {"a@b.c", "A@b.c", true}, {"*@b.c x@y", "z@B.c", true}, {"*@b.c", "z@evilb.c", false}} {
		if accepts(x.list, x.from) != x.want {
			t.Error(x)
		}
	}
}
