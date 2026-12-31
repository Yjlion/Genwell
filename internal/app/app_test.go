package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/horde"
	"github.com/yjlion/genwell/internal/fakekobold"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/models"
)

type rig struct {
	*App
	t    *testing.T
	fake *fakekobold.Server
	url  string
}

func start(t *testing.T, o fakekobold.Options, prep func(*App)) *rig {
	t.Helper()
	if o.StepTime == 0 {
		o.StepTime = time.Millisecond
	}
	fake := fakekobold.New(o)
	ts := httptest.NewServer(fake)
	a, err := New(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	a.ProbeEvery = 30 * time.Millisecond
	a.prefs.URL = "http://127.0.0.1:1" // nothing there
	if prep != nil {
		prep(a)
	}
	a.Start()
	t.Cleanup(func() { a.Close(); ts.Close() })
	return &rig{a, t, fake, ts.URL}
}

func (r *rig) connect() *rig {
	r.t.Helper()
	if err := r.Connect(context.Background(), ConnectRequest{URL: r.url}); err != nil {
		r.t.Fatal(err)
	}
	return r
}

func (r *rig) wait(what string, ok func() bool) {
	r.t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	r.mu.Lock()
	js, _ := json.Marshal(r.jobs)
	r.mu.Unlock()
	r.t.Fatalf("timed out waiting for %s; jobs %s", what, js)
}

func (r *rig) idle() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.jobs) == 0
}

func (r *rig) status() string { r.mu.Lock(); defer r.mu.Unlock(); return r.conn.Status }

func (r *rig) generate(g GenerateRequest) {
	r.t.Helper()
	if _, err := r.Generate(g); err != nil {
		r.t.Fatal(err)
	}
}

func one(p string) GenerateRequest {
	return GenerateRequest{Mode: "single", Request: "a fox", Count: 1, Items: []Item{{Prompt: p}}}
}

func TestGenerateCheckFix(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	r.generate(GenerateRequest{Mode: "single", Request: "a fox", Negative: "dog", Shape: "portrait", Count: 1, Items: []Item{{Prompt: "a red fox"}}})
	r.wait("picture and check", func() bool { l := r.Lib.List(); return r.idle() && len(l) == 1 && l[0].Check != nil })
	im := r.Lib.List()[0]
	if im.Settings.Width != 832 || im.Settings.Height != 1216 || im.Settings.Steps != 28 || im.Settings.Sampler != "dpm++2m" || im.Settings.Scheduler != "karras" {
		t.Errorf("settings %+v", im.Settings)
	}
	c := im.Check
	if c.Status != "done" || len(c.Issues) != 1 || c.Proposal == nil || c.Proposal.Kind != fix.Area {
		t.Fatalf("check %+v", c)
	}
	if err := r.Fix(im.ID, *c.Proposal); err != nil {
		t.Fatal(err)
	}
	r.wait("fix", func() bool { l := r.Lib.List(); return r.idle() && len(l) == 2 && l[0].Check != nil })
	fixed := r.Lib.List()[0]
	if fixed.Parent != im.ID || fixed.FixKind != fix.Area || len(fixed.Check.Issues) != 0 || fixed.Settings.Width != 832 {
		t.Errorf("fixed %+v", fixed)
	}
	imgs, _ := r.fake.Requests()
	last := imgs[len(imgs)-1]
	if last["mask"] == nil || last["init_images"] == nil || last["denoising_strength"] != 0.6 || last["prompt"] != "a relaxed left hand with five fingers" {
		t.Errorf("inpaint request wrong: prompt %v strength %v", last["prompt"], last["denoising_strength"])
	}
	// Everything survives a restart.
	again, err := library.Open(filepath.Join(r.DataDir, "images"))
	if err != nil || len(again.List()) != 2 || again.List()[0].Check == nil {
		t.Errorf("reopened library: %v %+v", err, again.List())
	}
}

