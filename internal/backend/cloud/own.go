package cloud

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
)

// OwnID is the service that is a server of the person's own, such as Ollama or
// LM Studio. It speaks OpenAI's older interface, and costs nothing.
const OwnID = "own"

const (
	ownContext = 4096  // tokens, if the server does not say
	mostTaken  = 32768 // more would only be slow, or dear
)

// notWriters are models in the list of such a server that cannot chat.
var notWriters = regexp.MustCompile(`(?i)embed|rerank|whisper|\btts\b|^bge-|^(all-)?minilm`)

// model is what a server of one's own said about the model in use.
type model struct {
	context int
	thinks  bool // it can be told not to
}

// ParseOwn turns what a person typed into the address before "/v1".
func ParseOwn(s string) (string, error) {
	bad := errors.New("this does not look like an address. Ollama's is normally http://localhost:11434, and LM Studio's http://localhost:1234")
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		host, _, _ := strings.Cut(s, "/")
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if private(host) {
			s = "http://" + s
		} else {
			s = "https://" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || strings.ContainsAny(u.Hostname(), " _") {
		return "", bad
	}
	path := strings.TrimRight(u.Path, "/")
	for _, end := range []string{"/chat/completions", "/models", "/v1"} {
		path = strings.TrimSuffix(path, end)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host) + path, nil
}

// private reports whether a host is this PC or on a network of one's own, also
// one like Tailscale's.
func private(host string) bool {
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		_, shared, _ := net.ParseCIDR("100.64.0.0/10")
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || shared.Contains(ip)
	}
	return backend.IsLocalName(host)
}

// KeySafe reports whether a key can be sent to an address without others on
// the internet being able to read it.
func KeySafe(base string) bool {
	u, err := url.Parse(base)
	return err == nil && (u.Scheme == "https" || private(u.Hostname()))
}

// about is the model in use, as far as it is known.
func (c *Client) about() model {
	if m := c.mine.Load(); m != nil {
		return *m
	}
	return model{context: ownContext}
}

// room is added because models think before they answer, and that counts as
// output. A small model of one's own has less to spare.
func (c *Client) room() int {
	if c.Service.Own {
		return min(roomToThink, c.about().context/4)
	}
	return roomToThink
}

