package app

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/cloud"
	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/models"
)

// voice reads aloud and writes down what is said: koboldcpp, or a service.
type voice interface {
	Transcribe(ctx context.Context, wav []byte) (string, error)
	Voices(ctx context.Context) ([]string, error)
	Speak(ctx context.Context, text, voice string) ([]byte, error)
}

// searcher looks things up on the web, which only koboldcpp can.
type searcher interface {
	Search(ctx context.Context, query string) ([]backend.Found, error)
}

// Speaker is the service that reads aloud and takes dictation, if that is not
// left to koboldcpp.
type Speaker struct {
	Service string   `json:"service"`
	Name    string   `json:"name"`
	Voice   string   `json:"voice"` // the model that reads aloud
	Voices  []string `json:"voices,omitempty"`
	Ear     string   `json:"ear"` // the model that writes down, empty = none
	Ears    []string `json:"ears,omitempty"`
	Error   string   `json:"error,omitempty"` // why it cannot be used
}

// speaker keeps trouble with the service apart from the connection to the
// server that draws.
type speaker struct {
	*cloud.Client
	name string
}

func (s speaker) explain(err error) error { return thinker{s.Client, s.name}.explain(err) }

func (s speaker) Transcribe(ctx context.Context, wav []byte) (string, error) {
	text, err := s.Client.Transcribe(ctx, wav)
	return text, s.explain(err)
}

func (s speaker) Voices(ctx context.Context) ([]string, error) {
	list, err := s.Client.Voices(ctx)
	return list, s.explain(err)
}

func (s speaker) Speak(ctx context.Context, text, voice string) ([]byte, error) {
	sound, err := s.Client.Speak(ctx, text, voice)
	return sound, s.explain(err)
}

