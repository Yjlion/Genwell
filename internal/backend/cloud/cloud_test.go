package cloud

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	_ "image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/fakekobold"
)

func client(t *testing.T, id, key string) (*Client, *fakekobold.Cloud) {
	t.Helper()
	fake := fakekobold.NewCloud()
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	s, _ := Find(id)
	c := New(s, Config{Key: key})
	c.Base, c.Pause = ts.URL+"/"+id, time.Millisecond
	return c, fake
}

func isFinal(err error) bool { var f backend.FinalError; return errors.As(err, &f) }

func picture() []byte {
	b, _ := base64.StdEncoding.DecodeString(fakekobold.Picture(320, 256, 1, 0))
	return b
}

var bg = context.Background()

func each(t *testing.T, f func(t *testing.T, id string)) {
	for _, s := range All() {
		if s.Own {
			continue // see own_test.go
		}
		t.Run(s.ID, func(t *testing.T) { t.Parallel(); f(t, s.ID) })
	}
}

func TestProbe(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		c, _ := client(t, id, fakekobold.CloudKey)
		s := c.Service
		caps, err := c.Probe(bg)
		if err != nil || caps.Kind != "cloud" || caps.ImageModel != s.imageModel || caps.TextModel != s.chatModel || !caps.Vision {
			t.Fatalf("%+v %v", caps, err)
		}
		for _, m := range append(caps.TextModels, caps.Models...) {
			for _, no := range []string{"embed", "transcribe", "video", "coder", "batch", "~", "only-edits", "no-edits", "line-art", "paused", "only-pictures", "seedream", "upscale", "pro-image", "micro", "glimmer", "qwen-vl"} {
				if strings.Contains(m, no) {
					t.Errorf("%s is offered", m)
				}
			}
		}
		for _, key := range []string{"", "sk-secret"} {
			c, _ = client(t, id, key)
			if _, err = c.Probe(bg); !errors.Is(err, backend.ErrPassword) || strings.Contains(err.Error(), "sk-secret") {
				t.Errorf("key %q: %v", key, err)
			}
		}
	})
}

func TestRetiredModel(t *testing.T) {
	if m, l := pick([]string{"b-2", "b-3"}, "", "a-1"); m != "b-3" || len(l) != 2 {
		t.Error("a retired usual model was kept:", m, l)
	}
	if m, l := pick([]string{"b-2"}, "mine", "a-1"); m != "mine" || !slices.Contains(l, "mine") {
		t.Error("the chosen model was dropped:", m, l)
	}
	if m, _ := pick([]string{"google/gemini-3.7-flash", "google/gemini-3.9-flash", "zed/zed-1"}, "", "google/gemini-3.8-flash"); m != "google/gemini-3.9-flash" {
		t.Error("replaced by something quite different:", m)
	}
	if m, _ := pick([]string{"a-0-uncensored", "a-2", "b-3"}, "", "a-1", "a-2"); m != "b-3" {
		t.Error("an uncensored model was chosen unasked:", m)
	}
	if m, _ := pick([]string{"a-0-uncensored"}, "", "a-1"); m != "a-0-uncensored" {
		t.Error("nothing was chosen:", m)
	}
	if m, _ := pick(nil, "", "a-1"); m != "a-1" {
		t.Error("no list:", m)
	}
}

