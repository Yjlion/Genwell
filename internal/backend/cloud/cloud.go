// Package cloud talks to services that make pictures and answer questions:
// OpenAI, Google AI Studio, Grok, Qwen, OpenRouter, Plugsky and NanoGPT, and
// text servers of a person's own that work the same way.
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

// site is how OpenRouter knows Genwell. Another address would be another app.
const site = "https://yjlion.github.io/Genwell"

// introduce tells OpenRouter which app is asking, for its public rankings. It
// is the same for everyone, and says nothing about the person.
func introduce(req *http.Request) {
	req.Header.Set("HTTP-Referer", site)
	req.Header.Set("X-OpenRouter-Title", "Genwell")
	req.Header.Set("X-OpenRouter-Categories", "image-gen,roleplay") // two at most
}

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
	Known   string   `json:"known,omitempty"`   // what people may look for instead of the name
	Regions []Region `json:"regions,omitempty"` // the first is the usual one
	Plan    bool     `json:"plan,omitempty"`    // requests count towards a plan, instead of being charged one by one
	Passes  bool     `json:"passes,omitempty"`  // it passes requests on to other companies
	Free    bool     `json:"free,omitempty"`    // some of its text models and voices cost nothing
	Speech  bool     `json:"speech,omitempty"`  // it can read aloud and take dictation
	Offer   bool     `json:"offer,omitempty"`   // it has a subscription that includes some of its text models
	Own     bool     `json:"own,omitempty"`     // a server of the person's own, which only writes and costs nothing

	base       string
	imageModel string
	chatModel  string
	freeModel  string // the same if nothing may be charged
	voiceModel string // reads aloud
	freeVoice  string
	earModel   string // writes down what is said
	// Which names in the service's list are for pictures and for questions.
	// Those without them have lists that say so (see catalog.go).
	isImage, isChat, isOther *regexp.Regexp
}

