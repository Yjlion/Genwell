// Package cloud talks to paid services that make pictures and answer questions:
// OpenAI, Gemini, Grok and Qwen.
package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/kobold"
)

// Region is one of several separate addresses a service has.
type Region struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	base string
}

// Service is a company's service, with the models used unless told otherwise.
type Service struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Regions []Region `json:"regions,omitempty"` // the first is the usual one

	base       string
	imageModel string
	chatModel  string
	// Which names in the service's list are for pictures and for questions.
	isImage, isChat, isOther *regexp.Regexp
}

var services = []Service{
	{ID: "openai", Name: "OpenAI", base: "https://api.openai.com",
		imageModel: "gpt-image-2.6-flare", chatModel: "gpt-6.1-terra",
		isImage: regexp.MustCompile(`^gpt-image-`), isChat: regexp.MustCompile(`^gpt-([5-9]|\d\d)`),
		isOther: regexp.MustCompile(`image|audio|realtime|transcribe|tts|search|codex|chat-latest|-\d{4}-\d\d-\d\d$`)},
	{ID: "gemini", Name: "Gemini", base: "https://generativelanguage.googleapis.com",
		imageModel: "gemini-nano-banana-3", chatModel: "gemini-3.8-flash",
		isImage: regexp.MustCompile(`^gemini-.*(image|banana)`), isChat: regexp.MustCompile(`^gemini-`),
		isOther: regexp.MustCompile(`image|banana|audio|live|tts|embedding|robotics|computer|research|omni`)},
	{ID: "grok", Name: "Grok", base: "https://api.x.ai",
		imageModel: "grok-imagine-image-2.0", chatModel: "grok-4.7",
		isImage: regexp.MustCompile(`^grok-imagine-image`), isChat: regexp.MustCompile(`^grok-`),
		isOther: regexp.MustCompile(`imagine|image|video|voice|audio|code|build|non-reasoning|multi-agent`)},
	{ID: "qwen", Name: "Qwen", imageModel: "qwen-image-3.0", chatModel: "qwen3.8-flash",
		Regions: []Region{
			{"intl", "International (Singapore)", "https://dashscope-intl.aliyuncs.com"},
			{"us", "United States", "https://dashscope-us.aliyuncs.com"},
			{"cn", "China", "https://dashscope.aliyuncs.com"}},
		isImage: regexp.MustCompile(`^qwen-image`), isChat: regexp.MustCompile(`^qwen`),
		isOther: regexp.MustCompile(`image|audio|asr|tts|omni|embedding|rerank|coder|-mt|ocr|realtime|translate|math|-\d{4}-\d\d-\d\d$`)},
}

// All lists the services in the order they are shown.
func All() []Service { return services }

// Find returns a service by its ID.
func Find(id string) (Service, bool) {
	i := slices.IndexFunc(services, func(s Service) bool { return s.ID == id })
	if i < 0 {
		return Service{}, false
	}
	return services[i], true
}

// Config is what a person chose for a service. Empty models mean the usual ones.
type Config struct {
	Key        string
	Region     string
	ImageModel string
	ChatModel  string
}

// Client is a connection to one service.
type Client struct {
	Service Service
	Base    string
	// Pause is how long to wait when a busy service does not say.
	Pause time.Duration

	key    string
	image  atomic.Pointer[string]
	chat   atomic.Pointer[string]
	chosen Config
	http   *http.Client
	plain  *http.Client // for downloads, which never get the key
}

// TestEnv names a variable that sends everything to a stand-in on this PC. Any
// other address is ignored, so it cannot lead a key astray.
const TestEnv = "GENWELL_TEST_CLOUD"

