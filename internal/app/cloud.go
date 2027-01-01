package app

import (
	"context"
	"errors"
	"slices"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/cloud"
)

// Saved is what is remembered about one paid service.
type Saved struct {
	OK         bool   `json:"ok"`            // notice accepted
	Key        string `json:"key,omitempty"` // only if the person wants it kept
	Region     string `json:"region,omitempty"`
	ImageModel string `json:"imageModel,omitempty"`
	ChatModel  string `json:"chatModel,omitempty"`
	TalkModel  string `json:"talkModel,omitempty"` // for chat replies, empty = ChatModel
	EyeModel   string `json:"eyeModel,omitempty"`  // for pictures, empty = ChatModel
	VoiceModel string `json:"voiceModel,omitempty"`
	EarModel   string `json:"earModel,omitempty"`
	Free       bool   `json:"free,omitempty"` // only text models that cost nothing
	FreeSpeech bool   `json:"freeSpeech,omitempty"`
	Included   bool   `json:"included,omitempty"` // only text models that a subscription includes
}

// Thinker is the service that writes prompts and checks pictures, if that is
// not left to whatever draws them.
type Thinker struct {
	Service string   `json:"service"`
	Name    string   `json:"name"`
	Model   string   `json:"model"`
	Talk    string   `json:"talk,omitempty"` // writes chat replies, empty = Model
	Eye     string   `json:"eye,omitempty"`  // looks at pictures, empty = Model
	Models  []string `json:"models,omitempty"`
	Blind   []string `json:"blind,omitempty"` // those that cannot look at pictures
	Adult   []string `json:"adult,omitempty"` // those that are uncensored
	Error   string   `json:"error,omitempty"` // why it cannot be used
	// Subscribed: a subscription covers some of them.
	Subscribed bool `json:"subscribed,omitempty"`
}

// know takes over what a service said about its models.
func (t *Thinker) know(c backend.Caps) {
	t.Models, t.Blind, t.Adult, t.Subscribed = c.TextModels, c.Blind, c.Adult, c.Subscribed
}

// ErrCloudConsent asks the window to show the notice about cost and privacy.
var ErrCloudConsent = errors.New("cloud-consent")

// CloudRequest chooses a service. Anything left empty stays as it was.
type CloudRequest struct {
	Service    string `json:"service"`
	Key        string `json:"key"`
	Region     string `json:"region"`
	ImageModel string `json:"imageModel"`
	ChatModel  string `json:"chatModel"`
	TalkModel  string `json:"talkModel"` // or sameModel
	EyeModel   string `json:"eyeModel"`  // or sameModel
	VoiceModel string `json:"voiceModel"`
	EarModel   string `json:"earModel"`
	Free       *bool  `json:"free"`
	FreeSpeech *bool  `json:"freeSpeech"`
	Included   *bool  `json:"included"`
	Remember   bool   `json:"remember"`
	Consent    bool   `json:"consent"`
}

// sameModel leaves chat replies or pictures to the text model again.
const sameModel = "none"

// probe is what try does to draw or write.
func probe(ctx context.Context, caps *backend.Caps) func(*cloud.Client) error {
	return func(c *cloud.Client) (err error) {
		*caps, err = c.Probe(ctx)
		return
	}
}

// try connects to a service without changing anything yet. keep, called with
// a.mu held, remembers what worked.
func (a *App) try(ctx context.Context, r CloudRequest, probe func(*cloud.Client) error) (c *cloud.Client, keep func(), err error) {
	s, ok := cloud.Find(r.Service)
	if !ok {
		return nil, nil, errors.New("unknown service")
	}
	a.mu.Lock()
	saved, key := a.prefs.Services[s.ID], a.keys[s.ID]
	a.mu.Unlock()
	if !saved.OK && !r.Consent {
		return nil, nil, ErrCloudConsent
	}
	for _, v := range []struct {
		to   *string
		from string
	}{{&key, trim(r.Key)}, {&saved.Region, r.Region}, {&saved.ImageModel, r.ImageModel}, {&saved.ChatModel, r.ChatModel},
		{&saved.TalkModel, r.TalkModel}, {&saved.EyeModel, r.EyeModel},
		{&saved.VoiceModel, r.VoiceModel}, {&saved.EarModel, r.EarModel}} {
		if v.from != "" {
			*v.to = v.from
		}
	}
	for _, m := range []*string{&saved.TalkModel, &saved.EyeModel} {
		if *m == sameModel {
			*m = ""
		}
	}
	if r.Free != nil {
		saved.Free = *r.Free && s.Free
	}
	if r.FreeSpeech != nil {
		saved.FreeSpeech = *r.FreeSpeech && s.Free
	}
	if r.Included != nil {
		saved.Included = *r.Included && s.Offer
	}
	if key == "" {
		return nil, nil, errors.New("enter your API key for " + s.Name)
	}
	c = a.NewCloud(s, saved.config(key))
	if err = probe(c); err != nil {
		if errors.Is(err, backend.ErrOffline) {
			err = unreachable(s.Name)
		}
		return nil, nil, err
	}
	return c, func() {
		saved.OK, saved.Key = true, ""
		if r.Remember {
			saved.Key = key
		}
		a.keys[s.ID], a.prefs.Services[s.ID] = key, saved
		if a.prefs.Speech == s.ID { // the key may be new
			if a.useSpeaker(nil, nil); a.speaker != nil {
				go a.lookAtSpeaker(a.speaker)
			}
		}
	}, nil
}

