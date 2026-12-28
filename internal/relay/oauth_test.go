package relay

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// identity plays the sign-in service. Refresh tokens work once, as with Microsoft's strictest setting.
type identity struct {
	mu        sync.Mutex
	url       string
	challenge string // from the sign-in that is going on
	refresh   string // the only one that works
	access    string // the newest
	n         int
	status    int    // answer with this instead
	errorCode string // and this
	grants    []string
	noRefresh bool
	expires   int
}

func (i *identity) issue(refresh bool) map[string]any {
	i.n++
	i.access = fmt.Sprint("access-", i.n)
	out := map[string]any{"access_token": i.access, "token_type": "Bearer", "expires_in": i.expires}
	if refresh && !i.noRefresh {
		i.refresh = fmt.Sprint("refresh-", i.n)
		out["refresh_token"] = i.refresh
	}
	claims, _ := json.Marshal(map[string]string{"email": "me@example.com"})
	out["id_token"] = "x." + base64.RawURLEncoding.EncodeToString(claims) + ".x"
	return out
}

func (i *identity) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	i.mu.Lock()
	defer i.mu.Unlock()
	r.ParseForm()
	refuse := func(status int, code string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": "About " + code + "\nTrace: 1"})
	}
	i.grants = append(i.grants, r.Form.Get("grant_type"))
	if i.status != 0 {
		refuse(i.status, i.errorCode)
		return
	}
	if r.Form.Get("client_id") != "app" || r.Form.Get("client_secret") != "s3cret" {
		refuse(401, "invalid_client")
		return
	}
	var out map[string]any
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if r.Form.Get("code") != "good" || base64.RawURLEncoding.EncodeToString(sum[:]) != i.challenge {
			refuse(400, "invalid_grant")
			return
		}
		out = i.issue(true)
	case "refresh_token":
		if r.Form.Get("refresh_token") != i.refresh {
			refuse(400, "invalid_grant")
			return
		}
		out = i.issue(true)
	case "client_credentials":
		out = i.issue(false)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func (i *identity) set(f func()) { i.mu.Lock(); defer i.mu.Unlock(); f() }

// tokenSession is a provider that takes only the newest access token.
type tokenSession struct {
	upSession
	i *identity
}

func (s *tokenSession) AuthMechanisms() []string { return []string{"XOAUTH2"} }
func (s *tokenSession) Auth(string) (sasl.Server, error) {
	return &xoauthServer{s: s}, nil
}

type xoauthServer struct {
	s       *tokenSession
	refused bool
}

func (x *xoauthServer) Next(in []byte) ([]byte, bool, error) {
	if x.refused {
		return nil, true, smtp.ErrAuthFailed
	}
	x.s.i.mu.Lock()
	defer x.s.i.mu.Unlock()
	if string(in) != "user=me@example.com\x01auth=Bearer "+x.s.i.access+"\x01\x01" {
		x.refused = true
		return []byte(`{"status":"401"}`), false, nil
	}
	x.s.auth = true
	return nil, true, nil
}

func oauthWorld(t *testing.T, auth string) (*world, *identity, store.Provider, string) {
	w := newWorld(t)
	w.client("")
	i := &identity{expires: 3600}
	web := httptest.NewServer(i)
	t.Cleanup(web.Close)
	i.url = web.URL

	cert, key, err := selfSigned("localhost")
	w.ok(err)
	pair, err := tls.X509KeyPair([]byte(cert), []byte(key.Reveal()))
	w.ok(err)
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	w.ok(err)
	sum := sha256.Sum256(leaf.Raw)
	w.up.user = "me@example.com"
	srv := smtp.NewServer(smtp.BackendFunc(func(c *smtp.Conn) (smtp.Session, error) {
		return &tokenSession{upSession{u: w.up, c: c}, i}, nil
	}))
	srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{pair}}
	srv.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, 0)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	w.ok(err)
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	p := w.provider(func(p *store.Provider) {
		p.Port, p.TLSMode, p.CertSHA256 = l.Addr().(*net.TCPAddr).Port, "starttls", hex.EncodeToString(sum[:])
		p.Auth, p.ClientID, p.Scope, p.AuthURL, p.TokenURL = auth, "app", "mail.send", i.url+"/auth", i.url+"/token"
		if auth == "oauth_app" {
			p.Username = "me@example.com"
		}
	})
	return w, i, *w.state0().provider(p.ID), w.listener(func(*store.Listener) {})
}

