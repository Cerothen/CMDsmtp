// Package relay takes mail in, keeps it in the queue and passes it on.
package relay

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/Cerothen/CMDsmtp/internal/guard"
	"github.com/Cerothen/CMDsmtp/internal/neighbor"
	"github.com/Cerothen/CMDsmtp/internal/rules"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

const (
	// GiveUp is how long the queue tries before a mail becomes a dead letter.
	GiveUp      = 48 * time.Hour
	heldFor     = 7 * 24 * time.Hour
	settingsKey = "relay"
	instanceKey = "instance"
	seededKey   = "first_listener_made"
)

// Settings apply to the whole relay.
type Settings struct {
	// Hostname is the name the relay gives itself. Empty: the computer's name.
	Hostname    string `json:"hostname"`
	AutoApprove bool   `json:"autoApprove"`
	BodyDays    int    `json:"bodyDays"`
	LogDays     int    `json:"logDays"`
	MaxBodyMB   int    `json:"maxBodyMb"`
	// AutoSuppress stops mail to addresses that a provider reported as not existing, for SuppressDays.
	AutoSuppress bool `json:"autoSuppress"`
	SuppressDays int  `json:"suppressDays"`
	// FailedPerHour is how much mail may fail within an hour before somebody is told.
	FailedPerHour int `json:"failedPerHour"`
	// Metrics opens /metrics to these networks, and to API tokens that may read it.
	Metrics         bool     `json:"metrics"`
	MetricsNetworks []string `json:"metricsNetworks"`
	// The service that certificates are fetched from, and where its check over HTTP is answered.
	AcmeDirectory string `json:"acmeDirectory"`
	AcmeEmail     string `json:"acmeEmail"`
	AcmeBind      string `json:"acmeBind"`
}

var defaults = Settings{BodyDays: 30, LogDays: 180, MaxBodyMB: 10, AutoSuppress: true, SuppressDays: 90, FailedPerHour: 1, MetricsNetworks: []string{}, AcmeDirectory: acme.LetsEncryptURL, AcmeBind: ":80"}

type Options struct {
	Core, Mail *store.DB
	Box        *secret.Box
	Log        *slog.Logger
	Limiter    *guard.Limiter
	// Changed tells open pages what to fetch again.
	Changed func(kind string)
	// FirstListener is the address of the only listener that the first start makes. Empty: the usual ports.
	FirstListener string
	// Neighbors knows MAC addresses. Nil: the system's table.
	Neighbors *neighbor.Table
}

type Relay struct {
	Options
	state    atomic.Pointer[state]
	instance string
	reload   sync.Mutex
	servers  map[int64]*server
	statusMu sync.Mutex
	status   map[int64]string // listener: what is wrong, "" if it works
	queue    *queue
	tokens   *tokens
	quotas   *meter // of clients, in recipients
	now      func() time.Time
	notices  notices
	fetch    chan struct{} // wakes fetchCertificates
}

// state is everything that sessions and workers read. A change makes a new one.
type state struct {
	settings           Settings
	host               string
	listeners          map[int64]store.Listener
	providers          []store.Provider
	clients            directory
	groups             []store.Group
	suppressed         map[string]store.Suppression
	routes, transforms []*rules.Rule
	routeOf            map[int64]store.Route
	signers            map[string]signer // by domain
}

func New(ctx context.Context, o Options) (*Relay, error) {
	r := &Relay{Options: o, servers: map[int64]*server{}, status: map[int64]string{}, fetch: make(chan struct{}, 1), now: time.Now, notices: notices{open: map[string]*notice{}, period: groupFor}}
	if r.Neighbors == nil {
		r.Neighbors = neighbor.New()
	}
	b, err := o.Core.Meta(ctx, instanceKey)
	if err != nil {
		return nil, err
	}
	if b == nil {
		b = []byte(strings.ToLower(rand.Text()))
		if err := o.Core.SetMeta(ctx, instanceKey, b); err != nil {
			return nil, err
		}
	}
	r.instance = string(b)
	if err := r.seed(ctx); err != nil {
		return nil, err
	}
	r.queue = newQueue(r)
	r.tokens = newTokens(r)
	r.quotas = newMeter(o.Mail.ClientMinutes)
	if err := r.oldAlert(ctx); err != nil {
		return nil, err
	}
	if err := r.load(ctx); err != nil {
		return nil, err
	}
	return r, nil
}

// usual are the ports where mail programs and devices look for a mail server.
var usual = []store.Listener{
	{Name: "SMTP", Bind: ":25", TLSMode: "starttls"},
	{Name: "Submission", Bind: ":587", TLSMode: "starttls_required"},
	{Name: "Submission over TLS", Bind: ":465", TLSMode: "implicit"},
}

// seed makes the first listeners, once: also somebody who deleted them keeps none.
func (r *Relay) seed(ctx context.Context) error {
	done, err := r.Core.Meta(ctx, seededKey)
	if err != nil || done != nil {
		return err
	}
	first := usual
	if r.FirstListener != "" {
		first = []store.Listener{{Name: "Main", Bind: r.FirstListener, TLSMode: "starttls"}}
	}
	for _, l := range first {
		l.Enabled, l.AuthMode, l.UnknownClients = true, "optional", "refuse"
		l.MaxSizeMB, l.MaxRecipients, l.MaxConnections, l.TimeoutSeconds = 25, 100, 50, 300
		var t *store.Taken
		if err := r.Core.SaveListener(ctx, &l); err != nil && !errors.As(err, &t) {
			return err
		}
	}
	return r.Core.SetMeta(ctx, seededKey, []byte("1"))
}

