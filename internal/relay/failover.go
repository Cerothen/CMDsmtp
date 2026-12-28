package relay

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/Cerothen/CMDsmtp/internal/store"
)

func (s *state) group(id int64) *store.Group {
	for i := range s.groups {
		if s.groups[i].ID == id {
			return &s.groups[i]
		}
	}
	return nil
}

// pick returns the first member that is in use, doesn't rest and isn't the one given, or 0.
func pick(members, inUse, resting []int64, not int64) int64 {
	for _, id := range members {
		if id != not && slices.Contains(inUse, id) && !slices.Contains(resting, id) {
			return id
		}
	}
	return 0
}

// settle decides after an attempt by provider p who tries next and when. broken: the provider itself
// didn't work, so the mail had no part in it.
func settle(j *store.Job, g *store.Group, p int64, inUse, resting []int64, res *store.Result, broken bool) {
	res.Wait = waitAfter(j.Tries, res.Outcome)
	res.Next = store.Plan{Provider: j.Provider, Uncertain: j.Uncertain}
	if res.Outcome == store.Uncertain {
		res.Next.Uncertain++
	}
	if g == nil {
		res.GiveUp = res.Outcome == store.Uncertain && j.OnUncertain == "never"
		return
	}
	res.Next = store.Plan{Provider: p, TriesHere: j.TriesHere, Uncertain: res.Next.Uncertain, Stay: j.Stay}
	at := slices.Index(g.Providers, p)
	later := g.Providers[at+1:]
	after := pick(later, inUse, resting, p)
	other := after
	if other == 0 {
		other = pick(g.Providers, inUse, resting, p)
	}

	if g.OnPolicy && !j.Stay && slices.ContainsFunc(later, func(id int64) bool { return slices.Contains(inUse, id) }) {
		moved := false
		for a, r := range res.Recipients {
			if r.Policy {
				delete(res.Recipients, a)
				moved = true
			}
		}
		if moved {
			res.Outcome = store.Deferred
			res.Next.Provider, res.Next.TriesHere = after, 0
			if after != 0 {
				res.Wait = 0
			}
			return
		}
	}

	switch {
	case res.Outcome == store.Uncertain:
		switch {
		case j.OnUncertain == "never":
			res.GiveUp = true
		case j.OnUncertain != "fallback":
			res.Next.Stay = true
		case res.Next.Uncertain%2 == 0 && other != 0:
			// The same provider had its second chance.
			res.Next.Provider, res.Next.TriesHere = other, 0
		}
	case res.Outcome != store.Deferred || j.Stay:
	case broken:
		res.Next.Provider, res.Next.TriesHere = 0, 0
		if other != 0 {
			res.Wait = 0
		}
	default:
		res.Next.TriesHere++
		if res.Next.TriesHere >= g.SwitchAfter && other != 0 {
			res.Next.Provider, res.Next.TriesHere = other, 0
			if after != 0 {
				res.Wait = 0 // back at the start of the chain, the pause applies
			}
		}
	}
}

// aboutPolicy says whether a refusal is about what this provider allows, so that another one may take the mail.
func aboutPolicy(step string, e *smtp.SMTPError) bool {
	c := e.EnhancedCode
	return step == "MAIL" || c[0] == 5 && (c[1] == 7 || c == smtp.EnhancedCode{5, 4, 5} || c == smtp.EnhancedCode{5, 3, 4})
}

// noMailbox is only true for answers that say so, never for full mailboxes, limits or refused content.
func noMailbox(e *smtp.SMTPError) bool {
	return e.EnhancedCode[0] == 5 && e.EnhancedCode[1] == 1 && slices.Contains([]int{1, 6, 10}, e.EnhancedCode[2])
}

// suppressedFor finds the entry for an address or its whole domain.
func (s *state) suppressedFor(address string) (store.Suppression, bool) {
	a := strings.ToLower(address)
	x, ok := s.suppressed[a]
	if at := strings.LastIndexByte(a, '@'); !ok && at >= 0 {
		x, ok = s.suppressed[a[at:]]
	}
	return x, ok && (x.ExpiresAt == nil || *x.ExpiresAt > time.Now().UnixMilli())
}

// suppress remembers mailboxes that don't exist.
func (r *Relay) suppress(ctx context.Context, p *store.Provider, res *store.Result) {
	s := r.Settings()
	if !s.AutoSuppress {
		return
	}
	n := 0
	for _, to := range res.Recipients {
		if !to.Dead {
			continue
		}
		until := time.Now().AddDate(0, 0, s.SuppressDays).UnixMilli()
		if err := r.Core.Suppress(ctx, p.Name+": "+to.Reply, "auto", &until, to.Address); err != nil {
			r.Log.Error("address not put on the suppression list", "error", err)
			continue
		}
		n++
	}
	if n == 0 {
		return
	}
	r.reload.Lock()
	defer r.reload.Unlock()
	if err := r.load(ctx); err != nil {
		r.Log.Error("suppression list not read", "error", err)
	}
	r.Changed("suppressions")
}
