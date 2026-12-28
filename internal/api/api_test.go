package api

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestClientIP(t *testing.T) {
	s := &Server{proxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}}
	for _, c := range []struct{ from, header, want string }{
		{"192.0.2.1:5", "", "192.0.2.1"},
		{"192.0.2.1:5", "1.1.1.1", "192.0.2.1"},        // not a proxy we trust
		{"10.0.0.2:5", "1.1.1.1", "1.1.1.1"},           // one proxy
		{"10.0.0.2:5", "6.6.6.6, 1.1.1.1", "1.1.1.1"},  // the sender made up the first
		{"10.0.0.2:5", "1.1.1.1, 10.0.0.3", "1.1.1.1"}, // two proxies
		{"10.0.0.2:5", "nonsense", "10.0.0.2"},
		{"[::ffff:10.0.0.2]:5", "1.1.1.1", "1.1.1.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.from
		if c.header != "" {
			r.Header.Set("X-Forwarded-For", c.header)
		}
		if got := s.clientIP(r); got != c.want {
			t.Errorf("%s with %q: %s instead of %s", c.from, c.header, got, c.want)
		}
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := newLimiter()
	l.now = func() time.Time { return now }
	for range freeAttempts - 1 {
		l.failed("2001:db8::1")
	}
	if l.wait("2001:db8::1") != 0 {
		t.Fatal("waits too early")
	}
	l.failed("2001:db8::2")
	if l.wait("2001:db8::3") != 5*time.Second {
		t.Fatal("the same network doesn't wait:", l.wait("2001:db8::3"))
	}
	for range 100 {
		l.failed("2001:db8::1")
	}
	if l.wait("2001:db8::1") != longestWait {
		t.Fatal(l.wait("2001:db8::1"))
	}
	now = now.Add(2 * forgetAfter)
	l.failed("2001:db8::1")
	if l.wait("2001:db8::1") != 0 {
		t.Fatal("never forgets")
	}
}

func TestCell(t *testing.T) {
	if cell("=1+1") != "'=1+1" || cell("fine") != "fine" || cell("") != "" {
		t.Fatal("formulas")
	}
}
