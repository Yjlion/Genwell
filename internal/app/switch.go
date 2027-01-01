package app

import (
	"context"
	"errors"
	"time"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/kobold"
)

// loading follows koboldcpp while it restarts with other models.
type loading struct {
	begun time.Time
	gone  bool // it has stopped answering, so the next answer is the new one
}

const (
	loadLimit = 5 * time.Minute
	// koboldcpp answers for a moment longer before it restarts.
	loadGrace = 15 * time.Second
)

// wait reports whether a probe says nothing about the new models yet.
func (l *loading) wait(before, now backend.Caps, err error) bool {
	spent := time.Since(l.begun)
	if err != nil {
		l.gone = l.gone || errors.Is(err, backend.ErrOffline)
		return spent < loadLimit && !errors.Is(err, backend.ErrPassword)
	}
	same := before.ImageModel == now.ImageModel && before.TextModel == now.TextModel
	return !l.gone && same && spent < loadGrace
}

// keepAdminPassword must be called with a.mu held.
func (a *App) keepAdminPassword() {
	a.prefs.AdminPassword = ""
	if a.prefs.Remember {
		a.prefs.AdminPassword = a.adminPassword
	}
}

// admin returns the server if it lets Genwell switch models.
func (a *App) admin(password string) (*kobold.Client, string, error) {
	b, conn, err := a.online()
	if err != nil {
		return nil, "", err
	}
	k, ok := b.(*kobold.Client)
	if !ok || conn.Caps.Admin == 0 {
		return nil, "", errors.New("koboldcpp was not started in admin mode")
	}
	if password == "" {
		a.mu.Lock()
		password = a.adminPassword
		a.mu.Unlock()
	}
	return k, password, nil
}

// Configs lists the setups koboldcpp can switch to. An empty password means
// the one from last time.
func (a *App) Configs(ctx context.Context, password string) ([]string, error) {
	k, password, err := a.admin(password)
	if err != nil {
		return nil, err
	}
	list, err := k.Configs(ctx, password)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.b == backend.Backend(k) && a.adminPassword != password {
		a.adminPassword = password
		a.keepAdminPassword()
		a.savePrefs()
	}
	return list, nil
}

// SwitchTo makes koboldcpp load another setup.
func (a *App) SwitchTo(ctx context.Context, name string) error {
	k, password, err := a.admin("")
	if err != nil {
		return err
	}
	a.mu.Lock()
	for _, j := range a.jobs {
		if j.Status != "failed" && j.Status != "paused" {
			a.mu.Unlock()
			return errors.New("pictures are still waiting, and another model would draw them. Let them finish or stop them first")
		}
	}
	if !a.gates().draw.idle() {
		a.mu.Unlock()
		return errors.New("koboldcpp is still busy. Try again in a moment")
	}
	if a.b != backend.Backend(k) || a.conn.Status != "online" {
		a.mu.Unlock()
		return errors.New("the connection just changed. Try again")
	}
	a.conn.Status, a.loading = "loading", loading{begun: time.Now()}
	a.emit("conn", a.conn)
	a.mu.Unlock()

	if err = k.LoadConfig(ctx, password, name); err != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.b == backend.Backend(k) && a.conn.Status == "loading" {
			a.conn.Status = "online"
			a.emit("conn", a.conn)
		}
	}
	return err
}
