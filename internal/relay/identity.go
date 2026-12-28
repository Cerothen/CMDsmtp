package relay

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	proxyproto "github.com/pires/go-proxyproto"

	"github.com/Cerothen/CMDsmtp/internal/store"
)

// byCertificate returns the client whose certificate came with the connection. The handshake has proved
// that the other side holds its key.
func (s *session) byCertificate(st *state) *store.Client {
	if s.l.ClientCerts == "none" {
		return nil
	}
	c, ok := s.conn.TLSConnectionState()
	if !ok || len(c.PeerCertificates) == 0 {
		return nil
	}
	sum := sha256.Sum256(c.PeerCertificates[0].Raw)
	return st.clients.certs[hex.EncodeToString(sum[:])]
}

// behindProxy reads who really connects from the PROXY header of the trusted proxies, which must send one.
// Anybody else who sends such a header is cut off, since it could name any address.
func behindProxy(ln net.Listener, trusted string) net.Listener {
	var nets []netip.Prefix
	for _, n := range strings.Fields(trusted) {
		if p, err := netip.ParsePrefix(n); err == nil {
			nets = append(nets, p)
		}
	}
	if len(nets) == 0 {
		return ln
	}
	return &proxied{ln, nets}
}

type proxied struct {
	net.Listener
	trusted []netip.Prefix
}

func (l *proxied) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	at, err := netip.ParseAddrPort(c.RemoteAddr().String())
	ip := at.Addr().Unmap().WithZone("")
	if err == nil && slices.ContainsFunc(l.trusted, func(p netip.Prefix) bool { return p.Contains(ip) }) {
		return proxyproto.NewConn(c, proxyproto.WithPolicy(proxyproto.REQUIRE), proxyproto.SetReadHeaderTimeout(10*time.Second)), nil
	}
	return &direct{Conn: c}, nil
}

// direct is a connection that may not have a PROXY header.
type direct struct {
	net.Conn
	start []byte // while it still looks like one
	done  bool
}

var headers = [][]byte{[]byte("PROXY "), []byte("\r\n\r\n\x00\r\nQUIT\n")}

func (c *direct) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if c.done {
		return n, err
	}
	c.start = append(c.start, b[:min(n, 12)]...)
	c.done = true
	for _, h := range headers {
		if bytes.HasPrefix(c.start, h) {
			c.Conn.Close()
			return 0, errors.New("PROXY header from an address that is no trusted proxy")
		}
		if bytes.HasPrefix(h, c.start) {
			c.done = false
		}
	}
	return n, err
}
