package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

func (s *Server) relayRoutes(user func(string, userHandler)) {
	user("GET /api/listeners", s.listeners)
	user("POST /api/listeners", s.saveListener)
	user("PUT /api/listeners/{id}", s.saveListener)
	user("DELETE /api/listeners/{id}", s.deleteListener)
	user("GET /api/certificates", s.certificates)
	user("POST /api/certificates", s.saveCertificate)
	user("PUT /api/certificates/{id}", s.saveCertificate)
	user("DELETE /api/certificates/{id}", s.deleteCertificate)
	user("GET /api/providers", s.providers)
	user("POST /api/providers", s.saveProvider)
	user("PUT /api/providers/{id}", s.saveProvider)
	user("DELETE /api/providers/{id}", s.deleteProvider)
	user("POST /api/provider-test", s.testProvider)
	user("POST /api/providers/{id}/test-mail", s.testMail)
	user("GET /api/clients", s.clients)
	user("POST /api/clients", s.saveClient)
	user("PUT /api/clients/{id}", s.saveClient)
	user("DELETE /api/clients/{id}", s.deleteClient)
	user("PUT /api/clients/{id}/state", s.decideClient)
	user("POST /api/clients/{id}/passwords", s.addClientPassword)
	user("DELETE /api/clients/{id}/passwords/{password}", s.deleteClientPassword)
	user("GET /api/mail", s.mail)
	user("GET /api/mail/{id}", s.mailDetail)
	user("POST /api/mail/{id}/retry", s.retryMail)
	user("POST /api/mail/{id}/stop", s.stopMail)
	user("GET /api/settings", s.settings)
	user("PUT /api/settings", s.saveSettings)
}

func number(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.PathValue(name), 10, 64)
	return n
}

// checks collects everything that is wrong with a request, so that the form can show it at once.
type checks []Field

func (c *checks) that(ok bool, path, code string) {
	if !ok {
		*c = append(*c, Field{path, code})
	}
}

// name cleans up a name in place and checks it.
func (c *checks) name(s *string) {
	*s = strings.TrimSpace(*s)
	c.that(*s != "", "name", "required")
	c.that(len(*s) <= 100 && printable(*s), "name", "not_usable")
}

func (c checks) err() error {
	if len(c) == 0 {
		return nil
	}
	e := invalid("", "")
	e.Fields = c
	return e
}

func printable(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

func between(n, low, high int) bool { return n >= low && n <= high }

// find gets the stored row that a request is about, for the audit log and for values that stay as they are.
func find[T any](rows []T, err error, match func(*T) bool) (*T, error) {
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(rows, func(v T) bool { return match(&v) }); i >= 0 {
		return &rows[i], nil
	}
	return nil, store.ErrNotFound
}

// saved puts a change into effect and notes it.
func (s *Server) saved(r *http.Request, u *User, kind, action, summary string, detail any) error {
	s.record(r, u.Name, action, summary, detail)
	s.Changed(kind)
	return s.Relay.Reload(context.WithoutCancel(r.Context()))
}

func verb(r *http.Request) (action, text string) {
	if r.Method == http.MethodPost {
		return "created", "Created"
	}
	return "changed", "Changed"
}

// Listeners

type listenerRow struct {
	store.Listener
	Problem string `json:"problem"`
}

func (s *Server) listeners(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Listeners(r.Context())
	if err != nil {
		return err
	}
	out := make([]listenerRow, len(rows))
	for i, l := range rows {
		out[i] = listenerRow{l, s.Relay.ListenerProblem(l.ID)}
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out})
}

