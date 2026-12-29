// Package api serves the web interface and its JSON API.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"path"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/guard"
	"github.com/Cerothen/CMDsmtp/internal/relay"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
	"github.com/Cerothen/CMDsmtp/internal/updater"
)

type Options struct {
	Config *config.Config
	Core   *store.DB
	Mail   *store.DB
	Box    *secret.Box
	UI     fs.FS
	Log    *slog.Logger
	Relay  *relay.Relay
	// Updates finds and installs newer versions.
	Updates *updater.Manager
	// Limiter slows down password guessing, here and on the listeners together.
	Limiter *guard.Limiter
	// Version is shown in the interface.
	Version string
	// PasswordChanged is called after the superuser chose a password.
	PasswordChanged func()
}

type Server struct {
	Options
	started  time.Time
	proxies  []netip.Prefix
	live     *hub
	mux      *http.ServeMux
	frames   *frames
	arrivals arrivals
	backups  sync.Map // key: file and name of a backup to fetch
}

func New(o Options) (*Server, error) {
	proxies, err := o.Config.UI.Proxies()
	if err != nil {
		return nil, err
	}
	s := &Server{Options: o, started: time.Now(), proxies: proxies, live: newHub(), mux: http.NewServeMux(), arrivals: arrivals{list: map[string]arrival{}}}
	s.mux.HandleFunc("GET /healthz", s.health)

	s.mux.Handle("GET /metrics", s.metricsPage())

	open := func(pattern string, h handler) { s.mux.Handle(pattern, s.wrap(h, nil)) }
	// first: also for somebody who still has to choose a password.
	first := func(what, pattern string, h userHandler) {
		s.mux.Handle(pattern, s.wrap(nil, func(w http.ResponseWriter, r *http.Request, u *User) error {
			if !u.may(what) {
				return errForbidden
			}
			return h(w, r, u)
		}))
	}
	user := func(what, pattern string, h userHandler) {
		first(what, pattern, func(w http.ResponseWriter, r *http.Request, u *User) error {
			if u.MustChangePassword {
				return &Error{Status: http.StatusForbidden, Code: "password_change_needed", Message: "Choose a new password first."}
			}
			return h(w, r, u)
		})
	}
	open("POST /api/session", s.signIn)
	first(isPerson, "GET /api/session", s.session)
	first(isPerson, "DELETE /api/session", s.signOut)
	first(isSuper, "PUT /api/password", s.changePassword)
	user(isPerson, "PUT /api/preferences", s.savePreferences)
	user(mayView, "GET /api/dashboard", s.dashboard)
	user(mayAdmin, "PUT /api/key-backup", s.keyBackup)
	user(mayAdmin, "GET /api/audit", s.audit)
	user(mayAdmin, "GET /api/audit.csv", s.auditCSV)
	user(isPerson, "GET /api/ws", s.socket)
	open("GET /api/sign-in", s.signInWays)
	open("GET /api/oidc/start", s.startOIDC)
	open("GET /api/oidc/return", s.finishOIDC)
	user(mayOwn, "GET /api/oidc", s.oidc)
	user(mayOwn, "PUT /api/oidc", s.saveOIDC)
	user(mayOwn, "GET /api/tokens", s.apiTokens)
	user(mayOwn, "POST /api/tokens", s.addAPIToken)
	user(mayOwn, "DELETE /api/tokens/{id}", s.deleteAPIToken)
	user(mayAdmin, "GET /api/channels", s.channels)
	user(mayAdmin, "POST /api/channels", s.saveChannel)
	user(mayAdmin, "PUT /api/channels/{id}", s.saveChannel)
	user(mayAdmin, "DELETE /api/channels/{id}", s.deleteChannel)
	user(mayAdmin, "POST /api/channels/{id}/test", s.testChannel)
	user(mayView, "GET /api/stats", s.stats)
	user(mayView, "GET /api/stats.csv", s.statsCSV)
	user(isSuper, "POST /api/backup", s.backup)
	user(isSuper, "GET /api/backup/{key}", s.fetchBackup)
	user(mayAdmin, "GET /api/updates", s.updates)
	user(mayOwn, "PUT /api/updates", s.saveUpdates)
	user(mayAdmin, "POST /api/updates/check", s.checkUpdates)
	user(mayOwn, "POST /api/updates/install", s.installUpdate)
	s.relayRoutes(user)
	s.ruleRoutes(user)
	s.contentRoutes(user)
	open("/api/", func(http.ResponseWriter, *http.Request) error { return errNotFound })
	s.mux.Handle("/", s.files())
	return s, nil
}

