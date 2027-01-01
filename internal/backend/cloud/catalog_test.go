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

func TestSizeNames(t *testing.T) {
	sdxl := []string{"1024x1024", "1920x1088", "1088x1920", "768x1024", "1024x768", "1408x1024", "512x512", "2048x2048"}
	names := []string{"square_hd", "square", "landscape_4_3", "landscape_16_9", "portrait_4_3", "portrait_16_9", "auto"}
	for _, x := range []struct {
		w, h  int
		sizes []string
		want  string
	}{
		{1024, 1024, sdxl, "1024x1024"},
		{512, 512, sdxl, "512x512"},
		{1344, 768, sdxl, "1920x1088"},
		{896, 1152, sdxl, "768x1024"},
		{1344, 768, []string{"256*256", "1024*1024", "1280*720", "720*1280"}, "1280*720"},
		{1024, 1024, names, "square_hd"},
		{768, 1344, names, "portrait_16_9"},
		{1152, 896, names, "landscape_4_3"},
		{768, 1344, []string{"1:1", "19.5:9", "9:16", "16:9", "1k", "2k"}, "9:16"},
		{1024, 1024, []string{"auto", "1k", "webpage_1k", "source", "0x0"}, ""},
		{1024, 1024, nil, ""},
	} {
		if got := fit(x.w, x.h, x.sizes); got != x.want {
			t.Errorf("%dx%d: %q, want %q", x.w, x.h, got, x.want)
		}
	}
	for _, x := range [][2]string{{"a red fox runs", "a red fox"}, {"short", "short"}, {"éééééééééééééé", "éééééééééé"}} {
		if got := shorten(x[0], 10); got != x[1] {
			t.Errorf("%q", got)
		}
	}
	if shorten("a red fox runs", 0) != "a red fox runs" {
		t.Error("cut without a limit")
	}
}

func TestTools(t *testing.T) {
	for _, id := range []string{"bria/upscale-exact", "bria/rmbg-3", "Cropper", "glm-image-edit", "nano-banana-pro-edit-ultra", "gemini-flash-edit", "bytedance/seedream/v5/flash/layerize",
		"flux-2-pro-image-to-image", "z-image-turbo-lora", "recraft-ai/recraft-v4.1/text-to-vector", "recraft-ai/recraft-20b-svg", "flux-pro/v1/vto", "bria/virtual-try-on", "meta/sam-3.1/image", "sam3-image",
		"persona:376130@2456367", "background-remover", "imagineart/imagineart-2.0-edit-preview/image-to-image", "flux-lora/inpainting", "qwen-edit-uncensored"} {
		if !tools.MatchString(id) {
			t.Errorf("%s would be offered", id)
		}
	}
	for _, id := range []string{"nano-banana-3", "krea-2/turbo", "z-image-turbo", "seedream-v4.5", "flux-kontext", "chroma", "recraft-v4", "flux-2-klein-base-9b/text-to-image", "ideogram/v4.6", "hidream-i1-fast",
		"dreamshaper-xl", "runware:106@1", "qwen-image-3-uncensored", "sensenova-u1-infographic", "minimax-h3/text-to-image"} {
		if tools.MatchString(id) {
			t.Errorf("%s is missing", id)
		}
	}
}

func TestNanoGPTLists(t *testing.T) {
	c, fake := client(t, "nanogpt", fakekobold.CloudKey)
	caps, err := c.Probe(bg)
	if err != nil || caps.Subscribed || caps.WordsOnly || caps.Refs != 14 {
		t.Fatalf("%+v %v", caps, err)
	}
	if want := []string{"krea-v2/turbo", "maker/any-shape", "maker/pixels", "maker/stars", "maker/words-to-picture", "nano-banana-3"}; !slices.Equal(caps.Models, want) {
		t.Error(caps.Models)
	}
	for _, m := range []string{"google/gemma-only-members", "maker/only-paid"} {
		if !slices.Contains(caps.TextModels, m) {
			t.Error(m, "is missing")
		}
	}
	if !slices.Contains(caps.Blind, "zai-org/glm-5.3") {
		t.Error("the first list should win")
	}
	if want := []string{"TEE/honest-uncensored", "maker/honest-7b", "maker/stars"}; !slices.Equal(caps.Adult, want) {
		t.Error(caps.Adult)
	}

	// Each model gets sizes the way it writes them.
	c = New(c.Service, Config{Key: fakekobold.CloudKey, ImageModel: "maker/pixels"})
	c.Base = strings.TrimSuffix(clientBase(t, fake), "/") + "/nanogpt"
	if caps, err = c.Probe(bg); err != nil || !caps.WordsOnly || caps.Refs != 0 {
		t.Fatalf("%+v %v", caps, err)
	}
	long := strings.Repeat("a quiet harbour, ", 9)
	for i, x := range []struct{ model, size string }{{"maker/pixels", "768x1024"}, {"maker/stars", "720*1280"}} {
		if _, err := c.Generate(bg, backend.ImageRequest{Model: x.model, Prompt: long, Width: 832, Height: 1216}, nil); err != nil {
			t.Fatal(err)
		}
		got := fake.Requests("v1/images")[i].Body
		if got["resolution"] != x.size || got["aspect_ratio"] != nil || (len(got["prompt"].(string)) <= 60) != (i == 0) {
			t.Error(got)
		}
	}
}

