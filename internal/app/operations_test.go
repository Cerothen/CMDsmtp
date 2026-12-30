package app

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"
	"github.com/go-jose/go-jose/v4"
)

const chosen = "correct horse battery"

func (r *running) enter(dir string) {
	r.t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, passwordFile))
	if err != nil {
		r.t.Fatal(err)
	}
	old := strings.TrimSpace(string(b))
	r.want(200, "POST", "/api/session", map[string]string{"username": "admin", "password": old})
	r.want(204, "PUT", "/api/password", map[string]string{"current": old, "new": chosen})
}

// mailbox is a provider that takes mail only with the right password.
type mailbox struct {
	mu   sync.Mutex
	got  []string
	fail bool
}

type mailboxSession struct {
	m  *mailbox
	in bool
}

func (m *mailbox) NewSession(*gosmtp.Conn) (gosmtp.Session, error) { return &mailboxSession{m: m}, nil }
func (s *mailboxSession) AuthMechanisms() []string                 { return []string{"PLAIN"} }
func (s *mailboxSession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, user, password string) error {
		if user != "me" || password != "hunter2-hunter2" {
			return errors.New("wrong")
		}
		s.in = true
		return nil
	}), nil
}
func (s *mailboxSession) Mail(string, *gosmtp.MailOptions) error {
	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	if !s.in {
		return gosmtp.ErrAuthRequired
	}
	if s.m.fail {
		return &gosmtp.SMTPError{Code: 450, EnhancedCode: gosmtp.EnhancedCode{4, 2, 0}, Message: "later"}
	}
	return nil
}
func (s *mailboxSession) Rcpt(string, *gosmtp.RcptOptions) error { return nil }
func (s *mailboxSession) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	s.m.got = append(s.m.got, string(b))
	return err
}
func (s *mailboxSession) Reset()        {}
func (s *mailboxSession) Logout() error { return nil }

