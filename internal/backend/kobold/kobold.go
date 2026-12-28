// Package kobold talks to a koboldcpp server.
package kobold

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/backend"
)

type Client struct {
	Base     string // no trailing slash
	Password string
	http     *http.Client
	// PollEvery is how often progress is fetched.
	PollEvery time.Duration
}

func New(base, password string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Password: password, PollEvery: 700 * time.Millisecond,
		http: &http.Client{Transport: &http.Transport{
			Proxy:               proxyFor,
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     30 * time.Second,
		}}}
}

// Home-network addresses never go through a proxy.
func proxyFor(r *http.Request) (*url.URL, error) {
	if backend.IsLocalName(r.URL.Hostname()) {
		return nil, nil
	}
	return http.ProxyFromEnvironment(r)
}

func (c *Client) SupportsMask() bool { return true }

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string {
	if e.msg != "" {
		return "koboldcpp said: " + e.msg
	}
	return fmt.Sprintf("koboldcpp answered with error %d", e.code)
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Password != "" {
		req.Header.Set("Authorization", "Bearer "+c.Password)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w (%s)", backend.ErrOffline, shortNetError(err))
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w (connection lost)", backend.ErrOffline)
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return backend.ErrPassword
	}
	if res.StatusCode == 502 || res.StatusCode == 504 { // tunnel up, koboldcpp down
		return backend.ErrOffline
	}
	if res.StatusCode >= 400 {
		return &statusError{res.StatusCode, detail(data)}
	}
	if out == nil {
		return nil
	}
	if raw, ok := out.(*[]byte); ok {
		*raw = data
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("koboldcpp sent a reply Genwell could not read")
	}
	return nil
}

func shortNetError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return err.Error()
}

