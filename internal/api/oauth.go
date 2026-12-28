package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// signInPage is the page of the interface to which a service sends people back.
const signInPage = "/oauth/callback"

// returnAddress allows this page itself, or this port on the person's own computer. From there the person
// copies the address by hand, since services take no plain HTTP or private names.
func returnAddress(back, origin string) bool {
	u, err := url.Parse(back)
	if err != nil || u.Path != signInPage || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return false
	}
	return u.Scheme == "https" && u.Scheme+"://"+u.Host == origin || u.Scheme == "http" && u.Hostname() == "localhost"
}

func (s *Server) connectProvider(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Back string `json:"back"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	if !returnAddress(in.Back, r.Header.Get("Origin")) {
		return invalid("back", "not_usable")
	}
	rows, err := s.Core.Providers(r.Context())
	p, err := find(rows, err, func(p *store.Provider) bool { return p.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if p.Auth != "oauth" {
		return invalid("auth", "not_usable")
	}
	to, err := s.Relay.SignIn(r.Context(), *p, u.Name, in.Back)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"url": to})
}

func (s *Server) finishSignIn(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Address string `json:"address"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	// The code works once, so what it brings is saved even if the person closes the page.
	p, account, err := s.Relay.FinishSignIn(context.WithoutCancel(r.Context()), u.Name, in.Address)
	var no *relay.Refused
	switch {
	case errors.As(err, &no):
		return reply(w, http.StatusOK, map[string]any{"ok": false, "text": no.Text})
	case errors.Is(err, relay.ErrAddress):
		return &Error{Status: http.StatusUnprocessableEntity, Code: "sign_in_address", Message: "This address holds no answer of a sign-in."}
	case errors.Is(err, relay.ErrStale), errors.Is(err, store.ErrChanged):
		return &Error{Status: http.StatusConflict, Code: "sign_in_stale", Message: "This sign-in is too old. Start it again."}
	case errors.Is(err, relay.ErrNoRefresh):
		return &Error{Status: http.StatusConflict, Code: "sign_in_no_refresh", Message: "The service gave no lasting permission."}
	case errors.Is(err, relay.ErrNoMailScope):
		return &Error{Status: http.StatusConflict, Code: "sign_in_no_scope", Message: "The permission to send mail is missing."}
	case err != nil:
		return err
	}
	s.record(r, u.Name, "provider.connected", "Connected the provider "+p.Name+" as "+account, nil)
	s.Changed("providers")
	return reply(w, http.StatusOK, map[string]any{"ok": true, "text": account, "name": p.Name})
}

// Alerts

func (s *Server) alert(w http.ResponseWriter, r *http.Request, u *User) error {
	a, err := s.Relay.Alert(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"kind": a.Kind, "urlSet": len(a.URL) > 0})
}

func (s *Server) saveAlert(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Kind string      `json:"kind"`
		URL  secret.Text `json:"url"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	in.URL = secret.Text(strings.TrimSpace(in.URL.Reveal()))
	old, err := s.Relay.Alert(r.Context())
	if err != nil {
		return err
	}
	var c checks
	c.that(in.Kind == "" || slices.Contains(relay.AlertKinds, in.Kind), "kind", "not_usable")
	if in.Kind != "" {
		c.that(in.URL != "" || len(old.URL) > 0 && old.Kind == in.Kind, "url", "required")
	}
	if in.URL != "" {
		a, err := url.Parse(in.URL.Reveal())
		c.that(err == nil && (a.Scheme == "https" || a.Scheme == "http") && a.Hostname() != "", "url", "not_a_url")
	}
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Relay.SaveAlert(r.Context(), in.Kind, in.URL); err != nil {
		return err
	}
	s.record(r, u.Name, "alert.changed", "Changed where alerts go", map[string]any{"kind": in.Kind, "newAddress": in.URL != ""})
	s.Changed("alert")
	return done(w)
}

func (s *Server) testAlert(w http.ResponseWriter, r *http.Request, u *User) error {
	if err := s.Relay.SendAlert(r.Context(), "CMDsmtp: test alert", "Alerts arrive here when a provider stops sending."); err != nil {
		return reply(w, http.StatusOK, map[string]any{"ok": false, "text": err.Error()})
	}
	return reply(w, http.StatusOK, map[string]any{"ok": true, "text": ""})
}