func (s *Server) saveListener(w http.ResponseWriter, r *http.Request, u *User) error {
	var l store.Listener
	if err := body(w, r, &l); err != nil {
		return err
	}
	l.ID = number(r, "id")
	var c checks
	c.name(&l.Name)
	l.Bind = strings.TrimSpace(l.Bind)
	if !strings.Contains(l.Bind, ":") {
		l.Bind = ":" + l.Bind // only a port: all addresses
	}
	c.that(config.CheckBind(l.Bind) == nil, "bind", "not_an_address")
	c.that(slices.Contains([]string{"none", "starttls", "starttls_required", "implicit"}, l.TLSMode), "tlsMode", "not_usable")
	c.that(slices.Contains([]string{"none", "optional", "required"}, l.AuthMode), "authMode", "not_usable")
	c.that(slices.Contains([]string{"refuse", "hold"}, l.UnknownClients), "unknownClients", "not_usable")
	c.that(between(l.MaxSizeMB, 1, 200), "maxSizeMb", "out_of_range")
	c.that(between(l.MaxRecipients, 1, 1000), "maxRecipients", "out_of_range")
	c.that(between(l.MaxConnections, 1, 1000), "maxConnections", "out_of_range")
	c.that(between(l.TimeoutSeconds, 10, 3600), "timeoutSeconds", "out_of_range")
	if l.TLSMode == "none" {
		l.CertificateID = nil
	}
	if l.CertificateID != nil {
		rows, err := s.Core.Certificates(r.Context())
		if _, err := find(rows, err, func(x *store.Certificate) bool { return x.ID == *l.CertificateID }); errors.Is(err, store.ErrNotFound) {
			c.that(false, "certificateId", "not_found")
		} else if err != nil {
			return err
		}
	}
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Core.SaveListener(r.Context(), &l); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "listeners", "listener."+action, text+" the listener "+l.Name, l); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": l.ID, "problem": s.Relay.ListenerProblem(l.ID)})
}

func (s *Server) deleteListener(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Listeners(r.Context())
	l, err := find(rows, err, func(l *store.Listener) bool { return l.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteListener(r.Context(), l.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "listeners", "listener.deleted", "Deleted the listener "+l.Name, nil); err != nil {
		return err
	}
	return done(w)
}

// Certificates

type certificateRow struct {
	store.Certificate
	Subject   string   `json:"subject"`
	Names     []string `json:"names"`
	ExpiresAt int64    `json:"expiresAt"`
}

func (s *Server) certificates(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Certificates(r.Context())
	if err != nil {
		return err
	}
	out := make([]certificateRow, len(rows))
	for i, c := range rows {
		out[i] = certificateRow{Certificate: c, Names: []string{}}
		if x := leaf(c.CertPEM); x != nil {
			out[i].Subject, out[i].Names, out[i].ExpiresAt = x.Subject.CommonName, append(out[i].Names, x.DNSNames...), x.NotAfter.UnixMilli()
		}
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out})
}

func (s *Server) saveCertificate(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Name, CertPEM string
		KeyPEM        secret.Text
		Version       int64
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	c.name(&in.Name)
	row := store.Certificate{ID: number(r, "id"), Name: in.Name, CertPEM: strings.TrimSpace(in.CertPEM) + "\n", Version: in.Version}
	key := in.KeyPEM
	if row.ID != 0 {
		rows, err := s.Core.Certificates(r.Context())
		old, err := find(rows, err, func(x *store.Certificate) bool { return x.ID == row.ID })
		if err != nil {
			return err
		}
		row.SelfMade = old.SelfMade && old.CertPEM == row.CertPEM
		if key == "" {
			if key, err = s.Box.Open(old.KeySealed, "certificates", fmt.Sprint(old.ID), "key"); err != nil {
				return err
			}
		}
	}
	if leaf(row.CertPEM) == nil {
		c.that(false, "certPem", "not_a_certificate")
	} else if _, err := tls.X509KeyPair([]byte(row.CertPEM), []byte(key.Reveal())); err != nil {
		c.that(false, "keyPem", "wrong_key")
	}
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Core.SaveCertificate(r.Context(), &row, func(id int64) []byte { return s.Box.Seal(key, "certificates", fmt.Sprint(id), "key") }); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "certificates", "certificate."+action, text+" the certificate "+row.Name, map[string]any{"newKey": in.KeyPEM != ""}); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": row.ID})
}

