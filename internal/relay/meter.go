package relay

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/store"
)

// limit allows max in the last so many minutes. 0 is no limit.
type limit struct{ minutes, max int }

func clientLimits(c *store.Client) []limit {
	return []limit{{1, c.PerMinute}, {60, c.PerHour}, {24 * 60, c.PerDay}}
}

// meter counts by the minute. What was before the start comes from the mail log.
type meter struct {
	mu   sync.Mutex
	past func(context.Context, int64) ([]store.Minute, error)
	of   map[int64][]store.Minute
}

func newMeter(past func(context.Context, int64) ([]store.Minute, error)) *meter {
	return &meter{past: past, of: map[int64][]store.Minute{}}
}

// room returns how much still fits, at least 0.
func (m *meter) room(ctx context.Context, id int64, limits ...limit) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.left(ctx, id, limits)
}

func (m *meter) left(ctx context.Context, id int64, limits []limit) int {
	left := math.MaxInt
	for _, l := range limits {
		if l.max > 0 {
			left = 0
		}
	}
	if left > 0 {
		delete(m.of, id) // not counted: a later limit starts from the log
		return left
	}
	list, ok := m.of[id]
	if !ok {
		var err error
		if list, err = m.past(ctx, id); err != nil {
			return 0
		}
	}
	at := time.Now().Unix() / 60
	for len(list) > 0 && list[0].At <= at-24*60 {
		list = list[1:]
	}
	m.of[id] = list
	left = math.MaxInt
	for _, l := range limits {
		if l.max <= 0 {
			continue
		}
		used := 0
		for i := len(list) - 1; i >= 0 && list[i].At > at-int64(l.minutes); i-- {
			used += int(list[i].N)
		}
		left = min(left, max(l.max-used, 0))
	}
	return left
}

// take counts n if they all fit.
func (m *meter) take(ctx context.Context, id int64, n int, limits ...limit) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.left(ctx, id, limits) < n {
		return false
	}
	m.count(id, n)
	return true
}

func (m *meter) add(id int64, n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.count(id, n)
}

func (m *meter) count(id int64, n int) {
	list, ok := m.of[id]
	if !ok || n == 0 {
		return
	}
	at := time.Now().Unix() / 60
	if k := len(list); k > 0 && list[k-1].At == at {
		list[k-1].N += int64(n)
		return
	}
	m.of[id] = append(list, store.Minute{At: at, N: int64(n)})
}
