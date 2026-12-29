package relay

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/Cerothen/CMDsmtp/internal/guard"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// upstream plays the provider.
type upstream struct {
	mu       sync.Mutex
	port     int
	user     string // empty: takes mail without a sign-in
	rcpt     func(to string) error
	data     func() error
	hangUp   bool // takes the whole mail, then ends the connection without an answer
	mails    []taken
	sessions int
}

type taken struct {
	from string
	to   []string
	data string
}

type upSession struct {
	u    *upstream
	c    *smtp.Conn
	auth bool
	taken
}

func (s *upSession) AuthMechanisms() []string { return []string{sasl.Plain} }
func (s *upSession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, user, password string) error {
		if user != s.u.user || password != "right" {
			return smtp.ErrAuthFailed
		}
		s.auth = true
		return nil
	}), nil
}
func (s *upSession) Reset()        { s.taken = taken{} }
func (s *upSession) Logout() error { return nil }
func (s *upSession) Mail(from string, _ *smtp.MailOptions) error {
	if s.u.user != "" && !s.auth {
		return smtp.ErrAuthRequired
	}
	s.from = from
	return nil
}
func (s *upSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.u.mu.Lock()
	f := s.u.rcpt
	s.u.mu.Unlock()
	if f != nil {
		if err := f(to); err != nil {
			return err
		}
	}
	s.to = append(s.to, to)
	return nil
}
func (s *upSession) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.u.mu.Lock()
	defer s.u.mu.Unlock()
	if s.u.data != nil {
		if err := s.u.data(); err != nil {
			return err
		}
	}
	s.taken.data = string(b)
	s.u.mails = append(s.u.mails, s.taken)
	if s.u.hangUp {
		s.c.Conn().Close()
	}
	return nil
}

func startUpstream(t *testing.T) *upstream {
	u := &upstream{}
	srv := smtp.NewServer(smtp.BackendFunc(func(c *smtp.Conn) (smtp.Session, error) {
		u.mu.Lock()
		u.sessions++
		u.mu.Unlock()
		return &upSession{u: u, c: c}, nil
	}))
	srv.AllowInsecureAuth = true
	srv.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, 0)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	u.port = l.Addr().(*net.TCPAddr).Port
	return u
}

func (u *upstream) got() []taken {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.mails)
}

type world struct {
	*testing.T
	*Relay
	up *upstream
}

