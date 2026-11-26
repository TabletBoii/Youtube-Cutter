package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type Hub struct {
	ctx      context.Context
	mu       sync.Mutex
	subs     map[chan bool]struct{}
	clients  int
	seen     bool
	lastLeft time.Time
	closed   bool
}

func NewHub(ctx context.Context) *Hub {
	return &Hub{ctx: ctx, subs: map[chan bool]struct{}{}}
}

func (h *Hub) Context() context.Context { return h.ctx }

func (h *Hub) Notify() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- false:
		default:
		}
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		select {
		case <-ch:
		default:
		}
		ch <- true
	}
}

func (h *Hub) Idle() (time.Duration, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.seen || h.clients > 0 {
		return 0, false
	}
	return time.Since(h.lastLeft), true
}

func (h *Hub) subscribe() (chan bool, func()) {
	ch := make(chan bool, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.clients++
	h.seen = true
	if h.closed {
		ch <- true
	}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.clients--
		h.lastLeft = time.Now()
		h.mu.Unlock()
	}
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, done := s.Hub.subscribe()
	defer done()

	send := func(event string, data any) error {
		payload, _ := json.Marshal(data)
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
			return err
		}
		return rc.Flush()
	}
	if send("status", map[string]any{"setup": s.Deps.Status()}) != nil {
		return
	}
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case bye := <-ch:
			if bye {
				send("bye", map[string]any{})
				return
			}
			if send("status", map[string]any{"setup": s.Deps.Status()}) != nil {
				return
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}