// SetSpeech lets a service read aloud and take dictation. With no service,
// that is left to koboldcpp.
func (a *App) SetSpeech(ctx context.Context, r CloudRequest) error {
	var c *cloud.Client
	var list cloud.Speech
	keep := func() {}
	if r.Service != "" {
		if s, ok := cloud.Find(r.Service); !ok || !s.Speech {
			return errors.New("this service has no speech that Genwell can use")
		}
		var err error
		c, keep, err = a.try(ctx, r, func(c *cloud.Client) (err error) {
			list, err = c.ProbeSpeech(ctx)
			return
		})
		if err != nil {
			return err
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	keep()
	a.prefs.Speech = r.Service
	a.useSpeaker(c, &list)
	a.savePrefs()
	a.emit("prefs", a.publicPrefs())
	a.emit("conn", a.conn)
	return nil
}

// useSpeaker sets up the chosen speaker, with c and its lists if there is a
// connection to it already. It must be called with a.mu held.
func (a *App) useSpeaker(c *cloud.Client, list *cloud.Speech) {
	old := a.conn.Speaker
	a.speaker, a.conn.Speaker = nil, nil
	if s, ok := cloud.Find(a.prefs.Speech); ok && s.Speech {
		if c == nil {
			c = a.client(s.ID)
		}
		now := &Speaker{Service: s.ID, Name: s.Name}
		if list != nil {
			now.Voice, now.Voices, now.Ear, now.Ears = list.VoiceModel, list.VoiceList, list.EarModel, list.EarList
		} else if old != nil && old.Service == s.ID {
			*now = *old
			now.Error = ""
		}
		a.conn.Speaker = now
		if c == nil || a.keys[s.ID] == "" {
			now.Error = "enter your API key for " + s.Name + " again, under Connection"
		} else {
			a.speaker = &speaker{c, s.Name}
		}
	}
	if a.conn.Caps.Kind != "" {
		a.conn.Caps = a.overlay(a.caps)
	}
}

// lookAtSpeaker asks a service remembered from last time for its models.
func (a *App) lookAtSpeaker(s *speaker) {
	list, err := s.ProbeSpeech(a.ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.speaker != s || a.conn.Speaker == nil {
		return
	}
	now := *a.conn.Speaker
	switch {
	case err == nil:
		now.Voice, now.Voices, now.Ear, now.Ears = list.VoiceModel, list.VoiceList, list.EarModel, list.EarList
	case errors.Is(err, backend.ErrPassword):
		now.Error = err.Error() + ". Change it under Connection"
		a.speaker = nil
	default: // it may be back by the time it is needed
		return
	}
	a.conn.Speaker = &now
	if a.conn.Caps.Kind != "" {
		a.conn.Caps = a.overlay(a.caps)
	}
	a.emit("conn", a.conn)
}

// lookAgain is how often the lists of services are read anew, because free
// models come and go.
const lookAgain = 6 * time.Hour

// lookNext is how long to wait before that. Without its lists, a service
// cannot speak at all.
func (a *App) lookNext() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.speaker != nil && a.conn.Speaker.Voice == "" && a.conn.Speaker.Ear == "" {
		return time.Minute
	}
	return lookAgain
}

// look reads the lists of the services that write and speak.
func (a *App) look() {
	a.mu.Lock()
	t, thinks := a.thinker.(thinker)
	s := a.speaker
	a.mu.Unlock()
	if thinks {
		go a.lookAtThinker(t)
	}
	if s != nil {
		go a.lookAtSpeaker(s)
	}
}

// listener is what reads aloud and takes dictation beside b, or nil.
func (a *App) listener(b backend.Backend) voice {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.speaker != nil {
		return a.speaker
	}
	v, _ := b.(voice)
	return v
}

// extras gives f whatever speaks and listens. koboldcpp has to be free first,
// but a service does not wait for pictures.
func (a *App) extras(ctx context.Context, can func(backend.Caps) bool, missing error, f func(voice) error) error {
	b, conn, err := a.online()
	if err != nil {
		return err
	}
	v := a.listener(b)
	if v == nil || !can(conn.Caps) {
		if conn.Speaker != nil && conn.Speaker.Error != "" {
			return errors.New(conn.Speaker.Error)
		}
		return missing
	}
	if _, service := v.(*speaker); service {
		return f(v)
	}
	a.mu.Lock()
	g := a.gates().draw
	a.mu.Unlock()
	l := lease{prio: prioPerson}
	defer l.off()
	if err := l.on(ctx, g); err != nil {
		return err
	}
	return f(v)
}

// Dictate writes down what is said in a WAV file.
func (a *App) Dictate(ctx context.Context, wav []byte) (text string, err error) {
	if !isWAV(wav) || len(wav) > maxFile {
		return "", errors.New("the recording could not be read")
	}
	err = a.extras(ctx, func(c backend.Caps) bool { return c.Transcribe }, errNoEars, func(v voice) (err error) {
		text, err = v.Transcribe(ctx, wav)
		return
	})
	if err == nil && text == "" {
		err = errors.New("no speech was recognised. Try again closer to the microphone")
	}
	return
}

// Voices lists who can read aloud. A service may not tell.
func (a *App) Voices(ctx context.Context) (list []string, err error) {
	b, conn, err := a.online()
	if err != nil {
		return nil, err
	}
	v := a.listener(b)
	if v == nil || !conn.Caps.Speak {
		return nil, errNoVoice
	}
	return v.Voices(ctx) // it answers while busy
}

// speechModel is what reads aloud, to remember voices by.
func (c Conn) speechModel() string {
	if c.Speaker != nil {
		return c.Speaker.Voice
	}
	return "koboldcpp"
}

// patience is the longest a message waits for a voice to be chosen, which may
// have to wait for a picture.
const patience = time.Minute

// voiceFor is the voice of a character: the one a person chose, if this speech
// model has it, or else one that suits them. That is chosen once for each
// speech model. Whenever this is not possible, it is the usual one.
func (a *App) voiceFor(ctx context.Context, c Chat, who, usual string) string {
	person, ok := a.people.Get(who)
	if !ok {
		return usual
	}
	voices, err := a.Voices(ctx)
	if (err != nil || len(voices) == 0) && person.Voice != "" { // they are unknown, not missing
		return person.Voice
	} else if err != nil || len(voices) == 0 {
		return usual
	}
	_, conn, err := a.online()
	if err != nil {
		return usual
	}
	model := conn.speechModel()
	own := func(p cards.Character) string {
		for _, v := range []string{p.Voice, p.Matched[model]} {
			if v != "" && slices.Contains(voices, v) {
				return v
			}
		}
		return ""
	}
	if v := own(person); v != "" {
		return v
	}
	if len(voices) == 1 || !conn.Caps.Text {
		return usual
	}
	a.matching.Lock()
	defer a.matching.Unlock()
	if person, ok = a.people.Get(who); !ok {
		return usual
	}
	if v := own(person); v != "" { // chosen while waiting
		return v
	}
	var taken []string
	for _, m := range c.Members {
		if other, ok := a.people.Get(m); ok && m != who {
			if v := own(other); v != "" {
				taken = append(taken, v)
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	match := ""
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, _ models.Profile) (err error) {
		match, err = ai.MatchVoice(ctx, t, ai.Actor{Name: person.Name, About: person.About, Personality: person.Personality, Examples: person.Greeting}, person.Look, voices, taken)
		return
	})
	if err != nil {
		return usual
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now, ok := a.people.Get(who)
	if !ok || now.Name != person.Name || now.About != person.About || now.Personality != person.Personality || now.Look != person.Look {
		return match // changed meanwhile, so it is chosen again next time
	}
	now.Matched = maps.Clone(now.Matched) // copies share it
	if now.Matched == nil {
		now.Matched = map[string]string{}
	}
	now.Matched[model] = match
	if a.people.Put(who, now) == nil {
		a.emit("character", now)
	}
	return match
}

// Aloud reads a message, and returns a sound file and its type. usual is the
// voice for everyone who has none of their own.
func (a *App) Aloud(ctx context.Context, id, message, usual string) (sound []byte, kind string, err error) {
	c, err := a.Chat(id)
	if err != nil {
		return nil, "", err
	}
	i := c.find(message)
	if i < 0 {
		return nil, "", errors.New("that message no longer exists")
	}
	text := ai.Aloud(c.Messages[i].text())
	if text == "" {
		return nil, "", errors.New("there is nothing to read aloud in this answer")
	}
	voiceName := a.voiceFor(ctx, c, c.Messages[i].Who, usual) // before extras, which may hold the same gate
	var parts [][]byte
	err = a.extras(ctx, func(c backend.Caps) bool { return c.Speak }, errNoVoice, func(v voice) error {
		size := 400
		if s, ok := v.(*speaker); ok {
			size = s.Room(ctx)
		}
		for _, p := range ai.Breaths(text, size) {
			part, err := v.Speak(ctx, p, voiceName)
			if err != nil {
				return err
			}
			parts = append(parts, part)
		}
		return nil
	})
	switch {
	case err != nil:
		return nil, "", err
	case len(parts) == 0:
		return nil, "", errors.New("there is nothing to read aloud in this answer")
	case isWAV(parts[0]):
		sound, err = joinWAV(parts)
		return sound, "audio/wav", err
	}
	return bytes.Join(parts, nil), "audio/mpeg", nil // MP3 files can simply follow each other
}
