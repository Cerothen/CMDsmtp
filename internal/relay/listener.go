package relay

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
	"golang.org/x/net/netutil"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/rules"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// server is a listener at work.
type server struct {
	conf store.Listener
	cert int64 // version of its certificate
	smtp *smtp.Server
	addr net.Addr
}

// Bodies up to this size stay in memory while they arrive, larger ones go to a file.
const spoolAt = 1 << 20

// Only a few mails are unpacked at once, however many are coming in.
var working = make(chan struct{}, 4)

// applyListeners stops what changed and starts what is new. The caller holds r.reload.
func (r *Relay) applyListeners(ctx context.Context) {
	s := r.state.Load()
	certs, err := r.Core.Certificates(ctx)
	if err != nil {
		r.Log.Error("certificates can't be read", "error", err)
		return
	}
	version := func(l store.Listener) int64 {
		for _, c := range certs {
			if l.CertificateID != nil && c.ID == *l.CertificateID {
				return c.Version
			}
		}
		return 0
	}
	for id, srv := range r.servers {
		if l, ok := s.listeners[id]; !ok || !l.Enabled || l != srv.conf && !same(l, srv.conf) || version(l) != srv.cert {
			delete(r.servers, id)
			r.drain(srv, 5*time.Minute)
		}
	}
	for id, l := range s.listeners {
		if !l.Enabled {
			r.setStatus(id, "")
			continue
		}
		if r.servers[id] != nil {
			continue
		}
		srv, err := r.listen(ctx, l, certs)
		if err != nil {
			r.Log.Error("listener doesn't work", "listener", l.Name, "error", err)
			r.setStatus(id, err.Error())
			continue
		}
		srv.cert = version(l)
		r.servers[id] = srv
		r.setStatus(id, "")
		r.Log.Info("listening for mail", "listener", l.Name, "address", srv.addr.String(), "tls", l.TLSMode, "auth", l.AuthMode)
	}
	r.Changed("listeners")
}

// same ignores what changes with every save.
func same(a, b store.Listener) bool {
	ca, cb := a.CertificateID, b.CertificateID
	if (ca == nil) != (cb == nil) || ca != nil && *ca != *cb {
		return false
	}
	a.CertificateID, b.CertificateID = nil, nil
	a.Version, b.Version, a.UpdatedAt, b.UpdatedAt = 0, 0, 0, 0
	return a == b
}

// drain frees the address at once. Mail that is just coming in gets time to end.
func (r *Relay) drain(srv *server, d time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	freed := make(chan struct{})
	go func() {
		defer cancel()
		time.AfterFunc(50*time.Millisecond, func() { close(freed) })
		if srv.smtp.Shutdown(ctx) != nil {
			srv.smtp.Close()
		}
	}()
	<-freed // Shutdown closes the socket first
}

func (r *Relay) stopListeners(d time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	for id, srv := range r.servers {
		if srv.smtp.Shutdown(ctx) != nil {
			srv.smtp.Close()
		}
		delete(r.servers, id)
	}
}

