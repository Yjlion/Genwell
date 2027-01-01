package app

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/backend/cloud"
	"github.com/yjlion/genwell/internal/fakekobold"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
)

var bg = context.Background()

func startCloud(t *testing.T, o fakekobold.Options, prep func(*App)) (*rig, *fakekobold.Cloud) {
	t.Helper()
	fake := fakekobold.NewCloud()
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	return start(t, o, func(a *App) {
		a.NewCloud = func(s cloud.Service, c cloud.Config) *cloud.Client {
			cl := cloud.New(s, c)
			cl.Base, cl.Pause = ts.URL+"/"+s.ID, time.Millisecond
			return cl
		}
		if prep != nil {
			prep(a)
		}
	}), fake
}

func with(service string) CloudRequest {
	return CloudRequest{Service: service, Key: fakekobold.CloudKey, Consent: true}
}

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) now() (Conn, publicPrefs) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conn, r.publicPrefs()
}

func TestCloudDraws(t *testing.T) {
	t.Parallel()
	for _, s := range cloud.All() {
		if s.Own {
			continue // see own_test.go
		}
		t.Run(s.ID, func(t *testing.T) {
			t.Parallel()
			r, fake := startCloud(t, fakekobold.Options{}, nil)
			if err := r.ConnectCloud(bg, CloudRequest{Service: s.ID, Key: "wrong"}); !errors.Is(err, ErrCloudConsent) {
				t.Fatal("no notice:", err)
			}
			if err := r.ConnectCloud(bg, CloudRequest{Service: s.ID, Key: "wrong", Consent: true}); err == nil || strings.Contains(err.Error(), "wrong") {
				t.Fatal("wrong key:", err)
			}
			if c, p := r.now(); c.Service != "" || !p.AutoCheck {
				t.Fatal("a failed connection changed something")
			}
			r.must(r.ConnectCloud(bg, with(s.ID)))
			c, p := r.now()
			if c.Status != "online" || c.Service != s.ID || c.AskKind || !c.Profile.Edits || c.UsesNeg || p.AutoCheck {
				t.Fatalf("%+v %+v", c, p)
			}
			r.generate(GenerateRequest{Mode: "single", Request: "a fox", Shape: "wide", Count: 1, Items: []Item{{Prompt: "a red fox"}}})
			r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
			im := r.Lib.List()[0]
			if im.Check != nil || len(fake.Requests("")) != 1 {
				t.Error("something else was sent or checked")
			}
			r.must(r.Edit(im.ID, EditRequest{Words: "make it night"}))
			r.wait("edit", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
			if len(fake.Requests("")) != 2 || r.Lib.List()[0].FixKind != fix.Edit {
				t.Error("the edit was checked unasked, or was not an edit")
			}
			r.must(r.CheckNow(im.ID))
			r.wait("check", func() bool { im, _ := r.Lib.Get(im.ID); return r.idle() && im.Check != nil })
			if im, _ := r.Lib.Get(im.ID); im.Check.Status != "done" || im.Check.Proposal == nil {
				t.Errorf("check %+v", im.Check)
			}
			out, err := r.Improve(bg, "a fox")
			if err != nil || !strings.Contains(out.Prompt, "golden") {
				t.Error(out, err)
			}
			if err := r.Upscale(im.ID, 0); err == nil || !strings.Contains(err.Error(), s.Name) {
				t.Error("upscale:", err)
			}
		})
	}
}

func paint(w, h, left, top, right, bottom int) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Rect, image.Black, image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(left, top, right, bottom), image.White, image.Point{}, draw.Src)
	b, _ := fix.PNG(m)
	return b
}

