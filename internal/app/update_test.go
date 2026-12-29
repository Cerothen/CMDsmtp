package app

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Cerothen/CMDsmtp/internal/service"
)

func TestUpdatePageAndRights(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	r := start(t, dir)
	r.enter(dir)
	got := r.want(200, "GET", "/api/updates", nil)
	st := got["state"].(map[string]any)
	if in := st["install"].(map[string]any); in["how"] != "hand" || in["reason"] != "development" {
		t.Error(in)
	}
	if got["settings"].(map[string]any)["mode"] != "notify" {
		t.Error(got["settings"])
	}
	r.want(422, "PUT", "/api/updates", map[string]any{"mode": "always"})
	got = r.want(200, "PUT", "/api/updates", map[string]any{"mode": "auto", "previews": true})
	if s := got["settings"].(map[string]any); s["mode"] != "auto" || s["previews"] != true {
		t.Error(s)
	}
	r.want(409, "POST", "/api/updates/install", map[string]any{"version": "2099.01.01.0000"})
}

// A new version that can't start gives way to the one before, and its settings stay readable.
func TestNewVersionThatFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := start(t, dir).stop(); err != nil {
		t.Fatal(err)
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	exe := filepath.Join(t.TempDir(), "cmdsmtp")
	os.WriteFile(exe+ext, []byte("new"), 0o755)
	os.WriteFile(exe+".old"+ext, []byte("old"), 0o755)
	s := steps(dir)
	note := fmt.Sprintf(`{"from":"2026.12.01.0900","version":"2026.12.02.0900","steps":[%d,%d]}`, s[0], s[1])
	if err := os.WriteFile(filepath.Join(dir, "update.json"), []byte(note), 0o600); err != nil {
		t.Fatal(err)
	}
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	o := Options{DataDir: dir, Exe: exe + ext, UIBind: busy.Addr().String(), Version: "2026.12.02.0900", Stderr: t.Output()}
	if err := Run(t.Context(), o); !errors.Is(err, service.ErrRestart) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe + ext); string(b) != "old" {
		t.Errorf("%s is in place", b)
	}
	if err := Run(t.Context(), o); err == nil || errors.Is(err, service.ErrRestart) {
		t.Error("goes back only once:", err)
	}
}