func (r *Relay) listen(ctx context.Context, l store.Listener, certs []store.Certificate) (*server, error) {
	srv := smtp.NewServer(smtp.BackendFunc(func(c *smtp.Conn) (smtp.Session, error) { return r.newSession(c, l) }))
	srv.Domain = r.state.Load().host
	srv.MaxMessageBytes = int64(l.MaxSizeMB) << 20
	srv.MaxRecipients = l.MaxRecipients
	srv.ReadTimeout = time.Duration(l.TimeoutSeconds) * time.Second
	srv.WriteTimeout = srv.ReadTimeout
	srv.EnableSMTPUTF8 = true
	srv.AllowInsecureAuth = l.TLSMode == "none"
	srv.ErrorLog = slog.NewLogLogger(r.Log.Handler(), slog.LevelDebug)
	if l.TLSMode != "none" {
		cert, err := r.certificate(ctx, l, certs)
		if err != nil {
			return nil, err
		}
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{*cert}, MinVersion: tls.VersionTLS12}
		switch l.ClientCerts { // who it is, is decided by the fingerprint, not by who signed it
		case "optional":
			srv.TLSConfig.ClientAuth = tls.RequestClientCert
		case "required":
			srv.TLSConfig.ClientAuth = tls.RequireAnyClientCert
		}
	}
	raw, err := net.Listen("tcp", l.Bind)
	if err != nil {
		return nil, err
	}
	ln := behindProxy(netutil.LimitListener(raw, l.MaxConnections), l.TrustedProxies)
	if l.TLSMode == "implicit" {
		ln = tls.NewListener(ln, srv.TLSConfig)
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, net.ErrClosed) {
			r.Log.Error("listener stopped", "listener", l.Name, "error", err)
			r.setStatus(l.ID, err.Error())
		}
	}()
	return &server{conf: l, smtp: srv, addr: raw.Addr()}, nil
}

const selfMadeName = "Self-signed"

// certificate returns the one a listener names, or the relay's own.
func (r *Relay) certificate(ctx context.Context, l store.Listener, certs []store.Certificate) (*tls.Certificate, error) {
	for _, c := range certs {
		if l.CertificateID != nil && c.ID == *l.CertificateID || l.CertificateID == nil && c.SelfMade {
			return r.openPair(&c)
		}
	}
	certPEM, key, err := selfSigned(r.state.Load().host)
	if err != nil {
		return nil, err
	}
	c := store.Certificate{Name: selfMadeName, CertPEM: certPEM, SelfMade: true}
	if err := r.Core.SaveCertificate(ctx, &c, func(id int64) []byte { return r.Box.Seal(key, "certificates", fmt.Sprint(id), "key") }); err != nil {
		var t *store.Taken
		if !errors.As(err, &t) {
			return nil, err
		}
		// Another listener made it just now, or somebody took the name. The connection is encrypted either way.
	}
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(key.Reveal()))
	return &pair, err
}

func (r *Relay) openPair(c *store.Certificate) (*tls.Certificate, error) {
	key, err := r.Box.Open(c.KeySealed, "certificates", fmt.Sprint(c.ID), "key")
	if err != nil {
		return nil, fmt.Errorf("certificate %s: %w", c.Name, err)
	}
	pair, err := tls.X509KeyPair([]byte(c.CertPEM), []byte(key.Reveal()))
	return &pair, err
}

func (r *Relay) keyPair(ctx context.Context, id int64) (*tls.Certificate, error) {
	cs, err := r.Core.Certificates(ctx)
	if err != nil {
		return nil, err
	}
	for i := range cs {
		if cs[i].ID == id {
			return r.openPair(&cs[i])
		}
	}
	return nil, errors.New("its client certificate is gone")
}

func selfSigned(host string) (certPEM string, key secret.Text, err error) {
	return SelfSigned([]string{host, "localhost"}, nil, time.Now().AddDate(10, 0, 0))
}

// SelfSigned makes a certificate for the names, the first of which is its own, and addresses.
func SelfSigned(names []string, ips []net.IP, until time.Time) (certPEM string, key secret.Text, err error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return "", "", err
	}
	t := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: names[0]}, DNSNames: names, IPAddresses: ips,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: until,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, &t, &t, &k.PublicKey, k)
	if err != nil {
		return "", "", err
	}
	kb, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return "", "", err
	}
	enc := func(kind string, b []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: b}))
	}
	return enc("CERTIFICATE", der), secret.Text(enc("PRIVATE KEY", kb)), nil
}

func say(code int, enhanced smtp.EnhancedCode, text string) *smtp.SMTPError {
	return &smtp.SMTPError{Code: code, EnhancedCode: enhanced, Message: text}
}