func TestCloudAreaKeepsTheRest(t *testing.T) {
	t.Parallel()
	r, _ := startCloud(t, fakekobold.Options{}, nil)
	r.must(r.ConnectCloud(bg, with("gemini")))
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	im := r.Lib.List()[0]
	w, h := im.Settings.Width, im.Settings.Height
	r.must(r.Edit(im.ID, EditRequest{Words: "a hat", Mask: paint(w, h, w/4, h/4, w/2, h/2)}))
	r.wait("area", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	was, _ := r.Lib.Bytes(im.ID)
	is, _ := r.Lib.Bytes(r.Lib.List()[0].ID)
	a, _ := fix.Decode(was)
	b, _ := fix.Decode(is)
	if a.Rect != b.Rect || a.NRGBAAt(w-3, h-3) != b.NRGBAAt(w-3, h-3) || a.NRGBAAt(w*3/8, h*3/8) == b.NRGBAAt(w*3/8, h*3/8) {
		t.Error("the wrong part changed")
	}
}

func TestCloudOnlyThinks(t *testing.T) {
	t.Parallel()
	r, fake := startCloud(t, fakekobold.Options{NoText: true}, nil)
	r.connect()
	if c, _ := r.now(); c.Caps.Text {
		t.Fatal("text without a text model")
	}
	if err := r.SetThinker(bg, CloudRequest{Service: "qwen", Key: "x"}); !errors.Is(err, ErrCloudConsent) {
		t.Fatal(err)
	}
	r.must(r.SetThinker(bg, with("qwen")))
	c, p := r.now()
	if !c.Caps.Text || !c.Caps.Vision || c.Caps.Kind != "kobold" || c.Caps.TextModel != "qwen3.8-flash" || p.AutoCheck {
		t.Fatalf("%+v %+v", c, p)
	}
	time.Sleep(100 * time.Millisecond) // probes must not undo it
	if c, _ := r.now(); !c.Caps.Vision {
		t.Fatal("a probe took the vision model away")
	}
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	im := r.Lib.List()[0]
	if len(fake.Requests("")) != 0 {
		t.Fatal("a picture was sent away unasked")
	}
	r.must(r.CheckNow(im.ID))
	r.wait("check", func() bool { im, _ := r.Lib.Get(im.ID); return r.idle() && im.Check != nil })
	im, _ = r.Lib.Get(im.ID)
	if im.Check.Status != "done" || im.Check.Proposal == nil {
		t.Fatalf("%+v", im.Check)
	}
	n := len(fake.Requests(""))
	r.must(r.Fix(im.ID, *im.Check.Proposal))
	r.wait("fix", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	if len(fake.Requests("")) != n {
		t.Error("the fixed picture was sent away unasked")
	}
	if _, chats := r.fake.Requests(); len(chats) != 0 {
		t.Error("koboldcpp was asked instead")
	}

	// Trouble with the service is not trouble with koboldcpp, and is not paid twice.
	for _, set := range []func(*fakekobold.Cloud){
		func(f *fakekobold.Cloud) { f.Drop = true },
		func(f *fakekobold.Cloud) { f.Drop, f.Status, f.Reply = false, 401, "{}" },
	} {
		fake.Look(set)
		n = len(fake.Requests(""))
		_, err := r.Improve(bg, "a fox")
		if err == nil || r.status() != "online" || len(fake.Requests("")) != n+1 {
			t.Error(err, r.status(), len(fake.Requests(""))-n)
		}
		r.must(r.CheckNow(im.ID))
		r.wait("failed check", func() bool { im, _ := r.Lib.Get(im.ID); return r.idle() && im.Check.Status == "failed" })
		if r.status() != "online" || len(fake.Requests("")) != n+2 {
			t.Error(r.status(), len(fake.Requests(""))-n)
		}
	}
	r.must(r.SetThinker(bg, CloudRequest{}))
	if c, _ := r.now(); c.Caps.Text || c.Thinker != nil {
		t.Errorf("%+v", c)
	}
}

func TestCloudIsNotPaidTwice(t *testing.T) {
	t.Parallel()
	r, fake := startCloud(t, fakekobold.Options{}, nil)
	r.must(r.ConnectCloud(bg, with("openai")))
	fake.Look(func(f *fakekobold.Cloud) { f.Drop = true })
	r.generate(one("a fox"))
	failed := func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.jobs) == 1 && r.jobs[0].Status == "failed" }
	r.wait("failure", failed)
	time.Sleep(100 * time.Millisecond)
	if n := len(fake.Requests("")); n != 1 || !failed() || r.status() != "online" {
		t.Error(n, r.status())
	}
}

