package app

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/fakekobold"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
)

// again closes Genwell and starts it once more with the same folder.
func (r *rig) again() *rig {
	r.t.Helper()
	r.Close()
	return r.after()
}

// after starts Genwell on the folder as it is now, as after a crash.
func (r *rig) after() *rig {
	r.t.Helper()
	a, err := New(r.DataDir, "test")
	r.must(err)
	a.ProbeEvery, a.NewCloud = r.ProbeEvery, r.NewCloud
	a.Start()
	r.t.Cleanup(a.Close)
	return &rig{a, r.t, r.fake, r.url}
}

func (r *rig) statuses() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := ""
	for _, j := range r.jobs {
		out += j.Status + " "
	}
	return trim(out)
}

func TestQueueComesBack(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{StepTime: 40 * time.Millisecond}, nil).connect()
	r.SetAuto(false, false)
	g := one("a fox")
	g.Count = 3
	r.generate(g)
	r.wait("a running job", func() bool { imgs, _ := r.fake.Requests(); return len(imgs) == 1 })
	r = r.again()
	if got := r.statuses(); got != "paused paused paused" {
		t.Fatal(got)
	}
	n, _ := r.fake.Requests()
	r.wait("the connection", func() bool { return r.status() == "online" })
	r.Cancel("", "") // is for what is running
	time.Sleep(80 * time.Millisecond)
	if now, _ := r.fake.Requests(); len(now) != len(n) || r.statuses() != "paused paused paused" {
		t.Fatal("it began without being asked to")
	}
	r.fake.SetOptions(func(o *fakekobold.Options) { o.StepTime = time.Millisecond })
	r.Continue()
	r.wait("the pictures", func() bool { return r.idle() && len(r.Lib.List()) == 3 })
	r = r.again()
	if r.statuses() != "" {
		t.Error("finished jobs came back:", r.statuses())
	}
	if _, err := os.Stat(r.queueFile()); err == nil {
		t.Error("an empty queue was kept")
	}
}

func TestQueueCanBeDiscarded(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{StepTime: 40 * time.Millisecond}, nil).connect()
	r.generate(one("a fox"))
	r = r.again()
	r.Discard()
	if r.statuses() != "" || r.over() != "stopped" {
		t.Error(r.statuses(), r.over())
	}
	if r = r.again(); r.statuses() != "" {
		t.Error("it came back")
	}
}

func TestQueueKeepsEverything(t *testing.T) {
	t.Parallel()
	a, err := New(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	mask := image.NewGray(image.Rect(0, 0, 8, 6))
	mask.Pix[11] = 255
	was := &job{jobView: jobView{Kind: "fix", Title: "Fox", Prompt: "a fox", ImageID: "x", Width: 64, Height: 48}, prio: prioFix,
		image: library.Image{App: "comics", Owner: "o", Batch: "b", Prompt: "a fox", Seed: 7, Parent: "x", Depth: 1}, shape: "wide", useRef: true,
		proposal: &fix.Proposal{Kind: fix.Area, AreaPrompt: "a paw"}, brief: &ai.Depiction{Scene: "a wood"}, refs: []reference{{"Ann", "p"}},
		words: "at night", mask: mask, denoise: 0.6, auto: true, times: 2}
	a.mu.Lock()
	a.enqueue(was)
	a.saveQueue()
	a.mu.Unlock()
	info, err := os.Stat(a.queueFile())
	if err != nil || (os.PathSeparator == '/' && info.Mode().Perm() != 0o600) {
		t.Error("prompts are private", err)
	}
	b, err := New(a.DataDir, "test")
	if err != nil || len(b.jobs) != 1 {
		t.Fatal(err, len(b.jobs))
	}
	got := b.jobs[0]
	if string(got.mask.Pix) != string(mask.Pix) || got.refs[0] != was.refs[0] || got.Status != "paused" || got.ID != was.ID {
		t.Errorf("%+v", got)
	}
	got.Status = "queued"
	b.mu.Lock()
	b.saveQueue()
	b.mu.Unlock()
	one, _ := os.ReadFile(a.queueFile())
	a.mu.Lock()
	a.saveQueue()
	a.mu.Unlock()
	if two, _ := os.ReadFile(a.queueFile()); string(one) != string(two) {
		t.Errorf("something was lost:\n%s\n%s", one, two)
	}
	a.stop()
	b.stop()
}

// A crash is a copy of the folder, taken while the service is at work.
func TestQueueNeverPaysTwice(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{})
	r, fake := startCloud(t, fakekobold.Options{}, nil)
	pay := with("openai")
	pay.Remember = true
	r.must(r.ConnectCloud(bg, pay))
	fake.Look(func(f *fakekobold.Cloud) { f.Hold = hold })
	g := one("a fox")
	g.Count = 2
	r.generate(g)
	r.wait("the request", func() bool { return len(fake.Requests("")) == 1 })
	crashed := t.TempDir()
	r.must(os.CopyFS(crashed, os.DirFS(r.DataDir)))
	close(hold)
	live := r.DataDir
	r.DataDir = crashed
	r2 := r.after()
	r.mu.Lock()
	r.DataDir = live
	r.mu.Unlock()
	r.wait("the rest", r.idle)
	sent := len(fake.Requests(""))
	r2.wait("the connection", func() bool { return r2.status() == "online" })
	if got := r2.statuses(); got != "failed paused" || r2.over() != "failed" {
		t.Fatal(got, r2.over())
	}
	time.Sleep(50 * time.Millisecond)
	if len(fake.Requests("")) != sent {
		t.Fatal("paid for again by itself")
	}
	r2.Continue()
	r2.wait("the other picture", func() bool { return r2.statuses() == "failed" })
	if len(fake.Requests("")) != sent+1 {
		t.Error(len(fake.Requests("")), sent)
	}
	r2.Retry(r2.jobs[0].ID) // the person's own decision
	r2.wait("the first picture", func() bool { return r2.idle() && len(r2.Lib.List()) == 2 })
}

func TestQueueThatCannotBeSaved(t *testing.T) {
	t.Parallel()
	a, err := New(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	defer a.stop()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enqueue(&job{jobView: jobView{Kind: "image"}})
	a.saveQueue()
	a.jobs[0].denoise = 1 / (a.jobs[0].denoise - a.jobs[0].denoise) // cannot be written as JSON
	a.saveQueue()
	if _, err := os.Stat(filepath.Join(a.DataDir, "queue.json")); err == nil {
		t.Error("an outdated queue was left behind")
	}
}