func (r *Relay) Settings() Settings { return r.state.Load().settings }

func (r *Relay) SaveSettings(ctx context.Context, s Settings) error {
	if err := r.Core.SetSetting(ctx, settingsKey, s); err != nil {
		return err
	}
	return r.Reload(ctx)
}

func (r *Relay) load(ctx context.Context) error {
	s := &state{settings: defaults, listeners: map[int64]store.Listener{}}
	if err := r.Core.Setting(ctx, settingsKey, &s.settings); err != nil {
		return err
	}
	if s.host = s.settings.Hostname; s.host == "" {
		if s.host, _ = os.Hostname(); s.host == "" {
			s.host = "localhost"
		}
	}
	ls, err := r.Core.Listeners(ctx)
	if err != nil {
		return err
	}
	for _, l := range ls {
		s.listeners[l.ID] = l
	}
	if s.providers, err = r.Core.Providers(ctx); err != nil {
		return err
	}
	if s.groups, err = r.Core.Groups(ctx); err != nil {
		return err
	}
	if err := r.loadRules(ctx, s); err != nil {
		return err
	}
	if err := r.loadSigners(ctx, s); err != nil {
		return err
	}
	list, err := r.Core.Suppressions(ctx)
	if err != nil {
		return err
	}
	s.suppressed = make(map[string]store.Suppression, len(list))
	for _, x := range list {
		s.suppressed[x.Address] = x
	}
	cs, err := r.Core.Clients(ctx)
	if err != nil {
		return err
	}
	s.clients = newDirectory(cs)
	r.state.Store(s)
	return nil
}

// Reload puts saved changes into effect. Mail that is just coming in keeps its old settings.
func (r *Relay) Reload(ctx context.Context) error {
	r.reload.Lock()
	defer r.reload.Unlock()
	if err := r.load(ctx); err != nil {
		return err
	}
	r.applyListeners(ctx)
	r.queue.wake()
	r.FetchSoon()
	return nil
}

// Run works until ctx ends, then stops taking mail in, finishes what is being sent and returns.
func (r *Relay) Run(ctx context.Context) error {
	n, err := r.Mail.Recover(ctx)
	if ctx.Err() != nil {
		return nil // stopped before it started
	}
	if err != nil {
		return fmt.Errorf("queue: %w", err)
	}
	if n > 0 {
		r.Log.Warn("mail was being sent when the program ended; it is sent again unless a rule forbids that", "messages", n)
	}
	r.reload.Lock()
	r.applyListeners(ctx)
	r.reload.Unlock()

	// Workers get their own time to finish.
	work, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() { r.queue.run(ctx, work) })
	wg.Go(func() { r.housekeeping(ctx) })
	wg.Go(func() { r.fetchCertificates(ctx) })
	<-ctx.Done()

	r.reload.Lock()
	r.stopListeners(15 * time.Second)
	r.reload.Unlock()
	late := time.AfterFunc(30*time.Second, cancel)
	defer late.Stop()
	wg.Wait()
	return nil
}

func (r *Relay) housekeeping(ctx context.Context) {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		r.renewOld(ctx)
		if err := r.Tidy(ctx); err != nil && ctx.Err() == nil {
			r.Log.Error("old mail was not deleted", "error", err)
		}
		t.Reset(time.Hour)
	}
}

// Tidy deletes what is older than the settings allow.
func (r *Relay) Tidy(ctx context.Context) error {
	s := r.Settings()
	ago := func(days int) int64 { return time.Now().AddDate(0, 0, -days).UnixMilli() }
	if err := r.Mail.ExpireHeld(ctx, time.Now().Add(-heldFor).UnixMilli()); err != nil {
		return err
	}
	if err := r.Core.ExpireSuppressions(ctx); err != nil {
		return err
	}
	n, err := r.Mail.Prune(ctx, ago(s.BodyDays), ago(s.LogDays), int64(s.MaxBodyMB)<<20)
	if n > 0 {
		r.Log.Info("old mail deleted", "rows", n)
		r.Changed("mail")
	}
	return err
}

// ListenerProblem returns why a listener doesn't work, or "".
func (r *Relay) ListenerProblem(id int64) string {
	r.statusMu.Lock()
	defer r.statusMu.Unlock()
	return r.status[id]
}

func (r *Relay) setStatus(id int64, problem string) {
	r.statusMu.Lock()
	defer r.statusMu.Unlock()
	r.status[id] = problem
}

// Provider returns one by its id, or the default for 0.
func (s *state) provider(id int64) *store.Provider {
	for i := range s.providers {
		if p := &s.providers[i]; p.Enabled && (p.ID == id || id == 0 && p.Default) {
			return p
		}
	}
	return nil
}

// Ready says whether there is a provider to send with.
func (r *Relay) Ready() bool { return r.state.Load().ready() }

// defaultGroup is the chain that all mail goes through, or nil.
func (s *state) defaultGroup() *store.Group {
	for i := range s.groups {
		if s.groups[i].Default {
			return &s.groups[i]
		}
	}
	return nil
}

func (s *state) ready() bool {
	if g := s.defaultGroup(); g != nil {
		return s.groupWorks(g)
	}
	return s.provider(0) != nil
}

func (s *state) groupWorks(g *store.Group) bool {
	return slices.ContainsFunc(g.Providers, func(id int64) bool { return s.provider(id) != nil })
}
