package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// hub tells open pages what changed. It sends only the kind of thing, never its content.
type hub struct {
	mu     sync.Mutex
	pages  map[chan string]struct{}
	timers map[string]bool // kinds that are about to be sent
	ctx    context.Context
	cancel context.CancelFunc
}

func newHub() *hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &hub{pages: map[chan string]struct{}{}, timers: map[string]bool{}, ctx: ctx, cancel: cancel}
}

func (h *hub) close() { h.cancel() }

// soon sends after a short while, so that a thousand mails don't make a thousand messages.
func (h *hub) soon(kind string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.timers[kind] {
		return
	}
	h.timers[kind] = true
	time.AfterFunc(300*time.Millisecond, func() {
		h.mu.Lock()
		delete(h.timers, kind)
		h.mu.Unlock()
		h.send(kind)
	})
}

func (h *hub) send(kind string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.pages {
		select {
		case c <- kind:
		default: // the page is behind: "all" makes it fetch everything once it catches up
			select {
			case <-c:
			default:
			}
			select {
			case c <- "all":
			default:
			}
		}
	}
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request, u *User) error {
	c, err := websocket.Accept(w, r, nil) // refuses other websites
	if err != nil {
		return nil // Accept has answered
	}
	defer c.CloseNow()
	news := make(chan string, 32)
	s.live.mu.Lock()
	s.live.pages[news] = struct{}{}
	s.live.mu.Unlock()
	defer func() {
		s.live.mu.Lock()
		delete(s.live.pages, news)
		s.live.mu.Unlock()
	}()
	ctx := c.CloseRead(r.Context())
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.live.ctx.Done():
			c.Close(websocket.StatusGoingAway, "")
			return nil
		case kind := <-news:
			if err := write(ctx, func(ctx context.Context) error { return wsjson.Write(ctx, c, map[string]string{"changed": kind}) }); err != nil {
				return nil
			}
		case <-tick.C:
			// Also ends the connection of somebody who was signed out elsewhere.
			if _, err := s.user(r); err != nil {
				c.Close(websocket.StatusPolicyViolation, "signed out")
				return nil
			}
			if err := write(ctx, c.Ping); err != nil {
				return nil
			}
		}
	}
}

func write(ctx context.Context, f func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return f(ctx)
}
