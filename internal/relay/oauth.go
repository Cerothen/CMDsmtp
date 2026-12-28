package relay

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

const (
	// An access token is renewed when it is good for less than this.
	renewEarly = 5 * time.Minute
	// Tokens are renewed at least this often, so that they don't expire unused and a withdrawn consent is
	// noticed before mail waits for it.
	renewDaily = 24 * time.Hour
	signInTime = 15 * time.Minute
)

var (
	ErrNotConnected = errors.New("nobody has signed in yet")
	ErrStale        = errors.New("this sign-in is too old or belongs to somebody else")
	ErrAddress      = errors.New("the address holds no answer of a sign-in")
	ErrNoRefresh    = errors.New("the service gave no lasting permission")
	ErrNoMailScope  = errors.New("the permission to send mail was not given")
)

type service struct{ auth, token, userScope, appScope, mailScope string }

// serviceOf is the one place that knows the addresses and permissions of each service.
func serviceOf(p *store.Provider) service {
	switch p.Kind {
	case "google":
		return service{"https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://mail.google.com/ openid email", "", "https://mail.google.com/"}
	case "microsoft":
		tenant := p.Tenant
		if tenant == "" {
			tenant = "organizations"
		}
		base := "https://login.microsoftonline.com/" + url.PathEscape(tenant) + "/oauth2/v2.0/"
		return service{base + "authorize", base + "token", "https://outlook.office.com/SMTP.Send offline_access openid email", "https://outlook.office365.com/.default", ""}
	}
	return service{p.AuthURL, p.TokenURL, p.Scope, p.Scope, ""}
}

// tokens gets access tokens. Each provider has a lock: a refresh token that is used twice at once can be withdrawn.
type tokens struct {
	r       *Relay
	mu      sync.Mutex
	locks   map[int64]*sync.Mutex
	signIns map[string]signIn
	http    *http.Client
}

type signIn struct {
	provider       store.Provider
	user           string
	verifier, back string
	until          time.Time
}