func detail(data []byte) string {
	var d struct {
		Detail struct {
			Msg string `json:"msg"`
		} `json:"detail"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &d)
	if d.Detail.Msg != "" {
		return d.Detail.Msg
	}
	return d.Error.Message
}

func (c *Client) Probe(ctx context.Context) (backend.Caps, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var v struct {
		Result    string `json:"result"`
		Version   string `json:"version"`
		Protected bool   `json:"protected"`
		LLM       *bool  `json:"llm"`
		Txt2img   bool   `json:"txt2img"`
		Vision    bool   `json:"vision"`
		Admin     int    `json:"admin"`

		Audio      bool `json:"audio"`
		Transcribe bool `json:"transcribe"`
		TTS        bool `json:"tts"`
		WebSearch  bool `json:"websearch"`
	}
	if err := c.do(ctx, "GET", "/api/extra/version", nil, &v); err != nil {
		var se *statusError
		if errors.Is(err, backend.ErrOffline) || errors.Is(err, backend.ErrPassword) {
			return backend.Caps{}, err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return backend.Caps{}, backend.ErrOffline
		}
		if errors.As(err, &se) || err != nil {
			return backend.Caps{}, backend.ErrNotKobold
		}
	}
	if v.Result != "KoboldCpp" {
		return backend.Caps{}, backend.ErrNotKobold
	}
	if v.Protected {
		// The progress endpoint is a cheap way to test the password.
		if err := c.do(ctx, "GET", "/sdapi/v1/progress?genkey=check", nil, nil); errors.Is(err, backend.ErrPassword) {
			return backend.Caps{}, err
		}
	}
	caps := backend.Caps{Kind: "kobold", Version: v.Version, Image: v.Txt2img, Text: v.LLM == nil || *v.LLM, Vision: v.Vision, Admin: v.Admin, Hear: v.Audio, Speak: v.TTS, Search: v.WebSearch}

	if caps.Text {
		var ms struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		// Without its name, a model would seem to have changed.
		if err := c.do(ctx, "GET", "/v1/models", nil, &ms); errors.Is(err, backend.ErrOffline) {
			return backend.Caps{}, err
		} else if err == nil && len(ms.Data) > 0 {
			caps.TextModel = strings.TrimPrefix(ms.Data[0].ID, "koboldcpp/")
			if strings.HasSuffix(caps.TextModel, "inactive") {
				caps.Text, caps.TextModel = false, ""
			}
		}
	}
	if caps.Text {
		var n struct {
			Value int `json:"value"`
		}
		if c.do(ctx, "GET", "/api/extra/true_max_context_length", nil, &n) == nil {
			caps.Context = n.Value
		}
	}
	caps.Vision, caps.Hear = caps.Vision && caps.Text, caps.Hear && caps.Text
	caps.Transcribe = v.Transcribe || caps.Hear // a model that hears can write it down, too
	if caps.Image {
		var sd []struct {
			Name     string `json:"model_name"`
			Filename string `json:"filename"`
		}
		if err := c.do(ctx, "GET", "/sdapi/v1/sd-models", nil, &sd); errors.Is(err, backend.ErrOffline) {
			return backend.Caps{}, err
		} else if err == nil && len(sd) > 0 {
			caps.ImageModel, caps.ModelPath = sd[0].Name, sd[0].Filename
		}
		_ = c.do(ctx, "GET", "/sdapi/v1/samplers", nil, &caps.Samplers)
		var sch []struct {
			Name string `json:"name"`
		}
		_ = c.do(ctx, "GET", "/sdapi/v1/schedulers", nil, &sch)
		for _, s := range sch {
			caps.Schedulers = append(caps.Schedulers, s.Name)
		}
		var ups []struct {
			Name string `json:"name"`
		}
		caps.Upscaler = c.do(ctx, "GET", "/sdapi/v1/upscalers", nil, &ups) == nil && len(ups) > 0
		var loras []struct {
			Name string `json:"name"`
		}
		_ = c.do(ctx, "GET", "/sdapi/v1/loras", nil, &loras) // older versions have none
		for _, l := range loras {
			if l.Name != "" && !strings.ContainsAny(l.Name, ":>") { // would break the tag
				caps.Loras = append(caps.Loras, l.Name)
			}
		}
	}
	return caps, nil
}

// ErrAdminPassword means the admin password is missing or wrong.
var ErrAdminPassword = errors.New("admin-password")

func (c *Client) admin(password string) *Client {
	a := *c
	a.Password = password
	return &a
}

// Configs lists the saved setups that koboldcpp can switch to.
func (c *Client) Configs(ctx context.Context, password string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var all []string
	if err := c.admin(password).do(ctx, "GET", "/api/admin/list_options", nil, &all); err != nil {
		return nil, err
	}
	// It always offers a few entries of its own, unless the password is wrong.
	if len(all) == 0 {
		return nil, ErrAdminPassword
	}
	out := []string{}
	for _, f := range all {
		// A bare .gguf would leave koboldcpp without an image model.
		if l := strings.ToLower(f); strings.HasSuffix(l, ".kcpps") || strings.HasSuffix(l, ".kcppt") || f == InitialModel {
			out = append(out, f)
		}
	}
	return out, nil
}

// InitialModel is koboldcpp's name for what it was started with.
const InitialModel = "initial_model"

// LoadConfig makes koboldcpp restart with another setup. It returns before
// that has happened.
func (c *Client) LoadConfig(ctx context.Context, password, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var r struct {
		Success bool `json:"success"`
	}
	if err := c.admin(password).do(ctx, "POST", "/api/admin/reload_config", map[string]any{"filename": name}, &r); err != nil {
		return err
	}
	if !r.Success {
		return errors.New("koboldcpp refused to load this setup")
	}
	return nil
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func (c *Client) Generate(ctx context.Context, r backend.ImageRequest, progress func(backend.Progress)) ([]byte, error) {
	keyBytes := make([]byte, 8)
	_, _ = rand.Read(keyBytes)
	key := "GW" + hex.EncodeToString(keyBytes)

	body := map[string]any{
		"prompt": r.Prompt, "negative_prompt": r.Negative,
		"width": r.Width, "height": r.Height, "steps": r.Steps, "cfg_scale": r.CFG,
		"seed": r.Seed, "genkey": key,
		// Finish the picture even if a tunnel drops, so it can be collected
		// afterwards. Cancelling goes through /interrupt instead.
		"kcpp_extra_args": map[string]any{"keep_image_gen_on_disconnect": 1},
	}
	if r.Sampler != "" {
		body["sampler_name"] = r.Sampler
	}
	if r.Scheduler != "" {
		body["scheduler"] = r.Scheduler
	}
	if r.Guidance > 0 {
		body["distilled_guidance"] = r.Guidance
	}
	if r.ClipSkip > 0 {
		body["clip_skip"] = r.ClipSkip
	}
	path := "/sdapi/v1/txt2img"
	if len(r.Init) > 0 {
		path = "/sdapi/v1/img2img"
		body["init_images"] = []string{b64(r.Init)}
		body["denoising_strength"] = r.Denoise
		if len(r.Mask) > 0 {
			body["mask"] = b64(r.Mask)
		}
	}
	if len(r.Refs) > 0 {
		refs := make([]string, len(r.Refs))
		for i, b := range r.Refs {
			refs[i] = b64(b)
		}
		body["extra_images"] = refs
	}

	type reply struct {
		img []byte
		err error
	}
	// The request outlives ctx briefly, so that a cancel can be delivered.
	post, stopPost := context.WithCancel(context.WithoutCancel(ctx))
	defer stopPost()
	done := make(chan reply, 1)
	go func() {
		img, err := c.post(post, path, body, key)
		if errors.Is(err, errNoPicture) && ctx.Err() == nil { // a cancel looks the same
			prompt, lost := plain(r.Prompt)
			negative, _ := plain(r.Negative)
			switch {
			case lost != "":
				err = fmt.Errorf("koboldcpp could not make this picture, probably because the image model cannot read these letters: %s. Write the prompt in English, or press Improve my prompt", lost)
			case prompt != r.Prompt || negative != r.Negative:
				body["prompt"], body["negative_prompt"] = prompt, negative
				img, err = c.post(post, path, body, key)
			}
		}
		done <- reply{img, err}
	}()

	tick := time.NewTicker(c.PollEvery)
	defer tick.Stop()
	for {
		select {
		case rep := <-done:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return rep.img, rep.err
		case <-ctx.Done():
			c.interrupt(key, done2(done))
			return nil, ctx.Err()
		case <-tick.C:
			if p, ok := c.progress(ctx, key); ok && progress != nil {
				progress(p)
			}
		}
	}
}

func done2[T any](c chan T) <-chan struct{} {
	out := make(chan struct{})
	go func() { <-c; close(out) }()
	return out
}

// interrupt keeps asking until the request ends: koboldcpp ignores the call
// if it has not started on our picture yet.
func (c *Client) interrupt(key string, finished <-chan struct{}) {
	deadline := time.After(15 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = c.do(ctx, "POST", "/sdapi/v1/interrupt", map[string]any{"genkey": key}, nil)
		cancel()
		select {
		case <-finished:
			return
		case <-deadline:
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Upscale enlarges a picture with koboldcpp's upscaler. It cannot be
// interrupted, and reports no progress.
func (c *Client) Upscale(ctx context.Context, picture []byte, times int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	for try := 0; ; try++ {
		var out struct {
			Image string `json:"image"`
		}
		err := c.do(ctx, "POST", "/sdapi/v1/upscale", map[string]any{"image": b64(picture), "upscaling_resize": times}, &out)
		var se *statusError
		if errors.As(err, &se) && se.code == 503 && try < 60 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		return genReply{Images: []string{out.Image}}.decode()
	}
}

type genReply struct {
	Images []string `json:"images"`
	Detail struct {
		Msg string `json:"msg"`
	} `json:"detail"`
}

var errNoPicture = errors.New("koboldcpp could not make this picture. Its own window usually says why. Running out of video memory is the most common reason")

func (g genReply) decode() ([]byte, error) {
	if len(g.Images) == 0 || g.Images[0] == "" {
		if g.Detail.Msg != "" && g.Detail.Msg != "Image generation failed." {
			return nil, errors.New("koboldcpp said: " + g.Detail.Msg)
		}
		return nil, errNoPicture
	}
	s := g.Images[0]
	if i := strings.Index(s, "base64,"); i >= 0 {
		s = s[i+7:]
	}
	return base64.StdEncoding.DecodeString(s)
}

func (c *Client) post(ctx context.Context, path string, body any, key string) ([]byte, error) {
	for try := 0; ; try++ {
		var g genReply
		err := c.do(ctx, "POST", path, body, &g)
		var se *statusError
		switch {
		case err == nil:
			return g.decode()
		case errors.As(err, &se) && se.code == 503 && try < 60: // busy with someone else
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		case errors.Is(err, backend.ErrOffline):
			return c.recover(ctx, key, err)
		default:
			return nil, err
		}
	}
}

// recover collects a picture koboldcpp finished after the connection dropped.
func (c *Client) recover(ctx context.Context, key string, cause error) ([]byte, error) {
	misses := 0
	for {
		var st struct {
			Status string `json:"status"`
		}
		err := c.do(ctx, "GET", "/sdapi/v1/recovery-status?genkey="+key, nil, &st)
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err == nil && st.Status == "complete":
			var g genReply
			if err := c.do(ctx, "GET", "/sdapi/v1/get_last.json?genkey="+key, nil, &g); err != nil {
				return nil, err
			}
			return g.decode()
		case err == nil && st.Status == "running":
			misses = 0
		default:
			if misses++; misses >= 3 {
				return nil, cause
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (c *Client) progress(ctx context.Context, key string) (backend.Progress, bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var p struct {
		Progress float64 `json:"progress"`
		ETA      float64 `json:"eta_relative"`
		State    struct {
			Count int `json:"job_count"`
			Step  int `json:"sampling_step"`
			Steps int `json:"sampling_steps"`
		} `json:"state"`
		Image string `json:"current_image"`
	}
	if c.do(ctx, "GET", "/sdapi/v1/progress?genkey="+key, nil, &p) != nil || p.State.Count == 0 {
		return backend.Progress{}, false
	}
	return backend.Progress{Fraction: p.Progress, ETA: p.ETA, Step: p.State.Step, Steps: p.State.Steps, Preview: backend.DataURL(p.Image)}, true
}

func (c *Client) Chat(ctx context.Context, r backend.ChatRequest) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	body := ChatBody(r)
	// Skip visible "thinking": the reply is held to a JSON shape anyway.
	body["chat_template_kwargs"] = map[string]any{"enable_thinking": false}
	for try := 0; ; try++ {
		var out ChatReply
		err := c.do(ctx, "POST", "/v1/chat/completions", body, &out)
		var se *statusError
		if errors.As(err, &se) && se.code == 503 && try < 60 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(2 * time.Second):
				continue
			}
		}
		if err != nil {
			return "", err
		}
		return out.Text()
	}
}

// ChatBody builds an OpenAI-style request, which AI Horde understands too.
func ChatBody(r backend.ChatRequest) map[string]any {
	messages := []any{map[string]any{"role": "system", "content": r.System}}
	for _, t := range r.Turns {
		messages = append(messages, map[string]any{"role": Role(t), "content": content(t.Text, t.Images, t.Sounds)})
	}
	body := map[string]any{
		"messages":   append(messages, map[string]any{"role": "user", "content": content(r.User, r.Images, r.Sounds)}),
		"max_tokens": r.MaxTokens, "temperature": r.Temperature, "stream": false,
	}
	if len(r.Stop) > 0 {
		body["stop"] = r.Stop
	}
	if len(r.Schema) > 0 {
		body["response_format"] = map[string]any{"type": "json_schema",
			"json_schema": map[string]any{"name": "reply", "schema": r.Schema}}
	}
	return body
}

// content is plain text, unless there is something to see or hear.
func content(text string, images, sounds [][]byte) any {
	if len(images)+len(sounds) == 0 {
		return text
	}
	parts := []any{map[string]any{"type": "text", "text": text}}
	for _, b := range images {
		parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": backend.DataURL(b64(b))}})
	}
	for _, b := range sounds {
		parts = append(parts, map[string]any{"type": "input_audio", "input_audio": map[string]any{"data": b64(b), "format": "wav"}})
	}
	return parts
}

// Role is what OpenAI-style services call the speaker.
func Role(t backend.Turn) string {
	if t.Model {
		return "assistant"
	}
	return "user"
}

type ChatReply struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func (r ChatReply) Text() (string, error) {
	if len(r.Choices) == 0 || strings.TrimSpace(r.Choices[0].Message.Content) == "" {
		return "", errors.New("the text model gave an empty reply")
	}
	return r.Choices[0].Message.Content, nil
}
