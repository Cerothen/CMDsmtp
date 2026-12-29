//go:build !windows

package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	older   = "2026.11.30.2359"
	current = "2026.12.01.0900"
	next    = "2026.12.01.1000"
	preview = "2027.01.01.0000"
)

func TestVersions(t *testing.T) {
	list := []string{"26.12.281530", older, current, next, preview}
	for i := 1; i < len(list); i++ {
		if !newer(list[i], list[i-1]) || newer(list[i-1], list[i]) {
			t.Error(list[i-1], list[i])
		}
	}
	for _, v := range []string{"", "dev", "dev-580fa20", "1.2", "1.2.x", "1.2.-3", "1.2.3.4.5", "1.2.3 ", "../1.2.3"} {
		if valid(v) {
			t.Errorf("%q is a version", v)
		}
	}
}

// github is a pretended release page. The program of each release is a script that says its version.
type github struct {
	*httptest.Server
	files  map[string][]byte
	status int
}

func archive(name, script string) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(script)), Typeflag: tar.TypeReg})
	w.Write([]byte(script))
	w.Close()
	gz.Close()
	return b.Bytes()
}

func says(v string) []byte { return []byte("#!/bin/sh\necho '" + v + "'\n") }

func pretend(t *testing.T) *github {
	g := &github{files: map[string][]byte{}, status: 200}
	mux := http.NewServeMux()
	mux.HandleFunc("/releases", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(g.status)
		var list []map[string]any
		for _, v := range []string{older, preview, current, next, "nightly", "2030.01.01.0000"} {
			var assets []map[string]any
			for _, n := range []string{programName(v, runtime.GOOS, runtime.GOARCH), sumsName} {
				assets = append(assets, map[string]any{"name": n, "browser_download_url": g.URL + "/" + v + "/" + n})
			}
			list = append(list, map[string]any{"tag_name": "v" + v, "prerelease": v == preview, "draft": v[:4] == "2030", "assets": assets, "body": "Notes of " + v})
		}
		json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/{version}/{file}", func(w http.ResponseWriter, r *http.Request) {
		if b, ok := g.files[r.PathValue("version")+"/"+r.PathValue("file")]; ok {
			w.Write(b)
		} else {
			http.NotFound(w, r)
		}
	})
	g.Server = httptest.NewServer(mux)
	oldList, oldOwner := List, owner
	List, owner = g.URL+"/releases", uint32(os.Getuid())
	t.Cleanup(func() { g.Close(); List, owner = oldList, oldOwner })
	for _, v := range []string{older, current, next, preview} {
		g.put(v, says(v))
	}
	return g
}

func (g *github) put(v string, b []byte) {
	n := programName(v, runtime.GOOS, runtime.GOARCH)
	g.files[v+"/"+n] = b
	g.files[v+"/"+sumsName] = fmt.Appendf(nil, "%x  other.zip\n%x  %s\n", sha256.Sum256(nil), sha256.Sum256(b), n)
}

type told struct {
	sync.Mutex
	found, failed []string
}

func (x *told) add(list *[]string, v string) {
	x.Lock()
	defer x.Unlock()
	*list = append(*list, v)
}

func manager(t *testing.T, s *Settings, dir string) (*Manager, *told, chan bool) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "cmdsmtp")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	restarted, x := make(chan bool, 1), &told{}
	m := New(Options{Version: current, Exe: exe, DataDir: dir, Log: slog.New(slog.DiscardHandler),
		Settings: func(context.Context) Settings { return *s },
		Found:    func(v string, _ bool) { x.add(&x.found, v) },
		Failed:   func(v, _ string) { x.add(&x.failed, v) },
		Before:   func(context.Context, string) error { return nil },
		Steps:    func() []int { return []int{3, 4} },
		Restart:  func() { restarted <- true }, Changed: func() {}})
	m.st.Install = Install{How: BySelf, exe: exe} // tests may run in a container
	m.status = dir
	return m, x, restarted
}