func newTokens(r *Relay) *tokens {
	return &tokens{r: r, locks: map[int64]*sync.Mutex{}, signIns: map[string]signIn{}, http: &http.Client{
		Timeout: 30 * time.Second,
		// The request holds secrets, which must not go anywhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (t *tokens) lock(id int64) *sync.Mutex {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.locks[id] == nil {
		t.locks[id] = &sync.Mutex{}
	}
	return t.locks[id]
}

func (t *tokens) secret(p *store.Provider) (string, error) {
	if len(p.SecretSealed) == 0 {
		return "", nil
	}
	s, err := t.r.Box.Open(p.SecretSealed, "providers", fmt.Sprint(p.ID), "secret")
	return s.Reveal(), err
}

func (t *tokens) config(p *store.Provider, back string) (*oauth2.Config, error) {
	key, err := t.secret(p)
	s := serviceOf(p)
	return &oauth2.Config{ClientID: p.ClientID, ClientSecret: key, RedirectURL: back, Scopes: strings.Fields(s.userScope),
		Endpoint: oauth2.Endpoint{AuthURL: s.auth, TokenURL: s.token, AuthStyle: oauth2.AuthStyleInParams}}, err
}

func (t *tokens) seal(p *store.Provider, v, column string) []byte {
	return t.r.Box.Seal(secret.Text(v), "oauth_tokens", fmt.Sprint(p.ID), column)
}

// access returns a token that is good for a while. renew asks for a new one in any case.
func (t *tokens) access(ctx context.Context, p *store.Provider, renew bool) (string, error) {
	l := t.lock(p.ID)
	l.Lock()
	defer l.Unlock()
	old, err := t.r.Core.Token(ctx, p.ID)
	if err != nil {
		return "", &problem{"connect", err}
	}
	if old == nil {
		if p.Auth == "oauth" {
			return "", &problem{"auth", ErrNotConnected}
		}
		old = &store.Token{}
	}
	row := func(column string, sealed []byte) (string, error) {
		s, err := t.r.Box.Open(sealed, "oauth_tokens", fmt.Sprint(p.ID), column)
		if err != nil {
			return "", &problem{"auth", err}
		}
		return s.Reveal(), nil
	}
	if !renew && old.AccessSealed != nil && time.Until(time.UnixMilli(old.ExpiresAt)) > renewEarly {
		return row("access", old.AccessSealed)
	}
	refresh := ""
	if p.Auth == "oauth" {
		if refresh, err = row("refresh", old.RefreshSealed); err != nil {
			return "", err
		}
	}
	// A new refresh token must be saved even if the mail that asked for it is given up meanwhile.
	keep := context.WithoutCancel(ctx)
	tok, err := t.fetch(keep, p, refresh)
	if err != nil {
		if why := (*problem)(nil); errors.As(err, &why) && why.step == "auth" {
			old.Error = why.Error()
			if e := t.r.Core.SaveToken(keep, p, *old); e != nil && !errors.Is(e, store.ErrChanged) {
				t.r.Log.Error("token not saved", "provider", p.Name, "error", e)
			}
		}
		return "", err
	}
	next := store.Token{Account: old.Account, RefreshSealed: old.RefreshSealed}
	if tok.RefreshToken != "" && tok.RefreshToken != refresh {
		next.RefreshSealed = t.seal(p, tok.RefreshToken, "refresh")
	}
	if err := t.save(keep, p, next, tok); err != nil {
		return "", &problem{"connect", err}
	}
	return tok.AccessToken, nil
}

func (t *tokens) save(ctx context.Context, p *store.Provider, next store.Token, tok *oauth2.Token) error {
	expires := tok.Expiry
	if expires.IsZero() {
		expires = time.Now().Add(time.Hour)
	}
	next.AccessSealed, next.ExpiresAt, next.RenewedAt = t.seal(p, tok.AccessToken, "access"), expires.UnixMilli(), time.Now().UnixMilli()
	return t.r.Core.SaveToken(ctx, p, next)
}

func (t *tokens) fetch(ctx context.Context, p *store.Provider, refresh string) (*oauth2.Token, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, t.http)
	c, err := t.config(p, "")
	if err != nil {
		return nil, &problem{"auth", err}
	}
	var tok *oauth2.Token
	if p.Auth == "oauth_app" {
		app := clientcredentials.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, TokenURL: c.Endpoint.TokenURL, Scopes: strings.Fields(serviceOf(p).appScope), AuthStyle: oauth2.AuthStyleInParams}
		tok, err = app.Token(ctx)
	} else {
		tok, err = c.TokenSource(ctx, &oauth2.Token{RefreshToken: refresh}).Token()
	}
	return tok, refused(err)
}

// refused tells a sign-in that somebody has to repair from a service that is only down for a moment.
func refused(err error) error {
	if err == nil {
		return nil
	}
	var e *oauth2.RetrieveError
	if !errors.As(err, &e) {
		return &problem{"connect", err}
	}
	status := e.Response.StatusCode
	text := e.ErrorDescription
	if text == "" {
		text = e.ErrorCode
	}
	if text == "" {
		text = e.Response.Status // the body may hold anything, so it is not shown
	}
	text, _, _ = strings.Cut(text, "\n")
	step := "auth"
	if status >= 500 || status == http.StatusTooManyRequests || e.ErrorCode == "temporarily_unavailable" {
		step = "connect"
	}
	return &problem{step, errors.New(clip(strings.TrimSpace(text)))}
}

