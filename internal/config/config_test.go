package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateLoadAndChangePassword(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	c, err := Create(path, dir, DefaultBind, "admin", "$argon2id$first")
	if err != nil {
		t.Fatal(err)
	}
	if c.MasterKey() != filepath.Join(dir, "master.key") || !c.Admin.MustChangePassword {
		t.Fatalf("unexpected first config: %+v", c)
	}
	if _, err := Create(path, dir, DefaultBind, "x", "y"); err == nil {
		t.Fatal("Create replaced an existing file")
	}
	if err := c.SetPassword("$argon2id$second", false); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path, dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.Admin.PasswordHash != "$argon2id$second" || again.Admin.MustChangePassword {
		t.Fatalf("password not saved: %+v", again.Admin)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "# Address of the web interface.") {
		t.Fatal("comments were lost")
	}
}

func TestRefusesBadFiles(t *testing.T) {
	good := "admin: {username: a, password_hash: b}\n"
	for name, text := range map[string]string{
		"typo":     good + "uii: {}\n",
		"bind":     good + "ui: {bind: nowhere}\n",
		"half tls": good + "ui: {tls: {cert_file: x}}\n",
		"proxy":    good + "ui: {trusted_proxies: [banana]}\n",
		"level":    good + "log: {level: loud}\n",
		"no admin": "ui: {}\n",
		"empty":    "",
	} {
		p := filepath.Join(t.TempDir(), "c.yaml")
		os.WriteFile(p, []byte(text), 0o600)
		if _, err := Load(p, "."); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
