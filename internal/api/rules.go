package api

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/rules"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

func (s *Server) ruleRoutes(user func(string, string, userHandler)) {
	user(mayRules, "GET /api/routes", s.routes)
	user(mayRules, "POST /api/routes", s.saveRoute)
	user(mayRules, "PUT /api/routes/{id}", s.saveRoute)
	user(mayRules, "DELETE /api/routes/{id}", s.deleteRoute)
	user(mayRules, "PUT /api/routes-order", s.orderRules("routes", "Changed the order of the routing rules", s.Core.OrderRoutes))
	user(mayRules, "GET /api/transforms", s.transforms)
	user(mayRules, "POST /api/transforms", s.saveTransform)
	user(mayRules, "PUT /api/transforms/{id}", s.saveTransform)
	user(mayRules, "DELETE /api/transforms/{id}", s.deleteTransform)
	user(mayRules, "PUT /api/transforms-order", s.orderRules("transforms", "Changed the order of the transform rules", s.Core.OrderTransforms))
	user(mayRules, "POST /api/rule-test", s.testRules)
}

func (s *Server) routes(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Routes(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows})
}

func (s *Server) transforms(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Transforms(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows})
}

// rule checks conditions and actions the way the relay will use them.
func (c *checks) rule(conds *rules.Conditions, actions []rules.Action) {
	if conds.List == nil {
		conds.List = []rules.Condition{}
	}
	var p *rules.Problem
	if _, err := rules.Compile(0, "", *conds, actions); errors.As(err, &p) {
		c.that(false, p.Path, p.Code)
	}
}

func (s *Server) saveRoute(w http.ResponseWriter, r *http.Request, u *User) error {
	var x store.Route
	if err := body(w, r, &x); err != nil {
		return err
	}
	x.ID = number(r, "id")
	var c checks
	c.name(&x.Name)
	c.rule(&x.Conditions, nil)
	c.that(slices.Contains([]string{"default", "provider", "group", "capture"}, x.Destination), "destination", "not_usable")
	c.that(slices.Contains([]string{"fallback", "same", "never"}, x.Uncertain), "uncertain", "not_usable")
	if x.Destination != "provider" {
		x.ProviderID = nil
	}
	if x.Destination != "group" {
		x.GroupID = nil
	}
	c.that(x.Destination != "provider" || x.ProviderID != nil, "providerId", "required")
	c.that(x.Destination != "group" || x.GroupID != nil, "groupId", "required")
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Core.SaveRoute(r.Context(), &x); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "routes", "route."+action, text+" the routing rule "+x.Name, x); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": x.ID})
}

func (s *Server) saveTransform(w http.ResponseWriter, r *http.Request, u *User) error {
	var x store.Transform
	if err := body(w, r, &x); err != nil {
		return err
	}
	x.ID = number(r, "id")
	var c checks
	c.name(&x.Name)
	c.that(len(x.Actions) > 0, "actions", "required")
	c.rule(&x.Conditions, x.Actions)
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Core.SaveTransform(r.Context(), &x); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "transforms", "transform."+action, text+" the transform rule "+x.Name, x); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": x.ID})
}

func (s *Server) deleteRoute(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Routes(r.Context())
	x, err := find(rows, err, func(x *store.Route) bool { return x.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteRoute(r.Context(), x.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "routes", "route.deleted", "Deleted the routing rule "+x.Name, x); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) deleteTransform(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Transforms(r.Context())
	x, err := find(rows, err, func(x *store.Transform) bool { return x.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteTransform(r.Context(), x.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "transforms", "transform.deleted", "Deleted the transform rule "+x.Name, x); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) orderRules(kind, text string, order func(context.Context, []int64) error) userHandler {
	return func(w http.ResponseWriter, r *http.Request, u *User) error {
		var in struct {
			IDs []int64 `json:"ids"`
		}
		if err := body(w, r, &in); err != nil {
			return err
		}
		if err := order(r.Context(), in.IDs); err != nil {
			return err
		}
		if err := s.saved(r, u, kind, kind+".ordered", text, in); err != nil {
			return err
		}
		return done(w)
	}
}

type testResult struct {
	relay.Outcome
	Raw     string           `json:"raw"`
	Cut     bool             `json:"cut"`
	Changes []message.Change `json:"changes"`
	View    map[string]any   `json:"view"`
}

// testRules shows what would happen to a mail. It is neither stored nor sent.
func (s *Server) testRules(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		ListenerID int64    `json:"listenerId"`
		ClientID   int64    `json:"clientId"`
		IP         string   `json:"ip"`
		Auth       string   `json:"auth"`
		MailFrom   string   `json:"mailFrom"`
		To         []string `json:"to"`
		Raw        string   `json:"raw"`
		// MailID is a mail that was received before; it takes the place of Raw.
		MailID int64 `json:"mailId"`
	}
	if err := bigBody(w, r, &in, maxShown*2); err != nil {
		return err
	}
	var c checks
	if in.IP = strings.TrimSpace(in.IP); in.IP == "" {
		in.IP = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(in.IP)
	c.that(err == nil, "ip", "not_an_address")
	c.that(slices.Contains([]string{"address", "password", "certificate"}, in.Auth), "auth", "not_usable")
	in.MailFrom = strings.TrimSpace(in.MailFrom)
	c.that(in.MailFrom == "" || message.ValidAddress(in.MailFrom), "mailFrom", "not_an_address")
	c.that(len(in.To) > 0, "to", "required")
	c.that(len(in.To) <= 100, "to", "too_many")
	for i := range in.To {
		if in.To[i] = strings.TrimSpace(in.To[i]); !message.ValidAddress(in.To[i]) {
			c.that(false, "to", "not_an_address")
			break
		}
	}
	c.that(in.MailID != 0 || strings.TrimSpace(in.Raw) != "", "raw", "required")
	c.that(len(in.Raw) <= maxShown, "raw", "too_long")
	if err := c.err(); err != nil {
		return err
	}
	original := message.Normalize([]byte(in.Raw))
	if in.MailID != 0 {
		if !u.may(mayMail) {
			return errForbidden
		}
		if original, _, err = s.readMailID(r, u, in.MailID, "Tested the rules with"); err != nil {
			return err
		}
	}
	list, err := s.Relay.Try(relay.Sample{Listener: in.ListenerID, Client: in.ClientID, IP: ip.Unmap(), Auth: in.Auth, MailFrom: in.MailFrom, To: in.To, Original: original})
	if err != nil {
		return err
	}
	out := make([]testResult, len(list))
	for i, o := range list {
		out[i] = testResult{Outcome: o, Changes: changes(original, o.Bytes), View: readable(o.Bytes)}
		out[i].Raw, out[i].Cut = shown(o.Bytes)
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out, "before": readable(original)})
}