func TestAutoFixStops(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Model: "flux1-kontext-dev"}, func(a *App) { a.prefs.AutoFix = true }).connect()
	r.generate(one("a fox"))
	r.wait("auto fix", func() bool { l := r.Lib.List(); return r.idle() && len(l) == 2 && l[0].Check != nil })
	imgs, _ := r.fake.Requests()
	if refs, _ := imgs[1]["extra_images"].([]any); len(refs) != 1 || !strings.HasPrefix(imgs[1]["prompt"].(string), "Give the left hand five natural fingers.") {
		t.Errorf("an editing model should be told what to change: %v", imgs[1]["prompt"])
	}
	if imgs[0]["negative_prompt"] != "" || imgs[0]["distilled_guidance"] != 2.5 {
		t.Errorf("kontext settings: %v %v", imgs[0]["negative_prompt"], imgs[0]["distilled_guidance"])
	}
}

func TestSequenceUsesReference(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Model: "Qwen-Image-Edit-2511", CleanChecks: true}, nil).connect()
	pl, err := r.Plan(context.Background(), "sequence", "a keeper goes to sea", "", 3)
	if err != nil || len(pl.Items) != 3 {
		t.Fatal(pl, err)
	}
	var items []Item
	for _, it := range pl.Items {
		items = append(items, Item(it))
	}
	r.generate(GenerateRequest{Mode: "sequence", Request: "a keeper goes to sea", Items: items})
	r.wait("sequence", func() bool { return r.idle() && len(r.Lib.List()) == 3 })
	imgs, _ := r.fake.Requests()
	if imgs[0]["extra_images"] != nil || imgs[1]["extra_images"] == nil || imgs[2]["extra_images"] == nil || imgs[0]["seed"] != imgs[2]["seed"] {
		t.Error("later scenes should refer to the first and share its seed")
	}
}

func TestPicturesBeforeChecks(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{CleanChecks: true}, nil).connect()
	g := one("a fox")
	g.Count = 3
	r.generate(g)
	r.wait("three pictures", func() bool { return len(r.Lib.List()) == 3 })
	if _, chats := r.fake.Requests(); len(chats) != 0 {
		t.Errorf("%d checks ran before all pictures were done", len(chats))
	}
	r.wait("checks", r.idle)
}

func TestCancel(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{StepTime: 50 * time.Millisecond}, nil).connect()
	g := one("a fox")
	g.Count = 3
	r.generate(g)
	r.wait("a running job", func() bool { imgs, _ := r.fake.Requests(); return len(imgs) == 1 })
	begun := time.Now()
	r.Cancel("", "")
	r.wait("the server to stop", func() bool { return r.idle() && r.free() })
	if d := time.Since(begun); d > 1200*time.Millisecond { // 28 steps would take 1.4 s
		t.Errorf("cancel took %v, so koboldcpp was not told", d)
	}
	if n := len(r.Lib.List()); n != 0 {
		t.Errorf("%d pictures after cancelling", n)
	}
	if got := r.over(); got != "stopped stopped stopped" {
		t.Error("remembered:", got)
	}
}

// over is how the remembered jobs ended, oldest first.
func (r *rig) over() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, d := range r.done {
		out = append(out, d.Status)
	}
	return strings.Join(out, " ")
}

func TestFinishedJobsAreRemembered(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{CleanChecks: true}, nil).connect()
	failed := func() (id string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.jobs) == 1 && r.jobs[0].Status == "failed" {
			id = r.jobs[0].ID
		}
		return
	}
	r.generate(one("a fox"))
	r.wait("picture and check", func() bool { return r.idle() && r.over() == "done done" })
	im := r.Lib.List()[0]
	r.mu.Lock()
	made, checked := r.done[0], r.done[1]
	r.mu.Unlock()
	if made.Kind != "image" || checked.Kind != "check" || made.Picture != im.ID || checked.Picture != im.ID || made.Progress != nil || made.Ended.IsZero() {
		t.Errorf("%+v %+v", made, checked)
	}

	r.SetAuto(false, false)
	r.fake.SetOptions(func(o *fakekobold.Options) { o.FailImages = true })
	r.generate(one("a fox"))
	r.wait("failure", func() bool { return r.over() == "done done failed" })
	r.Cancel("", "") // leaves it to be tried again
	id := failed()
	if id == "" {
		t.Fatal("stopping everything also dismissed the failed job")
	}
	r.fake.SetOptions(func(o *fakekobold.Options) { o.FailImages = false })
	r.Retry(id)
	r.wait("the second try", func() bool { return r.idle() && r.over() == "done done done" })

	r.fake.SetOptions(func(o *fakekobold.Options) { o.FailImages = true })
	r.generate(one("a fox"))
	r.wait("another failure", func() bool { return failed() != "" })
	r.Cancel(failed(), "")
	if got := r.over(); !r.idle() || got != "done done done failed" {
		t.Error("after dismissing it:", got)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for range maxDone + 5 {
		r.remember((&job{}).over("stopped"))
	}
	if len(r.done) != maxDone {
		t.Error(len(r.done), "jobs are kept")
	}
}

