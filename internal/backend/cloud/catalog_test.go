package cloud

import (
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

// Runs only when asked, because it needs the internet. It costs nothing: the
// lists are public, and the key is made up.
func TestRealLists(t *testing.T) {
	if !*real {
		t.Skip("use -real")
	}
	for id, key := range map[string]string{"openrouter": "sk-or-v1-0000", "plugsky": "sk-live-0000"} {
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
			res, err := http.Get(s.base + r.URL.Path)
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
		t.Logf("%s: %d for pictures %v; %d for text; refs %d; %+v", id, len(caps.Models), caps.Models, len(caps.TextModels), caps.Refs, c.writer())
	}
}

var real = flag.Bool("real", false, "also read the public model lists of real services")
