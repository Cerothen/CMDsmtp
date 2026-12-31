package relay

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/Cerothen/CMDsmtp/internal/store"
)

// failing is a provider that gives one answer of its own at one step. The answer "" ends the connection.
func failing(t *testing.T, step, answer string) (port int) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	talk := func(c net.Conn) {
		defer c.Close()
		in := bufio.NewReader(c)
		say := func(at, usual string) bool {
			if at == step {
				if answer == "" {
					return false
				}
				usual = answer
			}
			fmt.Fprintf(c, "%s\r\n", usual)
			return true
		}
		if !say("greeting", "220 hello") {
			return
		}
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			verb, _, _ := strings.Cut(strings.TrimSpace(line), " ")
			var ok bool
			switch strings.ToUpper(verb) {
			case "EHLO", "HELO":
				ok = say(verb, "250-me\r\n250 AUTH PLAIN")
			case "AUTH":
				ok = say(verb, "235 welcome")
			case "DATA":
				if ok = say(verb, "354 go"); ok && step != "DATA" {
					for line != ".\r\n" {
						if line, err = in.ReadString('\n'); err != nil {
							return
						}
					}
					ok = say("END", "250 taken")
				}
			case "QUIT":
				say(verb, "221 bye")
				return
			default:
				ok = say(verb, "250 fine")
			}
			if !ok {
				return
			}
		}
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go talk(c)
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func (w *world) add(name string, port int, f func(*store.Provider)) int64 {
	w.Helper()
	p := store.Provider{Name: name, Enabled: true, Host: "127.0.0.1", Port: port, TLSMode: "none", Kind: "smtp", Auth: "none", MaxConnections: 5}
	if f != nil {
		f(&p)
	}
	w.ok(w.Core.SaveProvider(w.Context(), &p, store.ProviderSecrets{Password: func(id int64) []byte { return w.Box.Seal("right", "providers", fmt.Sprint(id), "password") }}))
	w.ok(w.Reload(w.Context()))
	return p.ID
}

func (w *world) group(g store.Group) store.Group {
	w.Helper()
	g.Name, g.Default = "All", true
	if g.SwitchAfter == 0 {
		g.SwitchAfter = 1
	}
	w.ok(w.Core.SaveGroup(w.Context(), &g))
	w.ok(w.Reload(w.Context()))
	return g
}

