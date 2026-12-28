// Package guard slows down guessing of passwords.
package guard

import (
	"net/netip"
	"sync"
	"time"
)

// Limiter slows down guessing: after five wrong passwords an address waits, longer each time.
type Limiter struct {
	mu   sync.Mutex
	seen map[string]*attempts
	now  func() time.Time
}

type attempts struct {
	wrong int
	until time.Time
	last  time.Time
}

const (
	freeAttempts = 5
	longestWait  = 15 * time.Minute
	forgetAfter  = time.Hour
	mostSeen     = 10_000
)

func New() *Limiter { return &Limiter{seen: map[string]*attempts{}, now: time.Now} }

// key puts a whole IPv6 network together, since one person has all of its addresses.
func key(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Is4() {
		return ip
	}
	p, _ := a.Prefix(64)
	return p.String()
}

func (l *Limiter) Wait(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if a := l.seen[key(ip)]; a != nil {
		return max(0, a.until.Sub(l.now()))
	}
	return 0
}

func (l *Limiter) Failed(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	a := l.seen[key(ip)]
	if a == nil || now.Sub(a.last) > forgetAfter {
		if len(l.seen) >= mostSeen {
			for k, v := range l.seen {
				if now.Sub(v.last) > forgetAfter || len(l.seen) >= mostSeen {
					delete(l.seen, k)
				}
			}
		}
		a = &attempts{}
		l.seen[key(ip)] = a
	}
	a.wrong++
	a.last = now
	if n := a.wrong - freeAttempts; n >= 0 {
		a.until = now.Add(min(longestWait, 5*time.Second<<min(n, 10)))
	}
}

func (l *Limiter) Succeeded(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, key(ip))
}