func TestDroppedConnectionIsRecovered(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{DropConnection: 1, CleanChecks: true}, nil).connect()
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return len(r.Lib.List()) == 1 })
	if imgs, _ := r.fake.Requests(); len(imgs) != 1 {
		t.Errorf("the picture was made %d times", len(imgs))
	}
}

func TestMissingModels(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{NoText: true}, nil).connect()
	if _, err := r.Improve(context.Background(), "a fox"); err == nil {
		t.Error("improve should need a text model")
	}
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	im := r.Lib.List()[0]
	if im.Check != nil {
		t.Error("nothing should have been checked")
	}
	// Words still work without a text model.
	if err := r.Edit(im.ID, EditRequest{Words: "at night"}); err != nil {
		t.Fatal(err)
	}
	r.wait("edit", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	if e := r.Lib.List()[0]; e.Prompt != "a fox, at night" || e.Seed != im.Seed {
		t.Errorf("%+v", e)
	}
}

func TestPaintedArea(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{NoText: true}, nil).connect()
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return len(r.Lib.List()) == 1 })
	m := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			v := uint8(0)
			if x > 700 && y > 700 && x < 900 && y < 900 {
				v = 255
			}
			m.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
		}
	}
	mask, _ := fix.PNG(m)
	im := r.Lib.List()[0]
	tiny := 10
	r.SetModel(Choice{Override: models.Override{Side: &tiny}})
	if err := r.Edit(im.ID, EditRequest{Words: "a lantern", Mask: mask, Alot: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("edit", func() bool { return len(r.Lib.List()) == 2 })
	before, _ := r.Lib.Bytes(im.ID)
	after, _ := r.Lib.Bytes(r.Lib.List()[0].ID)
	b, _ := fix.Decode(before)
	a, _ := fix.Decode(after)
	if a.NRGBAAt(100, 100) != b.NRGBAAt(100, 100) || bytes.Equal(a.Pix, b.Pix) {
		t.Error("only the painted area should change")
	}
	imgs, _ := r.fake.Requests()
	if w := imgs[1]["width"].(float64); w != 256 {
		t.Errorf("the area was drawn %v wide", w)
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{FailImages: true, BadJSON: true}, nil).connect()
	r.generate(one("a fox"))
	r.wait("failure", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.jobs) == 1 && r.jobs[0].Status == "failed" && strings.Contains(r.jobs[0].Error, "memory")
	})
	if _, err := r.Improve(context.Background(), "a fox"); err == nil {
		t.Error("nonsense should be reported")
	}
	r.fake.SetOptions(func(o *fakekobold.Options) { o.FailImages = false })
	r.mu.Lock()
	id := r.jobs[0].ID
	r.mu.Unlock()
	r.Retry(id)
	r.wait("retry", func() bool { l := r.Lib.List(); return r.idle() && len(l) == 1 && l[0].Check != nil })
	if c := r.Lib.List()[0].Check; c.Status != "failed" {
		t.Errorf("an unreadable check must not look clean: %+v", c)
	}
}

func TestPassword(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Password: "pw"}, nil)
	if err := r.Connect(context.Background(), ConnectRequest{URL: r.url, Password: "no"}); !errors.Is(err, backend.ErrPassword) {
		t.Fatalf("got %v", err)
	}
	for _, remember := range []bool{true, false} {
		if err := r.Connect(context.Background(), ConnectRequest{URL: r.url, Password: "pw", Remember: remember}); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(r.prefsFile())
		if strings.Contains(string(b), `"pw"`) != remember {
			t.Errorf("remember=%v but settings.json is %s", remember, b)
		}
		if st, err := os.Stat(r.prefsFile()); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
			t.Errorf("others can read settings.json: %v %v", st.Mode(), err)
		}
	}
	ch, leave := r.Subscribe()
	defer leave()
	if strings.Contains(string(<-ch), `"pw"`) {
		t.Error("the password reached the window")
	}
}

