package app

import (
	"context"
	"net/url"
	"sync"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/cloud"
)

// gate lets one request at a time through to a server, most urgent first.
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

// gates are the ones to go through for the current connection. They are the
// same one if the same computer or service both draws and writes.
type gates struct {
	draw  *gate // also for koboldcpp's speech and search
	write *gate // prompts, replies and checks
}

// gates must be called with a.mu held.
func (a *App) gates() gates {
	at := a.place(a.conn.Service)
	if a.conn.Service == "" {
		at = computer(a.conn.URL)
	}
	g := gates{draw: a.gate(at)}
	g.write = g.draw
	if a.thinker != nil {
		g.write = a.gate(a.place(a.prefs.Think))
	}
	return g
}

// place is where a service works: online, or on a computer of one's own. It
// must be called with a.mu held.
func (a *App) place(service string) string {
	if service == cloud.OwnID {
		return computer(a.prefs.Services[service].Address)
	}
	return "service " + service
}

// gate must be called with a.mu held.
func (a *App) gate(at string) *gate {
	if a.allGates[at] == nil {
		a.allGates[at] = &gate{}
	}
	return a.allGates[at]
}

// computer is where a server runs. Two on the same one share its graphics card,
// so they take turns.
func computer(address string) string {
	if backend.IsLoopback(address) {
		return "here"
	}
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	return u.Hostname()
}

// lease holds at most one gate, so that two of them can never wait for each
// other. Staying at the same gate keeps it, and nobody gets in between.
type lease struct {
	prio int
	held *gate
}

func (l *lease) on(ctx context.Context, g *gate) error {
	if l.held == g {
		return ctx.Err()
	}
	l.off()
	if err := g.acquire(ctx, l.prio); err != nil {
		return err
	}
	l.held = g
	return nil
}

func (l *lease) off() {
	if l.held != nil {
		l.held.release()
		l.held = nil
	}
}
