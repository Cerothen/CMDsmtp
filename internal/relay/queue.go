package relay

import (
	"context"
	"errors"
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
	return &queue{r: r, signal: make(chan struct{}, 1), active: map[int64]int{}, rests: map[int64]rest{}}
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

func (q *queue) handOut(ctx, work context.Context, wg *sync.WaitGroup) {
	s := q.r.state.Load()
	var inUse []int64
	for _, p := range s.providers {
		if p.Enabled {
			inUse = append(inUse, p.ID)
		}
	}
	for i := range s.providers {
		p := &s.providers[i]
		q.mu.Lock()
		free := p.MaxConnections - q.active[p.ID]
		resting := time.Now().Before(q.rests[p.ID].until)
		if q.active[p.ID] > 0 && q.rests[p.ID].reason != "" {
			free = 0 // after a pause, one mail finds out whether it works again
		} else if q.rests[p.ID].reason != "" {
			free = min(free, 1)
		}
		q.mu.Unlock()
		if !p.Enabled || resting || free <= 0 {
			continue
		}
		ids, err := q.r.Mail.Take(ctx, p.ID, p.Name, p.Default, inUse, free)
		if err != nil {
			if ctx.Err() == nil {
				q.r.Log.Error("queue can't be read", "error", err)
			}
			return
		}
		q.mu.Lock()
		q.active[p.ID] += len(ids)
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
	res.Wait = waitAfter(j.Tries, res.Outcome)
	state, err := r.Mail.Finish(keep, j, res, message.Redact)
	if err != nil {
		// It stays "sending" and is taken up again at the next start.
		r.Log.Error("result not saved", "id", j.MessageID, "outcome", res.Outcome, "reply", res.Reply, "error", err)
		return
	}
	r.Log.Info("mail "+state, "id", j.MessageID, "provider", p.Name, "outcome", res.Outcome, "reply", res.Reply)
	r.Changed("mail")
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
		q.r.alert("CMDsmtp: "+p.Name+" doesn't send", x.reason+"\nMail waits in the queue.")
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
		q.r.alert("CMDsmtp: "+p.Name+" sends again", "Waiting mail goes out now.")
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
