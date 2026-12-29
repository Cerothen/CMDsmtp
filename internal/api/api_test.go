package api

import (
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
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

func TestCell(t *testing.T) {
	if cell("=1+1") != "'=1+1" || cell("fine") != "fine" || cell("") != "" {
		t.Fatal("formulas")
	}
}

func TestPreferences(t *testing.T) {
	for p, ok := range map[Preferences]bool{
		{}:                               true,
		{Theme: "ember", Language: "de"}: true,
		{Language: "tlh"}:                false,
		{Theme: strings.Repeat("x", 41)}: false,
	} {
		if (p.check() == nil) != ok {
			t.Errorf("%+v: %v", p, p.check())
		}
	}
}
