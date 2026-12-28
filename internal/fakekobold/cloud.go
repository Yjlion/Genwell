package fakekobold

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// CloudKey is the only key the stand-in services accept.
const CloudKey = "test-key"

// Asked is one request that a real service would charge for.
type Asked struct {
	Path string         `json:"path"` // starts with the service's ID
	Body map[string]any `json:"body"`
}

// Cloud imitates the parts of OpenAI, Gemini, Grok and Qwen that Genwell uses,
// as their documentation describes them. Each lives under its own ID.
type Cloud struct {
	mu    sync.Mutex
	Asked []Asked
	Leaks int // downloads that carried the key
	// What to do with requests for pictures and answers:
	Drop   bool   // hang up after receiving them
	Busy   int    // turn this many away with "too many requests"
	Status int    // fail with this...
	Reply  string // ...and this
	NoList bool   // the model list cannot be reached
	Clean  bool   // checks find no problem
	Say    string // the streamed reply; empty is a refusal
	Cut    bool   // streams end without saying so
	thinks *Server
}

func NewCloud() *Cloud { return &Cloud{thinks: New(Options{}), Say: "*nods* As you wish."} }

// Look reads or changes the fake safely while it is running.
func (c *Cloud) Look(f func(*Cloud)) { c.mu.Lock(); defer c.mu.Unlock(); f(c) }

// Requests returns the paid requests whose path contains part.
func (c *Cloud) Requests(part string) (out []Asked) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, a := range c.Asked {
		if strings.Contains(a.Path, part) {
			out = append(out, a)
		}
	}
	return out
}

func hangUp(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		if c, _, err := hj.Hijack(); err == nil {
			c.Close()
		}
	}
}

var cloudModels = map[string][]string{
	"/openai/v1/models":               {"gpt-6.1-terra", "gpt-6-luna", "gpt-image-2.6-flare", "gpt-image-2.6-sunburst", "gpt-4o-transcribe", "text-embedding-3-large"},
	"/gemini/v1beta/openai/models":    {"models/gemini-3.8-flash", "models/gemini-nano-banana-3", "models/gemini-embedding-2"},
	"/grok/v1/models":                 {"grok-4.7", "grok-imagine-image-2.0", "grok-imagine-video"},
	"/qwen/compatible-mode/v1/models": {"qwen3.8-flash", "qwen-max", "qwen3-coder-plus"}, // no image models
}