// allow plays the person who agrees in the browser, and returns the address where they end up.
func (i *identity) allow(t *testing.T, to string) string {
	u, err := url.Parse(to)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("access_type") != "offline" || q.Get("client_id") != "app" || q.Get("redirect_uri") != "http://localhost/oauth/callback" {
		t.Fatal(to)
	}
	i.set(func() { i.challenge = q.Get("code_challenge") })
	return q.Get("redirect_uri") + "?" + url.Values{"state": {q.Get("state")}, "code": {"good"}}.Encode()
}

func (w *world) connect(i *identity, id int64) {
	w.Helper()
	p := *w.state0().provider(id)
	to, err := w.SignIn(w.Context(), p, "admin", "http://localhost/oauth/callback")
	w.ok(err)
	_, account, err := w.FinishSignIn(w.Context(), "admin", i.allow(w.T, to))
	w.ok(err)
	if account != "me@example.com" {
		w.Fatal(account)
	}
}

func (w *world) expire(id int64) {
	w.Helper()
	_, err := w.Core.W.Exec("UPDATE oauth_tokens SET expires_at = 0, renewed_at = 0 WHERE provider_id = ?", id)
	w.ok(err)
}

func TestSignInAndRenew(t *testing.T) {
	w, i, p, addr := oauthWorld(t, "oauth")
	w.connect(i, p.ID)
	if got := w.state0().provider(p.ID).Username; got != "me@example.com" {
		t.Fatal("user name:", got)
	}
	c := w.dial(addr)
	w.ok(send(c, text, "b@example.com"))
	w.state(store.Sent)

	// Twice: the second renewal needs the refresh token that the first one brought.
	for range 2 {
		w.expire(p.ID)
		w.ok(send(c, text, "b@example.com"))
		w.state(store.Sent)
	}
	// The server refuses a token before its time.
	i.set(func() { i.access = "withdrawn" })
	w.ok(send(c, text, "b@example.com"))
	w.state(store.Sent)
	i.set(func() {
		if got := strings.Join(i.grants, " "); got != "authorization_code refresh_token refresh_token refresh_token" {
			t.Error(got)
		}
	})
	// Many mails at once ask for one new token, not for many.
	w.expire(p.ID)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, err := w.tokens.access(t.Context(), &p, false); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	w.expire(p.ID)
	w.renewOld(t.Context())
	i.set(func() {
		if len(i.grants) != 6 {
			t.Error(i.grants)
		}
	})
	// Nothing of it is readable in the database.
	tok, err := w.Core.Token(t.Context(), p.ID)
	w.ok(err)
	if s := string(tok.AccessSealed) + string(tok.RefreshSealed); strings.Contains(s, "access-") || strings.Contains(s, "refresh-") {
		t.Fatal("tokens are not encrypted")
	}
}