// The failover table of the plan: what happens when the first provider fails at each step.
func TestFailoverTable(t *testing.T) {
	const moves, final, waits = "moves", "final", "waits"
	for _, x := range []struct {
		name, step, answer string
		onPolicy           bool
		want               string
		paused             bool
	}{
		{"no connection", "none", "", false, moves, true},
		{"greeting refused", "greeting", "421 4.3.2 Closed", false, moves, true},
		{"hung up at the greeting", "greeting", "", false, moves, true},
		{"TLS fails", "STARTTLS", "454 4.7.0 No TLS today", false, moves, true},
		{"sign-in refused", "AUTH", "535 5.7.8 Wrong", false, moves, true},
		{"sender later", "MAIL", "451 4.3.0 Later", false, moves, false},
		{"sender refused, policy", "MAIL", "550 5.7.60 Not your address", true, moves, false},
		{"sender refused, no switch", "MAIL", "550 5.7.60 Not your address", false, final, false},
		{"recipient later", "RCPT", "450 4.2.0 Greylisted", false, moves, false},
		{"recipient unknown", "RCPT", "550 5.1.1 No such user", true, final, false},
		{"recipient, policy", "RCPT", "550 5.7.1 Not allowed", true, moves, false},
		{"hung up at the recipient", "RCPT", "", false, moves, false},
		{"data later", "DATA", "451 4.3.0 Later", false, moves, false},
		{"data refused", "DATA", "554 5.5.1 No", true, final, false},
		{"mail later", "END", "452 4.3.1 Full", false, moves, false},
		{"mail refused, quota", "END", "550 5.4.5 Daily limit", true, moves, false},
		{"mail refused, content", "END", "554 5.6.0 Broken", true, final, false},
		{"no answer", "END", "", true, waits, false},
	} {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.client("")
			port := failing(t, x.step, x.answer)
			if x.step == "none" {
				l, _ := net.Listen("tcp", "127.0.0.1:0")
				port = l.Addr().(*net.TCPAddr).Port
				l.Close()
			}
			bad := w.add("Bad", port, func(p *store.Provider) {
				p.Username, p.Auth = "me", "password"
				if x.step == "STARTTLS" {
					p.TLSMode = "starttls"
				}
			})
			good := w.state0().provider(0).ID
			w.group(store.Group{Providers: []int64{bad, good}, OnPolicy: x.onPolicy})
			w.ok(send(w.dial(w.listener(func(*store.Listener) {})), text, "b@example.com"))
			want := map[string]string{moves: store.Sent, final: store.Failed, waits: store.Deferred}[x.want]
			d := w.state(want)
			first := d.Attempts[len(d.Attempts)-1]
			if first.Provider != "Bad" || x.want == moves && (len(d.Attempts) != 2 || d.Provider != "Up") || x.want != moves && (len(d.Attempts) != 1 || len(w.up.got()) != 0) {
				t.Fatalf("%+v", d.Attempts)
			}
			if x.want == waits && (first.Outcome != store.Uncertain || time.Until(time.UnixMilli(d.NextAt)) < 9*time.Minute) {
				t.Fatalf("%+v %d", first, d.NextAt)
			}
			if got := pausedFor(w, bad) != ""; got != x.paused {
				t.Error("paused:", got, pausedFor(w, bad))
			}
			if onList := len(w.state0().suppressed) > 0; onList != (x.step == "RCPT" && strings.Contains(x.answer, "5.1.1")) {
				t.Error("suppression list:", w.state0().suppressed)
			}
		})
	}
}

func TestSettle(t *testing.T) {
	const a, b, c = 1, 2, 3
	all := []int64{a, b, c}
	soon := waits[0]
	policy := func() map[string]store.Recipient {
		return map[string]store.Recipient{"x@y": {Address: "x@y", State: store.Failed, Policy: true}}
	}
	for _, x := range []struct {
		name    string
		j       store.Job
		g       store.Group
		on      string
		p       int64
		resting []int64
		outcome string
		broken  bool
		next    store.Plan
		wait    time.Duration
		giveUp  bool
	}{
		{name: "stays until the limit", g: store.Group{SwitchAfter: 3}, p: a, outcome: store.Deferred, next: store.Plan{Provider: a, TriesHere: 1}, wait: soon},
		{name: "moves at the limit", j: store.Job{TriesHere: 2}, g: store.Group{SwitchAfter: 3}, p: a, outcome: store.Deferred, next: store.Plan{Provider: b}},
		{name: "skips one that rests", g: store.Group{SwitchAfter: 1}, p: a, resting: []int64{b}, outcome: store.Deferred, next: store.Plan{Provider: c}},
		{name: "back to the start after a pause", g: store.Group{SwitchAfter: 1}, p: c, outcome: store.Deferred, next: store.Plan{Provider: a}, wait: soon},
		{name: "nobody else", g: store.Group{SwitchAfter: 1}, p: a, resting: []int64{b, c}, outcome: store.Deferred, next: store.Plan{Provider: a, TriesHere: 1}, wait: soon},
		{name: "broken", g: store.Group{SwitchAfter: 9}, p: b, outcome: store.Deferred, broken: true},
		{name: "all broken", g: store.Group{SwitchAfter: 9}, p: b, resting: []int64{a, c}, outcome: store.Deferred, broken: true, wait: soon},
		{name: "uncertain once", on: "fallback", g: store.Group{}, p: a, outcome: store.Uncertain, next: store.Plan{Provider: a, Uncertain: 1}, wait: uncertainWait},
		{name: "uncertain twice", j: store.Job{Uncertain: 1}, on: "fallback", g: store.Group{}, p: a, outcome: store.Uncertain, next: store.Plan{Provider: b, Uncertain: 2}, wait: uncertainWait},
		{name: "uncertain, same only", on: "same", g: store.Group{}, p: a, outcome: store.Uncertain, next: store.Plan{Provider: a, Uncertain: 1, Stay: true}, wait: uncertainWait},
		{name: "then broken", j: store.Job{Uncertain: 1, Stay: true}, on: "same", g: store.Group{SwitchAfter: 1}, p: a, outcome: store.Deferred, broken: true, next: store.Plan{Provider: a, Uncertain: 1, Stay: true}, wait: soon},
		{name: "never again", on: "never", g: store.Group{}, p: a, outcome: store.Uncertain, next: store.Plan{Provider: a, Uncertain: 1}, wait: uncertainWait, giveUp: true},
		{name: "policy", g: store.Group{OnPolicy: true}, p: a, outcome: store.Failed, next: store.Plan{Provider: b}},
		{name: "policy, the next one rests", g: store.Group{OnPolicy: true}, p: b, resting: []int64{c}, outcome: store.Failed, wait: soon},
		{name: "policy at the last", g: store.Group{OnPolicy: true}, p: c, outcome: store.Failed, next: store.Plan{Provider: c}, wait: soon},
	} {
		x.g.Providers = all
		x.j.Tries, x.j.OnUncertain = 1, x.on
		res := store.Result{Outcome: x.outcome}
		if x.outcome == store.Failed {
			res.Recipients = policy()
		}
		settle(&x.j, &x.g, x.p, all, x.resting, &res, x.broken)
		if res.Next != x.next || res.Wait != x.wait || res.GiveUp != x.giveUp {
			t.Errorf("%s: %+v after %v, give up %v", x.name, res.Next, res.Wait, res.GiveUp)
		}
		if x.outcome == store.Failed && (len(res.Recipients) == 1) != (x.p == c) {
			t.Errorf("%s: %v", x.name, res.Recipients)
		}
	}
}