func TestCloudKeys(t *testing.T) {
	t.Parallel()
	var dir string
	r, _ := startCloud(t, fakekobold.Options{}, func(a *App) { dir = a.DataDir })
	events, leave := r.Subscribe()
	r.connect()
	r.must(r.ConnectCloud(bg, with("grok")))
	think := with("openai")
	think.Remember = true
	r.must(r.SetThinker(bg, think))
	leave()
	for e := range events {
		if strings.Contains(string(e), fakekobold.CloudKey) {
			t.Fatalf("the window was told a key: %s", e)
		}
	}
	b, _ := os.ReadFile(r.prefsFile())
	var p Prefs
	r.must(json.Unmarshal(b, &p))
	if p.Services["grok"].Key != "" || p.Services["openai"].Key != fakekobold.CloudKey || p.Draw != "grok" || p.Think != "openai" {
		t.Errorf("%+v", p)
	}

	// After a restart, the forgotten key is asked for and the other still works.
	r2, _ := startCloud(t, fakekobold.Options{}, func(a *App) {
		lib, err := library.Open(dir + "/images")
		r.must(err)
		a.Lib, a.prefs = lib, p
		for id, s := range p.Services {
			a.keys[id] = s.Key
		}
	})
	r2.wait("the question for a key", func() bool { return r2.status() == "password" })
	r2.must(r2.ConnectCloud(bg, with("grok")))
	c, _ := r2.now()
	if c.Thinker == nil || c.Thinker.Error != "" || c.Caps.TextModel != "gpt-6.1-terra" {
		t.Errorf("%+v", c)
	}
	// No need to type it again to choose another model.
	r2.must(r2.ConnectCloud(bg, CloudRequest{Service: "grok", ImageModel: "grok-imagine-image-9"}))
	if c, _ := r2.now(); c.Caps.ImageModel != "grok-imagine-image-9" {
		t.Error(c.Caps.ImageModel)
	}
	// Back to koboldcpp, which must not be confused with the service.
	r2.connect()
	if c, _ := r2.now(); c.Service != "" || c.Caps.Kind != "kobold" || c.Profile.ID != "sdxl" || c.Thinker == nil {
		t.Errorf("%+v", c)
	}
}

// Some models of a service draw from words only.
func TestWordsOnly(t *testing.T) {
	t.Parallel()
	r, fake := startCloud(t, fakekobold.Options{}, nil)
	req := with("nanogpt")
	req.ImageModel = "maker/pixels"
	r.must(r.ConnectCloud(bg, req))
	if c, _ := r.now(); c.Profile.Edits || !c.Profile.WordsOnly {
		t.Fatalf("%+v", c.Profile)
	}
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	im := r.Lib.List()[0]
	w, h := im.Settings.Width, im.Settings.Height
	if err := r.Edit(im.ID, EditRequest{Words: "a hat", Mask: paint(w, h, 0, 0, w/2, h/2)}); err == nil || !strings.Contains(err.Error(), "words only") {
		t.Error(err)
	}
	r.must(r.Edit(im.ID, EditRequest{Words: "make it night"}))
	r.wait("a new picture", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	if im := r.Lib.List()[0]; im.FixKind != fix.Reprompt {
		t.Error(im.FixKind)
	}
	r.must(r.CheckNow(im.ID))
	r.wait("check", func() bool { im, _ := r.Lib.Get(im.ID); return r.idle() && im.Check != nil })
	if im, _ := r.Lib.Get(im.ID); im.Check.Proposal == nil || im.Check.Proposal.Kind != fix.Reprompt {
		t.Errorf("%+v", im.Check)
	}
	own, _ := r.Lib.Bytes(im.ID)
	mine, err := r.Import("mine", own)
	r.must(err)
	if err := r.Edit(mine, EditRequest{Words: "a hat"}); err == nil {
		t.Error("a picture it cannot see was to be changed")
	}
	for _, a := range fake.Requests("v1/images") {
		if a.Body["input_references"] != nil {
			t.Error("a picture was sent")
		}
	}
	// Another model of the same service can.
	r.must(r.ConnectCloud(bg, CloudRequest{Service: "nanogpt", ImageModel: "nano-banana-3"}))
	if c, _ := r.now(); !c.Profile.Edits || c.Profile.WordsOnly {
		t.Errorf("%+v", c.Profile)
	}
}
