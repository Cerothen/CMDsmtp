package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type running struct {
	t    *testing.T
	base string
	http *http.Client
	stop func() error
}

func start(t *testing.T, dir string) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ready, ended := make(chan net.Addr, 1), make(chan error, 1)
	go func() {
		ended <- Run(ctx, Options{DataDir: dir, UIBind: "127.0.0.1:0", SMTPBind: "127.0.0.1:0", Version: "test", Stderr: t.Output(), Ready: func(a net.Addr) { ready <- a }})
	}()
	var addr net.Addr
	select {
	case addr = <-ready:
	case err := <-ended:
		cancel()
		t.Fatal(err)
	}
	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		stopped = true
		cancel()
		return <-ended
	}
	t.Cleanup(func() { stop() })
	jar, _ := cookiejar.New(nil)
	return &running{t, "http://" + addr.String(), &http.Client{Jar: jar}, stop}
}

func (r *running) do(method, path string, in any, header ...string) (int, map[string]any) {
	r.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, r.base+path, body)
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := r.http.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (r *running) want(status int, method, path string, in any, header ...string) map[string]any {
	r.t.Helper()
	got, out := r.do(method, path, in, header...)
	if got != status {
		r.t.Fatalf("%s %s: %d instead of %d: %v", method, path, got, status, out)
	}
	return out
}

func TestFirstStartToSecondStart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	r := start(t, dir)
	if res, err := http.Get(r.base + "/healthz"); err != nil || res.StatusCode != 200 {
		t.Fatal("not healthy", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, passwordFile))
	if err != nil {
		t.Fatal(err)
	}
	first := strings.TrimSpace(string(b))
	const second = "a much better password"

	r.want(401, "GET", "/api/dashboard", nil)
	r.want(401, "POST", "/api/session", map[string]string{"username": "admin", "password": "wrong"})
	r.want(401, "POST", "/api/session", map[string]string{"username": "nobody", "password": first})
	r.want(403, "POST", "/api/session", map[string]string{"username": "admin", "password": first}, "Origin", "https://evil.example")
	r.want(200, "POST", "/api/session", map[string]string{"username": "admin", "password": first})
	r.want(403, "GET", "/api/dashboard", nil)
	r.want(422, "PUT", "/api/password", map[string]string{"current": first, "new": "short"})
	r.want(422, "PUT", "/api/password", map[string]string{"current": "wrong", "new": second})

	other := &running{t: t, base: r.base, http: &http.Client{}}
	other.http.Jar, _ = cookiejar.New(nil)
	other.want(200, "POST", "/api/session", map[string]string{"username": "admin", "password": first})
	r.want(204, "PUT", "/api/password", map[string]string{"current": first, "new": second})
	other.want(401, "GET", "/api/session", nil)
	if exists(filepath.Join(dir, passwordFile)) {
		t.Fatal("the first password is still on disk")
	}

	d := r.want(200, "GET", "/api/dashboard", nil)
	if w := d["warnings"].([]any); len(w) != 1 || w[0].(map[string]any)["code"] != "key_not_backed_up" {
		t.Fatal(w)
	}
	r.want(204, "PUT", "/api/key-backup", nil)
	r.want(204, "PUT", "/api/preferences", map[string]string{"theme": "temple"})
	audit := r.want(200, "GET", "/api/audit?size=10&action=password.change", nil)
	if audit["total"].(float64) != 1 {
		t.Fatal(audit)
	}
	r.want(404, "GET", "/api/nothing", nil)

	if err := r.stop(); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "core.db-wal")) {
		t.Fatal("the write-ahead log was not folded in")
	}

	// The session and settings outlive a restart.
	again := start(t, dir)
	again.http = r.http
	s := again.want(200, "GET", "/api/session", nil)
	if s["preferences"].(map[string]any)["theme"] != "temple" || s["mustChangePassword"] != false {
		t.Fatal(s)
	}
	again.want(204, "DELETE", "/api/session", nil)
	again.want(401, "GET", "/api/session", nil)
	again.stop()

	if err := ResetPassword(t.Context(), Options{DataDir: dir, Stderr: io.Discard}); err != nil {
		t.Fatal(err)
	}
	last := start(t, dir)
	last.want(401, "POST", "/api/session", map[string]string{"username": "admin", "password": second})
}

func TestGuessingIsSlowedDown(t *testing.T) {
	r := start(t, t.TempDir())
	last := 0
	for range 6 {
		last, _ = r.do("POST", "/api/session", map[string]string{"username": "admin", "password": "wrong"}, "X-Forwarded-For", "203.0.113.9")
	}
	if last != 429 {
		t.Fatalf("the sixth guess got %d", last)
	}
}

func TestRefusesToStartWithoutItsKey(t *testing.T) {
	dir := t.TempDir()
	start(t, dir).stop()
	key := filepath.Join(dir, "master.key")
	os.Rename(key, key+".away")
	run := func() error {
		return Run(t.Context(), Options{DataDir: dir, UIBind: "127.0.0.1:0", SMTPBind: "127.0.0.1:0", Stderr: io.Discard})
	}
	if err := run(); err == nil || !strings.Contains(err.Error(), "restore it from your copy") {
		t.Fatal("started without the key:", err)
	}
	if exists(key) {
		t.Fatal("made a new key")
	}
	os.WriteFile(key, []byte(strings.Repeat("A", 43)+"=\n"), 0o600)
	if err := run(); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatal("started with another key:", err)
	}
	os.Rename(key+".away", key)
	os.Remove(filepath.Join(dir, "config.yaml"))
	if err := run(); err == nil || !strings.Contains(err.Error(), "there is a database") {
		t.Fatal("made a new config beside an old database:", err)
	}
}

// Mail isn't encrypted on the disk, so only the owner of the program may read it, also after a careless copy.
func TestOnlyTheOwnerReads(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has access lists instead, see internal/secret/restrict_windows.go")
	}
	dir := filepath.Join(t.TempDir(), "data")
	start(t, dir).stop()
	for _, name := range []string{"core.db", "mail.db"} {
		if err := os.Chmod(filepath.Join(dir, name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	start(t, dir)
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Error("the folder is open:", st.Mode())
	}
	files, _ := os.ReadDir(dir)
	seen := 0
	for _, f := range files {
		st, err := f.Info()
		if err == nil && !st.IsDir() {
			seen++
			if st.Mode().Perm()&0o077 != 0 {
				t.Error(f.Name(), "is open:", st.Mode())
			}
		}
	}
	if seen < 4 {
		t.Error("only", seen, "files")
	}
}