var (
	errLater      = say(451, smtp.EnhancedCode{4, 3, 0}, "Try again later")
	errNoProvider = say(451, smtp.EnhancedCode{4, 3, 5}, "This relay has no provider to send with yet")
	errWaiting    = say(451, smtp.EnhancedCode{4, 7, 1}, "This client waits for approval")
	errDenied     = say(550, smtp.EnhancedCode{5, 7, 1}, "This client may not send mail here")
	errNeedTLS    = say(530, smtp.EnhancedCode{5, 7, 0}, "Must issue a STARTTLS command first")
	errNeedAuth   = say(530, smtp.EnhancedCode{5, 7, 0}, "Authentication required")
	errWrongAuth  = say(535, smtp.EnhancedCode{5, 7, 8}, "Authentication credentials invalid")
	errTooMany    = say(454, smtp.EnhancedCode{4, 7, 0}, "Too many wrong passwords, try again later")
	errAddress    = say(501, smtp.EnhancedCode{5, 1, 3}, "This address can't be used")
	errLoop       = say(554, smtp.EnhancedCode{5, 4, 6}, "Mail loop: this message was here before")
	errQuota      = say(451, smtp.EnhancedCode{4, 7, 0}, "This client has reached its limit, try again later")
	errQuotaRcpt  = say(452, smtp.EnhancedCode{4, 5, 3}, "This client has reached its limit of recipients for now")
	errNeedCert   = say(550, smtp.EnhancedCode{5, 7, 1}, "This certificate belongs to no client")
	errHeldFull   = say(452, smtp.EnhancedCode{4, 3, 1}, "Too much mail of this client waits for approval")
)

// session is one conversation. It keeps the listener's settings from when it began.
type session struct {
	r      *Relay
	conn   *smtp.Conn
	l      store.Listener
	ip     netip.Addr
	user   *store.Client // set by SMTP AUTH
	cert   bool          // known by its certificate
	client *store.Client
	from   string
	utf8   bool
	to     []string
}

func (r *Relay) newSession(c *smtp.Conn, l store.Listener) (smtp.Session, error) {
	at, err := netip.ParseAddrPort(c.Conn().RemoteAddr().String())
	if err != nil {
		return nil, errLater
	}
	return &session{r: r, conn: c, l: l, ip: at.Addr().Unmap().WithZone("")}, nil
}

func (s *session) Reset()        { s.from, s.to, s.client, s.utf8 = "", nil, nil, false }
func (s *session) Logout() error { return nil }

func (s *session) tls() bool { _, ok := s.conn.TLSConnectionState(); return ok }

func (s *session) AuthMechanisms() []string {
	if s.l.AuthMode == "none" {
		return nil
	}
	return []string{sasl.Plain, sasl.Login}
}

func (s *session) Auth(mech string) (sasl.Server, error) {
	if s.l.AuthMode == "none" {
		return nil, smtp.ErrAuthUnsupported
	}
	switch mech {
	case sasl.Plain:
		return sasl.NewPlainServer(func(_, user, password string) error { return s.signIn(user, password) }), nil
	case sasl.Login:
		return &loginServer{check: s.signIn}, nil
	}
	return nil, smtp.ErrAuthUnknownMechanism
}

func (s *session) signIn(user, password string) error {
	ip := s.ip.String()
	if s.r.Limiter.Wait(ip) > 0 {
		return errTooMany
	}
	c, id := s.r.state.Load().clients.byPassword(user, s.r.Box.HashToken(password))
	if c == nil {
		s.r.Limiter.Failed(ip)
		s.r.Log.Warn("wrong SMTP password", "ip", ip, "listener", s.l.Name)
		return errWrongAuth
	}
	s.r.Limiter.Succeeded(ip)
	s.user = c
	s.r.seen(c, id)
	return nil
}

// loginServer is the old LOGIN way, which many devices still use.
type loginServer struct {
	check func(user, password string) error
	step  int
	user  string
}

