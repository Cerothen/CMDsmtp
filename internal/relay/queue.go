package relay

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// queue sends what is due, with a limit for each provider, so that a slow one doesn't hold up the others.
type queue struct {
	r      *Relay
	signal chan struct{}
	mu     sync.Mutex
	active map[int64]int
	rests  map[int64]rest
	limits *meter  // of providers, in mails
	inUse  []int64 // at the last look
}

// rest gives a provider that can't be used a pause, instead of trying it with every mail.
type rest struct {
	until  time.Time
	reason string
	auth   bool // somebody must do something
	times  int  // how often in a row
	told   bool // an alert went out
}

func newQueue(r *Relay) *queue {
	return &queue{r: r, signal: make(chan struct{}, 1), active: map[int64]int{}, rests: map[int64]rest{}, limits: newMeter(r.attempts)}
}

func (q *queue) wake() {
	select {
	case q.signal <- struct{}{}:
	default:
	}
}

// waits are the pauses after the first, second, ... failed attempt.
var waits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour}

const uncertainWait = 10 * time.Minute

func waitAfter(tries int, outcome string) time.Duration {
	w := waits[min(max(tries, 1), len(waits))-1]
	if outcome == store.Uncertain {
		return max(w, uncertainWait)
	}
	return w
}

// run hands out work until ctx ends, then waits for the workers, which may use the time that work has.
func (q *queue) run(ctx, work context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for ctx.Err() == nil {
		q.handOut(ctx, work, &wg)
		wait := time.Minute
		if at, err := q.r.Mail.NextDue(ctx); err == nil && at > 0 {
			// Due already, but no worker is free or the provider rests: a finished one wakes the queue.
			wait = min(max(time.Until(time.UnixMilli(at)), time.Second), wait)
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-q.signal:
		case <-t.C:
		}
		t.Stop()
	}
}

// look finds out which providers are in use, and which of them can't take mail now because they rest, are
// just being tried again or have reached their limit. Having no free connection is no reason: mail waits for one.
func (q *queue) look(ctx context.Context, s *state) (inUse, resting []int64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range s.providers {
		p := &s.providers[i]
		if !p.Enabled {
			continue
		}
		inUse = append(inUse, p.ID)
		x := q.rests[p.ID]
		if time.Now().Before(x.until) || x.reason != "" && q.active[p.ID] > 0 || q.limits.room(ctx, p.ID, providerLimits(p)...) <= 0 {
			resting = append(resting, p.ID)
		}
	}
	return
}

func providerLimits(p *store.Provider) []limit {
	return []limit{{1, p.PerMinute}, {24 * 60, p.PerDay}}
}

// attempts counts what a provider got in the last day.
func (r *Relay) attempts(ctx context.Context, id int64) ([]store.Minute, error) {
	p := r.state.Load().provider(id)
	if p == nil {
		return nil, nil
	}
	return r.Mail.ProviderMinutes(ctx, p.Name)
}

func (q *queue) handOut(ctx, work context.Context, wg *sync.WaitGroup) {
	s := q.r.state.Load()
	inUse, resting := q.look(ctx, s)
	var groups []int64
	turn := map[int64][]int64{}
	for _, g := range s.groups {
		groups = append(groups, g.ID)
		if first := pick(g.Providers, inUse, resting, 0); first != 0 {
			turn[first] = append(turn[first], g.ID)
		}
	}
	failed := func(err error) {
		if ctx.Err() == nil {
			q.r.Log.Error("queue can't be read", "error", err)
		}
	}
	if len(groups) > 0 && len(resting) > 0 || !slices.Equal(inUse, q.inUse) {
		if err := q.r.Mail.Free(ctx, groups, inUse, resting); err != nil {
			failed(err)
			return
		}
		q.inUse = inUse
	}
	for i := range s.providers {
		p := &s.providers[i]
		if !p.Enabled || slices.Contains(resting, p.ID) {
			continue
		}
		q.mu.Lock()
		free := min(p.MaxConnections-q.active[p.ID], q.limits.room(ctx, p.ID, providerLimits(p)...))
		if q.rests[p.ID].reason != "" {
			free = min(free, 1) // after a pause, one mail finds out whether it works again
		}
		q.mu.Unlock()
		if free <= 0 {
			continue
		}
		ids, err := q.r.Mail.Take(ctx, store.Claim{Provider: p.ID, Name: p.Name, Turn: turn[p.ID], Default: p.Default, Groups: groups, InUse: inUse, Limit: free})
		if err != nil {
			failed(err)
			return
		}
		q.mu.Lock()
		q.active[p.ID] += len(ids)
		q.limits.add(p.ID, len(ids))
		q.mu.Unlock()
		for _, id := range ids {
			wg.Go(func() {
				q.one(work, p, id)
				q.mu.Lock()
				q.active[p.ID]--
				q.mu.Unlock()
				q.wake()
			})
		}
	}
}