func (c *Cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	auth := r.Header.Get("Authorization") + r.Header.Get("x-goog-api-key")
	if strings.HasPrefix(r.URL.Path, "/files/") {
		if auth != "" {
			c.Leaks++
		}
		b, _ := base64.StdEncoding.DecodeString(Picture(256, 256, 3, 0))
		_, _ = w.Write(b)
		return
	}
	if auth != "Bearer "+CloudKey && auth != CloudKey {
		send(w, 401, map[string]any{"error": map[string]any{"code": "invalid_api_key", "message": "Incorrect API key provided: " + auth}})
		return
	}
	if list, ok := cloudModels[r.URL.Path]; ok {
		if c.NoList {
			hangUp(w)
			return
		}
		var data []any
		for _, id := range list {
			data = append(data, map[string]any{"id": id, "object": "model"})
		}
		send(w, 200, map[string]any{"data": data})
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	c.Asked = append(c.Asked, Asked{strings.TrimPrefix(r.URL.Path, "/"), body})
	switch {
	case c.Drop:
		hangUp(w)
		return
	case c.Busy > 0:
		c.Busy--
		w.Header().Set("Retry-After", "0")
		send(w, 429, map[string]any{"error": map[string]any{"code": "rate_limit_exceeded", "message": "Slow down"}})
		return
	case c.Status != 0:
		w.WriteHeader(c.Status)
		fmt.Fprint(w, c.Reply)
		return
	}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	wh := func(s, by string) (int, int) {
		var a, b int
		_, _ = fmt.Sscanf(strings.Replace(s, by, " ", 1), "%d %d", &a, &b)
		return a, b
	}
	shaped := func(s string) (int, int) { // about as large as "1K"
		a, b := wh(s, ":")
		if a == 0 || b == 0 {
			return 1024, 1024
		}
		k := 1024 / max(a, b)
		return a * k, b * k
	}
	n := int64(len(c.Asked)) * 40
	time.Sleep(20 * time.Millisecond)
	switch r.URL.Path {
	case "/openai/v1/images/generations", "/openai/v1/images/edits":
		pw, ph := wh(str(body, "size"), "x")
		if pw%16 != 0 || ph%16 != 0 || pw*ph < 655360 || pw*ph > 8294400 {
			send(w, 400, map[string]any{"error": map[string]any{"message": "Invalid size '" + str(body, "size") + "'"}})
			return
		}
		send(w, 200, map[string]any{"data": []any{map[string]any{"b64_json": Picture(pw, ph, n, 0)}}})
	case "/grok/v1/images/generations", "/grok/v1/images/edits":
		pw, ph := shaped(str(body, "aspect_ratio"))
		send(w, 200, map[string]any{"data": []any{map[string]any{"b64_json": Picture(pw, ph, n, 0)}}})
	case "/gemini/v1beta/interactions":
		f, _ := body["response_format"].(map[string]any)
		pw, ph := shaped(str(f, "aspect_ratio"))
		send(w, 200, map[string]any{"status": "completed", "steps": []any{
			map[string]any{"type": "thought"},
			map[string]any{"type": "model_output", "content": []any{map[string]any{"type": "image", "mime_type": "image/png", "data": Picture(pw, ph, n, 0)}}}}})
	case "/qwen/api/v1/services/aigc/multimodal-generation/generation":
		send(w, 200, map[string]any{"output": map[string]any{"choices": []any{map[string]any{"message": map[string]any{
			"content": []any{map[string]any{"image": "http://" + r.Host + strings.TrimSuffix(r.RequestURI, r.URL.Path) + "/files/x.png"}}}}}}})
	case "/openai/v1/responses", "/grok/v1/responses":
		if body["stream"] == true {
			c.stream(w, "", c.Say)
			return
		}
		text, _ := body["text"].(map[string]any)
		said := c.think(map[string]any{"json_schema": text["format"]}, body["input"])
		send(w, 200, map[string]any{"status": "completed", "output": []any{map[string]any{"type": "reasoning"},
			map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": said}}}}})
	case "/gemini/v1beta/openai/chat/completions", "/qwen/compatible-mode/v1/chat/completions":
		if body["stream"] == true {
			c.stream(w, "chat", c.Say)
			return
		}
		reply(w, c.think(body["response_format"], body["messages"]))
	default:
		send(w, 404, map[string]any{"error": map[string]any{"message": "unknown " + r.URL.Path}})
	}
}

// stream sends a reply in either of the two styles. An empty one is refused.
func (c *Cloud) stream(w http.ResponseWriter, style, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: x\ndata: %s\n\n", b)
	}
	for _, word := range strings.SplitAfter(text, " ") {
		if style == "chat" {
			event(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": word}}}})
		} else {
			event(map[string]any{"type": "response.output_text.delta", "delta": word})
		}
	}
	switch {
	case c.Cut:
	case style == "chat" && text == "":
		event(map[string]any{"choices": []any{map[string]any{"finish_reason": "content_filter", "delta": map[string]any{}}}})
	case style == "chat":
		event(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "delta": map[string]any{}}}})
	default:
		if text == "" {
			event(map[string]any{"type": "response.refusal.delta", "delta": "no"})
		}
		event(map[string]any{"type": "response.completed"})
	}
}

// think answers like the stand-in koboldcpp does.
func (c *Cloud) think(format, messages any) string {
	c.thinks.SetOptions(func(o *Options) { o.CleanChecks = c.Clean })
	user := messages
	if list, _ := messages.([]any); len(list) > 0 { // the words of the last message
		m, _ := list[len(list)-1].(map[string]any)
		user = m["content"]
		if parts, _ := user.([]any); len(parts) == 1 {
			p, _ := parts[0].(map[string]any)
			user = p["text"]
		}
	}
	rec := httptest.NewRecorder()
	c.thinks.chat(rec, map[string]any{"response_format": format, "messages": []any{map[string]any{}, map[string]any{"content": user}}}, c.thinks.opt())
	var out struct {
		Choices []struct{ Message struct{ Content string } }
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Choices) == 0 {
		return ""
	}
	return out.Choices[0].Message.Content
}
