package updater

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Settings are what an admin chose. Mode is "off", "notify" (look once a day and tell) or "auto" (also install).
type Settings struct {
	Mode     string `json:"mode"`
	Previews bool   `json:"previews"`
}

// SettingsKey is their name in core.db.
const SettingsKey = "updates"

func Defaults() Settings { return Settings{Mode: "notify"} }

const (
	every  = 24 * time.Hour
	settle = 20 * time.Second // a new program that lasts this long has proved itself
	calm   = 2 * time.Minute  // after a start, before the first check
)

// State is what is known about updates.
type State struct {
	Current      string    `json:"current"`
	Latest       *Release  `json:"latest"`
	Available    bool      `json:"available"` // Latest is newer than this program
	CheckedAt    int64     `json:"checkedAt"`
	NoReleases   bool      `json:"noReleases"`
	CheckError   string    `json:"checkError"`
	Installing   string    `json:"installing"`
	InstallError string    `json:"installError"`
	Install      Install   `json:"install"`
	Releases     []Release `json:"releases"`
}

type Options struct {
	Version  string
	Exe      string
	DataDir  string
	Log      *slog.Logger
	Settings func(context.Context) Settings
	// Found is told once of each newer release, and Failed of an update that didn't work.
	Found  func(version string, auto bool)
	Failed func(version, why string)
	// Before runs before an update; an error stops it.
	Before func(ctx context.Context, version string) error
	// Steps tells how far the tables of the databases are.
	Steps func() []int
	// Restart ends this program and starts the one that is now in place.
	Restart func()
	Changed func()
}

// Manager looks for releases once a day and installs them.
type Manager struct {
	Options
	spool, status string
	patience      time.Duration // how long the helper may take
	started       time.Time

	mu    sync.Mutex
	st    State
	found string
	tried string // by itself; a version that fails isn't tried again and again
}

func New(o Options) *Manager {
	m := &Manager{Options: o, spool: Spool, status: o.DataDir, patience: 15 * time.Minute, started: time.Now()}
	m.st = State{Current: o.Version, Install: detect(o.Version, o.Exe, Spool), Releases: []Release{}}
	if m.st.Install.How == ByHelper {
		m.status = Status
	}
	return m
}

// State returns what is known now.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

// Check reads the list of releases.
func (m *Manager) Check(ctx context.Context) State {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	list, err := Fetch(ctx)
	s := m.Settings(ctx)
	m.mu.Lock()
	m.st.CheckedAt, m.st.CheckError, m.st.NoReleases = time.Now().UnixMilli(), "", errors.Is(err, ErrNoReleases)
	if err == nil {
		m.st.Releases = list
		m.choose(s)
	} else if !m.st.NoReleases {
		m.st.CheckError = err.Error() // what the last good check found stays
	}
	st := m.st
	tell := err == nil && st.Available && m.found != st.Latest.Version
	if tell {
		m.found = st.Latest.Version
	}
	m.mu.Unlock()
	if tell && s.Mode != "off" {
		m.Found(st.Latest.Version, s.Mode == "auto" && st.Install.How != ByHand)
	}
	m.Changed()
	return st
}

// choose picks the newest release that fits the settings. The caller holds the lock.
func (m *Manager) choose(s Settings) {
	m.st.Latest = Pick(m.st.Releases, "", s.Previews)
	m.st.Available = m.st.Latest != nil && valid(m.Version) && newer(m.st.Latest.Version, m.Version)
}

// SettingsChanged applies new settings to what the last check found.
func (m *Manager) SettingsChanged(s Settings) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.choose(s)
}

// Start begins to install a version in the background. An older one is refused: it couldn't read the databases.
func (m *Manager) Start(v string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st.Installing != "" {
		return ErrBusy
	}
	if m.st.Install.How == ByHand {
		return ErrByHand
	}
	r := Pick(m.st.Releases, v, true)
	if v == "" || r == nil || !newer(r.Version, m.Version) {
		return ErrNewest
	}
	m.st.Installing, m.st.InstallError = v, ""
	go func() {
		err := m.install(r)
		if err != nil {
			m.failed(v, err.Error())
		}
	}()
	return nil
}

