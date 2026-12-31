package fakekobold

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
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

// Cloud imitates the parts of OpenAI, Google AI Studio, Grok, Qwen, OpenRouter,
// Plugsky and NanoGPT that Genwell uses, as their documentation describes them. Each lives under its own ID.
type Cloud struct {
	mu    sync.Mutex
	Asked []Asked
	Leaks int // downloads that carried the key
	// What to do with requests for pictures and answers:
	Drop   bool          // hang up after receiving them
	Busy   int           // turn this many away with "too many requests"
	Status int           // fail with this...
	Reply  string        // ...and this
	NoList bool          // the model list cannot be reached
	Clean  bool          // checks find no problem
	Say    string        // the streamed reply; empty is a refusal
	Cut    bool          // streams end without saying so
	NoFree bool          // the free models of the day are others
	Member bool          // the account at NanoGPT has a subscription
	Cost   float64       // dollars a request at OpenRouter costs; negative = it does not say
	Hold   chan struct{} `json:"-"` // answer once this is closed
	thinks *Server
}

// many makes up text models for NanoGPT, whose list is a long one.
func many(n int) (list string) {
	for i := range n {
		list += fmt.Sprintf(`{"id":"maker/text-%d","capabilities":{"vision":false},"supported_parameters":[]},`, i+1)
	}
	return
}

func NewCloud() *Cloud { return &Cloud{thinks: New(Options{}), Say: "*nods* As you wish.", Cost: 0.25} }

// Own imitates a text server of a person's own. Kind is "ollama", "lmstudio",
// "llama.cpp", or empty for one that says nothing about itself. It lives at the
// address it is served from.
type Own struct {
	*Cloud
	Kind    string
	Key     string // if it wants one
	Plain   bool   // it does not take schemas
	Context int    // of the loaded model
	Sees    bool
	Thinks  bool // aloud, before it answers
	Models  []string
}

func (o *Own) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.Key != "" && r.Header.Get("Authorization") != "Bearer "+o.Key {
		send(w, 401, map[string]any{"error": "unauthorized"})
		return
	}
	models := o.Models
	if models == nil {
		models = []string{"gemma-own:12b", "nomic-embed-text:latest"}
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	at := o.Kind + " " + r.Method + " " + r.URL.Path
	switch {
	case r.URL.Path == "/v1/models":
		var data []any
		for _, id := range models {
			data = append(data, map[string]any{"id": id, "object": "model"})
		}
		send(w, 200, map[string]any{"object": "list", "data": data})
	case at == "ollama POST /api/show":
		can := []string{"completion", "tools"}
		if o.Sees {
			can = append(can, "vision")
		}
		if o.Thinks {
			can = append(can, "thinking")
		}
		send(w, 200, map[string]any{"capabilities": can, "model_info": map[string]any{"gemma.context_length": 131072}})
	case at == "ollama GET /api/ps":
		var data []any
		if o.Context > 0 {
			data = append(data, map[string]any{"name": models[0], "context_length": o.Context})
		}
		send(w, 200, map[string]any{"models": data})
	case at == "lmstudio GET /api/v1/models":
		var loaded []any
		if o.Context > 0 {
			loaded = append(loaded, map[string]any{"id": models[0], "config": map[string]any{"context_length": o.Context}})
		}
		send(w, 200, map[string]any{"models": []any{
			map[string]any{"type": "llm", "key": models[0], "loaded_instances": loaded, "max_context_length": 262144, "capabilities": map[string]any{"vision": o.Sees}},
			map[string]any{"type": "embedding", "key": "nomic-embed-text:latest", "loaded_instances": []any{}, "max_context_length": 2048}}})
	case at == "llama.cpp GET /props":
		send(w, 200, map[string]any{"default_generation_settings": map[string]any{"n_ctx": o.Context}, "modalities": map[string]any{"vision": o.Sees}})
	case r.URL.Path == "/v1/chat/completions":
		o.Asked = append(o.Asked, Asked{"own/v1/chat/completions", body})
		if o.Plain && body["response_format"] != nil {
			send(w, 400, map[string]any{"error": map[string]any{"message": "'response_format.type' must be 'text'"}})
			return
		}
		if o.Status != 0 {
			w.WriteHeader(o.Status)
			fmt.Fprint(w, o.Reply)
			return
		}
		thought := ""
		if o.Thinks && body["reasoning_effort"] != "none" {
			thought = "<think>Hmm, {well}. </think>\n\n"
		}
		if body["stream"] == true {
			o.stream(w, "chat", thought+o.Say)
			return
		}
		reply(w, thought+o.think(body["response_format"], body["messages"]))
	default:
		send(w, 404, map[string]any{"error": "unknown " + r.URL.Path})
	}
}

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

