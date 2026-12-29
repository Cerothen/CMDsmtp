package api

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/Cerothen/CMDsmtp/internal/config"
)

func TestPagesMoveToHTTPS(t *testing.T) {
	const page = "text/html,*/*"
	s := &Server{Options: Options{Config: &config.Config{}}, proxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")}}
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for _, c := range []struct {
		what, from, method, url, accept, header, proto, to string
	}{
		{"a browser", "192.0.2.1:5", "GET", "http://relay:8025/mail?a=b", page, "", "HTTP/1.1", "https://relay:8025/mail?a=b"},
		{"two slashes", "192.0.2.1:5", "GET", "http://relay:8025//evil.example", page, "", "HTTP/1.1", "https://relay:8025//evil.example"},
		{"a script", "192.0.2.1:5", "GET", "http://relay:8025/api/mail", "*/*", "", "HTTP/1.1", ""},
		{"the return of a sign-in", "192.0.2.1:5", "GET", "http://relay:8025/api/oidc/return?code=1", page, "", "HTTP/1.1", ""},
		{"a change", "192.0.2.1:5", "POST", "http://relay:8025/", page, "", "HTTP/1.1", ""},
		{"this computer", "127.0.0.1:5", "GET", "http://relay:8025/", page, "", "HTTP/1.1", ""},
		{"localhost of a container", "172.17.0.1:5", "GET", "http://localhost:8025/", page, "", "HTTP/1.1", ""},
		{"a trusted proxy", "10.0.0.2:5", "GET", "http://relay:8025/", page, "", "HTTP/1.1", ""},
		{"a proxy nobody entered", "192.0.2.1:5", "GET", "http://relay:8025/", page, "X-Forwarded-Proto", "HTTP/1.1", ""},
		{"a simple proxy", "192.0.2.1:5", "GET", "http://relay:8025/", page, "", "HTTP/1.0", ""},
	} {
		r := httptest.NewRequest(c.method, c.url, nil)
		r.RemoteAddr = c.from
		r.Proto = c.proto
		r.ProtoMajor, r.ProtoMinor, _ = http.ParseHTTPVersion(c.proto)
		r.Header.Set("Accept", c.accept)
		if c.header != "" {
			r.Header.Set(c.header, "https")
		}
		w := httptest.NewRecorder()
		s.encrypt(ok).ServeHTTP(w, r)
		if got := w.Header().Get("Location"); got != c.to {
			t.Errorf("%s: %q instead of %q", c.what, got, c.to)
		}
	}
	r := httptest.NewRequest("GET", "https://relay:8025/", nil)
	r.Header.Set("Accept", page)
	w := httptest.NewRecorder()
	if s.encrypt(ok).ServeHTTP(w, r); w.Code != 200 {
		t.Error("HTTPS leads somewhere else")
	}
}
