package relay

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

const (
	acmeAccountKey = "acme_account"
	acmeTimeout    = 3 * time.Minute
	// Services allow only a few failures in an hour.
	acmeRetry = time.Hour
)

type acmeAccount struct {
	Directory string `json:"directory"`
	Key       []byte `json:"key"` // sealed
}

// acmeDue says whether a certificate has to be fetched now: for the first time, or in the last third of its life.
func acmeDue(c *store.Certificate, now time.Time) bool {
	if c.AcmeNames == "" || c.AcmeProblem != "" && now.Sub(time.UnixMilli(c.AcmeTriedAt)) < acmeRetry {
		return false
	}
	if !c.AcmeIssued {
		return true
	}
	b, _ := pem.Decode([]byte(c.CertPEM))
	if b == nil {
		return true
	}
	x, err := x509.ParseCertificate(b.Bytes)
	return err != nil || x.NotAfter.Sub(now) < x.NotAfter.Sub(x.NotBefore)/3
}

// fetchCertificates runs until ctx ends. It looks again after every change of the certificates.
func (r *Relay) fetchCertificates(ctx context.Context) {
	for {
		list, err := r.Core.Certificates(ctx)
		if err != nil && ctx.Err() == nil {
			r.Log.Error("certificates can't be read", "error", err)
		}
		for i := range list {
			if c := &list[i]; ctx.Err() == nil && acmeDue(c, time.Now()) {
				r.fetchCertificate(ctx, c)
			}
		}
		t := time.NewTimer(10 * time.Minute)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-r.fetch:
			t.Stop()
		case <-t.C:
		}
	}
}

// FetchSoon looks for certificates to fetch without waiting for the next round.
func (r *Relay) FetchSoon() {
	select {
	case r.fetch <- struct{}{}:
	default:
	}
}

func (r *Relay) fetchCertificate(ctx context.Context, c *store.Certificate) {
	limit, cancel := context.WithTimeout(ctx, acmeTimeout)
	defer cancel()
	certPEM, key, err := r.order(limit, strings.Fields(c.AcmeNames))
	if ctx.Err() != nil {
		return
	}
	if err == nil {
		c.CertPEM, c.AcmeIssued, c.AcmeTriedAt, c.AcmeProblem = certPEM, true, time.Now().UnixMilli(), ""
		err = r.Core.SaveCertificate(ctx, c, func(id int64) []byte { return r.Box.Seal(key, "certificates", fmt.Sprint(id), "key") })
		if errors.Is(err, store.ErrChanged) || errors.Is(err, store.ErrNotFound) {
			return // somebody changed it meanwhile; the next round sees what it is now
		}
	}
	if err != nil {
		r.Log.Error("certificate not fetched", "certificate", c.Name, "error", err)
		problem := acmeReason(err)
		if err := r.Core.AcmeTried(ctx, c.ID, time.Now().UnixMilli(), problem); err != nil {
			r.Log.Error("failed attempt not noted", "error", err)
		}
		r.notify(EventCertificate, "certificate "+c.Name, "The certificate "+c.Name+" can't be fetched", problem)
		r.Changed("certificates")
		return
	}
	r.Log.Info("certificate fetched", "certificate", c.Name, "names", c.AcmeNames)
	if err := r.Reload(ctx); err != nil {
		r.Log.Error("new certificate not in use yet", "error", err)
	}
	r.Changed("certificates")
}

// acmeReason leaves out what only a program understands.
func acmeReason(err error) string {
	var a *acme.AuthorizationError
	if errors.As(err, &a) && len(a.Errors) > 0 {
		err = a.Errors[0]
	}
	var e *acme.Error
	if errors.As(err, &e) {
		return clipText(e.Detail, 500)
	}
	return clipText(err.Error(), 500)
}

