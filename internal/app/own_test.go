package app

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/backend/cloud"
	"github.com/yjlion/genwell/internal/fakekobold"
)

func startOwn(t *testing.T, own *fakekobold.Own, prep func(*App)) (*rig, CloudRequest) {
	t.Helper()
	own.Cloud = fakekobold.NewCloud()
	ts := httptest.NewServer(own)
	t.Cleanup(ts.Close)
	return start(t, fakekobold.Options{}, prep), CloudRequest{Service: cloud.OwnID, Address: ts.URL + "/v1/"}
}

func TestOwnServerWritesBesideKobold(t *testing.T) {
	t.Parallel()
	own := &fakekobold.Own{Kind: "ollama", Context: 8192, Sees: true, Thinks: true}
	r, req := startOwn(t, own, nil)
	r.connect()
	r.must(r.SetThinker(t.Context(), req)) // on this PC, so there is nothing to agree to
	conn, prefs := r.now()
	if conn.Caps.TextModel != "gemma-own:12b" || !conn.Caps.Vision || conn.Caps.Context != 8192-2048 || !prefs.AutoCheck {
		t.Fatalf("%+v %v", conn.Caps, prefs.AutoCheck)
	}
	r.mu.Lock()
	if g := r.gates(); g.draw != g.write {
		t.Error("both use the graphics card of this PC")
	}
	r.mu.Unlock()
	id := r.assistant()
	r.ask(id, Question{Text: "Hello"})
	got := own.Requests("chat")
	if len(got) != 1 || got[0].Body["reasoning_effort"] != "none" {
		t.Fatalf("%+v", got)
	}
	if n := int(got[0].Body["max_tokens"].(float64)); n > 8192/2+2048 {
		t.Error("no room is left for the question:", n)
	}
	_, err := r.Generate(GenerateRequest{Mode: "single", Request: "a ship", Count: 1, Items: []Item{{Prompt: "a ship"}}})
	r.must(err)
	r.wait("the check", func() bool { l := r.Lib.List(); return r.idle() && len(l) > 0 && l[0].Check != nil })
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.costs) != 0 {
		t.Error("it costs nothing:", r.costs)
	}
}

func TestOwnServerAlone(t *testing.T) {
	t.Parallel()
	own := &fakekobold.Own{Kind: "lmstudio", Context: 4096}
	r, req := startOwn(t, own, func(a *App) { a.prefs.URL = "http://127.0.0.1:9" })
	r.must(r.ConnectCloud(t.Context(), req))
	conn, _ := r.now()
	if conn.Status != "online" || conn.Caps.Image || !conn.Caps.Text || conn.Caps.Vision || conn.Caps.Context != 3072 {
		t.Fatalf("%+v", conn)
	}
	id, err := r.NewChat([]string{r.person("Ann")}, "")
	r.must(err)
	r.must(r.Say(id, "Hi"))
	r.wait("reply", r.quiet(id))
	if c := r.read(id); c.Messages[len(c.Messages)-1].text() != "*nods* As you wish." {
		t.Errorf("%+v", c.Messages)
	}
	if _, err := r.Generate(GenerateRequest{Mode: "single", Count: 1, Items: []Item{{Prompt: "a ship"}}}); err == nil {
		t.Error("nothing here can draw")
	}
}

func TestOwnServerThatSaysLittle(t *testing.T) {
	t.Parallel()
	own := &fakekobold.Own{Plain: true, Thinks: true}
	r, req := startOwn(t, own, nil)
	r.connect()
	r.must(r.SetThinker(t.Context(), req))
	if conn, _ := r.now(); conn.Caps.Vision || !conn.Thinker.Unsure || conn.Caps.Context != 3072 {
		t.Fatalf("%+v %+v", conn.Caps, conn.Thinker)
	}
	sees := true
	r.must(r.SetThinker(t.Context(), CloudRequest{Service: cloud.OwnID, Sees: &sees}))
	if conn, _ := r.now(); !conn.Caps.Vision {
		t.Error("the person knows better")
	}
	// It turns schemas down, so it is asked again without, once and for all.
	for range 2 {
		if b, err := r.Improve(t.Context(), "a fox"); err != nil || b.Prompt == "" {
			t.Fatal(b, err)
		}
	}
	if n := len(own.Requests("chat")); n != 3 {
		t.Error(n, "requests")
	}
	id := r.assistant()
	r.ask(id, Question{Text: "Hello"})
	c := r.read(id)
	if got := c.Messages[1].text(); got != "*nods* As you wish." {
		t.Errorf("it thought aloud: %q", got)
	}
}

func TestOwnServerKeepsTheKeySafe(t *testing.T) {
	t.Parallel()
	own := &fakekobold.Own{Key: "test-key"}
	r, req := startOwn(t, own, nil)
	r.connect()
	if err := r.SetThinker(t.Context(), req); err == nil || !strings.Contains(err.Error(), "did not accept") {
		t.Error(err)
	}
	req.Key, req.Remember = "test-key", true
	r.must(r.SetThinker(t.Context(), req))
	r.must(r.SetThinker(t.Context(), CloudRequest{Service: cloud.OwnID, Remember: true})) // keeps it
	other, req2 := startOwn(t, &fakekobold.Own{Key: "test-key"}, nil)
	_ = other
	if err := r.SetThinker(t.Context(), CloudRequest{Service: cloud.OwnID, Address: req2.Address}); err == nil {
		t.Error("the key went to another address")
	}
	if err := r.SetThinker(t.Context(), CloudRequest{Service: cloud.OwnID, Address: "http://llm.example.com", Key: "k", Consent: true}); err == nil || !strings.Contains(err.Error(), "https") {
		t.Error(err)
	}
	if err := r.SetThinker(t.Context(), CloudRequest{Service: cloud.OwnID, Address: "192.168.1.7:11434"}); !errors.Is(err, ErrCloudConsent) {
		t.Error("another computer needs a word first:", err)
	}
}

func TestCostsAndLimit(t *testing.T) {
	t.Parallel()
	r, fake := startCloud(t, fakekobold.Options{}, nil)
	r.must(r.ConnectCloud(t.Context(), with("openrouter")))
	limit := 0.5
	r.SetOptions(Options{Limit: &limit})
	id := r.assistant()
	r.ask(id, Question{Text: "Hello"})
	today := func() Spent {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.costsView().Today["openrouter"]
	}
	if s := today(); s != (Spent{0.25, 1, 0}) {
		t.Fatalf("%+v", s)
	}
	_, err := r.Generate(GenerateRequest{Mode: "single", Request: "a ship", Count: 3, Items: []Item{{Prompt: "a ship"}}})
	r.must(err)
	r.wait("the limit", func() bool { return today().Dollars >= 0.5 })
	time.Sleep(300 * time.Millisecond)
	if n := len(fake.Requests("images")); n != 1 || r.idle() {
		t.Fatal(n, "pictures were drawn")
	}
	r.ask(id, Question{Text: "Still there?"}) // replies are not held back
	limit = 0
	r.SetOptions(Options{Limit: &limit})
	r.wait("the rest", r.idle)
	fake.Look(func(c *fakekobold.Cloud) { c.Cost = -1 })
	r.ask(id, Question{Text: "How much?"})
	if s := today(); s.Requests != 6 || s.Unknown != 1 || s.Dollars != 1.25 {
		t.Errorf("%+v", s)
	}
	o := r.again()
	o.mu.Lock()
	defer o.mu.Unlock()
	if s := o.costsView().Month["openrouter"]; s.Requests != 6 {
		t.Errorf("%+v", s)
	}
}