// Mail that waits for a provider moves on when that one is switched off, and doesn't when it may have been sent.
func TestProviderSwitchedOff(t *testing.T) {
	for policy, want := range map[string]string{"fallback": store.Deferred, "same": store.DeadLetter} {
		w := newWorld(t)
		w.client("")
		bad := w.add("Bad", failing(t, "END", ""), nil)
		w.group(store.Group{Providers: []int64{bad, w.state0().provider(0).ID}})
		w.route(store.Route{Uncertain: policy})
		w.ok(send(w.dial(w.listener(func(*store.Listener) {})), text, "b@example.com"))
		w.state(store.Deferred)
		ps, _ := w.Core.Providers(t.Context())
		p := ps[slices.IndexFunc(ps, func(p store.Provider) bool { return p.ID == bad })]
		p.Enabled = false
		w.ok(w.Core.SaveProvider(t.Context(), &p, store.ProviderSecrets{}))
		w.ok(w.Reload(t.Context()))
		w.state(want)
		if len(w.up.got()) != 0 {
			t.Error("sent before the wait was over")
		}
	}
}

func (w *world) route(r store.Route) {
	w.Helper()
	if r.Name == "" {
		r.Name = "All"
	}
	if r.Uncertain == "" {
		r.Uncertain = "same"
	}
	if r.Destination == "" {
		r.Destination = "default"
	}
	r.Enabled = true
	w.ok(w.Core.SaveRoute(w.Context(), &r))
	w.ok(w.Reload(w.Context()))
}

func (w *world) edit(f func(*store.Client)) {
	w.Helper()
	cs, err := w.Core.Clients(w.Context())
	w.ok(err)
	f(&cs[0])
	w.ok(w.Core.SaveClient(w.Context(), &cs[0]))
	w.ok(w.Reload(w.Context()))
}