func (a *loginServer) Next(in []byte) ([]byte, bool, error) {
	a.step++
	switch {
	case a.step == 1 && in == nil:
		return []byte("Username:"), false, nil
	case a.step <= 2 && a.user == "":
		a.user, a.step = string(in), 2
		return []byte("Password:"), false, nil
	case a.step == 3:
		return nil, true, a.check(a.user, string(in))
	}
	return nil, true, sasl.ErrUnexpectedClientResponse
}

func (s *session) Mail(from string, o *smtp.MailOptions) error {
	if s.l.TLSMode == "starttls_required" && !s.tls() {
		return errNeedTLS
	}
	if from != "" && !message.ValidAddress(from) {
		return errAddress
	}
	st := s.r.state.Load()
	c := s.user
	known := s.byCertificate(st)
	s.cert = c == nil && known != nil
	switch {
	case s.l.ClientCerts == "required" && known == nil:
		return errNeedCert
	case s.l.AuthMode == "required" && c == nil && known == nil:
		return errNeedAuth
	}
	if s.cert {
		c = known
	} else if c != nil {
		// Somebody may have changed or deleted the client since it signed in.
		now := st.clients.users[lower(c.Username)]
		if now == nil || now.ID != c.ID {
			return errDenied
		}
		c = now
	} else if c = s.r.byDevice(st, s.ip); c == nil {
		var err error
		if c, err = s.r.meet(context.Background(), s.ip); err != nil {
			s.r.Log.Error("new client not saved", "ip", s.ip, "error", err)
			return errLater
		}
		if c == nil {
			return errWaiting
		}
	}
	switch {
	case c.State == denied:
		return errDenied
	case c.State == pending && s.l.UnknownClients != "hold":
		s.r.seen(c, 0)
		return errWaiting
	case c.State == pending:
		n, err := s.r.Mail.HeldBy(context.Background(), c.ID)
		if err != nil {
			return errLater
		}
		if n >= maxHeld {
			return errHeldFull
		}
	}
	if !st.ready() && !c.Capture && len(st.routes) == 0 {
		return errNoProvider
	}
	if s.r.quotas.room(context.Background(), c.ID, clientLimits(c)...) <= 0 {
		s.r.Log.Warn("client reached its limit", "client", c.Name)
		s.r.limited(c)
		return errQuota
	}
	s.r.seen(c, 0)
	s.client, s.from, s.utf8 = c, from, o != nil && o.UTF8
	return nil
}

func (s *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	if !message.ValidAddress(to) {
		return errAddress
	}
	if s.r.quotas.room(context.Background(), s.client.ID, clientLimits(s.client)...) <= len(s.to) {
		return errQuotaRcpt
	}
	s.to = append(s.to, to)
	return nil
}

func (s *session) Data(in io.Reader) error {
	b, err := receive(in)
	if err != nil {
		var known *smtp.SMTPError
		if !errors.As(err, &known) && !errors.Is(err, io.ErrUnexpectedEOF) {
			s.r.Log.Warn("mail not received", "client", s.client.Name, "error", err)
		}
		return err
	}
	defer b.Close()
	working <- struct{}{}
	defer func() { <-working }()
	original, err := b.bytes()
	if err != nil {
		s.r.Log.Error("mail not stored", "error", err)
		return errLater
	}
	return s.accept(original)
}