// own asks for the models, and what the one in use can do. The usual interface
// does not say, so each program is asked in its own way.
func (c *Client) own(ctx context.Context) (backend.Caps, error) {
	caps := backend.Caps{Kind: "cloud", Text: true}
	var list struct {
		Data []struct {
			ID   string `json:"id"`
			Most int    `json:"max_model_len"` // vLLM
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.chatBase()+"/models", nil, &list, nil); err != nil {
		return caps, err
	}
	size := map[string]int{}
	for _, m := range list.Data {
		if !notWriters.MatchString(m.ID) {
			caps.TextModels = append(caps.TextModels, m.ID)
			size[m.ID] = m.Most
		}
	}
	if len(caps.TextModels) == 0 {
		return caps, final("this server has no text model yet. Load or download one there first")
	}
	caps.MarkAdult()
	name, all := pick(caps.TextModels, c.chosen.ChatModel, "", caps.Adult...)
	c.chat.Store(&name)
	caps.TextModel, caps.TextModels = name, all

	m, sees, said := model{context: size[name]}, false, false
	if !c.studio(ctx, name, &m, &caps, &sees, &said) && !c.ollama(ctx, name, &m, &sees, &said) {
		var props struct { // llama.cpp
			Settings struct {
				Context int `json:"n_ctx"`
			} `json:"default_generation_settings"`
			Modalities *struct{ Vision bool } `json:"modalities"`
		}
		if c.do(ctx, "GET", c.Base+"/props", nil, &props, nil) == nil && props.Settings.Context > 0 {
			m.context = props.Settings.Context
			if props.Modalities != nil {
				sees, said = props.Modalities.Vision, true
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return caps, err
	}
	if !said {
		sees, caps.Unsure = c.chosen.Sees, true
	}
	caps.Vision = sees
	if !sees && !slices.Contains(caps.Blind, name) {
		caps.Blind = append(caps.Blind, name)
	}
	if m.context <= 0 {
		m.context = ownContext
	}
	m.context = min(m.context, mostTaken)
	c.mine.Store(&m)
	caps.Context = m.context - c.room()
	return caps, nil
}

// studio asks LM Studio.
func (c *Client) studio(ctx context.Context, name string, m *model, caps *backend.Caps, sees, said *bool) bool {
	var list struct {
		Models []struct {
			Key    string `json:"key"`
			Type   string `json:"type"`
			Loaded []struct {
				ID     string `json:"id"`
				Config struct {
					Context int `json:"context_length"`
				} `json:"config"`
			} `json:"loaded_instances"`
			Can *struct{ Vision bool } `json:"capabilities"`
		} `json:"models"`
	}
	if c.do(ctx, "GET", c.Base+"/api/v1/models", nil, &list, nil) != nil || len(list.Models) == 0 {
		return false
	}
	for _, x := range list.Models {
		blind := x.Can != nil && !x.Can.Vision
		here := x.Key == name
		if len(x.Loaded) > 0 && here {
			m.context = x.Loaded[0].Config.Context
		}
		for _, l := range x.Loaded {
			if l.ID == name {
				here, m.context = true, l.Config.Context
			}
		}
		if here && x.Can != nil {
			*sees, *said = x.Can.Vision, true
		}
		if blind && slices.Contains(caps.TextModels, x.Key) {
			caps.Blind = append(caps.Blind, x.Key)
		}
	}
	return true
}

// ollama asks Ollama. How much a model takes in is only known for certain once
// it is loaded, which happens with the first question.
func (c *Client) ollama(ctx context.Context, name string, m *model, sees, said *bool) bool {
	var show struct {
		Can     []string `json:"capabilities"`
		Context int      `json:"serving_context_length"`
	}
	if c.do(ctx, "POST", c.Base+"/api/show", map[string]any{"model": name}, &show, nil) != nil || len(show.Can) == 0 {
		return false
	}
	m.context, m.thinks = show.Context, slices.Contains(show.Can, "thinking")
	*sees, *said = slices.Contains(show.Can, "vision"), true
	var running struct {
		Models []struct {
			Name    string `json:"name"`
			Context int    `json:"context_length"`
		} `json:"models"`
	}
	if c.do(ctx, "GET", c.Base+"/api/ps", nil, &running, nil) == nil {
		for _, r := range running.Models {
			if r.Name == name || strings.TrimSuffix(r.Name, ":latest") == name {
				m.context = r.Context
			}
		}
	}
	return true
}

// turnedDown is a request that a server of one's own would not take. It may
// take a plainer one, and asking twice costs nothing there.
type turnedDown struct{ error }

func (t turnedDown) Unwrap() error { return t.error }

// plainer reports whether to ask again without what not every server knows.
func (c *Client) plainer(err error, body map[string]any) bool {
	var t turnedDown
	if !errors.As(err, &t) || c.simple.Load() || (body["response_format"] == nil && body["reasoning_effort"] == nil) {
		return false
	}
	c.simple.Store(true)
	return true
}

// aloud passes on what is meant to be read, and leaves out what a model
// thought first, which some servers do not keep apart.
type aloud struct {
	piece func(string)
	held  string
	state int // 0 = at the start, 1 = thinking, 2 = speaking
	all   strings.Builder
}

const (
	thinkOpen  = "<think>"
	thinkClose = "</think>"
)

func (a *aloud) add(s string) {
	if a.state == 2 {
		a.say(s)
		return
	}
	a.held += s
	if a.state == 0 {
		start := strings.TrimLeft(a.held, " \n\r\t")
		switch {
		case strings.HasPrefix(start, thinkOpen):
			a.state = 1
		case strings.HasPrefix(thinkOpen, start):
			return // it may still become that
		default:
			a.end()
			return
		}
	}
	if _, after, ok := strings.Cut(a.held, thinkClose); ok {
		if after = strings.TrimLeft(after, " \n\r\t"); after != "" {
			a.state, a.held = 2, ""
			a.say(after)
		}
	}
}

// end lets go of what was held back, unless it was a thought.
func (a *aloud) end() {
	if a.state == 0 {
		a.state = 2
		a.say(a.held)
		a.held = ""
	}
}

func (a *aloud) say(s string) {
	if s != "" {
		a.all.WriteString(s)
		a.piece(s)
	}
}

func withoutThoughts(s string) string {
	a := aloud{piece: func(string) {}}
	a.add(s)
	a.end()
	return a.all.String()
}