func (q *queue) one(ctx context.Context, p *store.Provider, id int64) {
	r := q.r
	keep := context.WithoutCancel(ctx) // the result is saved also while the program stops
	j, err := r.Mail.LoadJob(keep, id)
	if err != nil {
		r.Log.Error("mail can't be read", "delivery", id, "error", err)
		if err := r.Mail.PutBack(keep, id, waits[1]); err != nil {
			r.Log.Error("mail not put back", "delivery", id, "error", err)
		}
		return
	}
	res, err := r.send(ctx, p, j)
	var bad *problem
	if errors.As(err, &bad) {
		q.pause(p, bad)
	} else {
		q.resume(p)
	}
	s := r.state.Load()
	inUse, resting := q.look(keep, s)
	settle(j, s.group(j.Group), p.ID, inUse, resting, &res, bad != nil)
	r.suppress(keep, p, &res)
	state, err := r.Mail.Finish(keep, j, res, message.Redact)
	if err != nil {
		// It stays "sending" and is taken up again at the next start.
		r.Log.Error("result not saved", "id", j.MessageID, "outcome", res.Outcome, "reply", res.Reply, "error", err)
		return
	}
	r.Log.Info("mail "+state, "id", j.MessageID, "provider", p.Name, "outcome", res.Outcome, "reply", res.Reply)
	r.Changed("mail")
	r.report(keep, s, p, j, res, state)
}

// report tells about mail that went another way than planned, or not at all.
func (r *Relay) report(ctx context.Context, s *state, p *store.Provider, j *store.Job, res store.Result, state string) {
	if j.ClientID == 0 && j.ClientName == store.Own {
		return // a notification about a notification would go in circles
	}
	if g := s.group(j.Group); g != nil && res.Outcome == store.Sent && len(g.Providers) > 0 && g.Providers[0] != p.ID {
		r.notify(EventFailover, "failover "+g.Name, g.Name+" uses "+p.Name, "The first provider of the failover group "+g.Name+" couldn't send, so "+p.Name+" did.")
	}
	if state != store.Failed && state != store.DeadLetter {
		return
	}
	n, err := r.Mail.Troubled(ctx, time.Now().Add(-time.Hour).UnixMilli())
	if err != nil {
		r.Log.Error("failed mail not counted", "error", err)
		return
	}
	if limit := max(s.settings.FailedPerHour, 1); n >= limit {
		r.notify(EventFailed, "failed", "Mail wasn't delivered", clipText(fmt.Sprintf("From %s to %s: %s", j.ClientName, strings.Join(j.To, ", "), res.Reply), 400))
	}
}

func (q *queue) pause(p *store.Provider, why *problem) {
	d := time.Minute
	if why.step == "auth" {
		d = 5 * time.Minute // more wrong passwords could lock the account
	}
	q.mu.Lock()
	x := q.rests[p.ID]
	x.until, x.reason, x.auth, x.times = time.Now().Add(d), why.Error(), why.step == "auth", x.times+1
	// A refused sign-in needs a person. A server that is away for ten minutes may need one.
	tell := !x.told && (x.auth || x.times >= 10)
	x.told = x.told || tell
	q.rests[p.ID] = x
	q.mu.Unlock()
	if tell {
		q.r.notify(EventProvider, "down "+p.Name, p.Name+" doesn't send", x.reason+"\nMail waits in the queue, or goes to the next provider of its failover group.")
	}
	q.r.Log.Warn("provider paused", "provider", p.Name, "for", d, "reason", why.Error())
	time.AfterFunc(d, q.wake)
	q.r.Changed("providers")
}

func (q *queue) resume(p *store.Provider) {
	q.mu.Lock()
	x, was := q.rests[p.ID]
	delete(q.rests, p.ID)
	q.mu.Unlock()
	if x.told {
		q.r.notify(EventProvider, "up "+p.Name, p.Name+" sends again", "Waiting mail goes out now.")
	}
	if was {
		q.r.Log.Info("provider works again", "provider", p.Name)
		q.r.Changed("providers")
	}
}

// ProviderProblem returns why a provider is paused, or "", and whether its sign-in is the reason.
func (r *Relay) ProviderProblem(id int64) (reason string, auth bool) {
	r.queue.mu.Lock()
	defer r.queue.mu.Unlock()
	return r.queue.rests[id].reason, r.queue.rests[id].auth
}

// Works ends a provider's pause after a test showed that it is fine.
func (r *Relay) Works(p store.Provider) { r.queue.resume(&p); r.queue.wake() }

// Resume ends a provider's pause, after its settings changed.
func (r *Relay) Resume(id int64) {
	r.queue.mu.Lock()
	delete(r.queue.rests, id)
	r.queue.mu.Unlock()
	r.queue.wake()
}

// Wake makes the queue look for work now.
func (r *Relay) Wake() { r.queue.wake() }
