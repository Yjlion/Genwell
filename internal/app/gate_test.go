package app

import (
	"context"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/fakekobold"
)

// drawingNow reports whether a picture is being made at this moment.
func (r *rig) drawingNow() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, j := range r.jobs {
		if j.Kind == "image" && j.Status == "running" {
			return true
		}
	}
	return false
}

func TestOnlineRepliesDoNotWaitForPictures(t *testing.T) {
	t.Parallel()
	r, _ := startCloud(t, fakekobold.Options{StepTime: 150 * time.Millisecond}, nil)
	r.connect()
	r.must(r.SetThinker(bg, with("openai")))
	id, err := r.NewChat([]string{r.person("Ann")}, "")
	r.must(err)
	r.generate(one("a fox"))
	r.wait("the picture to begin", r.drawingNow)
	r.must(r.Say(id, "Hello"))
	r.wait("the reply", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.replies) == 0 })
	if _, err := r.Improve(bg, "a wolf"); err != nil {
		t.Error(err)
	}
	if !r.drawingNow() {
		t.Error("the reply waited for the picture")
	}
	if n := len(r.read(id).Messages); n < 2 {
		t.Error(n, "messages")
	}
}

func TestChecksOnlineRunBesideDrawing(t *testing.T) {
	t.Parallel()
	r, _ := startCloud(t, fakekobold.Options{StepTime: 60 * time.Millisecond}, nil)
	r.connect()
	r.must(r.SetThinker(bg, with("openai")))
	r.SetAuto(true, false)
	g := one("a fox")
	g.Count = 2
	r.generate(g)
	r.wait("a check while the second one is drawn", func() bool {
		list := r.Lib.List()
		return len(list) == 1 && list[0].Check != nil && list[0].Check.Status == "done" && r.drawingNow()
	})
}

func TestOneServerStillTakesTurns(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{StepTime: 5 * time.Millisecond}, nil).connect()
	r.SetAuto(true, false)
	g := one("a fox")
	g.Count = 3
	r.generate(g)
	for !r.idle() {
		r.mu.Lock()
		n, checking, waiting := 0, false, false
		for _, j := range r.jobs {
			if j.Status == "running" {
				n++
				checking = checking || j.Kind == "check"
			}
			waiting = waiting || (j.Status == "queued" && j.Kind == "image")
		}
		r.mu.Unlock()
		if n > 1 || (checking && waiting) {
			t.Fatalf("%d at work, checking before the pictures: %v", n, checking && waiting)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestLeaseHoldsOneGate(t *testing.T) {
	t.Parallel()
	x, y := &gate{}, &gate{}
	l := lease{prio: prioPerson}
	for _, g := range []*gate{x, x, y, x} {
		if err := l.on(bg, g); err != nil || x.idle() == y.idle() {
			t.Fatal("not exactly one", err)
		}
	}
	ctx, cancel := context.WithTimeout(bg, 10*time.Millisecond)
	defer cancel()
	if other := (lease{}); other.on(ctx, x) == nil || other.held != nil {
		t.Error("two at the same gate")
	}
	l.off()
	l.off()
	if !x.idle() || !y.idle() {
		t.Error("something is still held")
	}
}

func TestSameComputerSameGate(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"http://127.0.0.1:5001", "http://localhost:11434", true},
		{"http://192.168.1.5:5001", "http://192.168.1.5:11434", true},
		{"http://192.168.1.5:5001", "http://127.0.0.1:5001", false},
	} {
		if (computer(c.a) == computer(c.b)) != c.same {
			t.Error(c)
		}
	}
}