func newWorld(t *testing.T) *world {
	ctx, cancel := context.WithCancel(t.Context())
	dir := t.TempDir()
	core, err := store.Open(ctx, filepath.Join(dir, store.CoreFile), "core")
	if err != nil {
		t.Fatal(err)
	}
	mail, err := store.Open(ctx, filepath.Join(dir, store.MailFile), "mail")
	if err != nil {
		t.Fatal(err)
	}
	master := make([]byte, 32)
	wrapped, _ := secret.NewDataKey(master)
	box, err := secret.OpenBox(master, wrapped)
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(ctx, Options{Core: core, Mail: mail, Box: box, Log: slog.New(slog.NewTextHandler(t.Output(), nil)), Limiter: guard.New(), Changed: func(string) {}})
	if err != nil {
		t.Fatal(err)
	}
	ls, err := core.Listeners(ctx)
	if err != nil || len(ls) != 3 {
		t.Fatal("first listeners:", ls, err)
	}
	for _, l := range ls { // the tests make their own, on free ports
		if err := core.DeleteListener(ctx, l.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.load(ctx); err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() { done <- r.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		core.Close()
		mail.Close()
	})
	w := &world{t, r, startUpstream(t)}
	w.provider(func(*store.Provider) {})
	return w
}

func (w *world) ok(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

func (w *world) provider(f func(*store.Provider)) store.Provider {
	w.Helper()
	ps, _ := w.Core.Providers(w.Context())
	p := store.Provider{Name: "Up", Enabled: true, Default: true, Host: "127.0.0.1", Port: w.up.port, TLSMode: "none", Kind: "smtp", Auth: "none", MaxConnections: 5}
	if len(ps) > 0 {
		p = ps[0]
	}
	f(&p)
	w.ok(w.Core.SaveProvider(w.Context(), &p, store.ProviderSecrets{
		Password: func(id int64) []byte { return w.Box.Seal("right", "providers", fmt.Sprint(id), "password") },
		Secret:   func(id int64) []byte { return w.Box.Seal("s3cret", "providers", fmt.Sprint(id), "secret") },
	}))
	w.Resume(p.ID)
	w.ok(w.Reload(w.Context()))
	return p
}

func (w *world) listener(f func(*store.Listener)) string {
	w.Helper()
	l := store.Listener{Name: w.Name() + time.Now().String(), Enabled: true, Bind: "127.0.0.1:0", TLSMode: "starttls", AuthMode: "optional", UnknownClients: "refuse", MaxSizeMB: 3, MaxRecipients: 10, MaxConnections: 10, TimeoutSeconds: 20}
	f(&l)
	w.ok(w.Core.SaveListener(w.Context(), &l))
	w.ok(w.Reload(w.Context()))
	w.reload.Lock()
	defer w.reload.Unlock()
	if w.servers[l.ID] == nil {
		w.Fatal(w.ListenerProblem(l.ID))
	}
	return w.servers[l.ID].addr.String()
}

// client adds a client that comes from this computer, or signs in if there is a user name.
func (w *world) client(user string) string {
	w.Helper()
	c := store.Client{Name: "c" + user, State: approved, Username: user}
	if user == "" {
		c.Networks = []string{"127.0.0.0/8"}
	}
	w.ok(w.Core.SaveClient(w.Context(), &c))
	password := secret.GeneratePassword()
	if user != "" {
		w.ok(w.Core.AddClientPassword(w.Context(), c.ID, "test", w.Box.HashToken(password)))
	}
	w.ok(w.Reload(w.Context()))
	return password
}

var trustAny = &tls.Config{InsecureSkipVerify: true}

const text = "From: a@example.com\r\nTo: b@example.com\r\nSubject: Hello\r\nBcc: hidden@example.com\r\n\r\nHi there.\r\n"

func send(c *smtp.Client, body string, to ...string) error {
	if err := c.Mail("a@example.com", nil); err != nil {
		return err
	}
	for _, a := range to {
		if err := c.Rcpt(a, nil); err != nil {
			return err
		}
	}
	d, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := io.WriteString(d, body); err != nil {
		return err
	}
	return d.Close()
}

func (w *world) dial(addr string) *smtp.Client {
	w.Helper()
	c, err := smtp.Dial(addr)
	w.ok(err)
	w.Cleanup(func() { c.Close() })
	return c
}

func (w *world) refused(err error, code int) {
	w.Helper()
	var s *smtp.SMTPError
	if !errors.As(err, &s) || s.Code != code {
		w.Fatalf("got %v instead of code %d", err, code)
	}
}

// state waits until the newest mail is in a state.
func (w *world) state(want string) *store.Detail {
	w.Helper()
	var last string
	for range 200 {
		rows, _, err := w.Mail.Mail(w.Context(), store.MailQuery{Limit: 1})
		w.ok(err)
		if len(rows) > 0 {
			if last = rows[0].State; last == want {
				d, err := w.Mail.MailDetail(w.Context(), rows[0].ID)
				w.ok(err)
				return d
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.Fatalf("mail is %q, not %q", last, want)
	return nil
}

func TestRelaysAndCleansUp(t *testing.T) {
	w := newWorld(t)
	w.client("")
	w.provider(func(p *store.Provider) { p.Username, p.Auth = "me", "password" })
	w.up.user = "me"
	c := w.dial(w.listener(func(*store.Listener) {}))
	w.ok(send(c, text, "b@example.com", "hidden@example.com"))
	d := w.state(store.Sent)
	if d.Subject != "Hello" || len(d.To) != 2 || d.Provider != "Up" || len(d.Attempts) != 1 {
		t.Fatalf("%+v", d)
	}
	m := w.up.got()[0]
	if strings.Contains(m.data, "hidden@") || !slices.Contains(m.to, "hidden@example.com") {
		t.Fatal("Bcc: ", m)
	}
	for _, h := range []string{"Received: ", "Message-ID: ", "Date: ", "\r\n\r\nHi there.\r\n"} {
		if !strings.Contains(m.data, h) {
			t.Errorf("no %q in\n%s", h, m.data)
		}
	}
	// A second mail on the same connection, larger than what stays in memory.
	big := text + strings.Repeat(strings.Repeat("x", 70)+"\r\n", 20000)
	w.ok(send(c, big, "b@example.com"))
	for range 200 {
		if len(w.up.got()) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if m := w.up.got(); len(m) != 2 || !strings.HasSuffix(m[1].data, big[len(big)-1200000:]) {
		t.Fatal("the large mail is not the same")
	}
	w.refused(send(c, text+strings.Repeat(strings.Repeat("x", 70)+"\r\n", 50000), "b@example.com"), 552)
	if err := w.Tidy(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, n, err := w.Mail.Mail(t.Context(), store.MailQuery{Limit: 10}); n != 2 || err != nil {
		t.Fatal("new mail was deleted: ", n, err)
	}
}

func TestListenerModes(t *testing.T) {
	w := newWorld(t)
	password := w.client("scanner")
	plain := func(p string) sasl.Client { return sasl.NewPlainClient("", "Scanner", p) }

	open := w.dial(w.listener(func(l *store.Listener) { l.TLSMode = "none"; l.AuthMode = "required" }))
	w.refused(send(open, text, "b@example.com"), 530)
	w.ok(open.Auth(sasl.NewLoginClient("scanner", password)))
	w.ok(send(open, text, "b@example.com"))

	optional := w.listener(func(*store.Listener) {})
	c := w.dial(optional)
	w.ok(c.Hello("me"))
	if ok, _ := c.Extension("AUTH"); ok {
		t.Error("a password without encryption")
	}
	if err := c.Auth(plain(password)); err == nil {
		t.Error("a password without encryption was taken")
	}
	c, err := smtp.DialStartTLS(optional, trustAny)
	w.ok(err)
	defer c.Close()
	w.refused(c.Auth(plain("wrong")), 535)
	w.ok(c.Auth(plain(password)))
	w.ok(send(c, text, "b@example.com"))

	must := w.listener(func(l *store.Listener) { l.TLSMode = "starttls_required" })
	w.refused(send(w.dial(must), text, "b@example.com"), 530)
	if c, err = smtp.DialStartTLS(must, trustAny); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	w.ok(c.Auth(plain(password)))
	w.ok(send(c, text, "b@example.com"))

	implicit := w.listener(func(l *store.Listener) { l.TLSMode = "implicit"; l.AuthMode = "required" })
	if c, err = smtp.DialTLS(implicit, trustAny); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	w.ok(c.Auth(plain(password)))
	w.ok(send(c, text, "b@example.com"))

	none := w.dial(w.listener(func(l *store.Listener) { l.TLSMode = "none"; l.AuthMode = "none" }))
	w.ok(none.Hello("me"))
	if ok, _ := none.Extension("AUTH"); ok {
		t.Error("AUTH is offered although it is off")
	}
	if certs, _ := w.Core.Certificates(t.Context()); len(certs) != 1 || !certs[0].SelfMade {
		t.Error("one certificate should serve all listeners: ", len(certs))
	}
}

func TestApproval(t *testing.T) {
	w := newWorld(t)
	addr := w.listener(func(l *store.Listener) { l.Name = "refuse" })
	c := w.dial(addr)
	w.refused(send(c, text, "b@example.com"), 451)
	w.refused(send(c, text, "b@example.com"), 451)
	cs, _ := w.Core.Clients(t.Context())
	if len(cs) != 1 || cs[0].State != pending || cs[0].Networks[0] != "127.0.0.1/32" {
		t.Fatalf("%+v", cs)
	}

	hold := w.dial(w.listener(func(l *store.Listener) { l.UnknownClients = "hold" }))
	w.ok(send(hold, text, "b@example.com"))
	w.state(store.Held)
	time.Sleep(100 * time.Millisecond)
	if len(w.up.got()) != 0 {
		t.Fatal("sent without approval")
	}
	w.ok(w.Decide(t.Context(), cs[0].ID, true))
	w.state(store.Sent)
	w.ok(send(c, text, "b@example.com")) // the open connection sees the approval too

	w.ok(w.Decide(t.Context(), cs[0].ID, false))
	w.refused(send(c, text, "b@example.com"), 550)
}

func TestAutoApprove(t *testing.T) {
	w := newWorld(t)
	s := w.Settings()
	s.AutoApprove = true
	w.ok(w.SaveSettings(t.Context(), s))
	w.ok(send(w.dial(w.listener(func(*store.Listener) {})), text, "b@example.com"))
	w.state(store.Sent)
}

func TestNoProvider(t *testing.T) {
	w := newWorld(t)
	w.client("")
	w.provider(func(p *store.Provider) { p.Enabled = false })
	w.refused(send(w.dial(w.listener(func(*store.Listener) {})), text, "b@example.com"), 451)
}

func TestProviderAnswers(t *testing.T) {
	w := newWorld(t)
	w.client("")
	c := w.dial(w.listener(func(*store.Listener) {}))
	again := func(id int64) { w.ok(w.Mail.Retry(t.Context(), id, 0, GiveUp)); w.Wake() }

	// One recipient is wrong for good, one only for now, one is fine.
	w.up.rcpt = func(to string) error {
		return map[string]error{"bad@example.com": say(550, smtp.EnhancedCode{5, 1, 1}, "No such user"), "busy@example.com": say(450, smtp.EnhancedCode{4, 2, 0}, "Busy")}[to]
	}
	w.ok(send(c, text, "bad@example.com", "busy@example.com", "fine@example.com"))
	d := w.state(store.Deferred)
	states := map[string]string{}
	for _, r := range d.To {
		states[r.Address] = r.State
	}
	if states["bad@example.com"] != store.Failed || states["busy@example.com"] != "open" || states["fine@example.com"] != store.Sent {
		t.Fatal(states)
	}
	if wait := time.Until(time.UnixMilli(d.NextAt)); wait < 50*time.Second || wait > time.Minute {
		t.Error("next attempt in", wait)
	}
	w.up.mu.Lock()
	w.up.rcpt = nil
	w.up.mu.Unlock()
	again(d.ID)
	w.state(store.Sent)
	if m := w.up.got(); len(m) != 2 || slices.Contains(m[1].to, "fine@example.com") {
		t.Fatal("somebody got it twice", m)
	}

	// Refused for good.
	w.up.mu.Lock()
	w.up.data = func() error { return say(554, smtp.EnhancedCode{5, 7, 1}, "Spam") }
	w.up.mu.Unlock()
	w.ok(send(c, text, "b@example.com"))
	if d = w.state(store.Failed); d.Reply != "554 5.7.1 Spam" {
		t.Error(d.Reply)
	}

	// The provider took everything and didn't answer: wait before the same mail goes out again.
	w.up.mu.Lock()
	w.up.data, w.up.hangUp = nil, true
	w.up.mu.Unlock()
	w.ok(send(c, text, "b@example.com"))
	d = w.state(store.Deferred)
	if d.Attempts[0].Outcome != store.Uncertain || time.Until(time.UnixMilli(d.NextAt)) < 9*time.Minute {
		t.Errorf("%+v %v", d.Attempts, time.Until(time.UnixMilli(d.NextAt)))
	}
}

func TestProviderRests(t *testing.T) {
	w := newWorld(t)
	w.client("")
	w.up.user = "somebody else"
	p := w.provider(func(p *store.Provider) { p.Username, p.Auth = "me", "password" })
	c := w.dial(w.listener(func(*store.Listener) {}))
	for range 3 {
		w.ok(send(c, text, "b@example.com"))
	}
	for range 100 {
		if pausedFor(w, p.ID) != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if s := pausedFor(w, p.ID); !strings.Contains(s, "Sign-in refused: 535") {
		t.Fatal(s)
	}
	time.Sleep(200 * time.Millisecond)
	w.ok(send(c, text, "b@example.com"))
	time.Sleep(200 * time.Millisecond)
	w.up.mu.Lock()
	n := w.up.sessions
	w.up.user = "me"
	w.up.mu.Unlock()
	if n > 3 {
		t.Errorf("%d sign-ins with a wrong password", n)
	}
	if text, err := w.Test(t.Context(), w.state0().providers[0]); err != nil {
		t.Fatal(text, err)
	}
	w.Resume(p.ID)
	w.state(store.Sent)
}

func (w *world) state0() *state { return w.Relay.state.Load() }

func TestLoopIsStopped(t *testing.T) {
	w := newWorld(t)
	w.client("")
	addr := w.listener(func(*store.Listener) {})
	w.provider(func(p *store.Provider) {
		_, port, _ := net.SplitHostPort(addr)
		fmt.Sscan(port, &p.Port)
	})
	w.ok(send(w.dial(addr), text, "b@example.com"))
	for range 200 {
		rows, total, _ := w.Mail.Mail(t.Context(), store.MailQuery{Limit: 10, States: []string{store.Failed}})
		if total == 1 {
			if !strings.Contains(rows[0].Reply, "Mail loop") {
				t.Fatal(rows[0].Reply)
			}
			if _, all, _ := w.Mail.Mail(t.Context(), store.MailQuery{Limit: 10}); all > 3 {
				t.Fatal(all, "copies")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the loop goes on")
}

func TestTestMail(t *testing.T) {
	w := newWorld(t)
	_, err := w.SendTest(t.Context(), w.state0().providers[0], "a@example.com", "b@example.com", "admin", "192.0.2.1")
	w.ok(err)
	w.state(store.Sent)
	if m := w.up.got()[0]; !strings.Contains(m.data, "Subject: Test email") {
		t.Fatal(m.data)
	}
}

// Line ends that servers understand differently must not let one mail become two.
func TestNoSmuggling(t *testing.T) {
	w := newWorld(t)
	w.client("")
	addr := w.listener(func(*store.Listener) {})
	for i, end := range []string{"\n.\n", "\n.\r\n", "\r\n.\n", "\r.\r", "\r\n.\r", "\r\n\x00.\r\n"} {
		conn, err := net.Dial("tcp", addr)
		w.ok(err)
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		in := bufio.NewReader(conn)
		say := func(line, want string) {
			if line != "" {
				fmt.Fprint(conn, line)
			}
			for {
				l, err := in.ReadString('\n')
				if err != nil {
					t.Fatal(err)
				}
				if l[3] == '-' {
					continue
				}
				if !strings.HasPrefix(l, want) {
					t.Fatalf("%q: %s", end, l)
				}
				return
			}
		}
		say("", "220")
		say("EHLO x\r\n", "250")
		say("MAIL FROM:<a@example.com>\r\n", "250")
		say("RCPT TO:<b@example.com>\r\n", "250")
		say("DATA\r\n", "354")
		say("Subject: one\r\n\r\nx"+end+"MAIL FROM:<evil@example.com>\r\nRCPT TO:<b@example.com>\r\nDATA\r\nSubject: two\r\n\r\ny\r\n.\r\n", "250")
		say("QUIT\r\n", "221")
		conn.Close()
		w.state(store.Sent)
		m := w.up.got()
		if len(m) != i+1 {
			t.Fatalf("%q made %d mails", end, len(m)-i)
		}
		body := m[i].data
		for j := range body {
			if body[j] == '\n' && (j == 0 || body[j-1] != '\r') || body[j] == '\r' && (j+1 == len(body) || body[j+1] != '\n') {
				t.Fatalf("%q: a bare line end was passed on", end)
			}
		}
	}
}

func pausedFor(w *world, id int64) string { s, _ := w.ProviderProblem(id); return s }
