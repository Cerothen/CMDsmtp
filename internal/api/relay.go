package api

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/rules"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

func (s *Server) relayRoutes(user func(string, string, userHandler)) {
	user(mayRules, "GET /api/listeners", s.listeners)
	user(mayAdmin, "POST /api/listeners", s.saveListener)
	user(mayAdmin, "PUT /api/listeners/{id}", s.saveListener)
	user(mayAdmin, "DELETE /api/listeners/{id}", s.deleteListener)
	user(mayAdmin, "GET /api/certificates", s.certificates)
	user(mayAdmin, "POST /api/certificates", s.saveCertificate)
	user(mayAdmin, "PUT /api/certificates/{id}", s.saveCertificate)
	user(mayAdmin, "DELETE /api/certificates/{id}", s.deleteCertificate)
	user(mayAdmin, "POST /api/certificates/{id}/fetch", s.fetchCertificate)
	user(mayAdmin, "GET /api/dkim", s.dkimKeys)
	user(mayAdmin, "POST /api/dkim", s.saveDKIMKey)
	user(mayAdmin, "PUT /api/dkim/{id}", s.saveDKIMKey)
	user(mayAdmin, "DELETE /api/dkim/{id}", s.deleteDKIMKey)
	user(mayAdmin, "POST /api/dkim/{id}/check", s.checkDKIMKey)
	user(mayRules, "GET /api/providers", s.providers)
	user(mayAdmin, "POST /api/providers", s.saveProvider)
	user(mayAdmin, "PUT /api/providers/{id}", s.saveProvider)
	user(mayAdmin, "DELETE /api/providers/{id}", s.deleteProvider)
	user(mayAdmin, "POST /api/provider-test", s.testProvider)
	user(mayAdmin, "POST /api/providers/{id}/test-mail", s.testMail)
	user(mayAdmin, "POST /api/providers/{id}/connect", s.connectProvider)
	user(mayAdmin, "POST /api/oauth", s.finishSignIn)
	user(mayRules, "GET /api/groups", s.groups)
	user(mayAdmin, "POST /api/groups", s.saveGroup)
	user(mayAdmin, "PUT /api/groups/{id}", s.saveGroup)
	user(mayAdmin, "DELETE /api/groups/{id}", s.deleteGroup)
	user(mayClients, "GET /api/suppressions", s.suppressions)
	user(mayClients, "POST /api/suppressions", s.addSuppressions)
	user(mayClients, "DELETE /api/suppressions/{id}", s.deleteSuppression)
	user(mayClients, "GET /api/clients", s.clients)
	user(mayClients, "POST /api/clients", s.saveClient)
	user(mayClients, "PUT /api/clients/{id}", s.saveClient)
	user(mayClients, "DELETE /api/clients/{id}", s.deleteClient)
	user(mayClients, "PUT /api/clients/{id}/state", s.decideClient)
	user(mayClients, "POST /api/clients/{id}/passwords", s.addClientPassword)
	user(mayClients, "DELETE /api/clients/{id}/passwords/{password}", s.deleteClientPassword)
	user(mayView, "GET /api/mail", s.mail)
	user(mayView, "GET /api/mail/{id}", s.mailDetail)
	user(mayMail, "POST /api/mail/{id}/retry", s.retryMail)
	user(mayMail, "POST /api/mail/{id}/stop", s.stopMail)
	user(mayAdmin, "GET /api/settings", s.settings)
	user(mayAdmin, "PUT /api/settings", s.saveSettings)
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

// bindOf also takes only a port, which means all addresses.
func bindOf(v string) string {
	if v = strings.TrimSpace(v); !strings.Contains(v, ":") {
		v = ":" + v
	}
	return v
}

func (s *Server) saveListener(w http.ResponseWriter, r *http.Request, u *User) error {
	var l store.Listener
	if err := body(w, r, &l); err != nil {
		return err
	}
	l.ID = number(r, "id")
	var c checks
	c.name(&l.Name)
	l.Bind = bindOf(l.Bind)
	c.that(config.CheckBind(l.Bind) == nil, "bind", "not_an_address")
	c.that(slices.Contains([]string{"none", "starttls", "starttls_required", "implicit"}, l.TLSMode), "tlsMode", "not_usable")
	c.that(slices.Contains([]string{"none", "optional", "required"}, l.AuthMode), "authMode", "not_usable")
	c.that(slices.Contains([]string{"refuse", "hold"}, l.UnknownClients), "unknownClients", "not_usable")
	c.that(between(l.MaxSizeMB, 1, 200), "maxSizeMb", "out_of_range")
	c.that(between(l.MaxRecipients, 1, 1000), "maxRecipients", "out_of_range")
	c.that(between(l.MaxConnections, 1, 1000), "maxConnections", "out_of_range")
	c.that(between(l.TimeoutSeconds, 10, 3600), "timeoutSeconds", "out_of_range")
	if l.ClientCerts == "" {
		l.ClientCerts = "none"
	}
	c.that(slices.Contains([]string{"none", "optional", "required"}, l.ClientCerts), "clientCerts", "not_usable")
	if l.TLSMode == "none" {
		l.CertificateID, l.ClientCerts = nil, "none"
	}
	l.Tag = strings.TrimSpace(l.Tag)
	c.that(len(l.Tag) <= 100 && printable(l.Tag), "tag", "not_usable")
	c.that(l.ClientCerts != "required" || l.TLSMode != "starttls", "clientCerts", "needs_encryption")
	proxies := c.networks("trustedProxies", strings.Fields(l.TrustedProxies))
	l.TrustedProxies = strings.Join(proxies, " ")
	if err := s.certificateExists(r, &c, l.CertificateID); err != nil {
		return err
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

func (s *Server) certificateExists(r *http.Request, c *checks, id *int64) error {
	if id == nil {
		return nil
	}
	rows, err := s.Core.Certificates(r.Context())
	if _, err = find(rows, err, func(x *store.Certificate) bool { return x.ID == *id }); errors.Is(err, store.ErrNotFound) {
		c.that(false, "certificateId", "not_found")
		return nil
	}
	return err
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
		// AcmeNames: fetch it for these names instead of taking one.
		AcmeNames []string
		Version   int64
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	c.name(&in.Name)
	if len(in.AcmeNames) > 0 {
		return s.saveFetched(w, r, u, &c, in.Name, in.AcmeNames, in.Version)
	}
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

// saveFetched keeps a certificate that CMDsmtp gets by itself. Until it arrives, a self-signed one stands in.
func (s *Server) saveFetched(w http.ResponseWriter, r *http.Request, u *User, c *checks, name string, names []string, version int64) error {
	for i, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		_, err := netip.ParseAddr(n)
		if err == nil || len(n) > 253 || !hostName.MatchString(n) || !strings.Contains(n, ".") {
			c.that(false, "acmeNames", "not_a_public_name")
		}
		names[i] = n
	}
	slices.Sort(names)
	names = slices.Compact(names)
	c.that(len(names) <= 50, "acmeNames", "too_many")
	if err := c.err(); err != nil {
		return err
	}
	row := store.Certificate{ID: number(r, "id"), Name: name, AcmeNames: strings.Join(names, " "), Version: version}
	if row.ID != 0 {
		rows, err := s.Core.Certificates(r.Context())
		old, err := find(rows, err, func(x *store.Certificate) bool { return x.ID == row.ID })
		if err != nil {
			return err
		}
		if old.AcmeNames == row.AcmeNames {
			row.CertPEM, row.AcmeIssued, row.AcmeTriedAt, row.AcmeProblem = old.CertPEM, old.AcmeIssued, old.AcmeTriedAt, old.AcmeProblem
		}
	}
	var seal func(id int64) []byte
	if row.CertPEM == "" {
		text, key, err := relay.StandIn(names[0])
		if err != nil {
			return err
		}
		row.CertPEM = text
		seal = func(id int64) []byte { return s.Box.Seal(key, "certificates", fmt.Sprint(id), "key") }
	}
	if err := s.Core.SaveCertificate(r.Context(), &row, seal); err != nil {
		return err
	}
	action, text := verb(r)
	if err := s.saved(r, u, "certificates", "certificate."+action, text+" the certificate "+row.Name, map[string]any{"fetchedFor": names}); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"id": row.ID})
}

func (s *Server) fetchCertificate(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Certificates(r.Context())
	x, err := find(rows, err, func(x *store.Certificate) bool { return x.ID == number(r, "id") && x.AcmeNames != "" })
	if err != nil {
		return err
	}
	if err := s.Core.AcmeTried(r.Context(), x.ID, 0, ""); err != nil {
		return err
	}
	s.Relay.FetchSoon()
	s.Changed("certificates")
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
	SecretSet   bool   `json:"secretSet"`
	Problem     string `json:"problem"`
	// Account is who signed in with OAuth, and ConnectedAt when the tokens were last renewed; 0 if nobody did.
	Account     string `json:"account"`
	ConnectedAt int64  `json:"connectedAt"`
}

func (s *Server) providers(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.Core.Providers(r.Context())
	if err != nil {
		return err
	}
	out := make([]providerRow, len(rows))
	for i, p := range rows {
		problem, _ := s.Relay.ProviderProblem(p.ID)
		out[i] = providerRow{Provider: p, PasswordSet: len(p.PasswordSealed) > 0, SecretSet: len(p.SecretSealed) > 0, Problem: problem}
		if p.Auth == "oauth" {
			t, err := s.Core.Token(r.Context(), p.ID)
			if err != nil {
				return err
			}
			if t != nil {
				out[i].Account, out[i].ConnectedAt = t.Account, t.RenewedAt
				if problem == "" {
					out[i].Problem = t.Error
				}
			}
		}
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out})
}