func New(s Service, c Config) *Client {
	base := s.base
	for i, r := range s.Regions {
		if i == 0 || r.ID == c.Region {
			base = r.base
		}
	}
	if t := os.Getenv(TestEnv); t != "" && backend.IsLoopback(t) {
		base = strings.TrimRight(t, "/") + "/" + s.ID
	}
	cl := &Client{Service: s, Base: base, Pause: 5 * time.Second, key: strings.TrimSpace(c.Key), chosen: c,
		// A redirect could take the key to another address.
		http:  &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		plain: &http.Client{Timeout: 2 * time.Minute}}
	im, ch := first(c.ImageModel, s.imageModel), first(c.ChatModel, s.chatModel)
	cl.image.Store(&im)
	cl.chat.Store(&ch)
	return cl
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ChatModel is the model that answers questions.
func (c *Client) ChatModel() string { return *c.chat.Load() }

// SupportsMask: some would take one, but none promises to leave the rest alone,
// so Genwell blends areas itself.
func (c *Client) SupportsMask() bool { return false }

// keyError means the service rejected the key.
type keyError struct{ name string }

func (e keyError) Error() string        { return e.name + " did not accept the API key" }
func (e keyError) Is(target error) bool { return target == backend.ErrPassword }

func final(format string, a ...any) error { return backend.FinalError(fmt.Sprintf(format, a...)) }

// do sends one request. Anything that may have reached the service is never
// sent again, because each request can cost money.
func (c *Client) do(ctx context.Context, method, url string, in, out any, wait func()) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	name := c.Service.Name
	for try := 0; ; try++ {
		var sent atomic.Bool
		req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			GotConn: func(httptrace.GotConnInfo) { sent.Store(true) },
		}), method, url, bytes.NewReader(body))
		if err != nil {
			return final("the address of %s is not valid", name)
		}
		req.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(url, c.Base+"/v1beta/interactions") {
			req.Header.Set("x-goog-api-key", c.key)
			req.Header.Set("Api-Revision", "2026-05-20")
		} else {
			req.Header.Set("Authorization", "Bearer "+c.key)
		}
		res, err := c.http.Do(req)
		var data []byte
		if stream, ok := out.(func(io.Reader) error); ok && err == nil && res.StatusCode == http.StatusOK {
			defer res.Body.Close()
			return stream(res.Body)
		}
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(res.Body, 128<<20))
			res.Body.Close()
		}
		if err != nil {
			switch {
			case ctx.Err() != nil:
				return ctx.Err()
			case !sent.Load() || method == "GET":
				return backend.ErrOffline
			}
			return final("the connection to %s broke before the answer came. It was not tried again, because it may have been charged", name)
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			if json.Unmarshal(data, out) != nil {
				return final("%s sent an answer Genwell could not read", name)
			}
			return nil
		}
		err = c.problem(res.StatusCode, data)
		// "Too many requests" is turned away before any work is done.
		if err != errBusy {
			return err
		}
		if try >= 3 {
			return final("%s is not taking more requests at the moment. Wait a little, or check the limits of your account", name)
		}
		if wait != nil {
			wait()
		}
		pause := c.Pause << try
		if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s >= 0 {
			pause = min(time.Duration(s)*time.Second, time.Minute)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
}

var errBusy = errors.New("busy")

var (
	badKey   = regexp.MustCompile(`(?i)invalid_?api_?key|api_key_invalid|incorrect api key|api key not valid|invalid api.?key`)
	noCredit = regexp.MustCompile(`(?i)insufficient_quota|insufficient.?(credit|balance|funds)|arrearage|billing_hard_limit|used all available credits|spending limit|out of credits`)
	refused  = regexp.MustCompile(`(?i)moderation|content_policy|datainspectionfailed|data_inspection_failed|safety|prohibited_content|content_filter`)
)

// problem turns an error reply into something a person can act on.
func (c *Client) problem(status int, data []byte) error {
	name := c.Service.Name
	code, msg := explain(data)
	all := code + " " + msg
	switch {
	case status == 401 || badKey.MatchString(all):
		return keyError{name}
	case status == 402 || noCredit.MatchString(all):
		return final("%s says your account has no credit left. API use is paid for separately from a subscription", name)
	case status == 429:
		return errBusy
	case status < 500 && refused.MatchString(all):
		return final("%s refused this for safety reasons. Try other words or another picture", name)
	case status >= 300 && status < 400:
		return final("%s answered from an unexpected address, so your key was not sent there", name)
	}
	if msg == "" {
		msg = fmt.Sprintf("error %d", status)
	}
	return final("%s said: %s", name, c.clean(msg))
}

// clean shortens a message and makes sure it does not repeat the key.
func (c *Client) clean(msg string) string {
	if c.key != "" {
		msg = strings.ReplaceAll(msg, c.key, "(your key)")
	}
	if r := []rune(strings.TrimSpace(msg)); len(r) > 300 {
		return string(r[:299]) + "…"
	}
	return strings.TrimSpace(msg)
}

// explain finds the code and message in the various shapes errors come in.
func explain(data []byte) (code, msg string) {
	var v any
	_ = json.Unmarshal(data, &v)
	if l, ok := v.([]any); ok && len(l) > 0 {
		v = l[0]
	}
	m, _ := v.(map[string]any)
	switch e := m["error"].(type) {
	case map[string]any:
		m = e
	case string:
		msg = e
	}
	for _, k := range []string{"code", "status", "type"} {
		if s, ok := m[k].(string); ok {
			code += s + " "
		}
	}
	if s, ok := m["message"].(string); ok {
		msg = s
	}
	return strings.TrimSpace(code), msg
}

func (c *Client) chatBase() string {
	switch c.Service.ID {
	case "gemini":
		return c.Base + "/v1beta/openai"
	case "qwen":
		return c.Base + "/compatible-mode/v1"
	}
	return c.Base + "/v1"
}

