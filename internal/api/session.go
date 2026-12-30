package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

const (
	cookieName  = "cmdsmtp_session"
	sessionIdle = 7 * 24 * time.Hour
	sessionMax  = 30 * 24 * time.Hour
	minPassword = 12
	maxPassword = 256
)

// User is the signed-in person, or a program with an API token.
type User struct {
	Name               string
	Role               string // empty for a token
	can                []string
	MustChangePassword bool
	hash               []byte
}

// Preferences are kept for each person.
type Preferences struct {
	Theme string `json:"theme"`
	// Language is empty for the one of the browser.
	Language string `json:"language"`
}

// languages are those of web/src/i18n.ts.
var languages = []string{"", "en", "fr", "de", "it"}

func (p Preferences) check() error {
	if len(p.Theme) > 40 {
		return invalid("theme", "too_long")
	}
	if !slices.Contains(languages, p.Language) {
		return invalid("language", "not_usable")
	}
	return nil
}

func bearer(r *http.Request) (string, bool) {
	kind, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	return strings.TrimSpace(token), ok && strings.EqualFold(kind, "Bearer")
}

// guestMax is short, because a role that the identity service takes away counts only at the next sign-in.
const guestMax = 12 * time.Hour

func (s *Server) user(r *http.Request) (*User, error) {
	if token, ok := bearer(r); ok {
		return s.byToken(r, token)
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return nil, errSignIn
	}
	hash := s.Box.HashToken(c.Value)
	var name, role string
	var created, seen int64
	err = s.Core.R.QueryRowContext(r.Context(), "SELECT user, role, created_at, seen_at FROM sessions WHERE hash = ?", hash).Scan(&name, &role, &created, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	admin := s.Config.Superuser()
	now := time.Now()
	if now.Sub(time.UnixMilli(created)) > sessionMax || now.Sub(time.UnixMilli(seen)) > sessionIdle ||
		role == "" && name != admin.Username || role != "" && now.Sub(time.UnixMilli(created)) > guestMax {
		return nil, errSignIn
	}
	if now.Sub(time.UnixMilli(seen)) > 5*time.Minute {
		if _, err := s.Core.W.ExecContext(r.Context(), "UPDATE sessions SET seen_at = ? WHERE hash = ?", now.UnixMilli(), hash); err != nil {
			return nil, err
		}
	}
	if role != "" {
		return &User{Name: name, Role: role, can: roles[role], hash: hash}, nil
	}
	return &User{Name: name, Role: isSuper, can: roles[isSuper], MustChangePassword: admin.MustChangePassword, hash: hash}, nil
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Username, Password string }
	if err := body(w, r, &in); err != nil {
		return err
	}
	if o, err := s.oidcSettings(r.Context()); err != nil {
		return err
	} else if o.PasswordOff {
		return &Error{Status: http.StatusForbidden, Code: "password_off", Message: "Signing in with a password is turned off."}
	}
	ip := s.clientIP(r)
	if wait := s.Limiter.Wait(ip); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		return &Error{Status: http.StatusTooManyRequests, Code: "too_many_attempts", Message: "Too many wrong passwords. Wait a little and try again."}
	}
	admin := s.Config.Superuser()
	ok := false
	if len(in.Password) <= maxPassword*utf8.UTFMax {
		var err error
		// Checked for unknown names too, so that the time taken doesn't tell which names exist.
		if ok, err = secret.CheckPassword(r.Context(), admin.PasswordHash, in.Password); err != nil {
			return err
		}
	}
	if !ok || in.Username != admin.Username {
		s.Limiter.Failed(ip)
		s.record(r, limit(in.Username, 60), "session.refused", "Wrong name or password", nil)
		return &Error{Status: http.StatusUnauthorized, Code: "wrong_password", Message: "The name or the password is wrong."}
	}
	s.Limiter.Succeeded(ip)
	if err := s.startSession(w, r, admin.Username, ""); err != nil {
		return err
	}
	s.record(r, admin.Username, "session.start", "Signed in", nil)
	return s.sessionReply(w, r, &User{Name: admin.Username, Role: isSuper, can: roles[isSuper], MustChangePassword: admin.MustChangePassword})
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user, role string) error {
	token, now := secret.NewToken(), time.Now()
	err := s.Core.Tx(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM sessions WHERE created_at < ? OR seen_at < ?", now.Add(-sessionMax).UnixMilli(), now.Add(-sessionIdle).UnixMilli()); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO sessions (hash, user, role, created_at, seen_at, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?, ?)",
			s.Box.HashToken(token), user, role, now.UnixMilli(), now.UnixMilli(), s.clientIP(r), limit(r.UserAgent(), 300))
		return err
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(r, token, int(sessionMax.Seconds())))
	return nil
}

func (s *Server) cookie(r *http.Request, value string, age int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: age, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.https(r)}
}

func (s *Server) session(w http.ResponseWriter, r *http.Request, u *User) error {
	return s.sessionReply(w, r, u)
}

