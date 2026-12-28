package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

var selectorName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,61}[a-z0-9])?$`)

// dkimRow has the DNS record that belongs to the key.
type dkimRow struct {
	store.DKIMKey
	Record string `json:"record"`
	Text   string `json:"text"`
}

func (s *Server) dkimKeys(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.DKIMKeys(r.Context())
	if err != nil {
		return err
	}
	out := make([]dkimRow, len(rows))
	for i, k := range rows {
		out[i].DKIMKey = k
		out[i].Record, out[i].Text = relay.DKIMRecord(k)
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out})
}

func (s *Server) dkimKey(r *http.Request) (*store.DKIMKey, error) {
	rows, err := s.Core.DKIMKeys(r.Context())
	return find(rows, err, func(k *store.DKIMKey) bool { return k.ID == number(r, "id") })
}

func (s *Server) saveDKIMKey(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Name     string      `json:"name"`
		Selector string      `json:"selector"`
		Enabled  bool        `json:"enabled"`
		KeyPEM   secret.Text `json:"keyPem"` // empty: a new one for a new domain, otherwise the stored one stays
		Version  int64       `json:"version"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	row := store.DKIMKey{ID: number(r, "id"), Domain: strings.ToLower(strings.TrimSpace(in.Name)), Selector: strings.ToLower(strings.TrimSpace(in.Selector)), Enabled: in.Enabled, Version: in.Version}
	var c checks
	c.that(len(row.Domain) <= 253 && hostName.MatchString(row.Domain) && strings.Contains(row.Domain, "."), "name", "not_a_domain")
	c.that(selectorName.MatchString(row.Selector), "selector", "not_a_selector")
	key := secret.Text(strings.TrimSpace(in.KeyPEM.Reveal()))
	if key != "" {
		k, err := relay.ParseDKIMKey(key)
		if c.that(err == nil, "keyPem", "not_an_rsa_key"); err == nil {
			if row.Public, err = relay.DKIMPublic(k); err != nil {
				return err
			}
		}
	}
	if err := c.err(); err != nil {
		return err
	}
	var seal func(id int64) []byte
	if row.ID != 0 && key == "" {
		old, err := s.dkimKey(r)
		if err != nil {
			return err
		}
		row.Public = old.Public
	} else {
		if key == "" {
			var err error
			if key, err = relay.NewDKIMKey(); err != nil {
				return err
			}
			k, err := relay.ParseDKIMKey(key)
			if err != nil {
				return err
			}
			if row.Public, err = relay.DKIMPublic(k); err != nil {
				return err
			}
		}
		seal = func(id int64) []byte { return s.Box.Seal(key, "dkim_keys", fmt.Sprint(id), "key") }
	}
	if err := s.Core.SaveDKIMKey(r.Context(), &row, seal); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "dkim", "dkim."+action, text+" the DKIM key of "+row.Domain, map[string]any{"key": row, "newKey": seal != nil}); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": row.ID})
}

func (s *Server) deleteDKIMKey(w http.ResponseWriter, r *http.Request, u *User) error {
	k, err := s.dkimKey(r)
	if err != nil {
		return err
	}
	if err := s.Core.DeleteDKIMKey(r.Context(), k.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "dkim", "dkim.deleted", "Deleted the DKIM key of "+k.Domain, nil); err != nil {
		return err
	}
	return done(w)
}

// checkDKIMKey says whether the DNS has the right record: ok, missing, different or no_answer.
func (s *Server) checkDKIMKey(w http.ResponseWriter, r *http.Request, u *User) error {
	k, err := s.dkimKey(r)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	name, _ := relay.DKIMRecord(*k)
	list, err := net.DefaultResolver.LookupTXT(ctx, name+".")
	var e *net.DNSError
	if err != nil && !(errors.As(err, &e) && e.IsNotFound) {
		return reply(w, http.StatusOK, map[string]string{"result": "no_answer"})
	}
	return reply(w, http.StatusOK, map[string]string{"result": recordFits(list, k.Public)})
}

// recordFits compares what the DNS has with the public key.
func recordFits(list []string, public string) string {
	result := "missing"
	for _, text := range list {
		result = "different"
		for part := range strings.SplitSeq(text, ";") {
			if p, v, ok := strings.Cut(part, "="); ok && strings.TrimSpace(p) == "p" && strings.Join(strings.Fields(v), "") == public {
				return "ok"
			}
		}
	}
	return result
}
