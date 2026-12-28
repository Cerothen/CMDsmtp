package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A stored credential must not be sent to a server that somebody enters later.
func TestStoredCredentialsStayWhereTheyBelong(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	r := start(t, dir)
	b, err := os.ReadFile(filepath.Join(dir, passwordFile))
	if err != nil {
		t.Fatal(err)
	}
	old := strings.TrimSpace(string(b))
	r.want(200, "POST", "/api/session", map[string]string{"username": "admin", "password": old})
	r.do("PUT", "/api/password", map[string]string{"current": old, "new": "correct horse battery"})

	provider := func(change ...any) map[string]any {
		m := map[string]any{"name": "One", "enabled": true, "host": "smtp.example.com", "port": 587, "tlsMode": "starttls", "maxConnections": 1}
		for i := 0; i < len(change); i += 2 {
			m[change[i].(string)] = change[i+1]
		}
		return m
	}
	refused := func(out map[string]any, field string) {
		t.Helper()
		if s := fmt.Sprint(out); !strings.Contains(s, "path:"+field) {
			t.Fatalf("%s is not refused: %s", field, s)
		}
	}
	id := r.want(200, "POST", "/api/providers", provider("username", "me", "password", "hunter2-hunter2"))["id"]
	path := fmt.Sprintf("/api/providers/%v", id)
	refused(r.want(422, "PUT", path, provider("username", "me", "version", 1, "host", "evil.example.com")), "password")
	refused(r.want(422, "PUT", path, provider("username", "me", "version", 1, "tlsMode", "none")), "password")
	refused(r.want(422, "POST", "/api/provider-test", provider("id", id, "username", "me", "host", "127.0.0.1")), "password")
	r.want(200, "PUT", path, provider("username", "me", "version", 1, "port", 2587))
	r.want(409, "PUT", path, provider("username", "me", "version", 1))

	oauth := []any{"name", "Two", "auth", "oauth", "clientId", "app", "secret", "s3cret-s3cret", "authUrl", "https://login.example.com/a", "tokenUrl", "https://login.example.com/t"}
	refused(r.want(422, "POST", "/api/providers", provider(append(oauth, "tlsMode", "none")...)), "tlsMode")
	refused(r.want(422, "POST", "/api/providers", provider(append(oauth, "tokenUrl", "http://login.example.com/t")...)), "tokenUrl")
	id = r.want(200, "POST", "/api/providers", provider(oauth...))["id"]
	path = fmt.Sprintf("/api/providers/%v", id)
	refused(r.want(422, "PUT", path, provider(append(oauth, "secret", "", "version", 1, "tokenUrl", "https://evil.example.com/t")...)), "secret")
	r.want(200, "PUT", path, provider(append(oauth, "secret", "", "version", 1)...))
	refused(r.want(422, "POST", path+"/connect", map[string]string{"back": "https://evil.example.com/oauth/callback"}), "back")
	refused(r.want(422, "POST", path+"/connect", map[string]string{"back": "http://localhost/elsewhere"}), "back")

	_, list := r.do("GET", "/api/providers", nil)
	_, audit := r.do("GET", "/api/audit", nil)
	if s := fmt.Sprint(list, audit); strings.Contains(s, "hunter2") || strings.Contains(s, "s3cret") {
		t.Fatal("a credential is shown")
	}
}
