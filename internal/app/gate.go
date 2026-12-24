package app

import (
	"context"
	"sync"
)

// gate lets one request at a time through to the server, most urgent first.
type gate struct {
	mu      sync.Mutex
	busy    bool
	waiting []*waiter
}

type waiter struct {
	prio  int
	ready chan struct{}
}

func (g *gate) acquire(ctx context.Context, prio int) error {
	g.mu.Lock()
	if !g.busy {
		g.busy = true
		g.mu.Unlock()
		return nil
	}
	w := &waiter{prio, make(chan struct{})}
	at := len(g.waiting)
	for i, o := range g.waiting {
		if prio < o.prio {
			at = i
			break
		}
	}
	g.waiting = append(g.waiting[:at], append([]*waiter{w}, g.waiting[at:]...)...)
	g.mu.Unlock()
	select {
	case <-w.ready:
		return nil
	case <-ctx.Done():
		g.mu.Lock()
		for i, o := range g.waiting {
			if o == w {
				g.waiting = append(g.waiting[:i], g.waiting[i+1:]...)
				g.mu.Unlock()
				return ctx.Err()
			}
		}
		g.mu.Unlock()
		g.release() // it was handed to us just now
		return ctx.Err()
	}
}

func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.waiting) == 0 {
		g.busy = false
		return
	}
	w := g.waiting[0]
	g.waiting = g.waiting[1:]
	close(w.ready)
}

func (g *gate) idle() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.busy
}
