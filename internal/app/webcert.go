package app

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/secret"
)

const (
	webCertFile = "web-certificate.pem" // certificate and key; delete it for a new one
	// Apple's systems refuse certificates that are valid for longer, even if somebody trusts them.
	webCertDays = 825
	webCertLeft = 30 * 24 * time.Hour
	sniffTime   = 10 * time.Second
)

// webCert is the self-signed certificate of the web interface. It is renewed while the program runs.
type webCert struct {
	file string
	log  *slog.Logger
	mu   sync.Mutex
	pair *tls.Certificate
	next time.Time // when to try again, if it couldn't be renewed
}

func (c *webCert) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.pair != nil && (now.Before(c.pair.Leaf.NotAfter.Add(-webCertLeft)) || now.Before(c.next)) {
		return c.pair, nil
	}
	if c.pair == nil {
		b, err := os.ReadFile(c.file)
		if err == nil {
			var pair tls.Certificate
			if pair, err = tls.X509KeyPair(b, b); err == nil && now.Before(pair.Leaf.NotAfter.Add(-webCertLeft)) {
				c.use(&pair)
				return c.pair, nil
			}
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			c.log.Warn("the certificate of the web interface can't be read; making a new one", "file", c.file, "error", err)
		}
	}
	c.next = now.Add(time.Hour)
	host, _ := os.Hostname()
	cert, key, err := relay.SelfSigned(webNames(host), ownAddresses(), now.AddDate(0, 0, webCertDays))
	if err == nil {
		var pair tls.Certificate
		if pair, err = tls.X509KeyPair([]byte(cert), []byte(key.Reveal())); err == nil {
			c.use(&pair)
		}
	}
	if err != nil {
		if c.pair != nil {
			c.log.Error("the certificate of the web interface can't be renewed", "error", err)
			return c.pair, nil
		}
		return nil, err
	}
	tmp := c.file + ".new"
	os.Remove(tmp) // left over from a start that didn't finish
	if err = secret.WritePrivateFile(tmp, cert+key.Reveal()); err == nil {
		err = os.Rename(tmp, c.file)
	}
	if err != nil {
		c.log.Warn("the certificate of the web interface can't be kept; the next start makes another", "error", err)
	}
	return c.pair, nil
}

// use logs the fingerprint, so that it can be compared with the one in the browser's warning.
func (c *webCert) use(p *tls.Certificate) {
	c.pair = p
	sum := sha256.Sum256(p.Leaf.Raw)
	c.log.Info("certificate of the web interface", "file", filepath.Base(c.file), "sha256", hex.EncodeToString(sum[:]), "until", p.Leaf.NotAfter.Format(time.DateOnly))
}

// webNames are the names under which this computer may be opened. A certificate can hold only plain ones.
func webNames(host string) []string {
	host = strings.ToLower(host)
	names := []string{"localhost"}
	if host == "" || host == "localhost" || strings.Trim(host, "abcdefghijklmnopqrstuvwxyz0123456789-.") != "" {
		return names
	}
	names = append([]string{host}, names...)
	if !strings.Contains(host, ".") {
		names = append(names, host+".local")
	}
	return names
}

func ownAddresses() []net.IP {
	list := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	at, _ := net.InterfaceAddrs()
	for _, a := range at {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			list = append(list, n.IP)
		}
	}
	return list
}

// split sorts the connections of one port into encrypted and plain ones, by their first byte.
func split(l net.Listener) (encrypted, plain net.Listener) {
	done := make(chan struct{})
	end := sync.OnceValue(func() error { close(done); return l.Close() })
	e := &half{l.Addr(), make(chan net.Conn), done, end}
	p := &half{l.Addr(), make(chan net.Conn), done, end}
	go func() {
		for {
			c, err := l.Accept()
			if errors.Is(err, net.ErrClosed) {
				_ = end()
				return
			}
			if err != nil { // such as too many open files
				select {
				case <-done:
				case <-time.After(100 * time.Millisecond):
				}
				continue
			}
			go func() {
				b := &peeked{Conn: c, r: bufio.NewReader(c)}
				_ = c.SetReadDeadline(time.Now().Add(sniffTime))
				first, err := b.r.Peek(1)
				_ = c.SetReadDeadline(time.Time{})
				if err != nil {
					c.Close()
					return
				}
				to := p
				if first[0] == 0x16 { // a TLS handshake
					to = e
				}
				select {
				case to.conns <- b:
				case <-done:
					c.Close()
				}
			}()
		}
	}()
	return e, p
}

type half struct {
	addr  net.Addr
	conns chan net.Conn
	done  chan struct{}
	end   func() error
}

func (h *half) Accept() (net.Conn, error) {
	select {
	case c := <-h.conns:
		return c, nil
	case <-h.done:
		return nil, net.ErrClosed
	}
}
func (h *half) Close() error   { return h.end() }
func (h *half) Addr() net.Addr { return h.addr }

type peeked struct {
	net.Conn
	r *bufio.Reader
}

func (p *peeked) Read(b []byte) (int, error) { return p.r.Read(b) }