func clientBase(t *testing.T, fake http.Handler) string {
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestSubscription(t *testing.T) {
	old, fake := client(t, "nanogpt", fakekobold.CloudKey)
	fake.Look(func(f *fakekobold.Cloud) { f.Member = true })
	make := func(model string) *Client {
		c := New(old.Service, Config{Key: fakekobold.CloudKey, Included: true, ChatModel: model})
		c.Base = old.Base
		return c
	}
	// Even before the list was asked for, nothing outside it is used.
	c := make("maker/only-paid")
	if _, err := c.Chat(bg, backend.ChatRequest{User: "u"}); err != nil {
		t.Fatal(err)
	}
	if m := fake.Requests("chat")[0].Body["model"]; m != "google/gemma-only-members" {
		t.Error(m, "was asked")
	}
	caps, err := c.Probe(bg)
	if err != nil || !caps.Subscribed || !slices.Equal(caps.TextModels, []string{"TEE/honest-uncensored", "google/gemma-only-members", "zai-org/glm-5.3"}) || caps.ImageModel != "nano-banana-3" {
		t.Errorf("%+v %v", caps, err)
	}
	if caps, err := make("zai-org/glm-5.3").Probe(bg); err != nil || caps.TextModel != "zai-org/glm-5.3" || caps.Vision {
		t.Errorf("%+v %v", caps, err)
	}
	fake.Look(func(f *fakekobold.Cloud) { f.NoList = true })
	n := len(fake.Requests(""))
	if _, err := make("maker/only-paid").Chat(bg, backend.ChatRequest{User: "u"}); err == nil || len(fake.Requests("")) != n {
		t.Error("asked without knowing what is included:", err)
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
		t.Logf("%s: %d for pictures %v; %d for text; refs %d; %+v", id, len(caps.Models), caps.Models, len(caps.TextModels), caps.Refs, c.writer(c.ChatModel()))
	}
}

var real = flag.Bool("real", false, "also read the public model lists of real services")

func TestOtherModelsFallBack(t *testing.T) {
	for _, x := range []struct {
		service   string
		c         Config
		talk, eye string
	}{
		{"nanogpt", Config{TalkModel: "maker/honest-7b", EyeModel: "zai-org/glm-5.3"}, "maker/honest-7b", ""}, // blind
		{"nanogpt", Config{TalkModel: "maker/gone", EyeModel: "maker/paused"}, "", ""},
		{"nanogpt", Config{Included: true, TalkModel: "maker/only-paid", EyeModel: "google/gemma-only-members"}, "", "google/gemma-only-members"},
		{"openrouter", Config{Free: true, ChatModel: "z-ai/glm-5.3:free", TalkModel: "google/gemini-3.8-flash", EyeModel: "openrouter/free"}, "", "openrouter/free"},
	} {
		old, fake := client(t, x.service, fakekobold.CloudKey)
		x.c.Key = fakekobold.CloudKey
		c := New(old.Service, x.c)
		c.Base = old.Base
		if x.c.Free && c.TalkModel() != "" {
			t.Error("would cost money before the list is read")
		}
		caps, err := c.Probe(bg)
		if err != nil || caps.TalkModel != x.talk || caps.EyeModel != x.eye || c.TalkModel() != x.talk || c.EyeModel() != x.eye {
			t.Errorf("%+v: %q %q %v", x.c, caps.TalkModel, caps.EyeModel, err)
		}
		_, _ = c.Stream(bg, backend.ChatRequest{User: "u", Talk: true}, func(string) {})
		if m := fake.Requests("chat")[0].Body["model"]; m != first(x.talk, caps.TextModel) {
			t.Error(m, "was asked")
		}
	}
	// The newer interface works the same.
	old, fake := client(t, "openai", fakekobold.CloudKey)
	c := New(old.Service, Config{Key: fakekobold.CloudKey, TalkModel: "gpt-talk", EyeModel: "gpt-eye"})
	c.Base = old.Base
	_, _ = c.Chat(bg, backend.ChatRequest{User: "u", Talk: true})
	_, _ = c.Chat(bg, backend.ChatRequest{User: "u", Talk: true, Turns: []backend.Turn{{Images: [][]byte{{1}}}}})
	if r := fake.Requests(""); len(r) != 2 || r[0].Body["model"] != "gpt-talk" || r[1].Body["model"] != "gpt-eye" {
		t.Errorf("%+v", r)
	}
}