func (s *session) accept(original []byte) error {
	r, at := s.r, s.r.now()
	info := message.Inspect(original)
	passed := 0
	for _, t := range info.Traces {
		if t == r.instance {
			passed++
		}
	}
	if passed >= 2 || info.Received >= 100 {
		r.Log.Warn("mail loop stopped", "client", s.client.Name, "from", s.from, "subject", info.Subject)
		return errLoop
	}
	auth, state := "address", store.Queued
	if s.user != nil {
		auth = "password"
	} else if s.cert {
		auth = "certificate"
	}
	// The client may have been approved or denied while the mail came in.
	c := s.client
	st := r.state.Load()
	if now := st.clients.byID(c.ID); now != nil {
		c = now
	}
	switch c.State {
	case denied:
		return errDenied
	case pending:
		state = store.Held
	}
	if !r.quotas.take(context.Background(), c.ID, len(s.to), clientLimits(c)...) {
		r.limited(c)
		return errQuota
	}
	env := rules.Envelope{Listener: s.l.Name, Tag: s.l.Tag, Client: c.Name, Auth: auth, MailFrom: s.from, IP: s.ip, To: s.to}
	p := r.prepare(st, original, env, message.Hop{Helo: s.conn.Hostname(), IP: s.ip.String(), Host: st.host, Trace: r.instance, TLS: s.tls(), Auth: s.user != nil || s.cert, At: at})
	ways := make([]store.Way, len(p.ways))
	// Many programs ask for international letters without using any. A provider without them can take that mail.
	head, _, _ := bytes.Cut(original, []byte("\r\n\r\n"))
	refused, utf8 := 0, s.utf8 && foreign(string(head)) || foreign(s.from) || slices.ContainsFunc(s.to, foreign)
	for i, w := range p.ways {
		switch {
		case state == store.Held:
			w.State = state
		case c.Capture:
			w.State, w.Refused = store.Captured, nil
		}
		if w.State == store.Queued && !st.sendable(w.Way) {
			r.quotas.add(c.ID, -len(s.to))
			return errNoProvider
		}
		refused += len(w.Refused)
		utf8 = utf8 || foreign(w.MailFrom) || slices.ContainsFunc(w.To, foreign)
		ways[i] = w.Way
	}
	m := store.Message{ReceivedAt: at.UnixMilli(), ListenerName: s.l.Name, ClientID: c.ID, ClientName: c.Name, ClientIP: s.ip.String(), Auth: auth, Helo: clip(s.conn.Hostname()),
		MailFrom: s.from, HeaderFrom: info.From, Subject: info.Subject, MessageID: p.messageID, Size: int64(len(original)), UTF8: utf8, Added: p.added, HasSecrets: info.Secrets}
	if err := r.Mail.AddMessage(context.Background(), &m, original, ways...); err != nil {
		r.quotas.add(c.ID, -len(s.to))
		r.Log.Error("mail not stored", "client", c.Name, "error", err)
		return errLater
	}
	r.Log.Info("mail accepted", "id", m.ID, "client", c.Name, "from", s.from, "recipients", len(s.to), "size", m.Size, "ways", len(ways), "suppressed", refused)
	r.queue.wake()
	r.Changed("mail")
	return nil
}

func (r *Relay) limited(c *store.Client) {
	r.notify(EventLimit, "limit "+c.Name, c.Name+" has reached its limit", "Its mail is put off until there is room again. The limits are in the window of the client.")
}

func foreign(s string) bool { return strings.ContainsFunc(s, func(r rune) bool { return r > '~' }) }

func lower(s string) string { return string(bytes.ToLower([]byte(s))) }

func clip(s string) string {
	if r := []rune(s); len(r) > 255 {
		return string(r[:255])
	}
	return s
}

// spool holds a mail that is coming in.
type spool struct {
	mem  bytes.Buffer
	file *os.File
}

func receive(in io.Reader) (*spool, error) {
	s := &spool{}
	n, err := io.CopyN(&s.mem, in, spoolAt)
	if err == io.EOF {
		return s, nil
	}
	if err != nil || n < spoolAt {
		return nil, err
	}
	if s.file, err = os.CreateTemp("", "cmdsmtp-*"); err != nil {
		return nil, errLater
	}
	if _, err := io.Copy(s.file, in); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *spool) bytes() ([]byte, error) {
	if s.file == nil {
		return s.mem.Bytes(), nil
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	rest, err := io.ReadAll(s.file)
	return append(s.mem.Bytes(), rest...), err
}

func (s *spool) Close() {
	if s.file != nil {
		s.file.Close()
		os.Remove(s.file.Name())
	}
}