func settled(t *testing.T, m *Manager) State {
	t.Helper()
	for range 500 {
		if st := m.State(); st.Installing == "" {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("still installing")
	return State{}
}

func read(path string) string { b, _ := os.ReadFile(path); return string(b) }

func TestFindsInstallsAndSettles(t *testing.T) {
	pretend(t)
	s, dir := Defaults(), t.TempDir()
	m, x, restarted := manager(t, &s, dir)
	st := m.Check(t.Context())
	if !st.Available || st.Latest.Version != next || st.Latest.Notes != "Notes of "+next || len(st.Releases) != 4 {
		t.Fatalf("%+v", st)
	}
	m.Check(t.Context())
	s.Previews = true
	m.SettingsChanged(s)
	if v := m.State().Latest.Version; v != preview {
		t.Error("with previews:", v)
	}
	if strings.Join(x.found, " ") != next {
		t.Error("told", x.found)
	}
	for _, v := range []string{older, current, "", "2099.01.01.0000"} {
		if err := m.Start(v); !errors.Is(err, ErrNewest) {
			t.Errorf("%q: %v", v, err)
		}
	}
	if err := m.Start(next); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(next); !errors.Is(err, ErrBusy) {
		t.Error("two at once:", err)
	}
	<-restarted
	if !strings.Contains(read(m.Exe), next) || read(beside(m.Exe, "old")) != "old" {
		t.Fatal("not in place, or the old one is gone too early")
	}

	n, _, _ := manager(t, &s, dir)
	n.Version, n.Exe = next, m.Exe
	if Starting(dir, next) {
		t.Fatal("gave up at the first start")
	}
	n.Settle()
	if o, err := readOutcome(dir); err != nil || !o.Done || o.From != current || exists(beside(m.Exe, "old")) {
		t.Errorf("%+v %v", o, err)
	}
	if GoBack(dir, m.Exe, next, errors.New("later"), m.Steps) {
		t.Error("went back after the new one had proved itself")
	}
}

func TestGoesBack(t *testing.T) {
	pretend(t)
	s := Settings{Mode: "auto"}
	for _, how := range []string{"fails", "crashes", "changed the databases"} {
		dir := t.TempDir()
		m, _, restarted := manager(t, &s, dir)
		m.Check(t.Context())
		if err := m.Start(next); err != nil {
			t.Fatal(err)
		}
		<-restarted
		steps := m.Steps
		if how == "changed the databases" {
			steps = func() []int { return []int{3, 5} }
		}
		if how == "crashes" {
			for range mostStarts {
				if Starting(dir, next) {
					t.Fatal("gave up too early")
				}
			}
			if !Starting(dir, next) {
				t.Fatal("never gives up")
			}
		}
		back := GoBack(dir, m.Exe, next, errors.New("port in use"), steps)
		if back != (how != "changed the databases") || (read(m.Exe) == "old") != back {
			t.Fatal(how, back, read(m.Exe))
		}
		if !back {
			continue
		}
		o, x, _ := manager(t, &s, dir)
		o.ended()
		if st := o.State(); st.InstallError != "port in use" || len(x.failed) != 1 {
			t.Errorf("%s: %+v %v", how, st, x)
		}
		o.tick(t.Context(), o.started.Add(time.Hour))
		if st := o.State(); !st.Available || st.Installing != "" {
			t.Errorf("%s: a version that failed is tried again by itself: %+v", how, st)
		}
	}
}

func TestRefusesBadDownloads(t *testing.T) {
	g := pretend(t)
	s := Defaults()
	m, _, _ := manager(t, &s, t.TempDir())
	m.Check(t.Context())
	name := next + "/" + programName(next, runtime.GOOS, runtime.GOARCH)
	good := m.Before
	for want, spoil := range map[string]func(){
		"checksum of": func() { g.files[name] = says(preview) },
		"not " + next: func() { g.put(next, says(preview)) },
		"disk full":   func() { m.Before = func(context.Context, string) error { return errors.New("disk full") } },
		"doesn't run": func() { g.put(next, []byte("\x7fELF nonsense")) },
		"no checksum": func() { g.files[next+"/"+sumsName] = nil },
	} {
		m.Before = good
		g.put(next, says(next))
		spoil()
		if err := m.Start(next); err != nil {
			t.Fatal(err)
		}
		if st := settled(t, m); !strings.Contains(st.InstallError, want) {
			t.Errorf("want %q, got %q", want, st.InstallError)
		}
		if read(m.Exe) != "old" || exists(beside(m.Exe, "new")) {
			t.Errorf("%s: the program was touched", want)
		}
	}
	g.status = 404
	if st := m.Check(t.Context()); !st.NoReleases || st.CheckError != "" || !st.Available {
		t.Errorf("private repository: %+v", st)
	}
	if _, err := get(t.Context(), "http://example.com/x", 1); err == nil || !strings.Contains(err.Error(), "https") {
		t.Error("plain http:", err)
	}
}

// The first release had archives.
func TestDownloadArchive(t *testing.T) {
	g := pretend(t)
	plain, packed := programName(next, "linux", "amd64"), archiveName(next, "linux", "amd64")
	r := Release{Version: next, files: map[string]string{packed: g.URL + "/" + next + "/" + packed, sumsName: g.URL + "/" + next + "/" + sumsName}}
	give := func(b []byte) {
		g.files[next+"/"+packed] = b
		g.files[next+"/"+sumsName] = fmt.Appendf(nil, "%x  %s\n%x  %s\n", sha256.Sum256(b), packed, sha256.Sum256([]byte("plain")), plain)
	}
	give(archive("cmdsmtp", "packed"))
	if b, err := r.download(t.Context(), "linux", "amd64"); err != nil || string(b) != "packed" {
		t.Errorf("%q %v", b, err)
	}
	r.files[plain], g.files[next+"/"+plain] = g.URL+"/"+next+"/"+plain, []byte("plain")
	if b, err := r.download(t.Context(), "linux", "amd64"); err != nil || string(b) != "plain" {
		t.Errorf("%q %v", b, err)
	}
	delete(r.files, plain)
	give(archive("other", "x"))
	if _, err := r.download(t.Context(), "linux", "amd64"); err == nil || !strings.Contains(err.Error(), "has no cmds") {
		t.Error(err)
	}
}

func TestSchedule(t *testing.T) {
	g := pretend(t)
	s := Settings{Mode: "off"}
	m, _, restarted := manager(t, &s, t.TempDir())
	at := func(d time.Duration) State { m.tick(t.Context(), m.started.Add(d)); return m.State() }
	if at(time.Hour).CheckedAt != 0 {
		t.Error("off means off")
	}
	s.Mode = "auto"
	if at(time.Minute).CheckedAt != 0 {
		t.Error("too early")
	}
	g.put(next, []byte("rubbish"))
	at(time.Hour)
	if st := settled(t, m); st.CheckedAt == 0 || st.InstallError == "" {
		t.Fatalf("%+v", st)
	}
	g.put(next, says(next))
	if st := at(2 * time.Hour); st.Installing != "" {
		t.Error("tried again by itself")
	}
	s.Previews = true
	m.SettingsChanged(s)
	at(3 * time.Hour)
	<-restarted
}

func TestHelper(t *testing.T) {
	pretend(t)
	s := Defaults()
	m, _, _ := manager(t, &s, t.TempDir())
	m.spool, m.patience = t.TempDir(), 2*time.Second
	os.Chmod(m.spool, 0o770)
	m.st.Install.How = ByHelper
	m.Check(t.Context())
	take := func() string {
		if err := m.Start(next); err != nil {
			t.Fatal(err)
		}
		for range 100 {
			if v, err := Requested(m.spool); err != nil || v != "" {
				return v
			}
			time.Sleep(10 * time.Millisecond)
		}
		return ""
	}
	if v := take(); v != next {
		t.Fatalf("asked for %q", v)
	}
	if err := Report(m.status, Outcome{From: current, Version: next, Error: "no space", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if st := settled(t, m); st.InstallError != "no space" {
		t.Errorf("%+v", st)
	}
	if take(); !strings.Contains(settled(t, m).InstallError, "didn't finish") {
		t.Errorf("%+v", m.State())
	}

	// The service can write to the folder, so whatever lies there is suspect.
	path, secret := filepath.Join(m.spool, Request), filepath.Join(t.TempDir(), "secret")
	os.WriteFile(secret, []byte(next), 0o600)
	for name, lay := range map[string]func() error{
		"link":    func() error { return os.Symlink(secret, path) },
		"folder":  func() error { return os.Mkdir(path, 0o755) },
		"command": func() error { return os.WriteFile(path, []byte("1.2.3; rm -rf /"), 0o600) },
	} {
		if err := lay(); err != nil {
			t.Fatal(err)
		}
		if v, err := Requested(m.spool); err == nil || v != "" {
			t.Errorf("%s: accepted %q", name, v)
		}
		if _, err := os.Lstat(path); err == nil {
			t.Errorf("%s: still there", name)
		}
	}
	if !exists(secret) {
		t.Error("followed the link")
	}
	os.Chmod(m.spool, 0o777)
	if _, err := Requested(m.spool); err == nil || helperReady(m.spool) {
		t.Error("a folder that everybody can write to isn't trusted")
	}
}