type providerInput struct {
	store.Provider
	// Password and Secret are empty if the stored ones stay.
	Password secret.Text `json:"password"`
	Secret   secret.Text `json:"secret"`
	// disconnect: the tokens don't fit any more.
	disconnect bool
}

var (
	hostName    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	tenantName  = regexp.MustCompile(`^[A-Za-z0-9.-]{0,253}$`)
	fingerprint = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// signInWays are the ways to sign in that each kind of provider knows.
var signInWays = map[string][]string{
	"smtp":      {"none", "password", "oauth", "oauth_app"},
	"google":    {"oauth", "password"},
	"microsoft": {"oauth", "oauth_app", "none", "password"}, // none: a connector
	"proton":    {"password"},
	"exchange":  {"password", "none"},
}

// serviceURL: secrets go there, so it is encrypted, except on this computer.
func serviceURL(v string) bool {
	u, err := url.Parse(v)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || ip.IsLoopback())
}

// readProvider checks the input. For a stored provider it puts the stored credentials in, unless there are new ones.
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
	c.that(between(in.PerMinute, 0, 1_000_000), "perMinute", "out_of_range")
	c.that(between(in.PerDay, 0, 10_000_000), "perDay", "out_of_range")
	if in.TLSMode == "none" {
		in.CertificateID = nil
	}
	if err := s.certificateExists(r, &c, in.CertificateID); err != nil {
		return nil, err
	}
	in.Senders = strings.Join(strings.Fields(strings.ToLower(in.Senders)), " ")
	for _, a := range strings.Fields(in.Senders) {
		if !message.ValidAddress(strings.Replace(a, "*@", "x@", 1)) {
			c.that(false, "senders", "not_an_address")
			break
		}
	}
	c.that(len(in.Senders) <= 10_000, "senders", "too_many")
	c.that(len(in.Username) <= 320 && printable(in.Username), "username", "not_usable")
	in.CertSHA256 = cleanPrint(in.CertSHA256)
	c.that(in.CertSHA256 == "" || fingerprint.MatchString(in.CertSHA256), "certSha256", "not_a_fingerprint")
	if in.Kind == "" {
		in.Kind = "smtp"
	}
	if in.Auth == "" { // a script that only knows passwords
		if in.Auth = "none"; in.Username != "" {
			in.Auth = "password"
		}
	}
	ways, ok := signInWays[in.Kind]
	c.that(ok, "kind", "not_usable")
	c.that(!ok || slices.Contains(ways, in.Auth), "auth", "not_usable")
	in.ClientID, in.Tenant, in.Scope = strings.TrimSpace(in.ClientID), strings.TrimSpace(in.Tenant), strings.Join(strings.Fields(in.Scope), " ")
	in.AuthURL, in.TokenURL = strings.TrimSpace(in.AuthURL), strings.TrimSpace(in.TokenURL)
	oauth := in.Auth == "oauth" || in.Auth == "oauth_app"
	if in.Auth == "none" {
		in.Username = ""
	}
	if !oauth {
		in.ClientID = ""
	}
	if !oauth || in.Kind != "microsoft" {
		in.Tenant = ""
	}
	if !oauth || in.Kind != "smtp" {
		in.AuthURL, in.TokenURL, in.Scope = "", "", ""
	}
	if in.Auth != "oauth" {
		in.AuthURL = ""
	}
	if oauth {
		c.that(in.ClientID != "", "clientId", "required")
		c.that(len(in.ClientID) <= 500 && printable(in.ClientID), "clientId", "not_usable")
		c.that(in.TLSMode != "none", "tlsMode", "needs_encryption")
		c.that(tenantName.MatchString(in.Tenant), "tenant", "not_usable")
		c.that(in.Auth != "oauth_app" || in.Kind != "microsoft" || in.Tenant != "", "tenant", "required")
		c.that(in.Auth != "oauth_app" || in.Username != "", "username", "required")
		if in.Kind == "smtp" {
			c.that(in.Auth != "oauth" || serviceURL(in.AuthURL), "authUrl", "not_a_url")
			c.that(serviceURL(in.TokenURL), "tokenUrl", "not_a_url")
			c.that(len(in.Scope) <= 2000 && printable(in.Scope), "scope", "not_usable")
		}
	}
	c.that(in.Auth != "password" || in.Username != "", "username", "required")

	// Stored credentials never go to another server, or without encryption where they had it.
	lost := ""
	if in.ID != 0 {
		rows, err := s.Core.Providers(r.Context())
		old, err := find(rows, err, func(p *store.Provider) bool { return p.ID == in.ID })
		if err != nil {
			return nil, err
		}
		sameHost := strings.EqualFold(old.Host, in.Host) && (in.TLSMode != "none" || old.TLSMode == "none")
		if in.Password == "" && sameHost {
			in.PasswordSealed = old.PasswordSealed
		}
		if in.Secret == "" && len(old.SecretSealed) > 0 {
			if old.Kind == in.Kind && old.Tenant == in.Tenant && old.TokenURL == in.TokenURL && old.ClientID == in.ClientID {
				in.SecretSealed = old.SecretSealed
			} else {
				lost = "enter_again"
			}
		}
		in.disconnect = !sameHost || !store.SameSignIn(old, &in.Provider)
	}
	c.that(in.Auth != "password" || in.Password != "" || in.PasswordSealed != nil, "password", "enter_again")
	if oauth && lost == "" && in.Secret == "" && in.SecretSealed == nil && (in.Auth == "oauth_app" || in.Kind == "google") {
		lost = "required"
	}
	c.that(!oauth || lost == "", "secret", lost)
	return &in, c.err()
}