var services = []Service{
	{ID: "openai", Name: "OpenAI", base: "https://api.openai.com",
		imageModel: "gpt-image-2.6-flare", chatModel: "gpt-6.1-terra",
		isImage: regexp.MustCompile(`^gpt-image-`), isChat: regexp.MustCompile(`^gpt-([5-9]|\d\d)`),
		isOther: regexp.MustCompile(`image|audio|realtime|transcribe|tts|search|codex|chat-latest|-\d{4}-\d\d-\d\d$`)},
	{ID: "gemini", Name: "Google AI Studio", Known: "Gemini", base: "https://generativelanguage.googleapis.com",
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
	{ID: "openrouter", Name: "OpenRouter", base: "https://openrouter.ai/api", Passes: true, Free: true, Speech: true,
		imageModel: "google/gemini-nano-banana-3", chatModel: "google/gemini-3.8-flash", freeModel: "openrouter/free",
		voiceModel: "hexgrad/kokoro-82m", freeVoice: "fish-audio/s3-pro:free", earModel: "openai/whisper-large-v3-turbo"},
	{ID: "nanogpt", Name: "NanoGPT", base: "https://nano-gpt.com/api", Passes: true, Speech: true, Offer: true,
		imageModel: "nano-banana-3", chatModel: "google/gemini-3.8-flash",
		voiceModel: "Kokoro-82m", earModel: "Whisper-Large-V3"},
	{ID: "plugsky", Name: "Plugsky", base: "https://api.plugsky.com", Plan: true,
		imageModel: "plugsky-flux", chatModel: "plugsky-lite"},
	{ID: OwnID, Name: "Your own server", Known: "Ollama, LM Studio", Own: true},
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
	TalkModel  string // for chat replies, empty = ChatModel
	EyeModel   string // for anything with a picture, empty = ChatModel
	VoiceModel string
	EarModel   string // or NoEars
	Free       bool   // only text models that cost nothing
	FreeSpeech bool   // the same for reading aloud
	Included   bool   // only text models that a subscription includes
	Address    string // of a server of one's own, from ParseOwn
	Sees       bool   // its model can look at pictures, if it does not say
}

// Client is a connection to one service.
type Client struct {
	Service Service
	Base    string
	// Pause is how long to wait when a busy service does not say.
	Pause time.Duration
	// Spent is told what each request cost, or that nobody knows.
	Spent func(dollars float64, known bool)

	key    string
	image  atomic.Pointer[string]
	chat   atomic.Pointer[string]
	talk   atomic.Pointer[string]  // empty = chat
	eye    atomic.Pointer[string]  // empty = chat
	list   atomic.Pointer[catalog] // only for services that describe their models
	speech atomic.Pointer[sounds]
	mine   atomic.Pointer[model] // only for a server of one's own
	simple atomic.Bool           // it does not take everything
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
	if s.Own {
		base = c.Address
	} else if t := os.Getenv(TestEnv); t != "" && backend.IsLoopback(t) {
		base = strings.TrimRight(t, "/") + "/" + s.ID
	}
	cl := &Client{Service: s, Base: base, Pause: 5 * time.Second, key: strings.TrimSpace(c.Key), chosen: c,
		// A redirect could take the key to another address.
		http:  &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		plain: &http.Client{Timeout: 2 * time.Minute}}
	im, ch := first(c.ImageModel, s.imageModel), first(c.ChatModel, s.chatModel)
	if c.Free && !strings.HasSuffix(ch, freeMark) { // until the list is read
		ch = s.freeModel
	}
	talk, eye := c.TalkModel, c.EyeModel
	for _, m := range []*string{&talk, &eye} {
		if s.Own || (c.Free && !costsNothing(*m)) { // one's own server has one model in use
			*m = ""
		}
	}
	if s.Own {
		cl.http.Timeout = 30 * time.Minute // some computers are slow
	}
	cl.use(im, ch, talk, eye)
	return cl
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (c *Client) use(image, chat, talk, eye string) {
	c.image.Store(&image)
	c.chat.Store(&chat)
	c.talk.Store(&talk)
	c.eye.Store(&eye)
}

// ChatModel is the model that answers questions, unless there is another for
// their kind.
func (c *Client) ChatModel() string { return *c.chat.Load() }

// TalkModel is the one for chat replies, if that is another.
func (c *Client) TalkModel() string { return *c.talk.Load() }

// EyeModel is the one for anything with a picture, if that is another.
func (c *Client) EyeModel() string { return *c.eye.Load() }

// modelFor decides who answers. Whoever looks at a picture must be able to.
func (c *Client) modelFor(r backend.ChatRequest) string {
	switch {
	case r.Pictures():
		return first(c.EyeModel(), c.ChatModel())
	case r.Talk:
		return first(c.TalkModel(), c.ChatModel())
	}
	return c.ChatModel()
}

// SupportsMask: some would take one, but none promises to leave the rest alone,
// so Genwell blends areas itself.
func (c *Client) SupportsMask() bool { return false }

// keyError means the service rejected the key.
type keyError struct{ name string }

func (e keyError) Error() string        { return e.name + " did not accept the API key" }
func (e keyError) Is(target error) bool { return target == backend.ErrPassword }

func final(format string, a ...any) error { return backend.FinalError(fmt.Sprintf(format, a...)) }

// upload is a request that is not JSON.
type upload struct {
	kind string
	body []byte
}

// do sends one request. Anything that may have reached the service is never
// sent again, because each request can cost money.
func (c *Client) do(ctx context.Context, method, url string, in, out any, wait func()) error {
	var body []byte
	kind := "application/json"
	if u, ok := in.(upload); ok {
		kind, body = u.kind, u.body
	} else if in != nil {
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
		req.Header.Set("Content-Type", kind)
		if strings.HasPrefix(url, c.Base+"/v1beta/interactions") {
			req.Header.Set("x-goog-api-key", c.key)
			req.Header.Set("Api-Revision", "2026-05-20")
		} else if c.key != "" {
			req.Header.Set("Authorization", "Bearer "+c.key)
		}
		if c.Service.ID == "openrouter" {
			introduce(req)
		}
		res, err := c.http.Do(req)
		var data []byte
		if stream, ok := out.(func(io.Reader) error); ok && err == nil && res.StatusCode == http.StatusOK {
			defer res.Body.Close()
			end := &tail{Reader: res.Body}
			err := stream(end)
			c.spent(in, end.last)
			return err
		}
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(res.Body, 128<<20))
			res.Body.Close()
		}
		if err != nil {
			if sent.Load() && method != "GET" {
				c.spent(in, nil)
			}
			switch {
			case ctx.Err() != nil:
				return ctx.Err()
			case !sent.Load() || method == "GET":
				return backend.ErrOffline
			case c.Service.Own:
				return final("the connection to your own server broke before the answer came. It may have run out of memory")
			}
			return final("the connection to %s broke before the answer came. It was not tried again, because it may have been charged", name)
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			if method != "GET" {
				c.spent(in, data)
			}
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
		if try >= 3 && free(in) {
			return busyFree(name)
		}
		if try >= 3 {
			return final("%s is not taking more requests at the moment. Wait a little, or check the limits of your account", name)
		}
		if wait != nil {
			wait()
		}
		pause := c.Pause << try
		if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s >= 0 {
			pause = time.Duration(s) * time.Second
			if pause > patience && free(in) {
				return busyFree(name)
			}
			if pause > patience && c.Service.Plan {
				return final("%s says your plan has reached its limit for now. Try again later", name)
			}
			pause = min(pause, patience)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
}

// freeMark ends the names of models that cost nothing.
const freeMark = ":free"

// free reports whether a request is to a model that costs nothing.
func free(in any) bool {
	body, _ := in.(map[string]any)
	model, _ := body["model"].(string)
	return costsNothing(model)
}

func costsNothing(model string) bool {
	return strings.HasSuffix(model, freeMark) || model == "openrouter/free"
}

func busyFree(name string) error {
	return final("%s is not taking more free requests at the moment. It allows 20 a minute and 50 a day, or 1,000 a day once you have bought 10 credits. Try again later, or choose another model", name)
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
	case c.Service.Own && status >= 400 && status < 500 && status != 401 && status != 403 && status != 429:
		return turnedDown{final("%s said: %s", name, c.clean(first(msg, fmt.Sprintf("error %d", status))))}
	case c.Service.Own && status == 403:
		return keyError{name}
	case status == 401 || badKey.MatchString(all):
		return keyError{name}
	case c.Service.Plan && noCredit.MatchString(all):
		return final("%s says your plan has no credit left for now", name)
	case c.Service.Plan && (status == 402 || status == 403) && !refused.MatchString(all):
		return final("%s says your plan does not cover this. Pictures, and most of its models, need a paid plan", name)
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
	if c.key == "" && !c.Service.Own { // not kept from last time
		return backend.Caps{}, keyError{c.Service.Name}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	caps, err := c.look(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		err = backend.ErrOffline
	}
	return caps, err
}

func (c *Client) look(ctx context.Context) (backend.Caps, error) {
	switch c.Service.ID {
	case "openrouter":
		return c.openRouter(ctx)
	case "plugsky":
		return c.plugsky(ctx)
	case "nanogpt":
		return c.nanoGPT(ctx)
	case OwnID:
		return c.own(ctx)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.chatBase()+"/models", nil, &list, nil); err != nil {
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
	c.choose(&caps)
	caps.MarkAdult()
	return caps, nil
}

// choose decides on the models to use, out of those in caps.
func (c *Client) choose(caps *backend.Caps) {
	s := c.Service
	var im, ch string
	im, caps.Models = pick(caps.Models, c.chosen.ImageModel, s.imageModel, caps.Adult...)
	chosen, usual := c.chosen.ChatModel, s.chatModel
	if c.chosen.Free {
		usual = s.freeModel
		if !slices.Contains(caps.TextModels, chosen) { // free models come and go
			chosen = "" // and never one that costs money instead
		}
	}
	if c.chosen.Included && !slices.Contains(caps.TextModels, chosen) {
		chosen = ""
	}
	// One that is gone, or no longer allowed, leaves its work to the text model.
	known := func(m string) string {
		if len(caps.TextModels) > 0 && !slices.Contains(caps.TextModels, m) {
			return ""
		}
		return m
	}
	talk, eye := known(c.chosen.TalkModel), known(c.chosen.EyeModel)
	if slices.Contains(caps.Blind, eye) {
		eye = ""
	}
	ch, caps.TextModels = pick(caps.TextModels, chosen, usual, caps.Adult...)
	c.use(im, ch, talk, eye)
	caps.ImageModel, caps.TextModel, caps.TalkModel, caps.EyeModel = im, ch, talk, eye
}

// pick decides on a model. A usual one that has been retired makes way for the
// one with the most similar name; some services do not list every model, so an empty list says
// nothing. Those in avoid, and other uncensored ones, only make way for it if
// there is nothing else.
func pick(list []string, chosen, usual string, avoid ...string) (string, []string) {
	slices.Sort(list)
	list = slices.Compact(list)
	want := first(chosen, usual)
	if slices.Contains(list, want) {
		return want, list
	}
	if chosen == "" && len(list) > 0 {
		best, score := list[0], -1
		for _, m := range list { // the last of equals, because names end in version numbers
			if n := alike(m, usual); n >= score && !slices.Contains(avoid, m) && !backend.AdultName(m) {
				best, score = m, n
			}
		}
		return best, list
	}
	return want, append([]string{want}, list...)
}

// alike is how many letters two names begin with in common.
func alike(a, b string) (n int) {
	for n < min(len(a), len(b)) && a[n] == b[n] {
		n++
	}
	return
}

// roomToThink is added because models think before they answer, and that counts
// as output.
const roomToThink = 4000

func (c *Client) Chat(ctx context.Context, r backend.ChatRequest) (string, error) {
	// Not every service enforces the schema, least of all with a picture.
	if len(r.Schema) > 0 {
		r.System += "\nReply with one JSON object only, matching this JSON schema:\n" + string(r.Schema)
	}
	if err := c.covered(ctx); err != nil {
		return "", err
	}
	r.MaxTokens += c.room()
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
	err := c.do(ctx, "POST", c.chatBase()+"/chat/completions", body, &out, nil)
	if c.plainer(err, body) {
		err = c.do(ctx, "POST", c.chatBase()+"/chat/completions", c.chatBody(r), &out, nil)
	}
	if err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return c.answer("", false)
	}
	if c.Service.Own {
		out.Choices[0].Message.Content = withoutThoughts(out.Choices[0].Message.Content)
	}
	return c.answer(out.Choices[0].Message.Content, refused.MatchString(out.Choices[0].Finish))
}

// covered makes sure that the models of a subscription are known before one is
// asked, because any other would be charged.
func (c *Client) covered(ctx context.Context) error {
	if !c.chosen.Included || c.list.Load() != nil {
		return nil
	}
	_, err := c.Probe(ctx)
	return err
}

// responds reports whether the service has the newer interface that OpenAI and
// Grok share.
func (c *Client) responds() bool { return c.Service.ID == "openai" || c.Service.ID == "grok" }

func (c *Client) chatBody(r backend.ChatRequest) map[string]any {
	r.Stop = nil // not every model accepts it
	body := kobold.ChatBody(r)
	model := c.modelFor(r)
	body["model"] = model
	switch c.Service.ID {
	case "gemini":
		body["reasoning_effort"] = "low"
		delete(body, "temperature") // it is meant to be left alone
	case "qwen":
		body["enable_thinking"] = false
	case OwnID:
		if c.about().thinks {
			body["reasoning_effort"] = "none"
		}
		if c.simple.Load() {
			delete(body, "response_format")
			delete(body, "reasoning_effort")
		}
	default:
		w := c.writer(model)
		if w.low {
			body["reasoning"] = map[string]any{"effort": "low"}
		}
		if !w.temperature {
			delete(body, "temperature")
		} else if r.Temperature > 1 { // some of the models they pass it on to refuse more
			body["temperature"] = 1
		}
		if w.most > 0 {
			body["max_tokens"] = min(r.MaxTokens, w.most)
		}
		if len(r.Schema) > 0 && !w.schema { // the instructions contain it too
			delete(body, "response_format")
			if w.json {
				body["response_format"] = map[string]any{"type": "json_object"}
			}
		}
	}
	return body
}

func (c *Client) respondBody(r backend.ChatRequest) map[string]any {
	see := func(text string, images [][]byte) []any {
		parts := []any{map[string]any{"type": "input_text", "text": text}}
		for _, b := range images {
			parts = append(parts, map[string]any{"type": "input_image", "image_url": dataURL(b)})
		}
		return parts
	}
	var input []any
	for _, t := range r.Turns {
		var said any = t.Text
		if len(t.Images) > 0 {
			said = see(t.Text, t.Images)
		}
		input = append(input, map[string]any{"role": kobold.Role(t), "content": said})
	}
	body := map[string]any{"model": c.modelFor(r), "instructions": r.System, "store": false,
		"input":     append(input, map[string]any{"role": "user", "content": see(r.User, r.Images)}),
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