func TestWaitsForServer(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil)
	r.wait("offline", func() bool { return r.status() == "offline" })
	if _, err := r.Generate(one("x")); err == nil {
		t.Error("should not queue while offline")
	}
	other := httptest.NewServer(nil)
	defer other.Close()
	if err := r.Connect(context.Background(), ConnectRequest{URL: other.URL}); !errors.Is(err, backend.ErrNotKobold) {
		t.Errorf("got %v", err)
	}
	r.connect()
	if r.status() != "online" {
		t.Error(r.status())
	}
}

func TestHorde(t *testing.T) {
	t.Parallel()
	h := &fakekobold.Horde{}
	ts := httptest.NewServer(h)
	defer ts.Close()
	r := start(t, fakekobold.Options{}, func(a *App) {
		a.NewHorde = func(key, model string) *horde.Client {
			c := horde.New(key, model)
			c.Base, c.ChatURL, c.Poll = ts.URL, ts.URL+"/v1", 5*time.Millisecond
			return c
		}
	})
	ctx := context.Background()
	if err := r.Connect(ctx, ConnectRequest{URL: "https://lite.koboldai.net/"}); !errors.Is(err, ErrHordeConsent) {
		t.Fatalf("must ask before using strangers' PCs, got %v", err)
	}
	if err := r.Connect(ctx, ConnectRequest{URL: "https://lite.koboldai.net/", Consent: true}); err != nil {
		t.Fatal(err)
	}
	if r.conn.Caps.ImageModel != "AlbedoBase XL (SDXL)" || r.conn.Profile.ID != "sdxl" || !r.conn.Caps.Vision {
		t.Errorf("%+v", r.conn)
	}
	r.SetAuto(false, false)
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return len(r.Lib.List()) == 1 })
	if m, _ := h.Submitted[0]["models"].([]any); m[0] != "AlbedoBase XL (SDXL)" || h.Submitted[0]["params"].(map[string]any)["sampler_name"] != "k_dpmpp_2m" {
		t.Errorf("%v", h.Submitted[0])
	}
	if p, err := r.Improve(ctx, "fox"); err != nil || p.Prompt != "horde fox" {
		t.Errorf("%+v %v", p, err)
	}
	r.must(r.Connect(ctx, ConnectRequest{URL: "https://lite.koboldai.net/", HordeText: "koboldcpp/Mistral"}))
	if c, _ := r.now(); c.Caps.TextModel != "koboldcpp/Mistral" || len(c.Caps.TextModels) != 2 || !c.Caps.Vision {
		t.Errorf("%+v", c.Caps)
	}
	h.Look(func(h *fakekobold.Horde) { h.Stuck = true })
	r.generate(one("a fox"))
	r.wait("submission", func() (ok bool) { h.Look(func(h *fakekobold.Horde) { ok = len(h.Submitted) == 2 }); return })
	r.Cancel("", "")
	r.wait("withdrawal", func() (ok bool) { h.Look(func(h *fakekobold.Horde) { ok = h.Deleted }); return })
}

// lastCheck is the text of the latest request to the vision model.
func (r *rig) lastCheck() string {
	_, chats := r.fake.Requests()
	for i := len(chats) - 1; i >= 0; i-- {
		if b, _ := json.Marshal(chats[i]); strings.Contains(string(b), "data:image/jpeg") {
			var c struct {
				Messages []struct{ Content any }
			}
			_ = json.Unmarshal(b, &c)
			return c.Messages[1].Content.([]any)[0].(map[string]any)["text"].(string)
		}
	}
	return ""
}

func (r *rig) edit(words string) library.Image {
	r.t.Helper()
	n := len(r.Lib.List())
	if err := r.Edit(r.Lib.List()[0].ID, EditRequest{Words: words}); err != nil {
		r.t.Fatal(err)
	}
	r.wait("edit", func() bool { l := r.Lib.List(); return r.idle() && len(l) == n+1 && l[0].Check != nil })
	return r.Lib.List()[0]
}

