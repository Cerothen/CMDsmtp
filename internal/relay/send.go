package relay

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// problem says at which step a provider failed. Its text is shown to people.
type problem struct {
	step string // "connect", "tls", "auth"
	err  error
}

func (p *problem) Error() string {
	return map[string]string{"connect": "Can't connect", "tls": "No secure connection", "auth": "Sign-in refused"}[p.step] + ": " + reply(p.err)
}
func (p *problem) Unwrap() error { return p.err }

func reply(err error) string {
	var e *smtp.SMTPError
	if errors.As(err, &e) {
		if e.EnhancedCode != (smtp.EnhancedCode{}) && e.EnhancedCode != smtp.NoEnhancedCode {
			return fmt.Sprintf("%d %d.%d.%d %s", e.Code, e.EnhancedCode[0], e.EnhancedCode[1], e.EnhancedCode[2], e.Message)
		}
		return fmt.Sprintf("%d %s", e.Code, e.Message)
	}
	return err.Error()
}

// open connects to a provider and signs in. If a token is refused before its time, it tries a new one.
func (r *Relay) open(ctx context.Context, p *store.Provider) (*smtp.Client, string, error) {
	if p.Auth != "oauth" && p.Auth != "oauth_app" {
		return r.connect(ctx, p, "")
	}
	for renew := false; ; renew = true {
		token, err := r.tokens.access(ctx, p, renew)
		if err != nil {
			return nil, "", err
		}
		c, tlsText, err := r.connect(ctx, p, token)
		var e *smtp.SMTPError
		if !renew && errors.As(err, &e) && e.Code == 535 {
			continue
		}
		return c, tlsText, err
	}
}

func (r *Relay) signIn(c *smtp.Client, p *store.Provider, token string) error {
	switch p.Auth {
	case "oauth", "oauth_app":
		if _, encrypted := c.TLSConnectionState(); !encrypted {
			return errors.New("a token is only sent over an encrypted connection")
		}
		if !c.SupportsAuth("XOAUTH2") {
			return errors.New("the server offers no sign-in with OAuth (XOAUTH2)")
		}
		return c.Auth(&xoauth2{p.Username, token})
	case "password":
		password, err := r.Box.Open(p.PasswordSealed, "providers", fmt.Sprint(p.ID), "password")
		if err != nil {
			return err
		}
		switch {
		case c.SupportsAuth(sasl.Plain):
			return c.Auth(sasl.NewPlainClient("", p.Username, password.Reveal()))
		case c.SupportsAuth(sasl.Login):
			return c.Auth(sasl.NewLoginClient(p.Username, password.Reveal()))
		}
		return errors.New("the server offers no sign-in with a password")
	}
	return nil
}

func (r *Relay) connect(ctx context.Context, p *store.Provider, token string) (c *smtp.Client, tlsText string, err error) {
	conn, err := (&net.Dialer{Timeout: 30 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(p.Host, strconv.Itoa(p.Port)))
	if err != nil {
		return nil, "", &problem{"connect", err}
	}
	// The end of ctx also ends a conversation that hangs.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer func() {
		if err != nil {
			stop()
			conn.Close()
		}
	}()
	conf := &tls.Config{ServerName: p.Host, MinVersion: tls.VersionTLS12}
	if p.CertificateID != nil {
		pair, err := r.keyPair(ctx, *p.CertificateID)
		if err != nil {
			return nil, "", &problem{"tls", err}
		}
		// Somebody chose it for this server, so it goes there even if the server names other issuers.
		conf.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return pair, nil }
	}
	if p.CertSHA256 != "" {
		conf.InsecureSkipVerify = true // the fingerprint is checked instead
		conf.VerifyConnection = func(s tls.ConnectionState) error { return pinned(s.PeerCertificates, p.CertSHA256) }
	}
	switch p.TLSMode {
	case "implicit":
		t := tls.Client(conn, conf)
		hs, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := t.HandshakeContext(hs); err != nil {
			return nil, "", &problem{"tls", err}
		}
		c = smtp.NewClient(t)
	case "starttls":
		if c, err = smtp.NewClientStartTLS(conn, conf); err != nil {
			return nil, "", &problem{"tls", err}
		}
	default:
		c = smtp.NewClient(conn)
	}
	c.CommandTimeout, c.SubmissionTimeout = 2*time.Minute, 10*time.Minute
	if err := c.Hello(helloName(r.state.Load().host)); err != nil {
		return nil, "", &problem{"connect", err}
	}
	if s, ok := c.TLSConnectionState(); ok {
		tlsText = tls.VersionName(s.Version)
	}
	if err := r.signIn(c, p, token); err != nil {
		return nil, "", &problem{"auth", err}
	}
	return c, tlsText, nil
}