// Handler is the whole web server.
func (s *Server) Handler() http.Handler {
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, r, &Error{Status: http.StatusForbidden, Code: "cross_origin", Message: "This request came from another website."})
	}))
	return s.recover(headers(s.encrypt(guard.Handler(s.mux))))
}

// Close ends the live connections, which a graceful shutdown doesn't wait for.
func (s *Server) Close() { s.live.close() }

// Changed tells open pages to fetch one kind of thing again. News of the same kind within a moment is sent once.
func (s *Server) Changed(kind string) { s.live.soon(kind) }

// Error is an answer that the interface can show.
type Error struct {
	Status  int     `json:"-"`
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Fields  []Field `json:"fields,omitempty"`
}

// Field is a problem with one value of the request.
type Field struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

func (e *Error) Error() string { return e.Message }

var (
	errNotFound = &Error{Status: http.StatusNotFound, Code: "not_found", Message: "There is nothing here."}
	errSignIn   = &Error{Status: http.StatusUnauthorized, Code: "signed_out", Message: "Sign in first."}
)

func invalid(path, code string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "invalid", Message: "Some values can't be used.", Fields: []Field{{path, code}}}
}

type (
	handler     func(http.ResponseWriter, *http.Request) error
	userHandler func(http.ResponseWriter, *http.Request, *User) error
)

func (s *Server) wrap(h handler, uh userHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var err error
		if uh != nil {
			var u *User
			if u, err = s.user(r); err == nil {
				err = uh(w, r, u)
			}
		} else {
			err = h(w, r)
		}
		if err != nil {
			s.fail(w, r, err)
		}
	})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	var t *store.Taken
	switch {
	case errors.As(err, &e):
	case errors.Is(err, store.ErrNotFound):
		e = errNotFound
	case errors.Is(err, store.ErrChanged):
		e = &Error{Status: http.StatusConflict, Code: "changed_elsewhere", Message: "Somebody else changed this in the meantime."}
	case errors.As(err, &t) && t.Field == "id":
		e = &Error{Status: http.StatusConflict, Code: "in_use", Message: "This is still in use."}
	case errors.As(err, &t):
		e = invalid(t.Field, "taken")
	default:
		if errors.Is(err, context.Canceled) {
			return
		}
		s.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		e = &Error{Status: http.StatusInternalServerError, Code: "internal", Message: "Something went wrong. The log says more."}
	}
	_ = reply(w, e.Status, map[string]any{"error": e})
}

func reply(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) // fails only if the reader is gone
	return nil
}

func done(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func body(w http.ResponseWriter, r *http.Request, v any) error { return bigBody(w, r, v, 1<<20) }

func bigBody(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	bad := &Error{Status: http.StatusBadRequest, Code: "bad_request", Message: "The request can't be read."}
	if ct, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); ct != "application/json" {
		return bad
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return bad
	}
	if _, err := d.Token(); err != io.EOF {
		return bad
	}
	return nil
}

func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil && v != http.ErrAbortHandler {
				s.Log.Error("request crashed", "method", r.Method, "path", r.URL.Path, "error", v, "stack", string(debug.Stack()))
				s.fail(w, r, &Error{Status: http.StatusInternalServerError, Code: "internal", Message: "Something went wrong. The log says more."})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// Mantine sets style attributes, so styles can't be limited further. Scripts come only from our own files.
const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; manifest-src 'self'; frame-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// health says only whether the program works.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	for _, db := range []*store.DB{s.Core, s.Mail} {
		var one int
		if err := db.R.QueryRowContext(ctx, "SELECT count(*) FROM meta").Scan(&one); err != nil {
			s.Log.Error("health check failed", "database", db.Path, "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, "down\n")
			return
		}
	}
	io.WriteString(w, "ok\n")
}

// files serves the built interface; addresses of its pages all get index.html.
func (s *Server) files() http.Handler {
	static := http.FileServerFS(s.UI)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			s.fail(w, r, errNotFound)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if st, err := fs.Stat(s.UI, name); name != "" && name != "index.html" && err == nil && !st.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // names carry a hash
			}
			static.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		b, err := fs.ReadFile(s.UI, "index.html")
		if err != nil {
			http.Error(w, "This build has no web interface. Run \"npm run build\" in web/ and build again.", http.StatusNotFound)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	})
}