func (m *mailbox) count() int { m.mu.Lock(); defer m.mu.Unlock(); return len(m.got) }

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 300 {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("never: ", what)
}

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// A backup restored on another computer sends mail with the credentials stored on the first one.
func TestBackupOnAnotherComputer(t *testing.T) {
	box := &mailbox{}
	srv := gosmtp.NewServer(box)
	srv.AllowInsecureAuth = true
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	defer srv.Close()

	tmp := t.TempDir()
	dir := filepath.Join(tmp, "one")
	r := start(t, dir)
	r.enter(dir)
	in := freePort(t)
	r.want(200, "POST", "/api/listeners", map[string]any{"name": "Test", "enabled": true, "bind": in, "tlsMode": "none", "authMode": "none", "unknownClients": "refuse", "maxSizeMb": 5, "maxRecipients": 5, "maxConnections": 5, "timeoutSeconds": 60})
	r.want(200, "POST", "/api/providers", map[string]any{"name": "Up", "enabled": true, "default": true, "host": "127.0.0.1", "port": l.Addr().(*net.TCPAddr).Port, "tlsMode": "none", "username": "me", "password": "hunter2-hunter2", "maxConnections": 1})
	r.want(200, "POST", "/api/clients", map[string]any{"name": "Here", "state": "approved", "networks": []string{"127.0.0.1"}})
	send := func(subject string) {
		t.Helper()
		if err := smtp.SendMail(in, nil, "a@example.com", []string{"b@example.com"}, []byte("Subject: "+subject+"\r\n\r\nHello\r\n")); err != nil {
			t.Fatal(err)
		}
	}
	send("first")
	until(t, "first mail", func() bool { return box.count() == 1 })
	box.mu.Lock()
	box.fail = true
	box.mu.Unlock()
	send("waiting")
	until(t, "waiting mail", func() bool {
		return fmt.Sprint(r.want(200, "GET", "/api/mail?state=deferred", nil)["total"]) == "1"
	})

	// The interface: only with the password, and the key only with a passphrase.
	const pass = "a long passphrase"
	r.want(422, "POST", "/api/backup", map[string]any{"password": "wrong", "mail": true})
	r.want(422, "POST", "/api/backup", map[string]any{"password": chosen, "mail": true, "key": true})
	fetch := func(in map[string]any) string {
		t.Helper()
		key := r.want(200, "POST", "/api/backup", in)["key"].(string)
		res, err := r.http.Get(r.base + "/api/backup/" + key)
		if err != nil || res.StatusCode != 200 {
			t.Fatal(res, err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		r.want(404, "GET", "/api/backup/"+key, nil)
		f := filepath.Join(tmp, fmt.Sprint(len(b), ".backup"))
		os.WriteFile(f, b, 0o600)
		return f
	}
	full := fetch(map[string]any{"password": chosen, "mail": true, "key": true, "passphrase": pass})
	plain := fetch(map[string]any{"password": chosen})
	if b, _ := os.ReadFile(full); bytes.Contains(b, []byte("PK\x03\x04")) || !bytes.HasPrefix(b, []byte("age-encryption.org/")) {
		t.Error("the backup is not encrypted")
	}
	// The command works beside the running program.
	byHand := filepath.Join(tmp, "by-hand.zip")
	if err := Backup(t.Context(), Options{DataDir: dir, Stderr: t.Output()}, BackupOptions{File: byHand}); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".cmdsmtp-work-*")); len(left) != 0 {
		t.Error("left over:", left)
	}
	old, err := os.ReadFile(filepath.Join(dir, "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Restore(t.Context(), Options{DataDir: dir, Stderr: t.Output()}, BackupOptions{File: byHand}); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatal("restored into a running CMDsmtp:", err)
	}
	r.stop()

	restore := func(dir, file, passphrase, key string) error {
		t.Setenv("CMDSMTP_PASSPHRASE", passphrase)
		return Restore(t.Context(), Options{DataDir: dir, Stderr: t.Output()}, BackupOptions{File: file, KeyFile: key})
	}
	two := filepath.Join(tmp, "two")
	for _, x := range []struct{ file, pass, key, want string }{
		{full, "", "", "needs its passphrase"}, {full, "another passphrase", "", "passphrase is wrong"}, {plain, "", "", "--key-file"},
		{filepath.Join(dir, "config.yaml"), "", "", "no backup"},
	} {
		if err := restore(two, x.file, x.pass, x.key); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%q is not in %v", x.want, err)
		}
	}
	// A damaged file changes nothing.
	b, _ := os.ReadFile(byHand)
	for i := range 300 { // one byte alone could hit a part of the file that nobody reads
		b[len(b)/2+i] ^= 0x55
	}
	bad := filepath.Join(tmp, "bad.zip")
	os.WriteFile(bad, b, 0o600)
	if restore(dir, bad, "", "") == nil {
		t.Error("restored a damaged backup")
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "master.key")); !bytes.Equal(now, old) || !exists(filepath.Join(dir, "core.db")) {
		t.Fatal("a failed restore changed something")
	}

	if err := restore(two, full, pass, ""); err != nil {
		t.Fatal(err)
	}
	box.mu.Lock()
	box.fail = false
	box.mu.Unlock()
	r2 := start(t, two)
	r2.want(200, "POST", "/api/session", map[string]string{"username": "admin", "password": chosen})
	send("second")
	until(t, "mail from the other computer", func() bool { return box.count() == 2 })
	if !strings.Contains(box.got[1], "Subject: second") {
		t.Error("the waiting mail was sent twice:", box.got[1])
	}
	list := r2.want(200, "GET", "/api/mail?state=failed", nil)
	if s := fmt.Sprint(list); !strings.Contains(s, "waiting") || !strings.Contains(s, "when the backup was made") {
		t.Error(s)
	}
	r2.stop()

	// Over an existing folder: the old state is kept beside it. The key comes from a copy.
	keyCopy := filepath.Join(tmp, "copy.key")
	os.WriteFile(keyCopy, old, 0o600)
	three := filepath.Join(tmp, "three")
	start(t, three).stop()
	if err := restore(three, plain, "", ""); err == nil || !strings.Contains(err.Error(), "doesn't belong") {
		t.Error(err)
	}
	if err := restore(three, plain, "", keyCopy); err != nil {
		t.Fatal(err)
	}
	if kept, _ := filepath.Glob(filepath.Join(three, "before-restore-*", "*")); len(kept) < 4 {
		t.Error("not kept:", kept)
	}
	r3 := start(t, three)
	r3.want(200, "POST", "/api/session", map[string]string{"username": "admin", "password": chosen})
	send("third")
	until(t, "mail after the second restore", func() bool { return box.count() == 3 })
}

