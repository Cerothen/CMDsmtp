package api

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

type channelRow struct {
	store.Channel
	SecretSet bool `json:"secretSet"`
}

func (s *Server) channels(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Channels(r.Context())
	if err != nil {
		return err
	}
	out := make([]channelRow, len(rows))
	for i, c := range rows {
		out[i] = channelRow{c, len(c.Secret) > 0}
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out})
}

var (
	botToken = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{10,100}$`)
	chatName = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z0-9_]{3,64})$`)
)

func (s *Server) saveChannel(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		store.Channel
		Key secret.Text `json:"key"` // empty: the stored one stays
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	x := in.Channel
	x.ID = number(r, "id")
	key := secret.Text(strings.TrimSpace(in.Key.Reveal()))
	var c checks
	c.name(&x.Name)
	c.that(slices.Contains(relay.ChannelKinds, x.Kind), "kind", "not_usable")
	if x.Events == nil {
		x.Events = []string{}
	}
	c.that(!slices.ContainsFunc(x.Events, func(e string) bool { return !slices.Contains(relay.Events, e) }), "events", "not_usable")
	x.Target, x.Sender = strings.TrimSpace(x.Target), strings.TrimSpace(x.Sender)
	switch x.Kind {
	case "email":
		c.that(message.ValidAddress(x.Target), "target", "not_an_address")
		c.that(message.ValidAddress(x.Sender), "sender", "not_an_address")
		key = ""
	case "telegram":
		c.that(chatName.MatchString(x.Target), "target", "not_a_chat")
		c.that(key == "" || botToken.MatchString(key.Reveal()), "key", "not_a_token")
		x.Sender = ""
	default:
		x.Target, x.Sender = "", ""
		if key != "" {
			a, err := url.Parse(key.Reveal())
			c.that(err == nil && (a.Scheme == "https" || a.Scheme == "http") && a.Hostname() != "", "key", "not_a_url")
		}
	}
	kept := false
	if x.ID != 0 {
		rows, err := s.Core.Channels(r.Context())
		old, err := find(rows, err, func(o *store.Channel) bool { return o.ID == x.ID })
		if err != nil {
			return err
		}
		kept = old.Kind == x.Kind && len(old.Secret) > 0
	}
	c.that(x.Kind == "email" || key != "" || kept, "key", "required")
	if err := c.err(); err != nil {
		return err
	}
	var seal func(int64) []byte
	if key != "" {
		seal = func(id int64) []byte { return s.Relay.ChannelSecret(key, id) }
	} else if x.Kind == "email" {
		seal = func(int64) []byte { return nil }
	}
	if err := s.Core.SaveChannel(r.Context(), &x, seal); err != nil {
		return err
	}
	action, text := verb(r)
	s.record(r, u.Name, "channel."+action, text+" the notification channel "+x.Name, map[string]any{"channel": x, "newKey": key != ""})
	s.Changed("channels")
	return reply(w, http.StatusOK, map[string]any{"id": x.ID})
}

func (s *Server) channel(r *http.Request) (*store.Channel, error) {
	rows, err := s.Core.Channels(r.Context())
	return find(rows, err, func(c *store.Channel) bool { return c.ID == number(r, "id") })
}

func (s *Server) deleteChannel(w http.ResponseWriter, r *http.Request, u *User) error {
	c, err := s.channel(r)
	if err != nil {
		return err
	}
	if err := s.Core.DeleteChannel(r.Context(), c.ID); err != nil {
		return err
	}
	s.record(r, u.Name, "channel.deleted", "Deleted the notification channel "+c.Name, nil)
	s.Changed("channels")
	return done(w)
}

func (s *Server) testChannel(w http.ResponseWriter, r *http.Request, u *User) error {
	c, err := s.channel(r)
	if err != nil {
		return err
	}
	if err := s.Relay.SendNotice(r.Context(), c, "test", "test", "Notifications arrive here."); err != nil {
		return reply(w, http.StatusOK, map[string]any{"ok": false, "text": err.Error()})
	}
	return reply(w, http.StatusOK, map[string]any{"ok": true, "text": ""})
}
