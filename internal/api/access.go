package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// What somebody may do. A route needs one of these.
const (
	mayView    = "view"    // dashboard, statistics, the list of mail without its content
	mayMail    = "mail"    // read content, send again, stop
	mayClients = "clients" // clients and the suppression list
	mayRules   = "rules"   // rules; also sees names of providers, groups and listeners
	mayAdmin   = "admin"   // everything else
	// Only for people, never for API tokens.
	isPerson = "person"
	mayOwn   = "own" // an admin who is a person: how others get in
	isSuper  = "superuser"
	// Only for API tokens.
	mayMetrics = "metrics"
)

var roles = map[string][]string{
	isSuper:    {mayView, mayMail, mayClients, mayRules, mayAdmin, isPerson, mayOwn, isSuper},
	"admin":    {mayView, mayMail, mayClients, mayRules, mayAdmin, isPerson, mayOwn},
	"operator": {mayView, mayMail, mayClients, mayRules, isPerson},
	"viewer":   {mayView, isPerson},
}

var tokenScopes = []string{mayView, mayMail, mayClients, mayRules, mayAdmin, mayMetrics}

func (u *User) may(what string) bool { return slices.Contains(u.can, what) }

var errForbidden = &Error{Status: http.StatusForbidden, Code: "not_allowed", Message: "You may not do this."}

// byToken checks "Authorization: Bearer ...".
func (s *Server) byToken(r *http.Request, token string) (*User, error) {
	ip := s.clientIP(r)
	if s.Limiter.Wait(ip) > 0 {
		return nil, &Error{Status: http.StatusTooManyRequests, Code: "too_many_attempts", Message: "Too many wrong tokens. Wait a little and try again."}
	}
	t, err := s.Core.APIToken(r.Context(), s.Box.HashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		s.Limiter.Failed(ip)
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	if t.ExpiresAt != nil && *t.ExpiresAt <= now || len(t.Networks) > 0 && !within(ip, t.Networks) {
		return nil, errSignIn
	}
	if t.LastUsedAt == nil || now-*t.LastUsedAt > 60_000 {
		if err := s.Core.UsedAPIToken(r.Context(), t.ID); err != nil {
			return nil, err
		}
	}
	return &User{Name: "token " + t.Name, can: t.Scopes}, nil
}

func within(ip string, networks []string) bool {
	a, err := netip.ParseAddr(ip)
	return err == nil && slices.ContainsFunc(networks, func(n string) bool {
		p, err := netip.ParsePrefix(n)
		return err == nil && p.Contains(a)
	})
}

// API tokens

func (s *Server) apiTokens(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.APITokens(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows})
}

func (s *Server) addAPIToken(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Name     string   `json:"name"`
		Scopes   []string `json:"scopes"`
		Networks []string `json:"networks"`
		Days     int      `json:"days"` // 0: for ever
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	c.name(&in.Name)
	c.that(len(in.Scopes) > 0, "scopes", "required")
	c.that(!slices.ContainsFunc(in.Scopes, func(x string) bool { return !slices.Contains(tokenScopes, x) }), "scopes", "not_usable")
	c.that(between(in.Days, 0, 3650), "days", "out_of_range")
	nets := c.networks("networks", in.Networks)
	if err := c.err(); err != nil {
		return err
	}
	token := "cmds_" + secret.NewToken()
	t := store.APIToken{Name: in.Name, Hash: s.Box.HashToken(token), Scopes: in.Scopes, Networks: nets, CreatedBy: u.Name}
	if in.Days > 0 {
		at := time.Now().AddDate(0, 0, in.Days).UnixMilli()
		t.ExpiresAt = &at
	}
	if err := s.Core.AddAPIToken(r.Context(), &t); err != nil {
		return err
	}
	s.record(r, u.Name, "token.created", "Made the API token "+t.Name, map[string]any{"scopes": t.Scopes, "networks": t.Networks, "days": in.Days})
	s.Changed("tokens")
	return reply(w, http.StatusOK, map[string]any{"id": t.ID, "token": token})
}

