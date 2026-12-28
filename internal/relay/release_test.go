package relay

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-msgauth/dkim"

	"github.com/Cerothen/CMDsmtp/internal/neighbor"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// A receiver that knows the DNS record accepts the signature, also after a rule changed the mail.
func TestDKIM(t *testing.T) {
	r := newWorld(t)
	text, err := NewDKIMKey()
	r.ok(err)
	k, err := ParseDKIMKey(text)
	r.ok(err)
	public, err := DKIMPublic(k)
	r.ok(err)
	key := store.DKIMKey{Domain: "example.com", Selector: "relay", Enabled: true, Public: public}
	r.ok(r.Core.SaveDKIMKey(t.Context(), &key, func(int64) []byte { return r.Box.Seal(text, "dkim_keys", "1", "key") }))
	r.ok(r.Reload(t.Context()))
	record, value := DKIMRecord(key)
	for from, signed := range map[string]bool{"Me <me@example.com>": true, "me@Shop.Example.com": true, "me@example.org": false, "me@badexample.com": false} {
		mail := []byte("From: " + from + "\r\nTo: you@example.net\r\nBcc: secret@example.net\r\nSubject: Hello\r\n\r\nLine  with spaces \nand a bare end\r\n\r\n\r\n")
		out, err := r.Try(Sample{IP: netip.MustParseAddr("127.0.0.1"), Auth: "address", MailFrom: "a@b.example", To: []string{"you@example.net"}, Original: mail})
		r.ok(err)
		list, err := dkim.VerifyWithOptions(bytes.NewReader(out[0].Bytes), &dkim.VerifyOptions{LookupTXT: func(name string) ([]string, error) {
			if name != record {
				t.Errorf("asked for %s", name)
			}
			return []string{value}, nil
		}})
		r.ok(err)
		if signed != (len(list) == 1) || signed && (list[0].Err != nil || list[0].Domain != "example.com") {
			t.Errorf("%s: %+v", from, list)
		}
		if signed && !bytes.HasPrefix(out[0].Bytes, []byte("DKIM-Signature:")) {
			t.Error("the signature isn't on top")
		}
	}
}

// A device is recognized by its MAC address, whatever address it has today.
func TestMAC(t *testing.T) {
	r := newWorld(t)
	here := netip.MustParseAddr("192.0.2.7")
	r.Neighbors = neighbor.Fake(map[netip.Addr]string{here: "00:1a:2b:3c:4d:5e"})
	device := store.Client{Name: "Scanner", State: approved, MACs: []string{"00:1a:2b:3c:4d:5e"}}
	r.ok(r.Core.SaveClient(t.Context(), &device))
	r.ok(r.Core.SaveClient(t.Context(), &store.Client{Name: "Everything", State: approved, Networks: []string{"192.0.2.0/24"}}))
	r.ok(r.Reload(t.Context()))
	st := r.Relay.state.Load()
	if c := r.byDevice(st, here); c == nil || c.Name != "Scanner" {
		t.Error(c)
	}
	if c := r.byDevice(st, netip.MustParseAddr("192.0.2.8")); c == nil || c.Name != "Everything" {
		t.Error(c)
	}
	err := r.Core.SaveClient(t.Context(), &store.Client{Name: "Twin", State: approved, MACs: device.MACs})
	if x, ok := err.(*store.Taken); !ok || x.Field != "macs" {
		t.Error(err)
	}
}