func TestChecksRememberEarlierChanges(t *testing.T) {
	t.Parallel()
	for model, drawnOn := range map[string]bool{"flux1-kontext-dev": true, "flux3-image-klein": true, "moss-image-sft": false, "juggernautXL_v9": false} {
		r := start(t, fakekobold.Options{Model: model, CleanChecks: true}, nil).connect()
		r.generate(one("a red fox"))
		r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
		r.edit("make it night")
		im := r.edit("add a hat")
		if (len(im.Changes) == 2) != drawnOn {
			t.Errorf("%s: changes %q, request %q", model, im.Changes, im.Request)
		}
		text := r.lastCheck()
		night, hat := strings.Index(text, "make it night"), strings.Index(text, "add a hat")
		if night < 0 || hat < night || strings.Count(text, "add a hat") != 1 {
			t.Errorf("%s: the check should name both changes in order, once: %q", model, text)
		}
		// An automatic or suggested fix keeps them too.
		if err := r.Fix(im.ID, fix.Proposal{Kind: fix.Reprompt, Prompt: "a fox at night in a hat"}); err != nil {
			t.Fatal(err)
		}
		r.wait("fix", func() bool { l := r.Lib.List(); return r.idle() && len(l) == 4 && l[0].Check != nil })
		if text := r.lastCheck(); !strings.Contains(text, "make it night") || !strings.Contains(text, "add a hat") {
			t.Errorf("%s: a new prompt lost the changes: %q", model, text)
		}
	}
}

func TestChosenSeed(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{NoText: true}, nil).connect()
	g := one("a fox")
	g.Count, g.Seed = 3, maxSeed-1
	r.generate(g)
	g.Mode, g.Seed, g.Items = "sequence", 7, []Item{{Prompt: "a"}, {Prompt: "b"}}
	r.generate(g)
	r.wait("pictures", func() bool { return r.idle() && len(r.Lib.List()) == 5 })
	imgs, _ := r.fake.Requests()
	for i, want := range []float64{maxSeed - 1, maxSeed, 1, 7, 7} {
		if imgs[i]["seed"] != want {
			t.Errorf("picture %d has seed %v, not %v", i, imgs[i]["seed"], want)
		}
	}
	g.Seed = maxSeed + 1
	if _, err := r.Generate(g); err == nil {
		t.Error("a seed that is too large should be refused")
	}
}

func TestManyAtOnce(t *testing.T) {
	t.Parallel()
	a, err := New(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for range 300 {
		im, err := a.Lib.Add(library.Image{Title: "x"}, []byte("png"))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, im.ID)
	}
	ch, leave := a.Subscribe()
	defer leave()
	<-ch
	a.Favourite(ids, true)
	if !a.Lib.List()[0].Favourite {
		t.Error("not marked")
	}
	if _, err := a.Delete(ids); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type":"images"`, `"type":"images-deleted"`} {
		if msg, ok := <-ch; !ok || !strings.Contains(string(msg), want) {
			t.Errorf("expected %s, got %.80s", want, msg)
		}
	}
	if n := len(a.Lib.List()); n != 0 {
		t.Errorf("%d left", n)
	}
}