func (m *Manager) failed(v, why string) {
	m.Log.Error("the update failed", "version", v, "error", why)
	m.mu.Lock()
	m.st.Installing, m.st.InstallError, m.tried = "", why, v
	m.mu.Unlock()
	m.Failed(v, why)
	m.Changed()
}

func (m *Manager) install(r *Release) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := m.Before(ctx, r.Version); err != nil {
		return fmt.Errorf("the backup before the update: %w", err)
	}
	m.Log.Info("installing an update", "from", m.Version, "to", r.Version)
	if m.st.Install.How == ByHelper {
		return m.wait(ctx, r)
	}
	if err := Replace(ctx, r, m.Exe); err != nil {
		return err
	}
	o := Outcome{From: m.Version, Version: r.Version, Steps: m.Steps(), At: time.Now()}
	if err := o.write(m.status, 0o600); err != nil {
		return errors.Join(err, Swap(m.Exe)) // without this note the new program couldn't go back
	}
	m.Restart()
	return nil
}

// wait asks the helper. If it succeeds, it restarts the service, so this only ends with an error.
func (m *Manager) wait(ctx context.Context, r *Release) error {
	asked := time.Now()
	if err := ask(m.spool, r.Version); err != nil {
		return err
	}
	for end := time.After(m.patience); ; {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-end:
			return errors.New("the update helper didn't finish; \"journalctl -u cmdsmtp-update\" says why")
		case <-time.After(min(2*time.Second, m.patience/20)):
			if o, err := readOutcome(m.status); err == nil && o.At.After(asked) && o.Error != "" {
				return errors.New(o.Error)
			}
		}
	}
}

// Run sees how the last update ended, and then looks for new ones until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	last := time.After(settle)
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	m.ended()
	for {
		select {
		case <-ctx.Done():
			return
		case <-last:
			m.Settle()
		case now := <-t.C:
			m.tick(ctx, now)
		}
	}
}

// Settle ends the update that brought this program: it has lasted for a while, so the one before may go.
func (m *Manager) Settle() {
	if m.st.Install.How != BySelf {
		return
	}
	o, err := readOutcome(m.status)
	if err == nil && o.pending(m.Version) {
		m.Log.Info("updated", "from", o.From, "to", o.Version)
		o.Done, o.Starts, o.At = true, 0, time.Now()
		err = o.write(m.status, 0o600)
	}
	if err == nil {
		Clean(m.Exe)
	}
}

// ended notices an update that didn't last and brought this older program back.
func (m *Manager) ended() {
	o, err := readOutcome(m.status)
	if err != nil || o.Error == "" || o.From != m.Version {
		return
	}
	m.mu.Lock()
	known := m.st.Installing != "" || m.tried == o.Version
	m.mu.Unlock()
	if known {
		return
	}
	if time.Since(o.At) < 10*time.Minute {
		m.failed(o.Version, o.Error)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.st.InstallError, m.tried = o.Error, o.Version
}

// tick checks if it is time for that, and installs what was found if it should.
func (m *Manager) tick(ctx context.Context, now time.Time) {
	m.ended() // the helper's note may come after this program started
	s, st := m.Settings(ctx), m.State()
	if s.Mode == "off" || !valid(m.Version) || st.Installing != "" || now.Sub(m.started) < calm {
		return
	}
	if now.Sub(time.UnixMilli(st.CheckedAt)) >= every {
		if st = m.Check(ctx); st.CheckError != "" {
			m.Log.Warn("looking for updates failed", "error", st.CheckError)
		}
	}
	m.mu.Lock()
	tried := st.Available && m.tried == st.Latest.Version
	m.mu.Unlock()
	if s.Mode != "auto" || !st.Available || st.Install.How == ByHand || tried {
		return
	}
	if err := m.Start(st.Latest.Version); err != nil {
		m.Log.Warn("the update didn't start", "error", err)
	}
}