// certifier is a small ACME service. It asks the relay for the answer, as a real one does.
func certifier(t *testing.T, asks string) *httptest.Server {
	ca, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Root"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	valid, issued := false, ""
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		var jws struct{ Payload string }
		json.NewDecoder(q.Body).Decode(&jws)
		payload, _ := base64.RawURLEncoding.DecodeString(jws.Payload)
		w.Header().Set("Replay-Nonce", rand.Text())
		out := func(code int, v any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(v)
		}
		state := "pending"
		if valid {
			state = "valid"
		}
		switch q.URL.Path {
		case "/dir":
			out(200, map[string]any{"newNonce": srv.URL + "/nonce", "newAccount": srv.URL + "/account", "newOrder": srv.URL + "/order", "revokeCert": srv.URL + "/x", "keyChange": srv.URL + "/x"})
		case "/account":
			w.Header().Set("Location", srv.URL+"/account/1")
			code := 201
			if strings.Contains(string(payload), "onlyReturnExisting") {
				code = 200
			}
			out(code, map[string]any{"status": "valid"})
		case "/order", "/order/1":
			w.Header().Set("Location", srv.URL+"/order/1")
			o := map[string]any{"status": state, "authorizations": []string{srv.URL + "/authz"}, "finalize": srv.URL + "/finalize", "identifiers": []any{}}
			if valid && issued == "" {
				o["status"] = "ready"
			}
			if issued != "" {
				o["certificate"] = srv.URL + "/cert"
			}
			code := 200
			if q.URL.Path == "/order" {
				code = 201
			}
			out(code, o)
		case "/authz":
			out(200, map[string]any{"status": state, "identifier": map[string]string{"type": "dns", "value": "mail.example.com"}, "challenges": []any{map[string]string{"type": "http-01", "url": srv.URL + "/challenge", "token": "tok", "status": state}}})
		case "/challenge":
			res, err := http.Get("http://" + asks + "/.well-known/acme-challenge/tok")
			if err != nil {
				out(400, map[string]any{"type": "urn:ietf:params:acme:error:connection", "detail": "nobody answers", "status": 400})
				return
			}
			b, _ := io.ReadAll(res.Body)
			valid = strings.HasPrefix(string(b), "tok.")
			out(200, map[string]any{"type": "http-01", "url": srv.URL + "/challenge", "token": "tok", "status": "processing"})
		case "/finalize":
			var in struct{ CSR string }
			json.Unmarshal(payload, &in)
			der, _ := base64.RawURLEncoding.DecodeString(in.CSR)
			csr, err := x509.ParseCertificateRequest(der)
			if err != nil {
				t.Error(err)
				return
			}
			c := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: csr.DNSNames, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(90 * 24 * time.Hour)}
			b, _ := x509.CreateCertificate(rand.Reader, c, root, csr.PublicKey, ca)
			issued = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b}))
			// No Location here: not every service sends one.
			out(200, map[string]any{"status": "processing", "certificate": srv.URL + "/cert", "finalize": srv.URL + "/finalize"})
		case "/cert":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			io.WriteString(w, issued)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchCertificate(t *testing.T) {
	r := newWorld(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	r.ok(err)
	bind := l.Addr().String()
	srv := certifier(t, bind)
	s := r.Settings()
	s.AcmeDirectory, s.AcmeBind, s.AcmeEmail = srv.URL+"/dir", bind, "me@example.com"
	r.ok(r.SaveSettings(t.Context(), s))
	certPEM, key, err := StandIn("mail.example.com")
	r.ok(err)
	c := store.Certificate{Name: "Mail", AcmeNames: "mail.example.com", CertPEM: certPEM}
	r.ok(r.Core.SaveCertificate(t.Context(), &c, func(int64) []byte { return r.Box.Seal(key, "certificates", "1", "key") }))
	now := func() store.Certificate {
		list, err := r.Core.Certificates(t.Context())
		r.ok(err)
		return list[0]
	}
	until := func(f func(store.Certificate) bool) store.Certificate {
		t.Helper()
		for range 500 {
			if x := now(); f(x) {
				return x
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%+v", now())
		return store.Certificate{}
	}

	if !acmeDue(&c, time.Now()) {
		t.Fatal("not due at first")
	}
	// Another program has the port: the reason is kept, and the next attempt waits.
	r.FetchSoon()
	if x := until(func(x store.Certificate) bool { return x.AcmeProblem != "" }); !strings.Contains(x.AcmeProblem, "port") || x.AcmeIssued || acmeDue(&x, time.Now()) || !acmeDue(&x, time.Now().Add(2*time.Hour)) {
		t.Fatalf("%+v", x)
	}
	l.Close()
	r.ok(r.Core.AcmeTried(t.Context(), c.ID, 0, ""))
	r.FetchSoon()
	x := until(func(x store.Certificate) bool { return x.AcmeIssued })
	if x.AcmeProblem != "" || acmeDue(&x, time.Now()) || !acmeDue(&x, time.Now().Add(61*24*time.Hour)) {
		t.Fatalf("%+v", x)
	}
	pair, err := r.openPair(&x)
	r.ok(err)
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	r.ok(err)
	if leaf.VerifyHostname("mail.example.com") != nil {
		t.Error(leaf.DNSNames)
	}
	if l, err := net.Listen("tcp", bind); err != nil {
		t.Error("the port stayed open:", err)
	} else {
		l.Close()
	}
}