func TestLimitsAndCapture(t *testing.T) {
	w := newWorld(t)
	w.client("")
	w.edit(func(c *store.Client) { c.PerMinute, c.PerDay, c.Capture = 0, 3, true })
	c := w.dial(w.listener(func(*store.Listener) {}))
	w.ok(send(c, text, "a@x.com", "b@x.com"))
	d := w.state(store.Captured)
	w.refused(send(c, text, "a@x.com", "b@x.com"), 452)
	c.Reset()
	w.ok(send(c, text, "a@x.com"))
	w.refused(send(c, text, "a@x.com"), 451)
	w.Relay.quotas = newMeter(w.Mail.ClientMinutes) // as after a new start
	w.refused(send(c, text, "a@x.com"), 451)
	w.edit(func(c *store.Client) { c.PerDay = 0 })
	w.ok(send(c, text, "a@x.com"))
	if len(w.up.got()) != 0 {
		t.Fatal("captured mail was sent")
	}
	w.ok(w.Mail.Retry(t.Context(), d.ID, 0, GiveUp))
	w.Wake()
	for range 200 {
		if len(w.up.got()) == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("not sent by hand")
}

func TestProviderLimit(t *testing.T) {
	w := newWorld(t)
	w.client("")
	w.provider(func(p *store.Provider) { p.PerDay = 1 })
	other := startUpstream(t)
	w.group(store.Group{Providers: []int64{w.state0().provider(0).ID, w.add("Other", other.port, nil)}})
	c := w.dial(w.listener(func(*store.Listener) {}))
	for range 3 {
		w.ok(send(c, text, "b@example.com"))
		w.state(store.Sent)
	}
	for range 100 {
		if len(other.got()) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(w.up.got()) != 1 || len(other.got()) != 2 {
		t.Fatal(len(w.up.got()), len(other.got()))
	}
}

func TestSuppression(t *testing.T) {
	w := newWorld(t)
	w.client("")
	c := w.dial(w.listener(func(*store.Listener) {}))
	w.ok(w.Core.Suppress(t.Context(), "closed", "manual", nil, "@Gone.example"))
	w.ok(w.Core.Suppress(t.Context(), "asked us", "manual", nil, "No@example.com"))
	w.ok(w.Reload(t.Context()))
	w.ok(send(c, text, "X@gone.example", "no@Example.com", "yes@example.com"))
	d := w.state(store.Failed) // not for everybody
	if m := w.up.got(); len(m) != 1 || len(m[0].to) != 1 || m[0].to[0] != "yes@example.com" {
		t.Fatal(m)
	}
	if !slices.ContainsFunc(d.To, func(r store.Recipient) bool { return r.Reply == "On the suppression list: asked us" }) {
		t.Error(d.To)
	}
	w.ok(send(c, text, "no@example.com"))
	if d = w.state(store.Failed); len(d.Attempts) != 0 {
		t.Error(d.Attempts)
	}
}

func TestClientCertificate(t *testing.T) {
	w := newWorld(t)
	certPEM, key, err := selfSigned("device")
	w.ok(err)
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(key.Reveal()))
	w.ok(err)
	sum := sha256.Sum256(pair.Certificate[0])
	w.client("somebody")
	w.edit(func(c *store.Client) { c.Certificates = []string{hex.EncodeToString(sum[:])} })
	addr := w.listener(func(l *store.Listener) {
		l.TLSMode, l.AuthMode, l.ClientCerts = "implicit", "required", "optional"
	})
	dial := func(addr string, certs ...tls.Certificate) error {
		c, err := smtp.DialTLS(addr, &tls.Config{InsecureSkipVerify: true, Certificates: certs})
		if err != nil {
			return err
		}
		defer c.Close()
		return send(c, text, "b@example.com")
	}
	w.ok(dial(addr, pair))
	if d := w.state(store.Sent); d.Auth != "certificate" || d.ClientName != "csomebody" {
		t.Errorf("%+v", d.Row)
	}
	w.refused(dial(addr), 530)
	must := w.listener(func(l *store.Listener) { l.TLSMode, l.ClientCerts = "implicit", "required" })
	w.ok(dial(must, pair))
	if dial(must) == nil {
		t.Error("no certificate was needed")
	}
	otherPEM, otherKey, _ := selfSigned("other")
	other, _ := tls.X509KeyPair([]byte(otherPEM), []byte(otherKey.Reveal()))
	w.refused(dial(must, other), 550)
}

// CMDsmtp can also show a certificate to a provider, even to one that names other issuers.
func TestCertificateForProvider(t *testing.T) {
	w := newWorld(t)
	serverPEM, serverKey, _ := selfSigned("up")
	pair, _ := tls.X509KeyPair([]byte(serverPEM), []byte(serverKey.Reveal()))
	sum := sha256.Sum256(pair.Certificate[0])
	seen := make(chan string, 1)
	issuers := x509.NewCertPool()
	issuers.AppendCertsFromPEM([]byte(serverPEM))
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAnyClientCert, ClientCAs: issuers})
	w.ok(err)
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.(*tls.Conn).Handshake()
		if p := c.(*tls.Conn).ConnectionState().PeerCertificates; len(p) > 0 {
			seen <- p[0].Subject.CommonName
		} else {
			seen <- "nobody"
		}
	}()
	mine, key, _ := selfSigned("relay")
	cert := store.Certificate{Name: "Mine", CertPEM: mine}
	w.ok(w.Core.SaveCertificate(t.Context(), &cert, func(id int64) []byte { return w.Box.Seal(key, "certificates", fmt.Sprint(id), "key") }))
	w.Test(t.Context(), store.Provider{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, TLSMode: "implicit", CertSHA256: hex.EncodeToString(sum[:]), Auth: "none", CertificateID: &cert.ID})
	if got := <-seen; got != "relay" {
		t.Error(got)
	}
}