// Lists that anyone can read, in the form of the real ones.
var publicLists = map[string]string{
	"/openrouter/v1/models": `{"data":[
		{"id":"google/gemini-3.8-flash","pricing":{"prompt":"0.00000075","completion":"0.0000045","overrides":[{"prompt":"1"}]},"architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["max_tokens","reasoning","response_format","structured_outputs"],"reasoning":{"mandatory":true,"supported_efforts":["high","medium","low"]},"top_provider":{"max_completion_tokens":65536}},
		{"id":"google/gemini-3.8-flash:batch","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":[]},
		{"id":"~anthropic/claude-haiku-latest","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":[]},
		{"id":"qwen/qwen3-vl-8b-instruct","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["max_tokens","temperature"],"reasoning":null,"top_provider":{"max_completion_tokens":null}},
		{"id":"z-ai/glm-5.3:free","pricing":{"prompt":"0","completion":"0"},"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"supported_parameters":["max_tokens","temperature"]},
		{"id":"google/gemma-4-31b-it:free","pricing":{"prompt":"0","completion":"0","image":null},"architecture":{"input_modalities":["image","text","video"],"output_modalities":["text"]},"supported_parameters":["max_tokens","temperature","response_format"]},
		{"id":"openrouter/free","pricing":{"prompt":"0","completion":"0"},"architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["max_tokens","temperature","response_format","structured_outputs"]},
		{"id":"openrouter/auto","pricing":{"prompt":"-1","completion":"-1"},"architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":[]},
		{"id":"maker/words-only","pricing":{"prompt":"0","completion":"0","request":"0.01"},"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"supported_parameters":[]},
		{"id":"google/gemini-3-pro-image","architecture":{"input_modalities":["text","image"],"output_modalities":["image","text"]},"supported_parameters":[]}]}`,
	"/openrouter/v1/images/models": `{"data":[
		{"id":"google/gemini-nano-banana-3","supported_parameters":{"resolution":{"type":"enum","values":["1K","2K"]},"aspect_ratio":{"type":"enum","values":["auto","1:1","3:4","16:9"]},"output_format":{"type":"enum","values":["png","jpeg"]},"input_references":{"type":"range","min":0,"max":14}}},
		{"id":"krea/krea-2-large","supported_parameters":{"seed":{"type":"boolean"},"aspect_ratio":{"type":"enum","values":["1:1","16:9"]},"input_references":{"type":"range","min":0,"max":1}}},
		{"id":"maker/only-edits","supported_parameters":{"input_references":{"type":"range","min":1,"max":8}}},
		{"id":"maker/no-edits","supported_parameters":{"aspect_ratio":{"type":"enum","values":["1:1"]}}},
		{"id":"maker/line-art","supported_parameters":{"output_format":{"type":"enum","values":["svg"]},"input_references":{"type":"range","min":0,"max":1}}}]}`,
	"/openrouter/v1/audio/speech/models": `{"data":[
		{"id":"hexgrad/kokoro-82m","output_modalities":[{"type":"speech","supported_parameters":{"voice":{"type":"enum","values":["af_alloy","am_adam"]},"response_format":{"type":"enum","values":["mp3","pcm"]}}}]},
		{"id":"fish-audio/s3-pro:free","output_modalities":[{"type":"speech","supported_parameters":{"voice":{"type":"unknown"},"response_format":{"type":"enum","values":["mp3","pcm"]}}}]},
		{"id":"heygen/heygen-voice-1-turbo:free","output_modalities":[{"type":"speech","supported_parameters":{"voice":{"type":"enum","values":["nadine"]},"response_format":{"type":"enum","values":["pcm"]}}}]}]}`,
	"/openrouter/v1/audio/transcriptions/models": `{"data":[{"id":"openai/whisper-large-v3-turbo"},{"id":"openai/whisper-1"}]}`,
	"/nanogpt/v1/models": `{"object":"list","data":[
		{"id":"google/gemini-3.8-flash","capabilities":{"vision":true,"structured_output":true},"supported_parameters":["reasoning_effort","response_format"],"reasoning_efforts":["minimal","low"],"max_output_tokens":65536},
		{"id":"zai-org/glm-5.3","capabilities":{"vision":false,"structured_output":false},"supported_parameters":["temperature"],"max_output_tokens":null,"subscription":{"included":true}},` + many(30) + `
		{"id":"maker/honest-7b","category":"Uncensored","capabilities":{"vision":true},"supported_parameters":[]},
		{"id":"TEE/honest-uncensored","category":"Private/TEE","capabilities":{"vision":true},"supported_parameters":[],"subscription":{"included":true}},
		{"id":"maker/paused","available":false,"capabilities":{"vision":true},"supported_parameters":[]}]}`,
	"/nanogpt/subscription/v1/models": `{"object":"list","data":[
		{"id":"zai-org/glm-5.3","capabilities":{"vision":true},"supported_parameters":[],"subscription":{"included":true}},
		{"id":"google/gemma-only-members","capabilities":{"vision":true},"supported_parameters":[],"subscription":{"included":true}}]}`,
	"/nanogpt/paid/v1/models": `{"object":"list","data":[
		{"id":"maker/only-paid","capabilities":{"vision":true},"supported_parameters":[],"subscription":{"included":false}}]}`,
	"/nanogpt/v1/image-models": `{"object":"list","data":[
		{"id":"nano-banana-3","capabilities":{"image_generation":true,"image_to_image":true},"supported_parameters":{"resolutions":["1k","2k","4k"],"aspect_ratio":["auto","1:1","3:4","16:9"],"max_input_images":14,"seed":{"type":"integer"}}},
		{"id":"krea-v2/turbo","capabilities":{"image_generation":true,"image_to_image":true},"supported_parameters":{"resolutions":["1k","2k"],"aspect_ratio":["1:1","16:9"],"max_input_images":1}},
		{"id":"maker/words-to-picture","capabilities":{"image_generation":true,"image_to_image":false},"supported_parameters":{"resolutions":["1k"],"aspect_ratio":["1:1"]}},
		{"id":"maker/any-shape","capabilities":{"image_generation":true,"image_to_image":true},"supported_parameters":{"resolutions":["1k"],"aspect_ratio":{"min":"1:4","max":"4:1"},"seed":null,"max_input_images":10}},
		{"id":"maker/pixels","architecture":{"input_modalities":["text"]},"capabilities":{"image_generation":true,"image_to_image":false},"supported_parameters":{"resolutions":["1024x1024","1024x768","768x1024","1920x1088"],"max_prompt_characters":60}},
		{"id":"maker/stars","capabilities":{"image_generation":true,"image_to_image":true,"nsfw":true},"supported_parameters":{"resolutions":["auto","1024*1024","720*1280"],"max_input_images":1}},
		{"id":"maker/only-pictures","architecture":{"input_modalities":["image"]},"capabilities":{"image_generation":true,"image_to_image":true},"supported_parameters":{"resolutions":["auto"],"max_input_images":1}},
		{"id":"maker/seedream/edit","capabilities":{"image_generation":true,"image_to_image":true},"supported_parameters":{"resolutions":["1k"],"aspect_ratio":["1:1"],"max_input_images":10}},
		{"id":"maker/upscale","capabilities":{"image_generation":true,"image_to_image":true},"supported_parameters":{"resolutions":["scale"],"max_input_images":1}}]}`,
	"/nanogpt/v1/audio-models": `{"object":"list","data":[
		{"id":"Kokoro-82m","category":"audio_tts","supported_parameters":{"max_chars":10000,"voices":["af_alloy","am_adam"]}},
		{"id":"maker/voice-design","category":"audio_tts","supported_parameters":{"max_chars":500}},
		{"id":"Whisper-Large-V3","category":"audio_stt","supported_parameters":{}},
		{"id":"Elevenlabs-STT","category":"audio_stt","supported_parameters":{}},
		{"id":"qwen-voice-clone","category":"audio_stt","supported_parameters":{}},
		{"id":"maker/song","category":"audio_music","supported_parameters":{}}]}`,
	"/plugsky/v1/models": `{"object":"list","data":[
		{"id":"plugsky-micro","vision":false,"legacy":false,"features":["chat","streaming","json-mode"],"max_output_tokens":8192},
		{"id":"plugsky-lite","vision":true,"legacy":false,"features":["chat","streaming","json-mode","vision"],"max_output_tokens":8192},
		{"id":"plugsky-glimmer-30b","vision":true,"legacy":false,"features":["chat","vision","video"]},
		{"id":"plugsky-qwen-vl","vision":true,"legacy":true,"features":["chat","streaming"]},
		{"id":"plugsky-plus","vision":true,"legacy":false,"features":["chat","streaming","json-mode"],"max_output_tokens":8192},
		{"id":"plugsky-embed","vision":false,"legacy":false,"features":["embeddings"]}]}`,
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
	if list, ok := publicLists[r.URL.Path]; ok {
		if c.NoList {
			hangUp(w)
			return
		}
		if c.NoFree {
			list = strings.NewReplacer("glm-5.3:free", "glm-6:free", "gemma-4-31b-it:free", "gemma-5:free").Replace(list)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, list)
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
	if r.URL.Path == "/openrouter/v1/key" {
		send(w, 200, map[string]any{"data": map[string]any{"label": "sk-or-v1-abc...def", "is_free_tier": false}})
		return
	}
	var body map[string]any
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		body = map[string]any{"prompt": r.FormValue("prompt")}
		if f, h, err := r.FormFile("image"); err == nil {
			b, _ := io.ReadAll(f)
			body["image"] = "data:" + h.Header.Get("Content-Type") + ";base64," + base64.StdEncoding.EncodeToString(b)
		}
		if f, h, err := r.FormFile("file"); err == nil {
			b, _ := io.ReadAll(f)
			body = map[string]any{"model": r.FormValue("model"), "file": h.Filename, "sound": string(b[:min(4, len(b))])}
		}
	} else {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if len(body) == 0 && r.URL.Path == "/plugsky/v1/chat/completions" { // Genwell testing the key, which is free
		send(w, 400, map[string]any{"error": map[string]any{"code": "400", "type": "invalid_request_error", "message": "messages is required"}})
		return
	}
	if r.URL.Path == "/nanogpt/check-balance" {
		send(w, 200, map[string]any{"usd_balance": "12.5"})
		return
	}
	if r.URL.Path == "/nanogpt/subscription/v1/usage" {
		send(w, 200, map[string]any{"active": c.Member, "state": map[bool]string{true: "active", false: "inactive"}[c.Member]})
		return
	}
	c.Asked = append(c.Asked, Asked{strings.TrimPrefix(r.URL.Path, "/"), body})
	if hold := c.Hold; hold != nil {
		c.mu.Unlock()
		<-hold
		c.mu.Lock()
	}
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
	case "/openrouter/v1/images", "/nanogpt/v1/images":
		pw, ph := shaped(str(body, "aspect_ratio"))
		if a, b := wh(strings.Replace(str(body, "resolution"), "*", "x", 1), "x"); a > 0 && b > 0 {
			pw, ph = a, b
		}
		send(w, 200, c.priced(map[string]any{"created": 1, "data": []any{map[string]any{"b64_json": Picture(pw, ph, n, 0), "media_type": "image/png"}}}))
	case "/plugsky/v1/images/generations":
		pw, ph := wh(str(body, "size"), "x")
		if pw < 256 || ph < 256 || max(pw, ph) > 1792 {
			send(w, 400, map[string]any{"error": map[string]any{"message": "Invalid size '" + str(body, "size") + "'"}})
			return
		}
		send(w, 200, map[string]any{"data": []any{map[string]any{"b64_json": Picture(pw, ph, n, 0)}}})
	case "/plugsky/v1/images/edits":
		if str(body, "image") == "" {
			send(w, 400, map[string]any{"error": map[string]any{"message": "image is required"}})
			return
		}
		send(w, 200, map[string]any{"data": []any{map[string]any{"url": "http://" + r.Host + strings.TrimSuffix(r.RequestURI, r.URL.Path) + "/files/x.png"}}})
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
	case "/gemini/v1beta/openai/chat/completions", "/qwen/compatible-mode/v1/chat/completions", "/openrouter/v1/chat/completions", "/plugsky/v1/chat/completions", "/nanogpt/v1/chat/completions":
		if body["stream"] == true {
			c.stream(w, "chat", c.Say)
			if strings.HasPrefix(r.URL.Path, "/openrouter/") && !c.Cut && c.Cost >= 0 {
				fmt.Fprintf(w, "data: {\"choices\":[],\"usage\":{\"completion_tokens\":5,\"cost\":%g}}\n\ndata: [DONE]\n\n", c.Cost)
			}
			return
		}
		if strings.HasPrefix(r.URL.Path, "/openrouter/") {
			send(w, 200, c.priced(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": c.think(body["response_format"], body["messages"])}}}}))
			return
		}
		reply(w, c.think(body["response_format"], body["messages"]))
	case "/openrouter/v1/audio/speech", "/nanogpt/v1/audio/speech":
		if str(body, "input") == "" || str(body, "response_format") != "mp3" {
			send(w, 400, map[string]any{"error": map[string]any{"message": "input and mp3 are required"}})
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(MP3(time.Second))
	case "/openrouter/v1/audio/transcriptions", "/nanogpt/v1/audio/transcriptions":
		send(w, 200, map[string]any{"text": " The lamp is lit. "})
	default:
		send(w, 404, map[string]any{"error": map[string]any{"message": "unknown " + r.URL.Path}})
	}
}

// priced adds what a request cost.
func (c *Cloud) priced(out map[string]any) map[string]any {
	if c.Cost >= 0 {
		out["usage"] = map[string]any{"prompt_tokens": 10, "cost": c.Cost}
	}
	return out
}

// MP3 is silence, in frames of 26 milliseconds.
func MP3(d time.Duration) (b []byte) {
	for range d / (26 * time.Millisecond) {
		b = append(append(b, 0xff, 0xfb, 0x90, 0), make([]byte, 413)...)
	}
	return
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
	if f, _ := format.(map[string]any); f == nil || f["type"] == "json_object" { // the instructions say which JSON
		if list, _ := messages.([]any); len(list) > 0 {
			m, _ := list[0].(map[string]any)
			text, _ := m["content"].(string)
			var schema any
			if _, after, ok := strings.Cut(text, "matching this JSON schema:\n"); ok && json.Unmarshal([]byte(after), &schema) == nil {
				format = map[string]any{"type": "json_schema", "json_schema": map[string]any{"schema": schema}}
			}
		}
	}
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