func (s *Server) saveProvider(w http.ResponseWriter, r *http.Request, u *User) error {
	in, err := s.readProvider(w, r, func(*providerInput) int64 { return number(r, "id") })
	if err != nil {
		return err
	}
	secrets := store.ProviderSecrets{Disconnect: in.disconnect}
	seal := func(v secret.Text, column string) func(int64) []byte {
		if v == "" {
			return nil
		}
		return func(id int64) []byte { return s.Box.Seal(v, "providers", fmt.Sprint(id), column) }
	}
	secrets.Password, secrets.Secret = seal(in.Password, "password"), seal(in.Secret, "secret")
	if err := s.Core.SaveProvider(r.Context(), &in.Provider, secrets); err != nil {
		return err
	}
	s.Relay.Resume(in.ID)
	action, text := verb(r)
	if err := s.saved(r, u, "providers", "provider."+action, text+" the provider "+in.Name, map[string]any{"provider": in.Provider, "newPassword": in.Password != "", "newSecret": in.Secret != ""}); err != nil {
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
	if in.Auth == "oauth" || in.Auth == "oauth_app" {
		// Tokens belong to saved settings, so only those are tested.
		rows, err := s.Core.Providers(r.Context())
		old, err := find(rows, err, func(p *store.Provider) bool { return p.ID == in.ID })
		if err != nil {
			return err
		}
		in.Provider = *old
	} else if in.Password != "" {
		in.PasswordSealed = s.Box.Seal(in.Password, "providers", fmt.Sprint(in.ID), "password")
	}
	s.record(r, u.Name, "provider.tested", "Tested the connection to "+in.Host, nil)
	tlsText, err := s.Relay.Test(r.Context(), in.Provider)
	if err != nil {
		return reply(w, http.StatusOK, map[string]any{"ok": false, "text": err.Error()})
	}
	if in.ID != 0 {
		rows, err := s.Core.Providers(r.Context())
		if old, err := find(rows, err, func(p *store.Provider) bool { return p.ID == in.ID }); err == nil && old.Host == in.Host && old.Port == in.Port && old.Username == in.Username && in.Password == "" {
			s.Relay.Works(*old)
		}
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
	type row struct {
		store.Client
		// Near is the MAC address of the device that has the client's only address right now.
		Near string `json:"near"`
	}
	out := make([]row, len(rows))
	for i, c := range rows {
		out[i].Client = c
		if len(c.Networks) == 1 {
			if p, err := netip.ParsePrefix(c.Networks[0]); err == nil && p.IsSingleIP() {
				out[i].Near = s.Relay.Neighbors.MAC(p.Addr())
			}
		}
	}
	return reply(w, http.StatusOK, map[string]any{"rows": out})
}

var userName = regexp.MustCompile(`^[A-Za-z0-9._@+-]{1,100}$`)

func (s *Server) saveClient(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Name         string   `json:"name"`
		State        string   `json:"state"`
		Username     string   `json:"username"`
		Networks     []string `json:"networks"`
		Certificates []string `json:"certificates"`
		MACs         []string `json:"macs"`
		Capture      bool     `json:"capture"`
		PerMinute    int      `json:"perMinute"`
		PerHour      int      `json:"perHour"`
		PerDay       int      `json:"perDay"`
		Note         string   `json:"note"`
		Version      int64    `json:"version"`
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
	nets, certs := c.networks("networks", in.Networks), []string{}
	for _, v := range in.Certificates {
		f, ok := certificatePrint(v)
		if !ok {
			c.that(false, "certificates", "not_a_fingerprint")
			break
		}
		if !slices.Contains(certs, f) {
			certs = append(certs, f)
		}
	}
	c.that(len(certs) <= 50, "certificates", "too_many")
	macs := []string{}
	for _, v := range in.MACs {
		m, err := net.ParseMAC(strings.TrimSpace(v))
		if err != nil || len(m) != 6 || m[0]&1 != 0 {
			c.that(false, "macs", "not_a_mac")
			break
		}
		if !slices.Contains(macs, m.String()) {
			macs = append(macs, m.String())
		}
	}
	c.that(len(macs) <= 50, "macs", "too_many")
	c.that(len(in.Networks) > 0 || len(in.MACs) > 0 || in.Username != "" || len(in.Certificates) > 0, "networks", "address_or_name")
	for path, n := range map[string]int{"perMinute": in.PerMinute, "perHour": in.PerHour, "perDay": in.PerDay} {
		c.that(between(n, 0, 10_000_000), path, "out_of_range")
	}
	if err := c.err(); err != nil {
		return err
	}
	row := store.Client{ID: number(r, "id"), Name: in.Name, State: in.State, Username: in.Username, Networks: nets, Certificates: certs, MACs: macs, Capture: in.Capture, PerMinute: in.PerMinute, PerHour: in.PerHour, PerDay: in.PerDay, Note: in.Note, Version: in.Version}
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

// certificatePrint takes a SHA-256 fingerprint or a whole certificate.
func certificatePrint(v string) (string, bool) {
	if x := leaf(v); x != nil {
		sum := sha256.Sum256(x.Raw)
		return hex.EncodeToString(sum[:]), true
	}
	v = cleanPrint(v)
	return v, fingerprint.MatchString(v)
}

func cleanPrint(v string) string {
	return strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(strings.TrimSpace(v)))
}

func (c *checks) networks(path string, in []string) []string {
	out := []string{}
	for _, n := range in {
		p, ok := network(n)
		if !ok {
			c.that(false, path, "not_a_network")
			return out
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	c.that(len(out) <= 200, path, "too_many")
	return out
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

var mailStates = []string{store.Held, store.Queued, store.Sending, store.Deferred, store.Sent, store.Failed, store.DeadLetter, store.Captured}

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
	if !u.may(mayMail) {
		for i := range d.Deliveries {
			d.Deliveries[i].Edits = withoutContent(d.Deliveries[i].Edits)
		}
	}
	return reply(w, http.StatusOK, d)
}

// withoutContent leaves which rules changed a mail, for people who may not read it.
func withoutContent(b json.RawMessage) json.RawMessage {
	var did *struct {
		Edits []rules.Edit `json:"edits"`
		Notes []string     `json:"notes"`
	}
	if json.Unmarshal(b, &did) != nil || did == nil {
		return json.RawMessage("null")
	}
	for i := range did.Edits {
		did.Edits[i].Before, did.Edits[i].After = "", ""
	}
	out, _ := json.Marshal(did)
	return out
}

func (s *Server) retryMail(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Provider int64 `json:"provider"` // 0: the usual way
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	text := "Sent mail %d once more"
	if in.Provider != 0 {
		rows, err := s.Core.Providers(r.Context())
		p, err := find(rows, err, func(p *store.Provider) bool { return p.ID == in.Provider })
		if err != nil {
			return err
		}
		if !p.Enabled {
			return &Error{Status: http.StatusConflict, Code: "provider_off", Message: "This provider is turned off."}
		}
		text += " with the provider " + strings.ReplaceAll(p.Name, "%", "%%")
	}
	return s.changeMail(w, r, u, "mail.retried", text, func(ctx context.Context, id int64) error {
		return s.Mail.Retry(ctx, id, in.Provider, relay.GiveUp)
	})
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
	c.that(!in.AutoSuppress || between(in.SuppressDays, 1, 3650), "suppressDays", "out_of_range")
	c.that(between(in.MaxBodyMB, 1, 200), "maxBodyMb", "out_of_range")
	c.that(between(in.FailedPerHour, 1, 100_000), "failedPerHour", "out_of_range")
	in.MetricsNetworks = c.networks("metricsNetworks", in.MetricsNetworks)
	in.AcmeDirectory, in.AcmeEmail, in.AcmeBind = strings.TrimSpace(in.AcmeDirectory), strings.TrimSpace(in.AcmeEmail), bindOf(in.AcmeBind)
	c.that(serviceURL(in.AcmeDirectory), "acmeDirectory", "not_a_url")
	c.that(in.AcmeEmail == "" || message.ValidAddress(in.AcmeEmail), "acmeEmail", "not_an_address")
	c.that(config.CheckBind(in.AcmeBind) == nil, "acmeBind", "not_an_address")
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