func TestProxyHeader(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.ok(w.Core.SaveClient(t.Context(), &store.Client{Name: "Behind", State: approved, Networks: []string{"192.0.2.7/32"}}))
	w.ok(w.Reload(t.Context()))
	talk := func(addr, header string) (*smtp.Client, error) {
		c, err := net.Dial("tcp", addr)
		w.ok(err)
		w.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(5 * time.Second))
		io.WriteString(c, header)
		s := smtp.NewClient(c)
		return s, s.Hello("me.example")
	}
	const header = "PROXY TCP4 192.0.2.7 192.0.2.1 5000 25\r\n"
	trusting := w.listener(func(l *store.Listener) { l.TrustedProxies = "127.0.0.0/8" })
	c, err := talk(trusting, header)
	w.ok(err)
	w.ok(send(c, text, "b@example.com"))
	if d := w.state(store.Sent); d.ClientIP != "192.0.2.7" || d.ClientName != "Behind" {
		t.Errorf("%+v", d.Row)
	}
	if _, err := talk(trusting, ""); err == nil {
		t.Error("the proxy sent no header")
	}
	other := w.listener(func(l *store.Listener) { l.TrustedProxies = "198.51.100.0/24" })
	if _, err := talk(other, header); err == nil {
		t.Error("anybody may name an address")
	}
	if _, err := talk(other, ""); err != nil {
		t.Error("a direct client:", err)
	}
	plain := w.listener(func(*store.Listener) {})
	if c, err := talk(plain, header); err == nil {
		w.refused(send(c, text, "b@example.com"), 451)
	}
}

// A change of a listener doesn't disturb a conversation that is under way.
func TestReloadDuringSession(t *testing.T) {
	w := newWorld(t)
	w.client("")
	addr := w.listener(func(*store.Listener) {})
	c := w.dial(addr)
	w.ok(c.Mail("a@example.com", nil))
	ls, _ := w.Core.Listeners(t.Context())
	ls[0].MaxSizeMB = 7
	w.ok(w.Core.SaveListener(t.Context(), &ls[0]))
	w.ok(w.Reload(t.Context()))
	w.ok(c.Rcpt("b@example.com", nil))
	d, err := c.Data()
	w.ok(err)
	io.WriteString(d, text)
	w.ok(d.Close())
	w.state(store.Sent)
}