// identityService signs in anybody at once, with the groups it was told.
type identityService struct {
	*httptest.Server
	key    *rsa.PrivateKey
	claims map[string]any
	nonce  string
}

func newIdentityService(t *testing.T) *identityService {
	i := &identityService{}
	i.key, _ = rsa.GenerateKey(rand.Reader, 2048)
	out := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	i.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			out(w, map[string]any{"issuer": i.URL, "authorization_endpoint": i.URL + "/auth", "token_endpoint": i.URL + "/token", "jwks_uri": i.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			out(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &i.key.PublicKey, KeyID: "1", Algorithm: "RS256", Use: "sig"}}})
		case "/auth":
			q := r.URL.Query()
			i.nonce = q.Get("nonce")
			http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {"good"}, "state": {q.Get("state")}}.Encode(), http.StatusFound)
		case "/token":
			r.ParseForm()
			_, secret, _ := r.BasicAuth()
			if secret+r.Form.Get("client_secret") != "s3cret" || r.Form.Get("code_verifier") == "" {
				w.WriteHeader(401)
				return
			}
			c := map[string]any{"iss": i.URL, "aud": "app", "sub": "42", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": i.nonce}
			for k, v := range i.claims {
				c[k] = v
			}
			s, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: i.key}, (&jose.SignerOptions{}).WithHeader("kid", "1"))
			b, _ := json.Marshal(c)
			sig, _ := s.Sign(b)
			raw, _ := sig.CompactSerialize()
			out(w, map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": raw})
		}
	}))
	t.Cleanup(i.Close)
	return i
}