func (s *Server) deleteAPIToken(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.APITokens(r.Context())
	t, err := find(rows, err, func(t *store.APIToken) bool { return t.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteAPIToken(r.Context(), t.ID); err != nil {
		return err
	}
	s.record(r, u.Name, "token.deleted", "Deleted the API token "+t.Name, nil)
	s.Changed("tokens")
	return done(w)
}

// Sign-in through an identity service

const oidcKey = "oidc"

type oidcSettings struct {
	Enabled  bool   `json:"enabled"`
	Label    string `json:"label"`
	Issuer   string `json:"issuer"`
	ClientID string `json:"clientId"`
	Scopes   string `json:"scopes"`
	// Claim is where the groups are; a dot leads into an object.
	Claim string `json:"claim"`
	// Groups of each role. Somebody in several gets the highest role, and somebody in none doesn't get in.
	Admins    []string `json:"admins"`
	Operators []string `json:"operators"`
	Viewers   []string `json:"viewers"`
	// PasswordOff leaves the service as the only way in, once an admin came in through it.
	PasswordOff bool   `json:"passwordOff"`
	Secret      []byte `json:"secret,omitempty"` // sealed
}

// provenKey holds the connection through which an admin came in last. It tells whether the password can be spared.
const provenKey = "oidc.proven"

// connection stands for everything that decides whether an admin gets in.
func (o *oidcSettings) connection() string {
	b, _ := json.Marshal([]any{o.Issuer, o.ClientID, o.Scopes, o.Claim, o.Admins, o.Secret})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (s *Server) proven(ctx context.Context, o *oidcSettings) (bool, error) {
	var last string
	err := s.Core.Setting(ctx, provenKey, &last)
	return last == o.connection(), err
}

// AllowPassword turns the sign-in with the password on again, and says whether it was off.
func AllowPassword(ctx context.Context, core *store.DB) (bool, error) {
	var o oidcSettings
	if err := core.Setting(ctx, oidcKey, &o); err != nil || !o.PasswordOff {
		return false, err
	}
	o.PasswordOff = false
	return true, core.SetSetting(ctx, oidcKey, o)
}

func (s *Server) oidcSettings(ctx context.Context) (o oidcSettings, err error) {
	o = oidcSettings{Scopes: "openid profile email groups", Claim: "groups", Admins: []string{}, Operators: []string{}, Viewers: []string{}}
	err = s.Core.Setting(ctx, oidcKey, &o)
	return
}

func (s *Server) oidc(w http.ResponseWriter, r *http.Request, u *User) error {
	o, err := s.oidcSettings(r.Context())
	if err != nil {
		return err
	}
	proven, err := s.proven(r.Context(), &o)
	if err != nil {
		return err
	}
	set := len(o.Secret) > 0
	o.Secret = nil
	return reply(w, http.StatusOK, map[string]any{"settings": o, "secretSet": set, "proven": proven, "returnAddress": s.returnAddress(r)})
}

func (s *Server) saveOIDC(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		oidcSettings
		Secret secret.Text `json:"secret"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	old, err := s.oidcSettings(r.Context())
	if err != nil {
		return err
	}
	o := in.oidcSettings
	o.Label, o.Issuer, o.ClientID, o.Claim = strings.TrimSpace(o.Label), strings.TrimSpace(o.Issuer), strings.TrimSpace(o.ClientID), strings.TrimSpace(o.Claim)
	o.Scopes = strings.Join(strings.Fields(o.Scopes), " ")
	var c checks
	if o.Enabled {
		c.that(o.Label != "", "label", "required")
		c.that(serviceURL(o.Issuer), "issuer", "not_a_url")
		c.that(o.ClientID != "", "clientId", "required")
		c.that(slices.Contains(strings.Fields(o.Scopes), oidc.ScopeOpenID), "scopes", "needs_openid")
		c.that(o.Claim != "", "claim", "required")
		c.that(len(o.Admins)+len(o.Operators)+len(o.Viewers) > 0, "admins", "needs_a_group")
	}
	for path, v := range map[string]string{"label": o.Label, "issuer": o.Issuer, "clientId": o.ClientID, "claim": o.Claim, "scopes": o.Scopes} {
		c.that(len(v) <= 500 && printable(v), path, "not_usable")
	}
	// The secret goes only to the service it was entered for.
	if o.Secret = nil; in.Secret != "" {
		o.Secret = s.Box.Seal(in.Secret, "settings", oidcKey, "secret")
	} else if old.Issuer == o.Issuer && old.ClientID == o.ClientID {
		o.Secret = old.Secret
	} else {
		c.that(len(old.Secret) == 0, "secret", "enter_again")
	}
	if o.PasswordOff = o.PasswordOff && o.Enabled; o.PasswordOff {
		proven, err := s.proven(r.Context(), &o)
		if err != nil {
			return err
		}
		c.that(proven, "passwordOff", "try_first")
	}
	if err := c.err(); err != nil {
		return err
	}
	if o.Enabled {
		ctx, cancel := s.outside(r.Context())
		defer cancel()
		if _, err := oidc.NewProvider(ctx, o.Issuer); err != nil {
			s.Log.Warn("identity service not usable", "issuer", o.Issuer, "error", err)
			return invalid("issuer", "no_answer")
		}
	}
	if err := s.Core.SetSetting(r.Context(), oidcKey, o); err != nil {
		return err
	}
	// Whoever came in by the old rules has to come in again.
	if _, err := s.Core.W.ExecContext(r.Context(), "DELETE FROM sessions WHERE role <> '' AND hash <> ?", u.hash); err != nil {
		return err
	}
	if o.PasswordOff && !old.PasswordOff {
		// So do those who came in with the password.
		if _, err := s.Core.W.ExecContext(r.Context(), "DELETE FROM sessions WHERE role = '' AND hash <> ?", u.hash); err != nil {
			return err
		}
	}
	o.Secret = nil
	s.record(r, u.Name, "oidc.changed", "Changed the sign-in through an identity service", map[string]any{"settings": o, "newSecret": in.Secret != ""})
	s.Changed("oidc")
	return done(w)
}

// outside prepares a request to the identity service.
func (s *Server) outside(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	return oidc.ClientContext(ctx, &http.Client{Timeout: 20 * time.Second}), cancel
}

// signInWays tells the sign-in page what it can offer.
func (s *Server) signInWays(w http.ResponseWriter, r *http.Request) error {
	o, err := s.oidcSettings(r.Context())
	if err != nil {
		return err
	}
	label := ""
	if o.Enabled {
		label = o.Label
	}
	return reply(w, http.StatusOK, map[string]any{"oidc": label, "password": !o.PasswordOff})
}

func (s *Server) returnAddress(r *http.Request) string {
	scheme := "http"
	if s.https(r) {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: r.Host, Path: "/api/oidc/return"}).String()
}

// arrivals are people who are at the identity service right now.
type arrivals struct {
	sync.Mutex
	list map[string]arrival
}

type arrival struct {
	nonce, verifier, back string
	until                 time.Time
}

const arrivalCookie = "cmdsmtp_oidc"

func (s *Server) oidcConfig(ctx context.Context, back string) (*oidc.Provider, *oauth2.Config, oidcSettings, error) {
	o, err := s.oidcSettings(ctx)
	if err != nil {
		return nil, nil, o, err
	}
	if !o.Enabled {
		return nil, nil, o, errNotFound
	}
	p, err := oidc.NewProvider(ctx, o.Issuer)
	if err != nil {
		return nil, nil, o, err
	}
	var key secret.Text
	if len(o.Secret) > 0 {
		if key, err = s.Box.Open(o.Secret, "settings", oidcKey, "secret"); err != nil {
			return nil, nil, o, err
		}
	}
	return p, &oauth2.Config{ClientID: o.ClientID, ClientSecret: key.Reveal(), Endpoint: p.Endpoint(), RedirectURL: back, Scopes: strings.Fields(o.Scopes)}, o, nil
}

func (s *Server) startOIDC(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := s.outside(r.Context())
	defer cancel()
	a := arrival{nonce: secret.NewToken(), verifier: oauth2.GenerateVerifier(), back: s.returnAddress(r), until: time.Now().Add(10 * time.Minute)}
	_, c, _, err := s.oidcConfig(ctx, a.back)
	if err != nil {
		return s.turnAway(w, r, "no_answer", err)
	}
	state := secret.NewToken()
	s.arrivals.Lock()
	for k, x := range s.arrivals.list {
		if time.Now().After(x.until) || len(s.arrivals.list) >= 1000 {
			delete(s.arrivals.list, k)
		}
	}
	s.arrivals.list[state] = a
	s.arrivals.Unlock()
	http.SetCookie(w, &http.Cookie{Name: arrivalCookie, Value: state, Path: "/api/oidc/", MaxAge: 600, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.https(r)})
	http.Redirect(w, r, c.AuthCodeURL(state, oidc.Nonce(a.nonce), oauth2.S256ChallengeOption(a.verifier)), http.StatusFound)
	return nil
}

// turnAway sends the browser back to the sign-in page with a reason.
func (s *Server) turnAway(w http.ResponseWriter, r *http.Request, why string, err error) error {
	s.Log.Warn("sign-in through the identity service failed", "reason", why, "error", err)
	http.Redirect(w, r, "/?signin="+why, http.StatusFound)
	return nil
}

func (s *Server) finishOIDC(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	state := q.Get("state")
	s.arrivals.Lock()
	a, ok := s.arrivals.list[state]
	delete(s.arrivals.list, state)
	s.arrivals.Unlock()
	http.SetCookie(w, &http.Cookie{Name: arrivalCookie, Path: "/api/oidc/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.https(r)})
	// The cookie ties the answer to the browser that asked, so nobody can be signed in to somebody else's account.
	if c, err := r.Cookie(arrivalCookie); !ok || err != nil || c.Value != state || time.Now().After(a.until) {
		return s.turnAway(w, r, "stale", err)
	}
	if e := q.Get("error"); e != "" {
		return s.turnAway(w, r, "refused", errors.New(limit(e, 200)))
	}
	ctx, cancel := s.outside(r.Context())
	defer cancel()
	p, c, o, err := s.oidcConfig(ctx, a.back)
	if err != nil {
		return s.turnAway(w, r, "no_answer", err)
	}
	tok, err := c.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(a.verifier))
	if err != nil {
		var e *oauth2.RetrieveError // its text could hold what was sent
		if errors.As(err, &e) {
			err = errors.New("the service answered " + limit(e.ErrorCode, 100))
		}
		return s.turnAway(w, r, "refused", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: o.ClientID}).Verify(ctx, raw)
	if err != nil || id.Nonce != a.nonce {
		return s.turnAway(w, r, "refused", errors.Join(errors.New("the token doesn't fit"), err))
	}
	claims := map[string]any{}
	if err := id.Claims(&claims); err != nil {
		return s.turnAway(w, r, "refused", err)
	}
	if groupsIn(claims, o.Claim) == nil {
		// Some services tell the groups only when asked again.
		if info, err := p.UserInfo(ctx, c.TokenSource(ctx, tok)); err == nil && info.Subject == id.Subject {
			more := map[string]any{}
			if info.Claims(&more) == nil {
				for k, v := range more {
					if _, ok := claims[k]; !ok {
						claims[k] = v
					}
				}
			}
		}
	}
	name := id.Subject
	for _, k := range []string{"name", "preferred_username", "email"} {
		if v, _ := claims[k].(string); v != "" && printable(v) {
			name = limit(v, 100)
		}
	}
	if strings.EqualFold(name, s.Config.Superuser().Username) || strings.HasPrefix(name, "token ") {
		name += " (" + o.Label + ")"
	}
	role := o.role(groupsIn(claims, o.Claim))
	if role == "" {
		s.record(r, name, "session.refused", "Has no role in CMDsmtp", nil)
		return s.turnAway(w, r, "no_role", nil)
	}
	if err := s.startSession(w, r, name, role); err != nil {
		return err
	}
	if role == "admin" {
		if known, err := s.proven(ctx, &o); err != nil {
			return err
		} else if !known {
			if err := s.Core.SetSetting(ctx, provenKey, o.connection()); err != nil {
				return err
			}
			s.Changed("oidc")
		}
	}
	s.record(r, name, "session.start", "Signed in through "+o.Label+" as "+role, nil)
	http.Redirect(w, r, "/", http.StatusFound)
	return nil
}

func (o *oidcSettings) role(groups []string) string {
	for _, x := range []struct {
		role string
		of   []string
	}{{"admin", o.Admins}, {"operator", o.Operators}, {"viewer", o.Viewers}} {
		if slices.ContainsFunc(groups, func(g string) bool { return slices.Contains(x.of, g) }) {
			return x.role
		}
	}
	return ""
}

// groupsIn finds a list of texts, or a single one, such as realm_access.roles.
func groupsIn(claims map[string]any, path string) []string {
	v, ok := claims[path]
	if !ok {
		v = any(claims)
		for _, k := range strings.Split(path, ".") {
			m, _ := v.(map[string]any)
			v = m[k]
		}
	}
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		out := []string{}
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