func TestOwnPicture(t *testing.T) {
	t.Parallel()
	photo, _ := fix.PNG(image.NewNRGBA(image.Rect(0, 0, 1500, 1000)))
	for _, model := range []string{"juggernautXL_v9", "flux1-kontext-dev"} {
		r := start(t, fakekobold.Options{Model: model, CleanChecks: true}, nil).connect()
		id, err := r.Import("Harbour", photo)
		if err != nil {
			t.Fatal(err)
		}
		if im, _ := r.Lib.Get(id); im.Mode != "import" || im.Settings.Width != 1500 || !r.idle() {
			t.Fatalf("%+v", im)
		}
		if err := r.More(id, 1); err == nil {
			t.Error("there is no prompt to repeat")
		}
		if err := r.CheckNow(id); err != nil {
			t.Fatal(err)
		}
		r.wait("check", func() bool { im, _ := r.Lib.Get(id); return im.Check != nil })
		if text := r.lastCheck(); !strings.Contains(text, "own picture") || strings.Contains(text, "asked for:") {
			t.Errorf("check: %q", text)
		}
		im := r.edit("make it night")
		if im.Parent != id || im.Settings.Width != 1280 || im.Settings.Height != 832 {
			t.Errorf("%s: %+v", model, im)
		}
		if text := r.lastCheck(); !strings.Contains(text, "make it night") {
			t.Errorf("check: %q", text)
		}
		imgs, _ := r.fake.Requests()
		req := imgs[0]
		if model == "flux1-kontext-dev" {
			if req["extra_images"] == nil || !strings.HasPrefix(req["prompt"].(string), "make it night") {
				t.Errorf("edit: %v", req["prompt"])
			}
		} else if req["init_images"] == nil || req["denoising_strength"] != 0.6 || !strings.Contains(req["prompt"].(string), "stone pier") || req["negative_prompt"] == "" {
			t.Errorf("redraw: %v %v %v", req["prompt"], req["denoising_strength"], req["negative_prompt"])
		}
		// An area of the photo itself keeps its full size.
		if err := r.Fix(id, fix.Proposal{Kind: fix.Area, AreaPrompt: "a gull", Box: &ai.Box{Left: 10, Top: 10, Right: 20, Bottom: 20}}); err != nil {
			t.Fatal(err)
		}
		r.wait("area", func() bool { return r.idle() && len(r.Lib.List()) == 3 })
		b, _ := r.Lib.Bytes(r.Lib.List()[0].ID)
		if img, err := fix.Decode(b); err != nil || img.Rect.Dx() != 1500 || r.Lib.List()[0].Settings.Width != 1500 {
			t.Errorf("area: %v %+v", err, r.Lib.List()[0].Settings)
		}
	}
}

func TestOwnPictureWithoutTextModel(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{NoText: true}, nil).connect()
	photo, _ := fix.PNG(image.NewNRGBA(image.Rect(0, 0, 300, 300)))
	id, err := r.Import("", photo)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Edit(id, EditRequest{Words: "a snowy harbour"}); err != nil {
		t.Fatal(err)
	}
	r.wait("redraw", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	if im := r.Lib.List()[0]; im.Prompt != "a snowy harbour" || im.FixKind != fix.Redraw {
		t.Errorf("%+v", im)
	}
	tiny, _ := fix.PNG(image.NewNRGBA(image.Rect(0, 0, 20, 20)))
	for _, bad := range [][]byte{nil, []byte("GIF89a"), tiny, photo[:len(photo)/2]} {
		if _, err := r.Import("x", bad); err == nil {
			t.Errorf("accepted %d bytes", len(bad))
		}
	}
}

func TestDraftAndOptionsAreKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a, _ := New(dir, "test")
	yes := true
	a.SetTray()
	if !a.StaysOpen() {
		t.Error("with a tray icon, Genwell stays open by default")
	}
	a.SetOptions(Options{RightAway: &yes, QuitOnClose: &yes})
	if a.StaysOpen() {
		t.Error("asked to quit when the window closes")
	}
	if err := a.SaveDraft(json.RawMessage(`{"idea":"a fox"}`)); err != nil {
		t.Fatal(err)
	}
	b, _ := New(dir, "test")
	ch, leave := b.Subscribe()
	defer leave()
	if s := string(<-ch); !strings.Contains(s, `"idea":"a fox"`) || !strings.Contains(s, `"rightAway":true`) || !strings.Contains(s, `"quitOnClose":true`) || b.OpensTab() {
		t.Errorf("%.300s", s)
	}
	// Damage must not stop Genwell from starting.
	_ = os.WriteFile(b.draftFile(), []byte("{oops"), 0o600)
	c, err := New(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	again, leave2 := c.Subscribe()
	defer leave2()
	if s := string(<-again); !strings.Contains(s, `"draft":null`) {
		t.Errorf("%.300s", s)
	}
}

