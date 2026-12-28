package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-smtp"
)

// provider counts how often each mail arrives.
type provider struct {
	mu  sync.Mutex
	got map[string]int
}

type visit struct{ p *provider }

var number = regexp.MustCompile(`(?m)^Subject: mail (\d+)\r$`)

func (v visit) Reset()                               {}
func (v visit) Logout() error                        { return nil }
func (v visit) Mail(string, *smtp.MailOptions) error { return nil }
func (v visit) Rcpt(string, *smtp.RcptOptions) error { return nil }
func (v visit) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	time.Sleep(time.Duration(rand.IntN(20)) * time.Millisecond) // so that kills hit mail that is being sent
	v.p.mu.Lock()
	defer v.p.mu.Unlock()
	if m := number.FindSubmatch(b); m != nil {
		v.p.got[string(m[1])]++
	}
	return nil
}

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// A thousand mails, while the program is killed again and again. Everything it said "250" to must arrive.
func TestNothingIsLostWhenKilled(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a while")
	}
	const mails = 1000
	dir := t.TempDir()
	exe := filepath.Join(dir, "cmdsmtp")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	p := &provider{got: map[string]int{}}
	up := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) { return visit{p}, nil }))
	up.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, 0)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go up.Serve(l)
	defer up.Close()

	data, web, mail := filepath.Join(dir, "data"), freePort(t), freePort(t)
	var cmd *exec.Cmd
	var log bytes.Buffer
	start := func() {
		cmd = exec.Command(exe, "--data-dir", data, "--ui-bind", web, "--smtp-bind", mail)
		cmd.Stderr = &log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
	}
	kill := func() { cmd.Process.Kill(); cmd.Wait() }
	start()
	defer func() { kill() }()
	setUp(t, web, data, l.Addr().(*net.TCPAddr).Port)

	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	work := make(chan int)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for n := range work {
				for ctx.Err() == nil && !sendOne(mail, n) {
					time.Sleep(20 * time.Millisecond)
				}
			}
		})
	}
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		for n := range mails {
			work <- n
			time.Sleep(12 * time.Millisecond)
		}
		close(work)
		wg.Wait()
	}()
	kills := 0
	for going := true; going; {
		select {
		case <-sent:
			going = false
		case <-time.After(time.Duration(200+rand.IntN(700)) * time.Millisecond):
		}
		kill()
		kills++
		start()
	}
	arrived := func() (n, twice int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, c := range p.got {
			if c > 1 {
				twice++
			}
		}
		return len(p.got), twice
	}
	for ctx.Err() == nil {
		if n, _ := arrived(); n == mails {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	n, twice := arrived()
	t.Logf("%d of %d mails arrived after %d kills, %d of them more than once", n, mails, kills, twice)
	if n != mails {
		lines := strings.Split(log.String(), "\n")
		t.Fatalf("mail was lost\n%s", strings.Join(lines[max(0, len(lines)-40):], "\n"))
	}
	if kills < 10 {
		t.Errorf("only %d kills: the test proves little", kills)
	}
}

// sendOne returns true only if the relay took the mail.
func sendOne(addr string, n int) bool {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	c := smtp.NewClient(conn)
	defer c.Close()
	text := fmt.Sprintf("From: a@example.com\r\nTo: b@example.com\r\nSubject: mail %d\r\n\r\n%s\r\n", n, strings.Repeat("x", rand.IntN(900)))
	return c.SendMail("a@example.com", []string{"b@example.com"}, strings.NewReader(text)) == nil
}

func setUp(t *testing.T, web, data string, port int) {
	jar, _ := cookiejar.New(nil)
	h := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	do := func(method, path string, in any) {
		t.Helper()
		b, _ := json.Marshal(in)
		req, _ := http.NewRequest(method, "http://"+web+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		res, err := h.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if out, _ := io.ReadAll(res.Body); res.StatusCode >= 300 {
			t.Fatalf("%s: %d %s", path, res.StatusCode, out)
		}
	}
	for range 200 {
		if res, err := h.Get("http://" + web + "/healthz"); err == nil {
			res.Body.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, err := os.ReadFile(filepath.Join(data, "initial-password.txt"))
	if err != nil {
		t.Fatal(err)
	}
	old := strings.TrimSpace(string(b))
	do("POST", "/api/session", map[string]string{"username": "admin", "password": old})
	do("PUT", "/api/password", map[string]string{"current": old, "new": "a much better password"})
	do("POST", "/api/providers", map[string]any{"name": "Test", "enabled": true, "host": "127.0.0.1", "port": port, "tlsMode": "none", "maxConnections": 10})
	do("POST", "/api/clients", map[string]any{"name": "Test", "state": "approved", "networks": []string{"127.0.0.1"}})
}
