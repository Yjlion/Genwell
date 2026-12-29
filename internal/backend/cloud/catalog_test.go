package cloud

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/fakekobold"
)

var asJSON = json.RawMessage(`{"properties":{"description":{}}}`)

func TestOpenRouterSendsWhatTheModelTakes(t *testing.T) {
	c, fake := client(t, "openrouter", fakekobold.CloudKey)
	c.chosen = Config{ImageModel: "krea/krea-2-large", ChatModel: "qwen/qwen3-vl-8b-instruct"}
	caps, err := c.Probe(bg)
	if err != nil || caps.Refs != 1 || caps.ImageModel != "krea/krea-2-large" {
		t.Fatalf("%+v %v", caps, err)
	}
	if _, err := c.Generate(bg, backend.ImageRequest{Prompt: "a fox", Width: 1344, Height: 768, Seed: 7}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Chat(bg, backend.ChatRequest{User: "u", Schema: asJSON, Temperature: 0.5}); err != nil {
		t.Fatal(err)
	}
	im, ch := fake.Requests("")[0].Body, fake.Requests("")[1].Body
	if im["seed"] != 7.0 || im["resolution"] != nil || im["output_format"] != nil || im["aspect_ratio"] != "16:9" {
		t.Errorf("%v", im)
	}
	if ch["temperature"] != 0.5 || ch["reasoning"] != nil || ch["response_format"] != nil {
		t.Errorf("%v", ch)
	}

	c, fake = client(t, "openrouter", fakekobold.CloudKey)
	if _, err = c.Probe(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Chat(bg, backend.ChatRequest{User: "u", Schema: asJSON, MaxTokens: 1e6}); err != nil {
		t.Fatal(err)
	}
	ch = fake.Requests("")[0].Body
	if r, _ := ch["reasoning"].(map[string]any); r["effort"] != "low" || ch["response_format"] == nil || ch["temperature"] != nil || ch["max_tokens"] != 65536.0 {
		t.Errorf("%v", ch)
	}
}

func TestPlugskyPlan(t *testing.T) {
	c, fake := client(t, "plugsky", fakekobold.CloudKey)
	if _, err := c.Probe(bg); err != nil || len(fake.Requests("")) != 0 {
		t.Fatal("testing the key counted as a request:", err)
	}
	if _, err := c.Generate(bg, backend.ImageRequest{Prompt: "x", Width: 1024, Height: 1024, Refs: [][]byte{picture(), picture()}}, nil); err != nil {
		t.Fatal(err)
	}
	fake.Look(func(f *fakekobold.Cloud) { f.Status, f.Reply = 403, `{"error":"addon_required"}` })
	if _, err := c.Generate(bg, backend.ImageRequest{Prompt: "x", Width: 1024, Height: 1024}, nil); !isFinal(err) || !strings.Contains(err.Error(), "paid plan") {
		t.Error(err)
	}
	// A plan that is used up asks to wait for hours.
	var n int
	full := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		w.Header().Set("Retry-After", "14400")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer full.Close()
	c.Base = full.URL
	if _, err := c.Chat(bg, backend.ChatRequest{User: "x"}); !isFinal(err) || !strings.Contains(err.Error(), "limit") || n != 1 {
		t.Error(n, err)
	}
}

func TestOnlyFreeModels(t *testing.T) {
	free := []string{"google/gemma-4-31b-it:free", "openrouter/free", "z-ai/glm-5.3:free"}
	ask := func(c *Client, fake *fakekobold.Cloud) string {
		t.Helper()
		if _, err := c.Chat(bg, backend.ChatRequest{User: "u"}); err != nil {
			t.Fatal(err)
		}
		all := fake.Requests("chat/completions")
		return all[len(all)-1].Body["model"].(string)
	}
	for _, x := range []struct {
		chosen, now string
		sees        bool
	}{
		{"", "openrouter/free", true},
		{"z-ai/glm-5.3:free", "z-ai/glm-5.3:free", false},
		{"google/gemma-4-31b-it:free", "google/gemma-4-31b-it:free", true},
		{"google/gemini-3.8-flash", "openrouter/free", true}, // chosen before, and costs money
		{"maker/gone:free", "openrouter/free", true},
	} {
		old, fake := client(t, "openrouter", fakekobold.CloudKey)
		c := New(old.Service, Config{Key: fakekobold.CloudKey, Free: true, ChatModel: x.chosen})
		c.Base = old.Base
		if m := c.ChatModel(); m != "openrouter/free" && !strings.HasSuffix(m, ":free") {
			t.Errorf("%s would be used before the list is read", m)
		}
		caps, err := c.Probe(bg)
		if err != nil || !slices.Equal(caps.TextModels, free) || caps.TextModel != x.now || caps.Vision != x.sees || !slices.Equal(caps.Blind, []string{"z-ai/glm-5.3:free"}) {
			t.Errorf("%q: %+v %v", x.chosen, caps, err)
		}
		if m := ask(c, fake); m != x.now {
			t.Errorf("%q: %s was asked", x.chosen, m)
		}
	}
	// The chosen one is withdrawn while Genwell is running.
	c, fake := client(t, "openrouter", fakekobold.CloudKey)
	c.chosen = Config{Free: true, ChatModel: "z-ai/glm-5.3:free"}
	if caps, err := c.Probe(bg); err != nil || caps.TextModel != "z-ai/glm-5.3:free" {
		t.Fatal(caps, err)
	}
	fake.Look(func(f *fakekobold.Cloud) { f.NoFree = true })
	if caps, _ := c.Probe(bg); caps.TextModel != "z-ai/glm-5.3:free" {
		t.Error("the list was read again at once")
	}
	c.list.Load().at = time.Now().Add(-fresh)
	if caps, err := c.Probe(bg); err != nil || caps.TextModel != "openrouter/free" || !slices.Contains(caps.TextModels, "z-ai/glm-6:free") {
		t.Errorf("%+v %v", caps, err)
	}
	if m := ask(c, fake); m != "openrouter/free" {
		t.Error(m, "was asked")
	}
	fake.Look(func(f *fakekobold.Cloud) { f.Busy = 9 })
	if _, err := c.Chat(bg, backend.ChatRequest{User: "u"}); !isFinal(err) || !strings.Contains(err.Error(), "50 a day") {
		t.Error(err)
	}
}

func TestIntroducesItself(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		c, fake := client(t, id, fakekobold.CloudKey)
		seen := 0
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header
			got := h.Get("HTTP-Referer") + " " + h.Get("X-OpenRouter-Title") + " " + h.Get("X-OpenRouter-Categories")
			want := "  "
			if id == "openrouter" {
				want = "https://yjlion.github.io/Genwell Genwell image-gen,roleplay"
			}
			if got != want {
				t.Errorf("%s: %q", r.URL.Path, got)
			}
			seen++
			fake.ServeHTTP(w, r)
		}))
		defer ts.Close()
		c.Base = ts.URL + "/" + id
		if _, err := c.Probe(bg); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Chat(bg, backend.ChatRequest{User: "u"}); err != nil || seen < 2 {
			t.Error(seen, err)
		}
	})
}

