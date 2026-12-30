package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/yjlion/genwell/internal/library"
)

// Spent is what went to a service in a day.
type Spent struct {
	Dollars  float64 `json:"dollars"`
	Requests int     `json:"requests"`
	Unknown  int     `json:"unknown,omitempty"` // of those, how many did not say what they cost
}

// costsView is what the window shows.
type costsView struct {
	Today   map[string]Spent `json:"today"`
	Month   map[string]Spent `json:"month"`
	Limit   float64          `json:"limit"`
	Reached bool             `json:"reached"`
}

const (
	dayForm  = "2006-01-02"
	keptDays = 400
)

func today() string { return time.Now().Format(dayForm) }

func (a *App) costsFile() string { return filepath.Join(a.DataDir, "costs.json") }

func (a *App) loadCosts() {
	if b, err := os.ReadFile(a.costsFile()); err == nil {
		_ = json.Unmarshal(b, &a.costs)
	}
	if a.costs == nil {
		a.costs = map[string]map[string]Spent{}
	}
	old := time.Now().AddDate(0, 0, -keptDays).Format(dayForm)
	for day := range a.costs {
		if day < old {
			delete(a.costs, day)
		}
	}
}

// spent adds a request to what a service has cost.
func (a *App) spent(service string, dollars float64, known bool) {
	a.costMu.Lock()
	defer a.costMu.Unlock()
	a.mu.Lock()
	day := a.costs[today()]
	if day == nil {
		day = map[string]Spent{}
		a.costs[today()] = day
	}
	s := day[service]
	s.Requests++
	s.Dollars += dollars
	if !known {
		s.Unknown++
	}
	day[service] = s
	b, _ := json.Marshal(a.costs)
	a.emit("costs", a.costsView())
	a.mu.Unlock()
	_ = library.WriteFile(a.costsFile(), b, 0o600)
}

// costsView must be called with a.mu held.
func (a *App) costsView() costsView {
	v := costsView{Today: map[string]Spent{}, Month: map[string]Spent{}, Limit: a.prefs.Limit}
	total := 0.0
	for day, list := range a.costs {
		for id, s := range list {
			if day[:min(7, len(day))] == today()[:7] {
				m := v.Month[id]
				v.Month[id] = Spent{m.Dollars + s.Dollars, m.Requests + s.Requests, m.Unknown + s.Unknown}
			}
			if day == today() {
				v.Today[id] = s
				total += s.Dollars
			}
		}
	}
	v.Reached = v.Limit > 0 && total >= v.Limit
	return v
}

// overLimit reports whether a job has to wait until tomorrow, because it would
// cost money. It must be called with a.mu held.
func (a *App) overLimit(j *job) bool {
	if a.prefs.Limit <= 0 || !a.charges(j) || !a.costsView().Reached {
		return false
	}
	// Free models can go on. Pictures are never free.
	return (j.Kind != "check" && a.drawsPaid()) || !a.prefs.Services[a.checker()].Free
}

// lookAtOwn asks the person's own server again what it can do, because its
// model may have been loaded or changed since. It leaves a busy one alone.
func (a *App) lookAtOwn() {
	a.mu.Lock()
	t, ok := a.thinker.(thinker)
	idle := ok && t.Service.Own && a.gates().write.idle()
	a.mu.Unlock()
	if idle {
		go a.lookAtThinker(t)
	}
}