func (s Saved) config(key string) cloud.Config {
	return cloud.Config{Key: key, Region: s.Region, ImageModel: s.ImageModel, ChatModel: s.ChatModel, TalkModel: s.TalkModel, EyeModel: s.EyeModel,
		VoiceModel: s.VoiceModel, EarModel: s.EarModel, Free: s.Free, FreeSpeech: s.FreeSpeech, Included: s.Included}
}

func unreachable(name string) error {
	return backend.FinalError(name + " could not be reached. Check your internet connection")
}

// client must be called with a.mu held.
func (a *App) client(id string) *cloud.Client {
	s, ok := cloud.Find(id)
	if saved := a.prefs.Services[id]; ok && saved.OK {
		return a.NewCloud(s, saved.config(a.keys[id]))
	}
	return nil
}

// ConnectCloud lets a service draw the pictures.
func (a *App) ConnectCloud(ctx context.Context, r CloudRequest) error {
	var caps backend.Caps
	c, keep, err := a.try(ctx, r, probe(ctx, &caps))
	if err != nil {
		return err
	}
	a.mu.Lock()
	keep()
	if a.conn.Service != r.Service {
		a.adminPassword, a.prefs.AdminPassword = "", ""
		a.cancelLocked(func(*job) bool { return true })
	}
	before := a.checker()
	a.b, a.prefs.Draw = c, r.Service
	a.conn = Conn{Status: "connecting", Service: r.Service, Thinker: a.conn.Thinker, Speaker: a.conn.Speaker}
	a.checkerChanged(before)
	if a.prefs.Think == r.Service { // the key may be new
		a.useThinker(c, caps)
	}
	a.savePrefs()
	a.emit("prefs", a.publicPrefs())
	a.mu.Unlock()
	a.setConn(c, caps, nil)
	return nil
}