func (r *Relay) acmeClient(ctx context.Context, s Settings) (*acme.Client, error) {
	var a acmeAccount
	if err := r.Core.Setting(ctx, acmeAccountKey, &a); err != nil {
		return nil, err
	}
	c := &acme.Client{DirectoryURL: s.AcmeDirectory, UserAgent: "CMDsmtp", HTTPClient: r.tokens.http}
	if a.Directory == s.AcmeDirectory {
		text, err := r.Box.Open(a.Key, "settings", acmeAccountKey, "key")
		if err != nil {
			return nil, err
		}
		b, _ := pem.Decode([]byte(text.Reveal()))
		if b == nil {
			return nil, errors.New("the account's key is damaged")
		}
		k, err := x509.ParsePKCS8PrivateKey(b.Bytes)
		if err != nil {
			return nil, err
		}
		c.Key = k.(crypto.Signer)
		return c, nil
	}
	k, text, err := newKey()
	if err != nil {
		return nil, err
	}
	c.Key = k
	who := &acme.Account{}
	if s.AcmeEmail != "" {
		who.Contact = []string{"mailto:" + s.AcmeEmail}
	}
	if _, err := c.Register(ctx, who, acme.AcceptTOS); err != nil {
		return nil, err
	}
	return c, r.Core.SetSetting(ctx, acmeAccountKey, acmeAccount{s.AcmeDirectory, r.Box.Seal(text, "settings", acmeAccountKey, "key")})
}

func newKey() (crypto.Signer, secret.Text, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, "", err
	}
	return k, secret.Text(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b})), nil
}

// order proves that the names lead here and gets a certificate for them.
func (r *Relay) order(ctx context.Context, names []string) (string, secret.Text, error) {
	s := r.Settings()
	c, err := r.acmeClient(ctx, s)
	if err != nil {
		return "", "", err
	}
	// The port is open only while the service asks.
	answers := map[string]string{} // by path; complete before the service hears that it may ask
	ln, err := net.Listen("tcp", s.AcmeBind)
	if err != nil {
		return "", "", fmt.Errorf("the port for the check can't be opened: %w", err)
	}
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if a, ok := answers[q.URL.Path]; ok {
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte(a))
			return
		}
		http.NotFound(w, q)
	})}
	defer srv.Close()

	o, err := c.AuthorizeOrder(ctx, acme.DomainIDs(names...))
	if err != nil {
		return "", "", err
	}
	var todo []*acme.Challenge
	var waits []string
	for _, u := range o.AuthzURLs {
		z, err := c.GetAuthorization(ctx, u)
		if err != nil {
			return "", "", err
		}
		if z.Status == acme.StatusValid {
			continue
		}
		var ch *acme.Challenge
		for _, x := range z.Challenges {
			if x.Type == "http-01" {
				ch = x
			}
		}
		if ch == nil {
			return "", "", fmt.Errorf("the service offers no check over HTTP for %s", z.Identifier.Value)
		}
		a, err := c.HTTP01ChallengeResponse(ch.Token)
		if err != nil {
			return "", "", err
		}
		answers[c.HTTP01ChallengePath(ch.Token)] = a
		todo, waits = append(todo, ch), append(waits, u)
	}
	go srv.Serve(ln)
	for _, ch := range todo {
		if _, err := c.Accept(ctx, ch); err != nil {
			return "", "", err
		}
	}
	for _, u := range waits {
		if _, err := c.WaitAuthorization(ctx, u); err != nil {
			return "", "", err
		}
	}
	if o, err = c.WaitOrder(ctx, o.URI); err != nil {
		return "", "", err
	}
	k, text, err := newKey()
	if err != nil {
		return "", "", err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: names}, k)
	if err != nil {
		return "", "", err
	}
	chain, _, err := c.CreateCertFromOrder(ctx, o, csr, true)
	if err != nil {
		return "", "", err
	}
	var out strings.Builder
	for _, der := range chain {
		pem.Encode(&out, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	return out.String(), text, nil
}

// StandIn makes the certificate that is used until the real one arrives.
func StandIn(name string) (certPEM string, key secret.Text, err error) { return selfSigned(name) }