func TestGenerate(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		c, fake := client(t, id, fakekobold.CloudKey)
		if _, err := c.Probe(bg); err != nil {
			t.Fatal(err)
		}
		b, err := c.Generate(bg, backend.ImageRequest{Prompt: "a fox <lora:x:1>", Width: 1344, Height: 768, Seed: 7}, func(backend.Progress) {})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := image.Decode(bytes.NewReader(b)); err != nil {
			t.Fatal(err)
		}
		_, err = c.Generate(bg, backend.ImageRequest{Prompt: "Make it night", Width: 1024, Height: 1024, Refs: [][]byte{picture()}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Generate(bg, backend.ImageRequest{Prompt: "a green hat", Width: 384, Height: 256, Init: picture(), Denoise: 0.55}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var sent [3]string
		for i, a := range fake.Requests("") {
			j, _ := json.Marshal(a)
			sent[i] = string(j)
		}
		if !strings.Contains(sent[0], `"a fox"`) || strings.Contains(sent[0], "lora") || strings.Contains(sent[0], "data:image") {
			t.Error("first:", sent[0])
		}
		want := map[string][]string{
			"openai":     {`"size":"1344x768"`, `openai/v1/images/generations`},
			"grok":       {`"aspect_ratio":"16:9"`, `"response_format":"b64_json"`},
			"gemini":     {`"aspect_ratio":"16:9"`, `"image_size":"1K"`, `"store":false`},
			"openrouter": {`"aspect_ratio":"16:9"`, `"resolution":"1K"`, `"output_format":"png"`, `openrouter/v1/images"`},
			"nanogpt":    {`"aspect_ratio":"16:9"`, `"resolution":"1k"`, `"seed":7`, `nanogpt/v1/images"`},
			"plugsky":    {`"size":"1792x1024"`, `"model":"plugsky-flux"`, `plugsky/v1/images/generations`},
			"qwen":       {`"size":"1344*768"`, `"seed":7`, `"prompt_extend":false`},
		}[id]
		for _, w := range want {
			if !strings.Contains(sent[0], w) {
				t.Errorf("no %s in %s", w, sent[0])
			}
		}
		data := base64.StdEncoding.EncodeToString(picture())
		if !strings.Contains(sent[1], data) || !strings.Contains(sent[1], `Make it night`) || strings.Contains(sent[1], "aspect_ratio") {
			t.Errorf("edit: %.300s", sent[1])
		}
		if !strings.Contains(sent[2], data) || !strings.Contains(sent[2], "shows this: a green hat.") {
			t.Errorf("area: %.300s", sent[2])
		}
		if fake.Leaks > 0 {
			t.Error("the key was sent along with a download")
		}
	})
}

func TestChat(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		c, fake := client(t, id, fakekobold.CloudKey)
		schema := json.RawMessage(`{"type":"object","properties":{"description":{"type":"string"}}}`)
		text, err := c.Chat(bg, backend.ChatRequest{System: "s", User: "u", Images: [][]byte{picture()}, Schema: schema, MaxTokens: 100, Temperature: 0.2})
		if err != nil || !strings.Contains(text, "quiet harbour") {
			t.Fatal(text, err)
		}
		a := fake.Requests("")[0]
		j, _ := json.Marshal(a.Body)
		if !strings.Contains(string(j), "data:image/png;base64,") || !strings.Contains(string(j), "matching this JSON schema") || a.Body["model"] != c.ChatModel() {
			t.Errorf("%.400s", j)
		}
		if _, has := a.Body["temperature"]; has && id != "qwen" && id != "plugsky" {
			t.Error("temperature is not accepted by every model")
		}
		if (id == "openai" || id == "grok") && a.Body["store"] != false {
			t.Error("the service was not asked to forget this")
		}
	})
}

// A request that reached the service may have been charged, so it is never repeated.
func TestNothingIsPaidTwice(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		for what, set := range map[string]func(*fakekobold.Cloud){
			"hang up":  func(f *fakekobold.Cloud) { f.Drop = true },
			"error":    func(f *fakekobold.Cloud) { f.Status, f.Reply = 500, "oops" },
			"nonsense": func(f *fakekobold.Cloud) { f.Status, f.Reply = 200, "<html>" },
			"nothing":  func(f *fakekobold.Cloud) { f.Status, f.Reply = 200, "{}" },
			"no credit": func(f *fakekobold.Cloud) {
				f.Status, f.Reply = 429, `{"error":{"code":"insufficient_quota","message":"You exceeded your quota"}}`
			},
			"unsafe": func(f *fakekobold.Cloud) {
				f.Status, f.Reply = 400, `{"code":"DataInspectionFailed","message":"Inappropriate"}`
			},
			"redirect": func(f *fakekobold.Cloud) { f.Status, f.Reply = 307, "" },
		} {
			c, fake := client(t, id, fakekobold.CloudKey)
			fake.Look(set)
			_, err := c.Generate(bg, backend.ImageRequest{Prompt: "a fox", Width: 1024, Height: 1024}, nil)
			if !isFinal(err) || errors.Is(err, backend.ErrOffline) || len(fake.Requests("")) != 1 {
				t.Errorf("%s, picture: %d requests, %v", what, len(fake.Requests("")), err)
			}
			_, err = c.Chat(bg, backend.ChatRequest{User: "x", MaxTokens: 5})
			if !isFinal(err) || len(fake.Requests("")) != 2 {
				t.Errorf("%s, chat: %d requests, %v", what, len(fake.Requests(""))-1, err)
			}
			if what == "no credit" && !strings.Contains(err.Error(), "no credit") || what == "unsafe" && !strings.Contains(err.Error(), "safety") {
				t.Errorf("%s: %v", what, err)
			}
		}
	})
}

