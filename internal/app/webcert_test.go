package app

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/relay"
)

func TestHTTPSWithoutSetup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	r := start(t, dir)
	at := strings.TrimPrefix(r.base, "http://")

	pool := x509.NewCertPool()
	b, err := os.ReadFile(filepath.Join(dir, webCertFile))
	if err != nil || !pool.AppendCertsFromPEM(b) {
		t.Fatal("no certificate", err)
	}
	if i, _ := os.Stat(filepath.Join(dir, webCertFile)); os.PathSeparator == '/' && i.Mode().Perm() != 0o600 {
		t.Fatal(i.Mode())
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}, ForceAttemptHTTP2: true}}
	res, err := client.Get("https://" + at + "/healthz")
	if err != nil || res.StatusCode != 200 || res.ProtoMajor != 2 {
		t.Fatal(res, err)
	}
	res.Body.Close()
	// A session over HTTPS has a cookie that never goes over plain HTTP.
	b, _ = os.ReadFile(filepath.Join(dir, passwordFile))
	res, err = client.Post("https://"+at+"/api/session", "application/json", strings.NewReader(fmt.Sprintf(`{"username":"admin","password":%q}`, strings.TrimSpace(string(b)))))
	if err != nil || res.StatusCode != 200 || len(res.Cookies()) != 1 || !res.Cookies()[0].Secure {
		t.Fatal(res, err)
	}
	res.Body.Close()
	r.want(401, "GET", "/api/dashboard", nil) // plain HTTP still answers
	client.CloseIdleConnections()

	// Neither a silent connection nor one that stays open holds up the end.
	silent, err := net.Dial("tcp", at)
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	before, _ := os.ReadFile(filepath.Join(dir, webCertFile))
	began := time.Now()
	if err := r.stop(); err != nil || time.Since(began) > 8*time.Second {
		t.Fatal(err, time.Since(began))
	}
	start(t, dir).stop()
	if after, _ := os.ReadFile(filepath.Join(dir, webCertFile)); string(after) != string(before) {
		t.Fatal("another certificate after a restart")
	}
}

func TestWebCertificateIsRenewed(t *testing.T) {
	file := filepath.Join(t.TempDir(), webCertFile)
	log := slog.New(slog.NewTextHandler(t.Output(), nil))
	left := func(c *webCert) time.Duration {
		p, err := c.get(nil)
		if err != nil {
			t.Fatal(err)
		}
		return time.Until(p.Leaf.NotAfter)
	}
	const long = 800 * 24 * time.Hour
	put := func(until time.Time) {
		cert, key, err := relay.SelfSigned([]string{"old"}, nil, until)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(cert+key.Reveal()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(time.Now().Add(webCertLeft + 24*time.Hour))
	c := &webCert{file: file, log: log}
	if left(c) > long {
		t.Fatal("a good certificate was replaced")
	}
	put(time.Now().Add(24 * time.Hour))
	c = &webCert{file: file, log: log}
	if left(c) < long {
		t.Fatal("not renewed at the start")
	}
	c.pair.Leaf.NotAfter = time.Now().Add(24 * time.Hour) // time passed while it ran
	c.next = time.Time{}
	if left(c) < long {
		t.Fatal("not renewed while running")
	}
	os.WriteFile(file, []byte("damaged"), 0o600)
	if left(&webCert{file: file, log: log}) < long {
		t.Fatal("no new one for a damaged file")
	}
	// Without a place to keep it, there is still HTTPS.
	if left(&webCert{file: filepath.Join(file, "no", "folder"), log: log}) < long {
		t.Fatal("no certificate")
	}
}

func TestWebNames(t *testing.T) {
	for host, want := range map[string]string{
		"": "localhost", "BÜRO": "localhost", "Mail": "mail localhost mail.local", "mail.example.com": "mail.example.com localhost",
	} {
		if got := strings.Join(webNames(host), " "); got != want {
			t.Errorf("%q: %q", host, got)
		}
	}
}

func TestPlainHTTPIfWanted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	start(t, dir).stop()
	file := filepath.Join(dir, "config.yaml")
	b, _ := os.ReadFile(file)
	off := strings.Replace(string(b), "# self_signed: false", "self_signed: false", 1)
	if off == string(b) {
		t.Fatal("config.yaml doesn't mention it")
	}
	os.WriteFile(file, []byte(off), 0o600)
	r := start(t, dir)
	r.want(401, "GET", "/api/dashboard", nil)
	c, err := net.Dial("tcp", strings.TrimPrefix(r.base, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := tls.Client(c, &tls.Config{InsecureSkipVerify: true}).Handshake(); err == nil {
		t.Fatal("HTTPS although it is off")
	}
}