func TestRolesAndTokens(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	r := start(t, dir)
	r.enter(dir)
	guest := func(groups any, more ...string) (*running, string) {
		t.Helper()
		g := &running{t: t, base: r.base, http: &http.Client{}}
		g.http.Jar, _ = cookiejar.New(nil)
		res, err := g.http.Get(r.base + "/api/oidc/start")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return g, res.Request.URL.Query().Get("signin")
	}
	if _, why := guest(nil); why != "no_answer" {
		t.Error("before it was set up:", why)
	}
	i := newIdentityService(t)
	set := map[string]any{"enabled": true, "label": "Office", "issuer": i.URL, "clientId": "app", "secret": "s3cret", "scopes": "openid groups", "claim": "realm.roles", "admins": []string{"boss"}, "operators": []string{"ops"}, "viewers": []string{"staff"}}
	r.want(204, "PUT", "/api/oidc", set)
	set["secret"], set["issuer"] = "", i.URL+"/elsewhere"
	r.want(422, "PUT", "/api/oidc", set)
	if s := fmt.Sprint(r.want(200, "GET", "/api/oidc", nil)); strings.Contains(s, "s3cret") || !strings.Contains(s, "secretSet:true") {
		t.Error(s)
	}
	as := func(name string, groups ...string) (*running, string) {
		i.claims = map[string]any{"email": name, "realm": map[string]any{"roles": groups}}
		return guest(groups)
	}
	if g, why := as("x@example.com", "others"); why != "no_role" {
		t.Error(why)
	} else {
		g.want(401, "GET", "/api/session", nil)
	}
	viewer, _ := as("v@example.com", "staff", "x")
	operator, _ := as("o@example.com", "staff", "ops")
	admin, _ := as("admin", "boss")
	if s := admin.want(200, "GET", "/api/session", nil); s["user"] != "admin (Office)" || s["role"] != "admin" {
		t.Error(s)
	}
	for path, want := range map[string][3]int{
		"/api/dashboard": {200, 200, 200}, "/api/mail": {200, 200, 200}, "/api/stats?about=client": {200, 200, 200}, "/api/mail/1/content": {403, 404, 404},
		"/api/clients": {403, 200, 200}, "/api/routes": {403, 200, 200}, "/api/providers": {403, 200, 200}, "/api/settings": {403, 403, 200}, "/api/audit": {403, 403, 200},
		"/api/oidc": {403, 403, 200}, "/api/tokens": {403, 403, 200}, "/api/backup/x": {403, 403, 403},
	} {
		for k, who := range []*running{viewer, operator, admin} {
			if got, _ := who.do("GET", path, nil); got != want[k] {
				t.Errorf("%s as %d: %d instead of %d", path, k, got, want[k])
			}
		}
	}
	operator.want(403, "POST", "/api/providers", map[string]any{})
	admin.want(403, "PUT", "/api/password", map[string]string{"current": "x", "new": "yyyyyyyyyyyyyyy"})
	if d := viewer.want(200, "GET", "/api/dashboard", nil); len(d["recent"].([]any)) != 0 || d["masterKey"] != "" {
		t.Error(d)
	}
	// Somebody else's answer from the identity service signs nobody in.
	stranger := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, _ := stranger.Get(r.base + "/api/oidc/start")
	to, _ := url.Parse(res.Header.Get("Location"))
	res, _ = stranger.Get(r.base + "/api/oidc/return?code=good&state=" + to.Query().Get("state"))
	if res.Header.Get("Location") != "/?signin=stale" {
		t.Error(res.Header)
	}

	token := func(in map[string]any) string {
		t.Helper()
		return "Bearer " + admin.want(200, "POST", "/api/tokens", in)["token"].(string)
	}
	bare := &running{t: t, base: r.base, http: &http.Client{}}
	admin.want(422, "POST", "/api/tokens", map[string]any{"name": "x", "scopes": []string{"own"}})
	reads := token(map[string]any{"name": "reads", "scopes": []string{"view"}, "days": 1})
	bare.want(200, "GET", "/api/mail", nil, "Authorization", reads)
	bare.want(403, "GET", "/api/clients", nil, "Authorization", reads)
	all := token(map[string]any{"name": "all", "scopes": []string{"view", "admin", "clients"}})
	bare.want(200, "GET", "/api/settings", nil, "Authorization", all)
	bare.want(403, "GET", "/api/tokens", nil, "Authorization", all)
	bare.want(403, "GET", "/api/session", nil, "Authorization", all)
	away := token(map[string]any{"name": "away", "scopes": []string{"view"}, "networks": []string{"192.0.2.0/24"}})
	bare.want(401, "GET", "/api/mail", nil, "Authorization", away)
	list := admin.want(200, "GET", "/api/tokens", nil)["rows"].([]any)
	admin.want(204, "DELETE", fmt.Sprint("/api/tokens/", list[0].(map[string]any)["id"]), nil)
	bare.want(401, "GET", "/api/settings", nil, "Authorization", all)

	// Metrics exist only once they are turned on, and then for whoever may read them.
	page := func(auth string) (int, string) {
		req, _ := http.NewRequest("GET", r.base+"/metrics", nil)
		req.Header.Set("Authorization", auth)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	counts := token(map[string]any{"name": "prometheus", "scopes": []string{"metrics"}})
	if code, _ := page(counts); code != 404 {
		t.Error("metrics are on by default")
	}
	s := r.want(200, "GET", "/api/settings", nil)
	s["metrics"] = true
	r.want(200, "PUT", "/api/settings", s)
	if code, _ := page(reads); code != 404 {
		t.Error(code)
	}
	if code, text := page(counts); code != 200 || !strings.Contains(text, `cmdsmtp_listener_up{listener="Main"} 1`) || !strings.Contains(text, "cmdsmtp_build_info") {
		t.Error(code, text)
	}
	s["metricsNetworks"] = []string{"127.0.0.1"}
	r.want(200, "PUT", "/api/settings", s)
	if code, _ := page(""); code != 200 {
		t.Error(code)
	}

	// A change of the rules ends the sessions that came from them.
	set["issuer"] = i.URL
	r.want(204, "PUT", "/api/oidc", set)
	viewer.want(401, "GET", "/api/session", nil)
	r.want(200, "GET", "/api/session", nil)
}

func TestPasswordSignInOff(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	r := start(t, dir)
	r.enter(dir)
	visitor := func(r *running) *running {
		g := &running{t: t, base: r.base, http: &http.Client{}}
		g.http.Jar, _ = cookiejar.New(nil)
		return g
	}
	password := map[string]string{"username": "admin", "password": chosen}
	i := newIdentityService(t)
	come := func(group string) *running {
		t.Helper()
		i.claims = map[string]any{"email": "a@example.com", "groups": []string{group}}
		g := visitor(r)
		res, err := g.http.Get(r.base + "/api/oidc/start")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		g.want(200, "GET", "/api/session", nil)
		return g
	}
	set := map[string]any{"enabled": true, "label": "Office", "issuer": i.URL, "clientId": "app", "secret": "s3cret", "scopes": "openid", "claim": "groups", "admins": []string{"boss"}, "operators": []string{}, "viewers": []string{"staff"}, "passwordOff": true}
	save := func(who *running, code int, off bool) {
		t.Helper()
		set["passwordOff"] = off
		who.want(code, "PUT", "/api/oidc", set)
		set["secret"] = ""
	}
	// Not before an admin came in through exactly this service; a viewer proves nothing.
	save(r, 422, true)
	set["secret"] = "s3cret"
	save(r, 204, false)
	come("staff")
	save(r, 422, true)
	come("boss")
	set["admins"] = []string{"nobody"}
	save(r, 422, true)
	set["admins"] = []string{"boss"}
	other := visitor(r)
	other.want(200, "POST", "/api/session", password)
	save(r, 204, true)

	r.want(200, "GET", "/api/session", nil)
	other.want(401, "GET", "/api/session", nil)
	other.want(403, "POST", "/api/session", password)
	if w := other.want(200, "GET", "/api/sign-in", nil); w["password"] != false || w["oidc"] != "Office" {
		t.Error(w)
	}
	admin := come("boss")
	// While it is off, nothing that admins need to get in can change.
	set["claim"] = "roles"
	save(admin, 422, true)
	set["claim"] = "groups"
	// Without the service, the password is needed again.
	set["enabled"] = false
	save(admin, 204, true)
	visitor(r).want(200, "POST", "/api/session", password)
	set["enabled"] = true
	save(admin, 204, true)
	visitor(r).want(403, "POST", "/api/session", password)

	// The way back in when the service is gone.
	i.Close()
	r.stop()
	var out strings.Builder
	if err := ResetPassword(t.Context(), Options{DataDir: dir, Stderr: &out}); err != nil {
		t.Fatal(err)
	}
	r = start(t, dir)
	fresh := strings.Fields(out.String())[3]
	if s := visitor(r).want(200, "POST", "/api/session", map[string]string{"username": "admin", "password": fresh}); s["role"] != "superuser" {
		t.Error(s)
	}
}