// Probe reads the list of models, which is free and also tests the key.
func (c *Client) Probe(ctx context.Context) (backend.Caps, error) {
	if c.key == "" { // not kept from last time
		return backend.Caps{}, keyError{c.Service.Name}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.chatBase()+"/models", nil, &list, nil); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = backend.ErrOffline
		}
		return backend.Caps{}, err
	}
	// They could take in far more, but every word sent is charged each time.
	caps := backend.Caps{Kind: "cloud", Image: true, Text: true, Vision: true, Context: 32768}
	s := c.Service
	for _, m := range list.Data {
		id := strings.TrimPrefix(m.ID, "models/")
		switch {
		case s.isImage.MatchString(id):
			caps.Models = append(caps.Models, id)
		case s.isChat.MatchString(id) && !s.isOther.MatchString(id):
			caps.TextModels = append(caps.TextModels, id)
		}
	}
	var im, ch string
	im, caps.Models = pick(caps.Models, c.chosen.ImageModel, s.imageModel)
	ch, caps.TextModels = pick(caps.TextModels, c.chosen.ChatModel, s.chatModel)
	c.image.Store(&im)
	c.chat.Store(&ch)
	caps.ImageModel, caps.TextModel = im, ch
	return caps, nil
}

// pick decides on a model. A usual one that has been retired makes way for one
// that exists; some services do not list every model, so an empty list says
// nothing.
func pick(list []string, chosen, usual string) (string, []string) {
	slices.Sort(list)
	list = slices.Compact(list)
	want := first(chosen, usual)
	if slices.Contains(list, want) {
		return want, list
	}
	if chosen == "" && len(list) > 0 {
		return list[len(list)-1], list // names end in version numbers
	}
	return want, append([]string{want}, list...)
}

// roomToThink is added because models think before they answer, and that counts
// as output.
const roomToThink = 4000

func (c *Client) Chat(ctx context.Context, r backend.ChatRequest) (string, error) {
	// Not every service enforces the schema, least of all with a picture.
	if len(r.Schema) > 0 {
		r.System += "\nReply with one JSON object only, matching this JSON schema:\n" + string(r.Schema)
	}
	r.MaxTokens += roomToThink
	if c.responds() {
		return c.respond(ctx, r)
	}
	body := c.chatBody(r)
	var out struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := c.do(ctx, "POST", c.chatBase()+"/chat/completions", body, &out, nil); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return c.answer("", false)
	}
	return c.answer(out.Choices[0].Message.Content, refused.MatchString(out.Choices[0].Finish))
}

// responds reports whether the service has the newer interface that OpenAI and
// Grok share.
func (c *Client) responds() bool { return c.Service.ID == "openai" || c.Service.ID == "grok" }

func (c *Client) chatBody(r backend.ChatRequest) map[string]any {
	r.Stop = nil // not every model accepts it
	body := kobold.ChatBody(r)
	body["model"] = c.ChatModel()
	if c.Service.ID == "gemini" {
		body["reasoning_effort"] = "low"
		delete(body, "temperature") // it is meant to be left alone
	} else {
		body["enable_thinking"] = false
	}
	return body
}

func (c *Client) respondBody(r backend.ChatRequest) map[string]any {
	content := []any{map[string]any{"type": "input_text", "text": r.User}}
	if len(r.Image) > 0 {
		content = append(content, map[string]any{"type": "input_image", "image_url": dataURL(r.Image)})
	}
	var input []any
	for _, t := range r.Turns {
		input = append(input, map[string]any{"role": kobold.Role(t), "content": t.Text})
	}
	body := map[string]any{"model": c.ChatModel(), "instructions": r.System, "store": false,
		"input":     append(input, map[string]any{"role": "user", "content": content}),
		"reasoning": map[string]any{"effort": "low"}, "max_output_tokens": r.MaxTokens}
	if len(r.Schema) > 0 {
		body["text"] = map[string]any{"format": map[string]any{"type": "json_schema", "name": "reply", "schema": r.Schema, "strict": false}}
	}
	return body
}

func (c *Client) respond(ctx context.Context, r backend.ChatRequest) (string, error) {
	body := c.respondBody(r)
	var out struct {
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := c.do(ctx, "POST", c.Base+"/v1/responses", body, &out, nil); err != nil {
		return "", err
	}
	text, no := "", false
	for _, o := range out.Output {
		for _, p := range o.Content {
			no = no || p.Type == "refusal"
			if o.Type == "message" && p.Type == "output_text" {
				text += p.Text
			}
		}
	}
	return c.answer(text, no)
}

func (c *Client) answer(text string, refusal bool) (string, error) {
	if refusal {
		return "", final("%s refused this for safety reasons. Try other words or another picture", c.Service.Name)
	}
	if strings.TrimSpace(text) == "" {
		return "", final("%s gave an empty answer", c.Service.Name)
	}
	return text, nil
}