func (s *Server) sessionReply(w http.ResponseWriter, r *http.Request, u *User) error {
	var p Preferences
	if err := s.Core.Preferences(r.Context(), u.Name, &p); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{
		"user": u.Name, "role": u.Role, "can": u.can, "mustChangePassword": u.MustChangePassword, "preferences": p, "version": s.Version,
	})
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request, u *User) error {
	if _, err := s.Core.W.ExecContext(r.Context(), "DELETE FROM sessions WHERE hash = ?", u.hash); err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(r, "", -1))
	s.record(r, u.Name, "session.end", "Signed out", nil)
	return done(w)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct{ Current, New string }
	if err := body(w, r, &in); err != nil {
		return err
	}
	switch n := utf8.RuneCountInString(in.New); {
	case n < minPassword:
		return invalid("new", "too_short")
	case n > maxPassword:
		return invalid("new", "too_long")
	case in.New == in.Current:
		return invalid("new", "same")
	}
	ip := s.clientIP(r)
	if s.Limiter.Wait(ip) > 0 {
		return &Error{Status: http.StatusTooManyRequests, Code: "too_many_attempts", Message: "Too many wrong passwords. Wait a little and try again."}
	}
	ok, err := secret.CheckPassword(r.Context(), s.Config.Superuser().PasswordHash, in.Current)
	if err != nil {
		return err
	}
	if !ok {
		s.Limiter.Failed(ip)
		return invalid("current", "wrong")
	}
	hash, err := secret.HashPassword(r.Context(), in.New)
	if err != nil {
		return err
	}
	if err := s.Config.SetPassword(hash, false); err != nil {
		return err
	}
	// Everybody else who knew the old password is signed out.
	if _, err := s.Core.W.ExecContext(r.Context(), "DELETE FROM sessions WHERE hash <> ?", u.hash); err != nil {
		return err
	}
	if s.PasswordChanged != nil {
		s.PasswordChanged()
	}
	s.record(r, u.Name, "password.change", "Changed the password", nil)
	return done(w)
}

func (s *Server) savePreferences(w http.ResponseWriter, r *http.Request, u *User) error {
	var p Preferences
	if err := body(w, r, &p); err != nil {
		return err
	}
	if err := p.check(); err != nil {
		return err
	}
	if err := s.Core.SetPreferences(r.Context(), u.Name, p); err != nil {
		return err
	}
	return done(w)
}

// record adds to the audit log. An action that worked isn't undone because its entry could not be written.
func (s *Server) record(r *http.Request, actor, action, summary string, detail any) {
	e := store.Entry{Actor: actor, IP: s.clientIP(r), Action: action, Summary: summary}
	if detail != nil {
		e.Detail, _ = json.Marshal(detail)
	}
	if err := s.Core.AddAudit(r.Context(), e); err != nil {
		s.Log.Error("audit entry lost", "action", action, "actor", actor, "error", err)
		return
	}
	s.Changed("audit")
}

func (s *Server) trusted(a netip.Addr) bool {
	for _, p := range s.proxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func remote(r *http.Request) netip.Addr {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	a, _ := netip.ParseAddr(host)
	return a.Unmap().WithZone("")
}

// clientIP follows X-Forwarded-For from the right for as long as the senders are trusted proxies.
func (s *Server) clientIP(r *http.Request) string {
	at := remote(r)
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && s.trusted(at); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		at = next.Unmap().WithZone("")
	}
	return at.String()
}

func (s *Server) https(r *http.Request) bool {
	return r.TLS != nil || s.trusted(remote(r)) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// sameComputer says whether the browser, or a proxy that doesn't say it is one, runs here.
func sameComputer(r *http.Request) bool {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip, _ := netip.ParseAddr(strings.Trim(host, "[]"))
	return !proxied(r) && (remote(r).IsLoopback() || strings.EqualFold(host, "localhost") || ip.IsLoopback())
}

// proxied says whether a proxy passed the request on. Many still speak HTTP/1.0, which no browser does.
func proxied(r *http.Request) bool {
	for _, h := range []string{"Forwarded", "Via", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip"} {
		if r.Header.Get(h) != "" {
			return true
		}
	}
	return !r.ProtoAtLeast(1, 1)
}

// encrypt sends a browser that opens a page over plain HTTP to HTTPS on the same port. Everything else is answered
// as it came: a script would stop at the self-signed certificate, and a proxy may bring its own.
func (s *Server) encrypt(next http.Handler) http.Handler {
	if !s.Config.UI.TLS.SelfSigned() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") && !strings.HasPrefix(r.URL.Path, "/api/")
		if r.TLS != nil || !page || sameComputer(r) || proxied(r) || s.trusted(remote(r)) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	})
}

func limit(s string, n int) string {
	if r := []rune(strings.ToValidUTF8(s, "")); len(r) > n {
		return string(r[:n])
	} else {
		return string(r)
	}
}
