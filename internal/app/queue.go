package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend/cloud"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
)

// savedJob is a job as it is kept in queue.json.
type savedJob struct {
	View     jobView       `json:"view"`
	Paid     bool          `json:"paid,omitempty"` // it had been sent to a paid service
	Prio     int           `json:"prio"`
	Image    library.Image `json:"image"`
	Shape    string        `json:"shape,omitempty"`
	UseRef   bool          `json:"useRef,omitempty"`
	Proposal *fix.Proposal `json:"proposal,omitempty"`
	Brief    *ai.Depiction `json:"brief,omitempty"`
	Refs     [][2]string   `json:"refs,omitempty"` // name, picture
	Words    string        `json:"words,omitempty"`
	Mask     []byte        `json:"mask,omitempty"` // PNG
	Denoise  float64       `json:"denoise,omitempty"`
	Auto     bool          `json:"auto,omitempty"`
	Times    int           `json:"times,omitempty"`
}

// saveQueueAfter is how long to wait for more changes before writing.
const saveQueueAfter = 300 * time.Millisecond

func (a *App) queueFile() string { return filepath.Join(a.DataDir, "queue.json") }

// queueChanged must be called with a.mu held.
func (a *App) queueChanged() {
	if a.queueTimer == nil && !a.queueShut {
		a.queueTimer = time.AfterFunc(saveQueueAfter, func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.queueTimer != nil && !a.queueShut {
				a.saveQueue()
			}
		})
	}
}

// saveQueue writes what is waiting. If that fails, the old file goes: it might
// say that something is still waiting which has been paid for meanwhile. It must
// be called with a.mu held.
func (a *App) saveQueue() {
	if a.queueTimer != nil {
		a.queueTimer.Stop()
		a.queueTimer = nil
	}
	var out []savedJob
	for _, j := range a.jobs {
		if j.saved != "" { // finished, but not yet off the list
			continue
		}
		s := savedJob{View: j.jobView, Paid: j.paid && j.Status == "running", Prio: j.prio, Image: j.image, Shape: j.shape, UseRef: j.useRef,
			Proposal: j.proposal, Brief: j.brief, Words: j.words, Mask: j.maskPNG(), Denoise: j.denoise, Auto: j.auto, Times: j.times}
		s.View.Progress = nil
		for _, r := range j.refs {
			s.Refs = append(s.Refs, [2]string{r.name, r.image})
		}
		out = append(out, s)
	}
	if len(out) > 0 {
		if b, err := json.Marshal(out); err == nil && library.WriteFile(a.queueFile(), b, 0o600) == nil {
			return
		}
	}
	_ = os.Remove(a.queueFile())
}

func (j *job) maskPNG() []byte {
	if j.mask == nil {
		return nil
	}
	if j.drawnMask == nil {
		var b bytes.Buffer
		if png.Encode(&b, j.mask) == nil {
			j.drawnMask = b.Bytes()
		}
	}
	return j.drawnMask
}

// loadQueue brings back what was waiting when Genwell closed. Nothing starts
// by itself: the person may have closed it to stop just that.
func (a *App) loadQueue() {
	b, err := os.ReadFile(a.queueFile())
	if err != nil {
		return
	}
	var saved []savedJob
	if json.Unmarshal(b, &saved) != nil {
		return
	}
	var over []doneView
	for _, s := range saved {
		if s.View.ID == "" || (s.View.Kind == "check" && !a.has(s.View.ImageID)) {
			continue
		}
		j := &job{jobView: s.View, prio: s.Prio, image: s.Image, shape: s.Shape, useRef: s.UseRef, proposal: s.Proposal, brief: s.Brief,
			words: s.Words, denoise: s.Denoise, auto: s.Auto, times: s.Times}
		for _, r := range s.Refs {
			j.refs = append(j.refs, reference{r[0], r[1]})
		}
		lost := false
		if s.Mask != nil {
			if m, err := png.Decode(bytes.NewReader(s.Mask)); err == nil {
				j.mask = image.NewGray(m.Bounds())
				draw.Draw(j.mask, m.Bounds(), m, m.Bounds().Min, draw.Src)
			} else {
				lost = true // without it, the wrong area would be redrawn
			}
		}
		const charged = "Genwell closed while the service was working on this. It may have been charged, so it was not sent again"
		switch {
		case lost:
			continue
		case s.Paid && j.Kind == "check":
			a.Lib.SetCheck(j.ImageID, &library.Check{Status: "failed", Error: charged, Issues: []ai.Issue{}})
			continue
		case s.Paid:
			j.Status, j.Error = "failed", charged
		case j.Status != "failed":
			j.Status, j.Error = "paused", ""
		}
		if j.Status == "failed" {
			over = append(over, j.over("failed"))
		}
		a.seq++
		j.seq = a.seq
		a.jobs = append(a.jobs, j)
	}
	a.done = over
}

func (a *App) has(id string) bool { _, ok := a.Lib.Get(id); return ok }

// Continue starts what was waiting when Genwell last closed.
func (a *App) Continue() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, j := range a.jobs {
		if j.Status == "paused" {
			j.Status = "queued"
			a.emit("job", j.jobView)
		}
	}
	a.queueChanged()
	a.poke()
}

// Discard forgets it instead.
func (a *App) Discard() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancelLocked(func(j *job) bool { return j.Status == "paused" })
}

// charges reports whether working on j uses a paid service. It must be called
// with a.mu held.
func (a *App) charges(j *job) bool {
	writes := a.checker() != ""
	if j.Kind == "check" {
		return writes
	}
	return a.drawsPaid() || (writes && (j.brief != nil || j.words != "" || (j.larger() && j.image.Prompt == "")))
}

// drawsPaid reports whether pictures are charged for. It must be called with
// a.mu held.
func (a *App) drawsPaid() bool { return a.conn.Service != "" && a.conn.Service != cloud.OwnID }
