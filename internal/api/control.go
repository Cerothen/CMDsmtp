package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// Failover groups

func (s *Server) groups(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Groups(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows})
}

func (s *Server) saveGroup(w http.ResponseWriter, r *http.Request, u *User) error {
	var g store.Group
	if err := body(w, r, &g); err != nil {
		return err
	}
	g.ID = number(r, "id")
	var c checks
	c.name(&g.Name)
	c.that(between(g.SwitchAfter, 1, 20), "switchAfter", "out_of_range")
	c.that(slices.Contains([]string{"fallback", "same", "never"}, g.Uncertain), "uncertain", "not_usable")
	c.that(len(g.Providers) > 0, "providers", "required")
	c.that(len(g.Providers) <= 20, "providers", "too_many")
	known, err := s.Core.Providers(r.Context())
	if err != nil {
		return err
	}
	for i, id := range g.Providers {
		if !slices.ContainsFunc(known, func(p store.Provider) bool { return p.ID == id }) || slices.Contains(g.Providers[:i], id) {
			c.that(false, "providers", "not_usable")
			break
		}
	}
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Core.SaveGroup(r.Context(), &g); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "groups", "group."+action, text+" the failover group "+g.Name, g); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": g.ID})
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Groups(r.Context())
	g, err := find(rows, err, func(g *store.Group) bool { return g.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteGroup(r.Context(), g.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "groups", "group.deleted", "Deleted the failover group "+g.Name, nil); err != nil {
		return err
	}
	return done(w)
}

// Suppression list

func (s *Server) suppressions(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Suppressions(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows})
}

// addSuppressions takes one address or many, since such lists usually come from another service.
func (s *Server) addSuppressions(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Addresses []string `json:"addresses"`
		Reason    string   `json:"reason"`
		Days      int      `json:"days"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		in.Reason = "Added by " + u.Name
	}
	c.that(len(in.Reason) <= 500 && printable(in.Reason), "reason", "not_usable")
	c.that(between(in.Days, 0, 3650), "days", "out_of_range")
	c.that(len(in.Addresses) > 0, "addresses", "required")
	c.that(len(in.Addresses) <= 10_000, "addresses", "too_many")
	for i, a := range in.Addresses {
		a = strings.ToLower(strings.TrimSpace(a))
		whole := strings.HasPrefix(a, "@") && message.ValidAddress("x"+a)
		if !whole && (strings.HasPrefix(a, "@") || !message.ValidAddress(a)) {
			c.that(false, "addresses", "not_an_address")
			break
		}
		in.Addresses[i] = a
	}
	if err := c.err(); err != nil {
		return err
	}
	var until *int64
	if in.Days > 0 {
		t := time.Now().AddDate(0, 0, in.Days).UnixMilli()
		until = &t
	}
	if err := s.Core.Suppress(context.WithoutCancel(r.Context()), in.Reason, "manual", until, in.Addresses...); err != nil {
		return err
	}
	text := in.Addresses[0]
	if n := len(in.Addresses); n > 1 {
		text = fmt.Sprintf("%d addresses", n)
	}
	if err := s.saved(r, u, "suppressions", "suppression.created", "Put "+text+" on the suppression list", nil); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) deleteSuppression(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Suppressions(r.Context())
	x, err := find(rows, err, func(x *store.Suppression) bool { return x.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteSuppression(r.Context(), x.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "suppressions", "suppression.deleted", "Took "+x.Address+" off the suppression list", nil); err != nil {
		return err
	}
	return done(w)
}
