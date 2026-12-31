package app

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/fakekobold"
)

// A service speaks and listens, while koboldcpp does the rest.
func TestSpeechFromService(t *testing.T) {
	t.Parallel()
	r, paid := startCloud(t, fakekobold.Options{NoVoice: true}, nil)
	events, leave := r.Subscribe()
	r.connect()
	if c, _ := r.now(); c.Caps.Speak || c.Caps.Transcribe {
		t.Fatalf("%+v", c.Caps)
	}
	if _, err := r.Dictate(bg, fakekobold.Sound(1e9)); err != errNoEars {
		t.Error(err)
	}
	if err := r.SetSpeech(bg, CloudRequest{Service: "nanogpt", Key: "x"}); !errors.Is(err, ErrCloudConsent) {
		t.Fatal(err)
	}
	if err := r.SetSpeech(bg, with("grok")); err == nil {
		t.Fatal("Grok was accepted")
	}
	r.must(r.SetSpeech(bg, with("nanogpt")))
	c, _ := r.now()
	if s := c.Speaker; s == nil || s.Voice != "Kokoro-82m" || s.Ear != "Whisper-Large-V3" || !c.Caps.Speak || !c.Caps.Transcribe || !c.Caps.Search || c.Thinker != nil {
		t.Fatalf("%+v %+v", c.Speaker, c.Caps)
	}
	if v, err := r.Voices(bg); err != nil || len(v) != 2 {
		t.Error(v, err)
	}
	if text, err := r.Dictate(bg, fakekobold.Sound(1e9)); err != nil || text != "The lamp is lit." {
		t.Error(text, err)
	}
	// It speaks even while a picture is being drawn.
	g := r.drawGate()
	r.must(g.acquire(bg, prioPerson))
	if _, err := r.Dictate(bg, fakekobold.Sound(1e9)); err != nil {
		t.Error(err)
	}
	g.release()
	id := r.assistant()
	r.ask(id, Question{Text: "Listen", Files: []Upload{sound()}, Web: true})
	if !strings.Contains(r.sent(), "The lamp is lit.") || !strings.Contains(r.sent(), "tides.example") {
		t.Error("the sound or the web was left out:", r.sent())
	}
	b, kind, err := r.Aloud(bg, id, r.read(id).Messages[1].ID, "am_adam")
	if err != nil || kind != "audio/mpeg" || len(b) < 1000 || paid.Requests("audio/speech")[0].Body["voice"] != "am_adam" {
		t.Error(len(b), kind, err)
	}
	// Changing the server that draws leaves it alone.
	r.connect()
	if c, _ := r.now(); c.Speaker == nil || !c.Caps.Speak {
		t.Errorf("%+v", c)
	}
	// Dictation can be done without.
	r.must(r.SetSpeech(bg, CloudRequest{Service: "nanogpt", EarModel: "none"}))
	if c, _ := r.now(); c.Caps.Transcribe || !c.Caps.Speak {
		t.Errorf("%+v", c.Speaker)
	}
	// Trouble with it is not trouble with koboldcpp.
	paid.Look(func(f *fakekobold.Cloud) { f.Status, f.Reply = 401, "{}" })
	if _, _, err := r.Aloud(bg, id, r.read(id).Messages[1].ID, ""); err == nil || !strings.Contains(err.Error(), "NanoGPT") || r.status() != "online" {
		t.Error(err, r.status())
	}
	r.must(r.SetSpeech(bg, CloudRequest{}))
	if c, _ := r.now(); c.Speaker != nil || c.Caps.Speak {
		t.Errorf("%+v", c)
	}
	leave()
	for e := range events {
		if strings.Contains(string(e), fakekobold.CloudKey) {
			t.Fatal("the window was told a key")
		}
	}
}

func TestSpeechAfterRestart(t *testing.T) {
	t.Parallel()
	saved := map[string]Saved{"nanogpt": {OK: true, Key: fakekobold.CloudKey}, "openrouter": {OK: true}}
	r, _ := startCloud(t, fakekobold.Options{NoVoice: true}, func(a *App) {
		a.prefs.Speech, a.prefs.Services, a.keys["nanogpt"] = "nanogpt", saved, fakekobold.CloudKey
	})
	r.connect()
	r.wait("speech", func() bool { c, _ := r.now(); return c.Caps.Speak && c.Caps.Transcribe })
	r, _ = startCloud(t, fakekobold.Options{NoVoice: true}, func(a *App) { a.prefs.Speech, a.prefs.Services = "openrouter", saved })
	r.connect()
	if c, _ := r.now(); c.Speaker == nil || c.Speaker.Error == "" || c.Caps.Speak {
		t.Errorf("%+v", c.Speaker)
	}
	if _, err := r.Dictate(bg, fakekobold.Sound(1e9)); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Error(err)
	}
	r.must(r.SetThinker(bg, with("openrouter"))) // the same key serves both
	if c, _ := r.now(); c.Speaker.Error != "" {
		t.Error(c.Speaker.Error)
	}
	r.wait("speech", func() bool { c, _ := r.now(); return c.Caps.Speak })
}