func (s *Server) deleteCertificate(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Certificates(r.Context())
	c, err := find(rows, err, func(c *store.Certificate) bool { return c.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteCertificate(r.Context(), c.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "certificates", "certificate.deleted", "Deleted the certificate "+c.Name, nil); err != nil {
		return err
	}
	return done(w)
}

func leaf(certPEM string) *x509.Certificate {
	if block := firstBlock(certPEM); block != nil {
		if c, err := x509.ParseCertificate(block); err == nil {
			return c
		}
	}
	return nil
}

// Providers

type providerRow struct {
	store.Provider
	PasswordSet bool   `json:"passwordSet"`
	Problem     string `json:"problem"`
}

func (s *Server) providers(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Providers(r.Context())
	if err != nil {
		return err
	}
	out := make([]providerRow, len(rows))
	for i, p := range rows {
		out[i] = providerRow{p, len(p.PasswordSealed) > 0, s.Relay.ProviderProblem(p.ID)}
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out})
}

type providerInput struct {
	store.Provider
	// Password is empty if the stored one stays.
	Password secret.Text `json:"password"`
}

var (
	hostName    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	fingerprint = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// readProvider checks the input. For a stored provider it puts the stored password in, unless there is a new one.
func (s *Server) readProvider(w http.ResponseWriter, r *http.Request, id func(*providerInput) int64) (*providerInput, error) {
	var in providerInput
	if err := body(w, r, &in); err != nil {
		return nil, err
	}
	in.ID = id(&in)
	var c checks
	c.name(&in.Name)
	in.Host, in.Username = strings.TrimSpace(in.Host), strings.TrimSpace(in.Username)
	_, ipErr := netip.ParseAddr(in.Host)
	c.that(ipErr == nil || len(in.Host) <= 253 && hostName.MatchString(in.Host), "host", "not_an_address")
	c.that(between(in.Port, 1, 65535), "port", "out_of_range")
	c.that(slices.Contains([]string{"none", "starttls", "implicit"}, in.TLSMode), "tlsMode", "not_usable")
	c.that(between(in.MaxConnections, 1, 50), "maxConnections", "out_of_range")
	c.that(len(in.Username) <= 320 && printable(in.Username), "username", "not_usable")
	in.CertSHA256 = strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(in.CertSHA256))
	c.that(in.CertSHA256 == "" || fingerprint.MatchString(in.CertSHA256), "certSha256", "not_a_fingerprint")
	if in.ID != 0 && in.Password == "" && in.Username != "" {
		rows, err := s.Core.Providers(r.Context())
		old, err := find(rows, err, func(p *store.Provider) bool { return p.ID == in.ID })
		if err != nil {
			return nil, err
		}
		// A stored password never goes to another server, or without encryption where it had it.
		if len(old.PasswordSealed) > 0 && strings.EqualFold(old.Host, in.Host) && (in.TLSMode != "none" || old.TLSMode == "none") {
			in.PasswordSealed = old.PasswordSealed
		}
	}
	c.that(in.Username == "" || in.Password != "" || in.PasswordSealed != nil, "password", "enter_again")
	return &in, c.err()
}

func (s *Server) saveProvider(w http.ResponseWriter, r *http.Request, u *User) error {
	in, err := s.readProvider(w, r, func(*providerInput) int64 { return number(r, "id") })
	if err != nil {
		return err
	}
	var seal func(int64) []byte
	if in.Password != "" {
		seal = func(id int64) []byte { return s.Box.Seal(in.Password, "providers", fmt.Sprint(id), "password") }
	}
	if err := s.Core.SaveProvider(r.Context(), &in.Provider, seal); err != nil {
		return err
	}
	s.Relay.Resume(in.ID)
	action, text := verb(r)
	if err := s.saved(r, u, "providers", "provider."+action, text+" the provider "+in.Name, map[string]any{"provider": in.Provider, "newPassword": in.Password != ""}); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": in.ID})
}

func (s *Server) deleteProvider(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Providers(r.Context())
	p, err := find(rows, err, func(p *store.Provider) bool { return p.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteProvider(r.Context(), p.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "providers", "provider.deleted", "Deleted the provider "+p.Name, nil); err != nil {
		return err
	}
	return done(w)
}

// testProvider signs in with the values of the form, saved or not.
func (s *Server) testProvider(w http.ResponseWriter, r *http.Request, u *User) error {
	in, err := s.readProvider(w, r, func(in *providerInput) int64 { return in.ID })
	if err != nil {
		return err
	}
	if in.Password != "" {
		in.PasswordSealed = s.Box.Seal(in.Password, "providers", fmt.Sprint(in.ID), "password")
	}
	s.record(r, u.Name, "provider.tested", "Tested the connection to "+in.Host, nil)
	tlsText, err := s.Relay.Test(r.Context(), in.Provider)
	if err != nil {
		return reply(w, http.StatusOK, map[string]any{"ok": false, "text": err.Error()})
	}
	return reply(w, http.StatusOK, map[string]any{"ok": true, "text": tlsText})
}

func (s *Server) testMail(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct{ From, To string }
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	in.From, in.To = strings.TrimSpace(in.From), strings.TrimSpace(in.To)
	c.that(message.ValidAddress(in.From), "from", "not_an_address")
	c.that(message.ValidAddress(in.To), "to", "not_an_address")
	if err := c.err(); err != nil {
		return err
	}
	rows, err := s.Core.Providers(r.Context())
	p, err := find(rows, err, func(p *store.Provider) bool { return p.ID == number(r, "id") })
	if err != nil {
		return err
	}
	if !p.Enabled {
		return &Error{Status: http.StatusConflict, Code: "provider_off", Message: "Turn the provider on first."}
	}
	id, err := s.Relay.SendTest(r.Context(), *p, in.From, in.To, u.Name, s.clientIP(r))
	if err != nil {
		return err
	}
	s.record(r, u.Name, "provider.test_mail", "Sent a test email with "+p.Name+" to "+in.To, nil)
	return reply(w, http.StatusOK, map[string]any{"id": id})
}

// Clients

func (s *Server) clients(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Clients(r.Context())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows})
}

var userName = regexp.MustCompile(`^[A-Za-z0-9._@+-]{1,100}$`)

func (s *Server) saveClient(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Name     string   `json:"name"`
		State    string   `json:"state"`
		Username string   `json:"username"`
		Networks []string `json:"networks"`
		Note     string   `json:"note"`
		Version  int64    `json:"version"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	c.name(&in.Name)
	c.that(slices.Contains([]string{"approved", "denied", "pending"}, in.State), "state", "not_usable")
	in.Username = strings.TrimSpace(in.Username)
	c.that(in.Username == "" || userName.MatchString(in.Username), "username", "not_usable")
	c.that(len(in.Note) <= 2000, "note", "too_long")
	nets := []string{}
	for _, n := range in.Networks {
		p, ok := network(n)
		if !ok {
			c.that(false, "networks", "not_a_network")
			break
		}
		if !slices.Contains(nets, p) {
			nets = append(nets, p)
		}
	}
	c.that(len(nets) <= 200, "networks", "too_many")
	c.that(len(nets) > 0 || in.Username != "" || len(in.Networks) > 0, "networks", "address_or_name")
	if err := c.err(); err != nil {
		return err
	}
	row := store.Client{ID: number(r, "id"), Name: in.Name, State: in.State, Username: in.Username, Networks: nets, Note: in.Note, Version: in.Version}
	if err := s.Core.SaveClient(r.Context(), &row); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "clients", "client."+action, text+" the client "+row.Name, row); err != nil {
		return err
	}
	if err := s.Relay.Settle(context.WithoutCancel(r.Context()), row.ID, row.State); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": row.ID})
}

// network takes an address or a network, and returns it the way it is stored.
func network(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if a, err := netip.ParseAddr(s); err == nil {
		a = a.Unmap().WithZone("")
		return netip.PrefixFrom(a, a.BitLen()).String(), true
	}
	p, err := netip.ParsePrefix(s)
	if err != nil || p.Addr().Is4In6() {
		return "", false
	}
	return p.Masked().String(), true
}

func (s *Server) client(r *http.Request) (*store.Client, error) {
	rows, err := s.Core.Clients(r.Context())
	return find(rows, err, func(c *store.Client) bool { return c.ID == number(r, "id") })
}

func (s *Server) deleteClient(w http.ResponseWriter, r *http.Request, u *User) error {
	c, err := s.client(r)
	if err != nil {
		return err
	}
	if err := s.Core.DeleteClient(r.Context(), c.ID); err != nil {
		return err
	}
	s.record(r, u.Name, "client.deleted", "Deleted the client "+c.Name, nil)
	s.Changed("clients")
	if err := s.Relay.Settle(context.WithoutCancel(r.Context()), c.ID, "denied"); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) decideClient(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		State string `json:"state"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	if in.State != "approved" && in.State != "denied" {
		return invalid("state", "not_usable")
	}
	c, err := s.client(r)
	if err != nil {
		return err
	}
	if err := s.Relay.Decide(context.WithoutCancel(r.Context()), c.ID, in.State == "approved"); err != nil {
		return err
	}
	text := map[string]string{"approved": "Approved", "denied": "Denied"}[in.State]
	s.record(r, u.Name, "client."+in.State, text+" the client "+c.Name, nil)
	s.Changed("clients")
	return done(w)
}

// addClientPassword makes a password. It is shown this one time; only its hash is stored.
func (s *Server) addClientPassword(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Label string `json:"label"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	in.Label = strings.TrimSpace(in.Label)
	if in.Label == "" {
		return invalid("label", "required")
	}
	if len(in.Label) > 100 || !printable(in.Label) {
		return invalid("label", "not_usable")
	}
	c, err := s.client(r)
	if err != nil {
		return err
	}
	if c.Username == "" {
		return invalid("username", "required")
	}
	if len(c.Passwords) >= 50 {
		return invalid("label", "too_many")
	}
	password := secret.GeneratePassword()
	if err := s.Core.AddClientPassword(r.Context(), c.ID, in.Label, s.Box.HashToken(password)); err != nil {
		return err
	}
	if err := s.saved(r, u, "clients", "client.password_added", "Made the password "+in.Label+" for the client "+c.Name, nil); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"password": password})
}

func (s *Server) deleteClientPassword(w http.ResponseWriter, r *http.Request, u *User) error {
	c, err := s.client(r)
	if err != nil {
		return err
	}
	p, err := find(c.Passwords, nil, func(p *store.ClientPassword) bool { return p.ID == number(r, "password") })
	if err != nil {
		return err
	}
	if err := s.Core.DeleteClientPassword(r.Context(), c.ID, p.ID); err != nil {
		return err
	}
	if err := s.saved(r, u, "clients", "client.password_deleted", "Deleted the password "+p.Label+" of the client "+c.Name, nil); err != nil {
		return err
	}
	return done(w)
}

// Mail

var mailStates = []string{store.Held, store.Queued, store.Sending, store.Deferred, store.Sent, store.Failed, store.DeadLetter}

func (s *Server) mail(w http.ResponseWriter, r *http.Request, u *User) error {
	v := r.URL.Query()
	q := store.MailQuery{Text: v.Get("text"), Asc: v.Get("dir") == "asc"}
	for _, x := range strings.Split(v.Get("state"), ",") {
		if slices.Contains(mailStates, x) {
			q.States = append(q.States, x)
		}
	}
	q.Limit, _ = strconv.Atoi(v.Get("size"))
	if !slices.Contains(pageSizes, q.Limit) {
		q.Limit = 25
	}
	page, _ := strconv.Atoi(v.Get("page"))
	q.Offset = min(max(page, 1)-1, 1_000_000) * q.Limit
	rows, total, err := s.Mail.Mail(r.Context(), q)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
}

func (s *Server) mailDetail(w http.ResponseWriter, r *http.Request, u *User) error {
	d, err := s.Mail.MailDetail(r.Context(), number(r, "id"))
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, d)
}

func (s *Server) retryMail(w http.ResponseWriter, r *http.Request, u *User) error {
	return s.changeMail(w, r, u, "mail.retried", "Sent mail %d once more", func(ctx context.Context, id int64) error { return s.Mail.Retry(ctx, id, relay.GiveUp) })
}

func (s *Server) stopMail(w http.ResponseWriter, r *http.Request, u *User) error {
	return s.changeMail(w, r, u, "mail.stopped", "Stopped mail %d", s.Mail.Stop)
}

func (s *Server) changeMail(w http.ResponseWriter, r *http.Request, u *User, action, text string, f func(context.Context, int64) error) error {
	id := number(r, "id")
	if err := f(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		return &Error{Status: http.StatusConflict, Code: "too_late", Message: "The mail is in another state by now."}
	} else if err != nil {
		return err
	}
	s.record(r, u.Name, action, fmt.Sprintf(text, id), nil)
	s.Relay.Wake()
	s.Changed("mail")
	return done(w)
}

// Settings

func (s *Server) settings(w http.ResponseWriter, r *http.Request, u *User) error {
	return reply(w, http.StatusOK, s.Relay.Settings())
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request, u *User) error {
	var in relay.Settings
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	in.Hostname = strings.TrimSpace(in.Hostname)
	c.that(in.Hostname == "" || len(in.Hostname) <= 253 && hostName.MatchString(in.Hostname), "hostname", "not_an_address")
	c.that(between(in.BodyDays, 1, 3650), "bodyDays", "out_of_range")
	c.that(between(in.LogDays, 1, 3650), "logDays", "out_of_range")
	c.that(in.LogDays >= in.BodyDays, "logDays", "shorter_than_bodies")
	c.that(between(in.MaxBodyMB, 1, 200), "maxBodyMb", "out_of_range")
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Relay.SaveSettings(context.WithoutCancel(r.Context()), in); err != nil {
		return err
	}
	s.record(r, u.Name, "settings.changed", "Changed the settings", in)
	s.Changed("settings")
	return reply(w, http.StatusOK, in)
}

func firstBlock(s string) []byte {
	for rest := []byte(s); ; {
		b, more := pem.Decode(rest)
		if b == nil {
			return nil
		}
		if b.Type == "CERTIFICATE" {
			return b.Bytes
		}
		rest = more
	}
}