func TestSpeech(t *testing.T) {
	for id, want := range map[string][2]string{"openrouter": {"hexgrad/kokoro-82m", "openai/whisper-large-v3-turbo"}, "nanogpt": {"Kokoro-82m", "Whisper-Large-V3"}} {
		c, _ := client(t, id, "sk-secret")
		if _, err := c.ProbeSpeech(bg); !errors.Is(err, backend.ErrPassword) {
			t.Error(id, err)
		}
		c, fake := client(t, id, fakekobold.CloudKey)
		s, err := c.ProbeSpeech(bg)
		if err != nil || s.VoiceModel != want[0] || s.EarModel != want[1] || len(fake.Requests("")) != 0 {
			t.Fatalf("%s: %+v %v", id, s, err)
		}
		for _, m := range append(s.VoiceList, s.EarList...) {
			for _, no := range []string{"heygen", "design", "clone", "Elevenlabs", "song"} {
				if strings.Contains(m, no) {
					t.Errorf("%s is offered", m)
				}
			}
		}
		if v, err := c.Voices(bg); err != nil || len(v) != 2 {
			t.Error(v, err)
		}
		for i, voice := range []string{"am_adam", "somebody else"} {
			b, err := c.Speak(bg, "Hello", voice)
			if err != nil || len(b) < 1000 {
				t.Fatal(id, len(b), err)
			}
			if got := fake.Requests("audio/speech")[i].Body; got["voice"] != []string{"am_adam", "af_alloy"}[i] || got["model"] != want[0] {
				t.Error(got)
			}
		}
		if text, err := c.Transcribe(bg, fakekobold.Sound(time.Second)); err != nil || text != "The lamp is lit." {
			t.Error(id, text, err)
		}
		if got := fake.Requests("transcriptions")[0].Body; got["model"] != want[1] || got["sound"] != "RIFF" && got["input_audio"] == nil {
			t.Error(got)
		}
		fake.Look(func(f *fakekobold.Cloud) { f.Drop = true })
		n := len(fake.Requests(""))
		if _, err := c.Speak(bg, "Hello", ""); !isFinal(err) || len(fake.Requests("")) != n+1 {
			t.Error("paid twice:", err)
		}
	}
	c, fake := client(t, "openrouter", fakekobold.CloudKey)
	c.chosen = Config{FreeSpeech: true, VoiceModel: "hexgrad/kokoro-82m"}
	s, err := c.ProbeSpeech(bg)
	if err != nil || s.VoiceModel != "fish-audio/s3-pro:free" || len(s.VoiceList) != 1 || s.EarModel != "" || len(s.EarList) != 2 {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := c.Speak(bg, "Hello", "am_adam"); err != nil || fake.Requests("")[0].Body["voice"] != nil {
		t.Error("a voice it may not have was asked for:", err)
	}
	if _, err := c.Transcribe(bg, fakekobold.Sound(time.Second)); err == nil || len(fake.Requests("transcriptions")) != 0 {
		t.Error("dictation was charged for unasked")
	}
}

// Runs only when asked, because it needs the internet. It costs nothing: the
// lists are public, and the key is made up.
func TestRealLists(t *testing.T) {
	if !*real {
		t.Skip("use -real")
	}
	for id, key := range map[string]string{"openrouter": "sk-or-v1-0000", "plugsky": "sk-live-0000", "nanogpt": "sk-nano-00000000-0000-0000-0000-000000000000"} {
		s, _ := Find(id)
		if _, err := New(s, Config{Key: key}).Probe(bg); err == nil || !strings.Contains(err.Error(), "API key") {
			t.Errorf("%s accepted a made-up key: %v", id, err)
		}
		// Past the key, with the real lists.
		c := New(s, Config{Key: key})
		pass := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" || r.URL.Path == "/v1/key" {
				_, _ = w.Write([]byte("{}"))
				return
			}
			res, err := http.Get(s.base + r.URL.RequestURI())
			if err != nil {
				return
			}
			defer res.Body.Close()
			_, _ = io.Copy(w, res.Body)
		}))
		defer pass.Close()
		c.Base = pass.URL
		caps, err := c.Probe(bg)
		if err != nil || caps.ImageModel != s.imageModel || caps.TextModel != s.chatModel || len(caps.Models) < 2 || len(caps.TextModels) < 2 {
			t.Errorf("%s: %+v %v", id, caps, err)
		}
		if s.Speech {
			sp, err := c.ProbeSpeech(bg)
			if err != nil || sp.VoiceModel != s.voiceModel || sp.EarModel != s.earModel || len(sp.VoiceList) < 2 || len(sp.EarList) < 2 {
				t.Errorf("%s speech: %+v %v", id, sp, err)
			}
			if v, err := c.Voices(bg); err != nil || len(v) < 2 {
				t.Errorf("%s voices: %v %v", id, v, err)
			}
			t.Logf("%s: %d read aloud, %d write down %v", id, len(sp.VoiceList), len(sp.EarList), sp.EarList)
		}
		if s.Free {
			c := New(s, Config{Key: key, Free: true, FreeSpeech: true})
			c.Base = pass.URL
			free, err := c.Probe(bg)
			sp, err2 := c.ProbeSpeech(bg)
			if err != nil || err2 != nil || free.TextModel != s.freeModel || len(free.TextModels) < 3 || len(free.TextModels) > 100 || sp.VoiceModel != s.freeVoice || sp.EarModel != "" {
				t.Errorf("%s free: %+v %v %+v %v", id, free, err, sp, err2)
			}
			t.Logf("%s: free %v; blind %v; voices %v", id, free.TextModels, free.Blind, sp.VoiceList)
		}
		t.Logf("%s: %d for pictures %v; %d for text; refs %d; %+v", id, len(caps.Models), caps.Models, len(caps.TextModels), caps.Refs, c.writer())
	}
}

var real = flag.Bool("real", false, "also read the public model lists of real services")