// SetThinker lets a service write prompts and check pictures. With no service,
// that is left to whatever draws them.
func (a *App) SetThinker(ctx context.Context, r CloudRequest) error {
	var c *cloud.Client
	var caps backend.Caps
	keep := func() {}
	if r.Service != "" {
		var err error
		if c, keep, err = a.try(ctx, r, probe(ctx, &caps)); err != nil {
			return err
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	keep()
	before := a.checker()
	a.prefs.Think = r.Service
	a.checkerChanged(before)
	a.useThinker(c, caps)
	if c != nil && a.prefs.Draw == r.Service {
		a.b = c
	}
	a.savePrefs()
	a.emit("prefs", a.publicPrefs())
	a.emit("conn", a.conn)
	return nil
}

// checker is the paid service that checks pictures, if any. It must be called
// with a.mu held.
func (a *App) checker() string {
	if a.prefs.Think != "" {
		return a.prefs.Think
	}
	return a.prefs.Draw
}

// checkerChanged turns automatic checks off when they would begin to cost
// money and send every picture away. It must be called with a.mu held.
func (a *App) checkerChanged(before string) {
	if now := a.checker(); now != "" && now != before {
		a.prefs.AutoCheck, a.prefs.AutoFix = false, false
	}
}

// useThinker sets up the chosen thinker, with c if there is a connection to it
// already. It must be called with a.mu held.
func (a *App) useThinker(c *cloud.Client, caps backend.Caps) {
	a.thinker, a.conn.Thinker = nil, nil
	if s, ok := cloud.Find(a.prefs.Think); ok {
		if c == nil {
			c = a.client(s.ID)
		}
		t := &Thinker{Service: s.ID, Name: s.Name}
		t.know(caps)
		a.conn.Thinker = t
		if c == nil || a.keys[s.ID] == "" {
			t.Error = "enter your API key for " + s.Name + " again, under Connection"
		} else {
			t.Model, t.Talk, t.Eye = c.ChatModel(), c.TalkModel(), c.EyeModel()
			a.thinker = thinker{c, s.Name}
		}
	}
	if a.conn.Caps.Kind != "" {
		a.conn.Caps = a.overlay(a.caps)
	}
}

// lookAtThinker asks a service remembered from last time for its models.
func (a *App) lookAtThinker(t thinker) {
	caps, err := t.Client.Probe(a.ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.thinker != ai.Chatter(t) || a.conn.Thinker == nil {
		return
	}
	now := *a.conn.Thinker
	switch {
	case err == nil:
		now.Model, now.Talk, now.Eye = caps.TextModel, caps.TalkModel, caps.EyeModel
		now.know(caps)
	case errors.Is(err, backend.ErrPassword):
		now.Error = err.Error() + ". Change it under Connection"
		a.thinker = nil
	default: // it may be back by the time it is needed
		return
	}
	a.conn.Thinker = &now
	if a.conn.Caps.Kind != "" {
		a.conn.Caps = a.overlay(a.caps)
	}
	a.emit("conn", a.conn)
}

// overlay replaces what the drawing server can say and see with what the
// thinker can. It must be called with a.mu held.
func (a *App) overlay(c backend.Caps) backend.Caps {
	if t := a.conn.Thinker; t != nil {
		ok := t.Error == ""
		c.Text, c.Vision, c.TextModel, c.Context = ok, ok && (t.Eye != "" || !slices.Contains(t.Blind, t.Model)), t.Model, 32768
		c.TalkModel, c.EyeModel = t.Talk, t.Eye
		// Speech and search stay with koboldcpp, but this model hears nothing.
		c.Hear = false
	}
	if s := a.conn.Speaker; s != nil {
		c.Speak, c.Transcribe = s.Error == "" && s.Voice != "", s.Error == "" && s.Ear != ""
	}
	return c
}

// thinker keeps trouble with the thinking service apart from the connection to
// the server that draws.
type thinker struct {
	*cloud.Client
	name string
}

func (t thinker) Chat(ctx context.Context, r backend.ChatRequest) (string, error) {
	out, err := t.Client.Chat(ctx, r)
	return out, t.explain(err)
}

func (t thinker) explain(err error) error {
	switch {
	case errors.Is(err, backend.ErrOffline):
		return unreachable(t.name)
	case errors.Is(err, backend.ErrPassword):
		return backend.FinalError(err.Error() + ". Change it under Connection")
	}
	return err
}

func (t thinker) Stream(ctx context.Context, r backend.ChatRequest, piece func(string)) (string, error) {
	out, err := t.Client.Stream(ctx, r, piece)
	return out, t.explain(err)
}

// think returns what writes prompts and checks pictures. It must be called
// with a.mu held.
func (a *App) think() ai.Streamer {
	if a.thinker != nil {
		return a.thinker
	}
	return a.b
}

// needs explains why text or vision is missing.
func (c Conn) needs(what string) error {
	if c.Thinker != nil && c.Thinker.Error != "" {
		return errors.New(c.Thinker.Error)
	}
	if c.Caps.Text && !c.Caps.Vision && (c.Thinker != nil || c.Service != "") {
		return errors.New(c.Caps.TextModel + " cannot look at pictures. Choose a picture model under Connection")
	}
	return errors.New(what)
}

// wordsOnly explains why a picture cannot be changed.
func (c Conn) wordsOnly() error {
	return errors.New(c.Caps.ImageModel + " draws from words only, and cannot change a picture. Choose another image model under Connection")
}

// server is what draws, by name.
func (c Conn) server() string {
	if s, ok := cloud.Find(c.Service); ok {
		return s.Name
	}
	if c.Caps.Kind == "horde" {
		return "AI Horde"
	}
	return "koboldcpp"
}

type publicService struct {
	cloud.Service
	OK         bool   `json:"ok"`
	HasKey     bool   `json:"hasKey"`
	Kept       bool   `json:"kept"` // the key is saved on this PC
	Region     string `json:"region"`
	ImageModel string `json:"imageModel"`
	ChatModel  string `json:"chatModel"`
	OnlyFree   bool   `json:"onlyFree"`
	FreeSpeech bool   `json:"freeSpeech"`
	Included   bool   `json:"included"`
}

func (a *App) publicServices() []publicService {
	var out []publicService
	for _, s := range cloud.All() {
		v := a.prefs.Services[s.ID]
		out = append(out, publicService{s, v.OK, a.keys[s.ID] != "", v.Key != "", v.Region, v.ImageModel, v.ChatModel, v.Free, v.FreeSpeech, v.Included})
	}
	return out
}