func TestWaitsWhenBusy(t *testing.T) {
	c, fake := client(t, "openai", fakekobold.CloudKey)
	fake.Look(func(f *fakekobold.Cloud) { f.Busy = 2 })
	if _, err := c.Generate(bg, backend.ImageRequest{Prompt: "a fox", Width: 1024, Height: 1024}, nil); err != nil || len(fake.Requests("")) != 3 {
		t.Error(len(fake.Requests("")), err)
	}
	fake.Look(func(f *fakekobold.Cloud) { f.Busy = 100 })
	if _, err := c.Generate(bg, backend.ImageRequest{Prompt: "a fox", Width: 1024, Height: 1024}, nil); !isFinal(err) || len(fake.Requests("")) != 7 {
		t.Error(len(fake.Requests("")), err)
	}
}

func TestOffline(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	l.Close()
	c, _ := client(t, "grok", "x")
	c.Base = "http://" + l.Addr().String()
	if _, err := c.Generate(bg, backend.ImageRequest{Prompt: "a fox", Width: 64, Height: 64}, nil); !errors.Is(err, backend.ErrOffline) {
		t.Error(err)
	}
}

func TestKeyStaysHome(t *testing.T) {
	var got int
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { got++ }))
	defer other.Close()
	here := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer here.Close()
	c, _ := client(t, "gemini", "secret")
	c.Base = here.URL
	if _, err := c.Probe(bg); err == nil {
		t.Error("a redirect was accepted")
	}
	_, _ = c.Generate(bg, backend.ImageRequest{Prompt: "x", Width: 64, Height: 64}, nil)
	if got > 0 {
		t.Error("the redirect was followed")
	}
	if e := c.problem(400, []byte(`{"error":{"message":"bad header secret"}}`)); strings.Contains(e.Error(), "secret") {
		t.Error(e)
	}
}

func TestSizes(t *testing.T) {
	for _, s := range [][2]int{{256, 256}, {1024, 1024}, {1344, 768}, {512, 768}, {2720, 1536}, {4096, 4096}, {256, 2048}} {
		w, h := within(s[0], s[1], 655360, 8294400, 3)
		if w%16 != 0 || h%16 != 0 || w*h < 655360 || w*h > 8294400 || max(w, h) > 3*min(w, h)+48 {
			t.Errorf("%v became %dx%d", s, w, h)
		}
	}
	if w, h := within(832, 1216, 655360, 8294400, 3); w != 832 || h != 1216 {
		t.Error("a good size was changed", w, h)
	}
	if n := nearest(832, 1216, "1:1", "2:3", "3:4"); n != "2:3" {
		t.Error(n)
	}
}

// Runs only with real keys, and costs a few cents for each: one question, one
// picture and one edit. GENWELL_OPENAI_KEY, GENWELL_GEMINI_KEY,
// GENWELL_GROK_KEY, GENWELL_OPENROUTER_KEY, GENWELL_PLUGSKY_KEY,
// GENWELL_QWEN_KEY and GENWELL_QWEN_REGION (intl, us or cn).
func TestReal(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		key := os.Getenv("GENWELL_" + strings.ToUpper(id) + "_KEY")
		if key == "" {
			t.Skip("no key")
		}
		s, _ := Find(id)
		c := New(s, Config{Key: key, Region: os.Getenv("GENWELL_" + strings.ToUpper(id) + "_REGION")})
		caps, err := c.Probe(bg)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v", caps)
		b, err := c.Generate(bg, backend.ImageRequest{Prompt: "a red cube on a white table", Width: 1024, Height: 1024}, nil)
		if err != nil {
			t.Fatal("picture:", err)
		}
		text, err := c.Chat(bg, backend.ChatRequest{System: "You describe pictures.", User: "Describe it.", Images: [][]byte{b}, MaxTokens: 200,
			Schema: json.RawMessage(`{"type":"object","properties":{"description":{"type":"string"}},"required":["description"]}`)})
		t.Log(text)
		if err != nil {
			t.Error("question:", err)
		}
		if _, err = c.Generate(bg, backend.ImageRequest{Prompt: "Make the cube blue.", Width: 1024, Height: 1024, Refs: [][]byte{b}}, nil); err != nil {
			t.Error("edit:", err)
		}
	})
}