func TestWithdrawnConsent(t *testing.T) {
	w, i, p, addr := oauthWorld(t, "oauth")
	alerts := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		alerts <- r.Header.Get("Title") + "|" + string(b)
	}))
	defer hook.Close()
	c0 := store.Channel{Name: "Me", Kind: "ntfy", Enabled: true, Events: Events}
	w.ok(w.Core.SaveChannel(t.Context(), &c0, func(id int64) []byte { return w.ChannelSecret(secret.Text(hook.URL+"/topic"), id) }))
	next := func() string {
		select {
		case s := <-alerts:
			return s
		case <-time.After(5 * time.Second):
			t.Fatal("no alert")
			return ""
		}
	}
	w.connect(i, p.ID)
	c := w.dial(addr)

	// The service is down for a moment: no reason to call somebody.
	w.expire(p.ID)
	i.set(func() { i.status, i.errorCode = 503, "" })
	w.ok(send(c, text, "b@example.com"))
	w.state(store.Deferred)
	if why, auth := w.ProviderProblem(p.ID); why == "" || auth {
		t.Fatal(why, auth)
	}

	// The person took the permission back.
	i.set(func() { i.status, i.errorCode = 400, "invalid_grant" })
	w.expire(p.ID)
	w.renewOld(t.Context())
	if why, auth := w.ProviderProblem(p.ID); !auth || why != "Sign-in refused: About invalid_grant" {
		t.Fatal(why, auth)
	}
	if s := next(); !strings.HasPrefix(s, "CMDsmtp: Up doesn't send|Sign-in refused") {
		t.Fatal(s)
	}
	if tok, _ := w.Core.Token(t.Context(), p.ID); tok.Error == "" {
		t.Error("the reason is not stored")
	}
	w.renewOld(t.Context())

	// They sign in again, and the waiting mail goes out.
	i.set(func() { i.status = 0 })
	w.connect(i, p.ID)
	if s := next(); !strings.HasPrefix(s, "CMDsmtp: Up sends again|") {
		t.Fatal("not one alert each: ", s)
	}
	if why := pausedFor(w, p.ID); why != "" {
		t.Error(why)
	}
	rows, _, _ := w.Mail.Mail(t.Context(), store.MailQuery{Limit: 1})
	w.ok(w.Mail.Retry(t.Context(), rows[0].ID, 0, GiveUp))
	w.Wake()
	w.state(store.Sent)
}

func TestSignInIsSafe(t *testing.T) {
	w, i, p, _ := oauthWorld(t, "oauth")
	begin := func() string {
		to, err := w.SignIn(t.Context(), p, "admin", "http://localhost/oauth/callback")
		w.ok(err)
		return i.allow(t, to)
	}
	want := func(user, address string, want error) {
		t.Helper()
		if _, _, err := w.FinishSignIn(t.Context(), user, address); !errors.Is(err, want) {
			t.Fatalf("%v instead of %v", err, want)
		}
	}
	first := begin()
	want("somebody else", first, ErrStale)
	want("admin", "http://localhost/oauth/callback?code=good", ErrAddress)
	want("admin", strings.Replace(first, "state=", "state=x", 1), ErrStale)
	second := begin()
	want("admin", first, ErrStale) // only the newest counts
	want("admin", second, nil)
	want("admin", second, ErrStale) // and only once

	third := begin()
	_, _, err := w.FinishSignIn(t.Context(), "admin", strings.Replace(third, "code=good", "error=access_denied", 1))
	var no *Refused
	if !errors.As(err, &no) || no.Text != "access_denied" {
		t.Fatal(err)
	}
	i.set(func() { i.noRefresh = true })
	want("admin", begin(), ErrNoRefresh)
	i.set(func() { i.noRefresh = false })

	// The settings change while the person signs in: the token would belong to something else.
	fourth := begin()
	w.provider(func(p *store.Provider) { p.Scope = "other" })
	want("admin", fourth, store.ErrChanged)
}

func TestSignInAsApp(t *testing.T) {
	w, i, p, addr := oauthWorld(t, "oauth_app")
	w.ok(send(w.dial(addr), text, "b@example.com"))
	w.state(store.Sent)
	i.set(func() {
		if len(i.grants) != 1 || i.grants[0] != "client_credentials" {
			t.Error(i.grants)
		}
	})
	w.expire(p.ID)
	if _, err := w.Test(t.Context(), *w.state0().provider(p.ID)); err != nil {
		t.Fatal(err)
	}
}

func TestServices(t *testing.T) {
	g := serviceOf(&store.Provider{Kind: "google"})
	m := serviceOf(&store.Provider{Kind: "microsoft", Tenant: "contoso.com"})
	if !strings.HasPrefix(g.auth, "https://accounts.google.com/") || !strings.Contains(g.userScope, "https://mail.google.com/") {
		t.Error(g)
	}
	if m.token != "https://login.microsoftonline.com/contoso.com/oauth2/v2.0/token" || !strings.Contains(m.userScope, "offline_access") {
		t.Error(m)
	}
}