func TestOnlyFreeText(t *testing.T) {
	t.Parallel()
	r, paid := startCloud(t, fakekobold.Options{NoText: true}, nil)
	r.connect()
	yes, no := true, false
	ask := with("openrouter")
	ask.Free = &yes
	r.must(r.SetThinker(bg, ask))
	if c, _ := r.now(); c.Caps.TextModel != "openrouter/free" || !c.Caps.Vision || !r.prefs.Services["openrouter"].Free {
		t.Fatalf("%+v", c.Thinker)
	}
	r.must(r.SetThinker(bg, CloudRequest{Service: "openrouter", ChatModel: "z-ai/glm-5.3:free"}))
	c, _ := r.now()
	if !c.Caps.Text || c.Caps.Vision {
		t.Fatalf("%+v", c.Caps)
	}
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	if err := r.CheckNow(r.Lib.List()[0].ID); err == nil || !strings.Contains(err.Error(), "cannot look at pictures") {
		t.Error(err)
	}
	// The one that draws can write too, with a model of one's own choice.
	r.must(r.SetThinker(bg, CloudRequest{}))
	r.must(r.ConnectCloud(bg, CloudRequest{Service: "openrouter"}))
	if c, _ := r.now(); c.Caps.TextModel != "z-ai/glm-5.3:free" || c.Caps.Vision || c.Caps.ImageModel != "google/gemini-nano-banana-3" {
		t.Errorf("%+v", c.Caps)
	}
	if _, err := r.Improve(bg, "a fox"); err != nil {
		t.Error(err)
	}
	for _, q := range paid.Requests("chat/completions") {
		if m, _ := q.Body["model"].(string); !strings.HasSuffix(m, "free") {
			t.Error("not free:", m)
		}
	}
	r.must(r.ConnectCloud(bg, CloudRequest{Service: "openrouter", Free: &no, ChatModel: "google/gemini-3.8-flash"}))
	if c, _ := r.now(); c.Caps.TextModel != "google/gemini-3.8-flash" || !c.Caps.Vision {
		t.Errorf("%+v", c.Caps)
	}
}

func TestTheme(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil)
	for _, x := range []string{"dark", "purple"} { // the second is ignored
		r.SetOptions(Options{Theme: &x})
	}
	var p Prefs
	b, _ := os.ReadFile(r.prefsFile())
	r.must(json.Unmarshal(b, &p))
	if p.Theme != "dark" {
		t.Error(p.Theme)
	}
}

// Every character gets a voice that suits them, once.
func TestVoicesMatchCharacters(t *testing.T) {
	t.Parallel()
	r, paid := startCloud(t, fakekobold.Options{}, nil)
	r.connect()
	mira, tom := r.person("Mira"), r.person("Tom")
	id, err := r.NewChat([]string{mira, tom}, "")
	r.must(err)
	aloud := func() string {
		t.Helper()
		_, _, err := r.Aloud(bg, id, r.read(id).Messages[0].ID, "usual")
		r.must(err)
		asked := r.fake.Asked()
		v, _ := asked[len(asked)-1]["voice"].(string)
		return v
	}
	chats := func() int { _, c := r.fake.Requests(); return len(c) }
	voices, err := r.Voices(bg)
	r.must(err)
	last := voices[len(voices)-1]
	n := chats()
	if v := aloud(); v != last || chats() != n+1 {
		t.Fatal(v, chats()-n)
	}
	// Saving from the window, which may know nothing of it, keeps it.
	p, _ := r.people.Get(mira)
	matched := p.Matched
	p.Matched, p.Scenario = nil, "A pier"
	_, err = r.SaveCharacter(p)
	r.must(err)
	if v := aloud(); v != last || chats() != n+1 {
		t.Error("chosen again:", v)
	}
	if p, _ = r.people.Get(mira); p.Matched["koboldcpp"] != last || matched["koboldcpp"] != last || strings.Contains(string(p.JSON()), "matched") {
		t.Error(p.Matched)
	}
	// Others in the chat get another one.
	if v := r.voiceFor(bg, r.read(id), tom, ""); v == last || v == "" {
		t.Error("both sound the same:", v)
	}
	// What a person chose comes first, unless this speech model does not have it.
	p.Voice = voices[0]
	_, err = r.SaveCharacter(p)
	r.must(err)
	if v := aloud(); v != voices[0] {
		t.Error(v)
	}
	r.must(r.SetSpeech(bg, with("nanogpt")))
	if v := r.voiceFor(bg, r.read(id), mira, "usual"); v != "am_adam" {
		t.Error(v)
	}
	if p, _ = r.people.Get(mira); p.Matched["Kokoro-82m"] != "am_adam" || p.Matched["koboldcpp"] != last {
		t.Error(p.Matched)
	}
	if len(paid.Requests("chat")) != 0 {
		t.Error("the speech service was asked to choose")
	}
	// Someone else needs another voice.
	p.About = "A lighthouse keeper"
	_, err = r.SaveCharacter(p)
	r.must(err)
	if p, _ = r.people.Get(mira); p.Matched != nil {
		t.Error(p.Matched)
	}
}

func TestUsualVoiceWithoutTextModel(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{NoText: true}, nil).connect()
	mira := r.person("Mira")
	id, err := r.NewChat([]string{mira}, "")
	r.must(err)
	if v := r.voiceFor(bg, r.read(id), mira, "usual"); v != "usual" {
		t.Error(v)
	}
}