func TestFixesKeepLoras(t *testing.T) {
	t.Parallel()
	for _, model := range []string{"juggernautXL_v9", "flux1-kontext-dev"} {
		r := start(t, fakekobold.Options{Model: model, NoText: true}, nil).connect()
		if l := r.conn.Caps.Loras; len(l) != 2 || l[0] != "watercolour" {
			t.Errorf("loras: %v", l)
		}
		r.generate(one("a fox <lora:watercolour:0.8>"))
		r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
		id := r.Lib.List()[0].ID
		if err := r.Fix(id, fix.Proposal{Kind: fix.Area, AreaPrompt: "a gull", Box: &ai.Box{Left: 10, Top: 10, Right: 20, Bottom: 20}}); err != nil {
			t.Fatal(err)
		}
		if err := r.Edit(id, EditRequest{Words: "at night"}); err != nil {
			t.Fatal(err)
		}
		r.wait("fixes", func() bool { return r.idle() && len(r.Lib.List()) == 3 })
		imgs, _ := r.fake.Requests()
		for _, im := range imgs {
			if p := im["prompt"].(string); strings.Count(p, "<lora:watercolour:0.8>") != 1 {
				t.Errorf("%s: %q", model, p)
			}
		}
	}
}

func TestUpscale(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Model: "dreamshaper_8", CleanChecks: true}, nil).connect() // draws small pictures
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	first := r.Lib.List()[0]
	latest := func(n int) library.Image {
		r.t.Helper()
		r.wait("version", func() bool { return r.idle() && len(r.Lib.List()) == n })
		return r.Lib.List()[0]
	}
	if err := r.Upscale(first.ID, 2); err == nil {
		t.Error("there is no upscaler")
	}
	if err := r.Upscale(first.ID, 0); err != nil {
		t.Fatal(err)
	}
	im := latest(2)
	imgs, _ := r.fake.Requests()
	if im.Settings.Width != 768 || !im.Enlarged || im.Check != nil || imgs[1]["denoising_strength"] != 0.3 || imgs[1]["prompt"] != "a fox" {
		t.Errorf("redrawn: %+v, strength %v", im, imgs[1]["denoising_strength"])
	}
	r.fake.SetOptions(func(o *fakekobold.Options) { o.Upscaler = true })
	r.wait("the upscaler", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.conn.Caps.Upscaler })
	if err := r.Upscale(first.ID, 2); err != nil {
		t.Fatal(err)
	}
	im = latest(3)
	if im.Settings.Width != 1024 || !im.Enlarged || im.Parent != first.ID {
		t.Errorf("upscaled: %+v", im)
	}
	// An area keeps the large size, and anything drawn anew goes back to normal.
	if err := r.Fix(im.ID, fix.Proposal{Kind: fix.Area, AreaPrompt: "a gull", Box: &ai.Box{Left: 10, Top: 10, Right: 20, Bottom: 20}}); err != nil {
		t.Fatal(err)
	}
	if a := latest(4); a.Settings.Width != 1024 || !a.Enlarged {
		t.Errorf("area: %+v", a)
	}
	if err := r.More(im.ID, 1); err != nil {
		t.Fatal(err)
	}
	if m := latest(5); m.Settings.Width != 512 || m.Enlarged {
		t.Errorf("more: %+v", m)
	}
	if err := r.Edit(im.ID, EditRequest{Words: "at night"}); err != nil {
		t.Fatal(err)
	}
	if e := latest(6); e.Settings.Width != 512 || e.Enlarged {
		t.Errorf("changed: %+v", e)
	}
	big, _ := fix.PNG(image.NewNRGBA(image.Rect(0, 0, 2000, 500)))
	id, err := r.Import("wide", big)
	if err != nil {
		t.Fatal(err)
	}
	if r.Upscale(id, 0) == nil || r.Upscale(id, 4) == nil {
		t.Error("the result would be too large")
	}
}

func TestSmallModelIsNotEnlarged(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Model: "sdxs-512-tinySDdistilled_Q8_0", CleanChecks: true}, nil).connect()
	g := one("a fox")
	g.Shape = "portrait"
	r.generate(g)
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	im := r.Lib.List()[0]
	if im.Settings.Width != 384 || im.Settings.Height != 576 || im.Settings.Steps != 1 {
		t.Errorf("%+v", im.Settings)
	}
	if err := r.Upscale(im.ID, 0); err == nil || !strings.Contains(err.Error(), "SDXS") {
		t.Errorf("redrawing larger: %v", err)
	}
}

func (r *rig) drawGate() *gate {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.gates().draw
}

// free reports whether nobody is at koboldcpp.
func (r *rig) free() bool { return r.drawGate().idle() }