// SignIn returns the address where a person allows CMDsmtp to send. The service then sends them to back.
func (r *Relay) SignIn(ctx context.Context, p store.Provider, user, back string) (string, error) {
	c, err := r.tokens.config(&p, back)
	if err != nil {
		return "", err
	}
	state, verifier := secret.NewToken(), oauth2.GenerateVerifier()
	r.tokens.mu.Lock()
	for k, s := range r.tokens.signIns {
		if time.Now().After(s.until) || s.provider.ID == p.ID {
			delete(r.tokens.signIns, k)
		}
	}
	r.tokens.signIns[state] = signIn{p, user, verifier, back, time.Now().Add(signInTime)}
	r.tokens.mu.Unlock()
	// Google gives a refresh token only for a new consent, and only for offline access. Others ignore what they don't know.
	options := []oauth2.AuthCodeOption{oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"), oauth2.S256ChallengeOption(verifier)}
	if p.Username != "" && strings.Contains(p.Username, "@") {
		options = append(options, oauth2.SetAuthURLParam("login_hint", p.Username))
	}
	return c.AuthCodeURL(state, options...), nil
}

// Refused is the answer of a service that didn't let somebody in.
type Refused struct{ Text string }

func (e *Refused) Error() string { return e.Text }

// FinishSignIn takes the address to which the service sent the person, and stores the tokens.
func (r *Relay) FinishSignIn(ctx context.Context, user, address string) (*store.Provider, string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Query().Get("state") == "" {
		return nil, "", ErrAddress
	}
	q := u.Query()
	r.tokens.mu.Lock()
	s, ok := r.tokens.signIns[q.Get("state")]
	if ok && s.user == user {
		delete(r.tokens.signIns, q.Get("state")) // it works once
	}
	r.tokens.mu.Unlock()
	if !ok || s.user != user || time.Now().After(s.until) {
		return nil, "", ErrStale
	}
	p := &s.provider
	if q.Get("error") != "" {
		text := q.Get("error_description")
		if text == "" {
			text = q.Get("error")
		}
		return nil, "", &Refused{clip(text)}
	}
	if q.Get("code") == "" {
		return nil, "", ErrAddress
	}
	c, err := r.tokens.config(p, s.back)
	if err != nil {
		return nil, "", err
	}
	tok, err := c.Exchange(context.WithValue(ctx, oauth2.HTTPClient, r.tokens.http), q.Get("code"), oauth2.VerifierOption(s.verifier))
	if err != nil {
		return nil, "", &Refused{refused(err).(*problem).err.Error()}
	}
	if tok.RefreshToken == "" {
		return nil, "", ErrNoRefresh
	}
	// Google lets people untick single permissions.
	if need, got := serviceOf(p).mailScope, tok.Extra("scope"); need != "" && got != nil && !strings.Contains(" "+fmt.Sprint(got)+" ", " "+need+" ") {
		return nil, "", ErrNoMailScope
	}
	account := accountOf(tok)
	l := r.tokens.lock(p.ID)
	l.Lock()
	err = r.tokens.save(ctx, p, store.Token{Account: account, RefreshSealed: r.tokens.seal(p, tok.RefreshToken, "refresh")}, tok)
	l.Unlock()
	if err != nil {
		return nil, "", err
	}
	// With Microsoft, the user name may be a shared mailbox that the account may use.
	if account != "" && account != p.Username && (p.Username == "" || p.Kind == "google") {
		if err := r.Core.SetProviderUser(ctx, p.ID, account); err != nil {
			return nil, "", err
		}
	}
	err = r.Reload(ctx)
	r.Works(*p)
	return p, account, err
}

// accountOf reads the address from the ID token. It came straight from the service over TLS, so its signature adds nothing.
func accountOf(tok *oauth2.Token) string {
	raw, _ := tok.Extra("id_token").(string)
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Email string `json:"email"`
		Name  string `json:"preferred_username"`
	}
	if err != nil || json.Unmarshal(b, &claims) != nil {
		return ""
	}
	for _, s := range []string{claims.Email, claims.Name} {
		if strings.Contains(s, "@") {
			return clip(s)
		}
	}
	return ""
}

// renewOld keeps the tokens of all providers fresh.
func (r *Relay) renewOld(ctx context.Context) {
	for _, p := range r.state.Load().providers {
		if !p.Enabled || p.Auth != "oauth" || ctx.Err() != nil {
			continue
		}
		t, err := r.Core.Token(ctx, p.ID)
		if err != nil || t == nil || time.Since(time.UnixMilli(t.RenewedAt)) < renewDaily {
			continue
		}
		if _, err := r.tokens.access(ctx, &p, true); err != nil {
			var why *problem
			if errors.As(err, &why) && why.step == "auth" {
				r.queue.pause(&p, why)
			}
		} else if _, auth := r.ProviderProblem(p.ID); auth {
			r.Works(p)
		}
	}
}

// xoauth2 is the way in with an access token that Google and Microsoft share.
type xoauth2 struct{ user, token string }

func (a *xoauth2) Start() (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + a.user + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

// Next: a refusal comes as a question first, and an empty answer brings the real error.
func (a *xoauth2) Next([]byte) ([]byte, error) { return []byte{}, nil }