// helloName: a bare computer name is no domain, and some servers refuse it.
func helloName(host string) string {
	if strings.Contains(host, ".") || host == "localhost" {
		return host
	}
	return host + ".local"
}

func pinned(chain []*x509.Certificate, want string) error {
	if len(chain) > 0 {
		sum := sha256.Sum256(chain[0].Raw)
		got := hex.EncodeToString(sum[:])
		if got == want {
			return nil
		}
		return fmt.Errorf("the certificate has the fingerprint %s, not the one that was set", got)
	}
	return errors.New("the server sent no certificate")
}

// Test connects and signs in without sending anything. The provider need not be saved; password "" uses the stored one.
func (r *Relay) Test(ctx context.Context, p store.Provider) (tlsText string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	c, tlsText, err := r.open(ctx, &p)
	if err != nil {
		return "", err
	}
	c.Quit()
	return tlsText, nil
}

// send makes one attempt.
func (r *Relay) send(ctx context.Context, p *store.Provider, j *store.Job) (res store.Result, err error) {
	res = store.Result{Provider: p.Name, Outcome: store.Deferred, Start: time.Now(), Recipients: map[string]store.Recipient{}}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	c, tlsText, err := r.open(ctx, p)
	if err != nil {
		res.Reply = err.Error()
		return res, err
	}
	defer c.Close()
	res.TLS = tlsText

	refuse := func(step string, to []string, e error) {
		var s *smtp.SMTPError
		permanent := errors.As(e, &s) && s.Code >= 500
		res.Reply = reply(e)
		if !permanent {
			return
		}
		for _, a := range to {
			res.Recipients[a] = store.Recipient{Address: a, State: store.Failed, Reply: res.Reply, Policy: aboutPolicy(step, s), Dead: step == "RCPT" && noMailbox(s)}
		}
	}
	defer func() {
		if res.Outcome == store.Deferred && len(res.Recipients) == len(j.To) {
			res.Outcome = store.Failed
		}
	}()

	if j.UTF8 {
		if ok, _ := c.Extension("SMTPUTF8"); !ok {
			refuse("MAIL", j.To, say(550, smtp.EnhancedCode{5, 6, 7}, "The provider doesn't take addresses with international letters"))
			return res, nil
		}
	}
	data := message.Outgoing(j.Original, j.Added)
	if size, ok := c.MaxMessageSize(); ok && size > 0 && len(data) > size {
		refuse("MAIL", j.To, say(552, smtp.EnhancedCode{5, 3, 4}, fmt.Sprintf("The provider takes mail up to %d MB", size>>20)))
		return res, nil
	}
	if err := c.Mail(j.MailFrom, &smtp.MailOptions{UTF8: j.UTF8}); err != nil {
		refuse("MAIL", j.To, err)
		return res, nil
	}
	var open []string
	for _, to := range j.To {
		if err := c.Rcpt(to, nil); err != nil {
			refuse("RCPT", []string{to}, err)
			var s *smtp.SMTPError
			if !errors.As(err, &s) {
				return res, nil // the connection is gone
			}
			continue
		}
		open = append(open, to)
	}
	if len(open) == 0 {
		return res, nil
	}
	w, err := c.Data()
	if err != nil {
		refuse("DATA", open, err)
		return res, nil
	}
	if _, err := w.Write(data); err != nil {
		res.Reply = reply(err)
		return res, nil
	}
	answer, err := w.CloseWithResponse()
	var s *smtp.SMTPError
	switch {
	case err == nil:
		text := "250 " + answer.StatusText
		for _, to := range open {
			res.Recipients[to] = store.Recipient{Address: to, State: store.Sent, Reply: text}
		}
		if res.Outcome = store.Sent; res.Reply == "" {
			res.Reply = text
		}
	case errors.As(err, &s):
		refuse("DATA", open, err)
	default:
		res.Outcome, res.Reply = store.Uncertain, "No answer after the whole mail was sent: "+reply(err)
	}
	c.Quit()
	return res, nil
}
