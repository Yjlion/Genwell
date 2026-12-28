package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
)

// Assistant is the Kind of regular chats, and who answers in them.
const Assistant = "assistant"

var errKind = errors.New("this is another kind of chat")

// app is where the pictures of a chat belong.
func (c ChatInfo) app() string {
	if c.Kind == Assistant {
		return inAssistant
	}
	return inRoleplay
}

// voice is what koboldcpp can do besides writing and drawing.
type voice interface {
	Transcribe(ctx context.Context, wav []byte) (string, error)
	Voices(ctx context.Context) ([]string, error)
	Speak(ctx context.Context, text, voice string) ([]byte, error)
	Search(ctx context.Context, query string) ([]backend.Found, error)
}

var (
	errNoEars   = errors.New("sound needs koboldcpp with a speech-to-text model, or a text model that can hear")
	errNoVoice  = errors.New("reading aloud needs a text-to-speech model in koboldcpp")
	errNoSearch = errors.New("searching the web needs koboldcpp, started with WebSearch enabled")
	errNoEyes   = "looking at pictures needs a vision model in koboldcpp, or a paid service"
)

// NewAssistantChat starts a regular chat.
func (a *App) NewAssistantChat() (string, error) {
	c := Chat{ChatInfo: ChatInfo{ID: library.NewID(), Kind: Assistant, Members: []string{}, Names: map[string]string{}, Created: time.Now(), Updated: time.Now()}, Messages: []Message{}}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.chats.Put(c.ID, c) != nil {
		return "", errors.New("the chat could not be saved")
	}
	a.emit("chat", c.ChatInfo)
	return c.ID, nil
}

// Question is a message to a regular chat.
type Question struct {
	Text  string   `json:"text"`
	Files []Upload `json:"files"`
	Web   bool     `json:"web"`
	Draw  bool     `json:"draw"` // answer with a picture
	Shape string   `json:"shape"`
}

func (q Question) has(kind string) (n int) {
	for _, f := range q.Files {
		if f.Kind == kind {
			n++
		}
	}
	return
}

// possible explains what is missing, before anything is kept or sent.
func (q Question) possible(conn Conn) error {
	switch {
	case q.Text == "" && (len(q.Files) == 0 || q.Draw):
		return errors.New("write something first")
	case q.Draw && !conn.Caps.Image:
		return errors.New("drawing needs an image model in koboldcpp, or a paid service")
	case q.Draw && (len(q.Files) > 1 || q.has("picture") != len(q.Files)):
		return errors.New("a picture can be made from words and one other picture. Remove the other files")
	case q.Draw:
		return nil
	case !conn.Caps.Text:
		return conn.needs("chatting needs a text model in koboldcpp, or a paid service under Connection")
	case q.has("picture") > 0 && !conn.Caps.Vision:
		return conn.needs(errNoEyes)
	case q.has("sound") > 0 && !conn.Caps.Hear && !conn.Caps.Transcribe:
		return errNoEars
	case q.Web && !conn.Caps.Search:
		return errNoSearch
	}
	return nil
}

// Ask adds a message to a regular chat, and has it answered.
func (a *App) Ask(id string, q Question) error {
	q.Text = trim(q.Text)
	c, err := a.Chat(id)
	if err != nil {
		return err
	}
	if c.Kind != Assistant {
		return errKind
	}
	_, conn, err := a.online()
	if err != nil {
		return err
	}
	if err := q.possible(conn); err != nil {
		return err
	}
	a.mu.Lock()
	busy := a.replies[id] != nil
	a.mu.Unlock()
	if busy {
		return errWriting
	}
	m := Message{ID: library.NewID(), Texts: []string{q.Text}, Draw: q.Draw, Web: q.Web && !q.Draw, Created: time.Now()}
	if m.Files, err = a.attach(id, m.ID, q.Files); err != nil {
		return err
	}
	add := []Message{m}
	if q.Draw {
		add = append(add, Message{ID: library.NewID(), Texts: []string{}, Picture: true, Created: time.Now()})
	}
	a.mu.Lock()
	if a.replies[id] != nil { // two windows at once
		err = errWriting
	} else {
		err = a.changeChat(id, func(c *Chat) error {
			c.Messages = append(c.Messages, add...)
			if c.Title == "" {
				if c.Title = short(strings.Join(strings.Fields(q.Text), " ")); c.Title == "" {
					c.Title = short(m.Files[0].Name)
				}
			}
			return nil
		})
	}
	if err == nil {
		for _, x := range add {
			a.emitMessage(id, x)
		}
		if !q.Draw {
			a.startReply(id, []string{Assistant}, "")
		}
	}
	a.mu.Unlock()
	if err != nil {
		_ = a.discard(inAssistant, id, m)
		return err
	}
	if q.Draw {
		if err := a.drawAsked(c, q, m, add[1].ID); err != nil {
			for _, x := range add { // nothing was asked, then
				_ = a.DeleteMessage(id, x.ID)
			}
			return err
		}
	}
	return nil
}

// drawAsked makes the picture for a message. c is the chat before it.
func (a *App) drawAsked(c Chat, q Question, m Message, batch string) error {
	if len(m.Files) == 1 {
		return a.edit(m.Files[0].ID, EditRequest{Words: q.Text}, func(im *library.Image) {
			im.Batch, im.Index, im.Title = batch, 0, short(q.Text)
		})
	}
	before := ""
	for _, x := range c.Messages[max(0, len(c.Messages)-6):] {
		who := "Person"
		switch {
		case x.Picture:
			before += "(A picture was drawn.)\n"
			continue
		case x.Who != "":
			who = "Assistant"
		}
		text := []rune(x.text())
		before += who + ": " + string(text[:min(len(text), 600)]) + "\n"
	}
	return a.Draw(DrawRequest{App: inAssistant, Owner: c.ID, Batch: batch, Title: q.Text, Scene: q.Text, Shape: q.Shape, before: before, asked: true, urgent: true})
}

// AskAgain changes a message of the person, removes what came after it, and
// has it answered anew.
func (a *App) AskAgain(id, message, text string) error {
	a.mu.Lock()
	if a.replies[id] != nil {
		a.mu.Unlock()
		return errWriting
	}
	var gone []Message
	var now Message
	err := a.changeChat(id, func(c *Chat) error {
		i := c.find(message)
		switch {
		case c.Kind != Assistant:
			return errKind
		case i < 0:
			return errors.New("that message no longer exists")
		case c.Messages[i].Who != "" || c.Messages[i].Picture || c.Messages[i].Draw:
			return errors.New("only a question can be asked again")
		case trim(text) == "" && len(c.Messages[i].Files) == 0:
			return errors.New("the message is empty. Delete it instead")
		}
		m := &c.Messages[i]
		m.Texts, m.At, m.Query, m.Found = []string{trim(text)}, 0, "", nil
		now, gone = *m, slices.Clone(c.Messages[i+1:])
		c.Messages = c.Messages[:i+1]
		return nil
	})
	if err == nil {
		a.emitMessage(id, now)
		for _, g := range gone {
			a.emit("message-gone", map[string]string{"chat": id, "message": g.ID})
		}
		a.startReply(id, []string{Assistant}, "")
	}
	a.mu.Unlock()
	if err != nil {
		return err
	}
	return a.discard(inAssistant, id, gone...)
}

// step tells the window what is being done before the answer.
func (a *App) step(r *reply, what string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r.view.Step = what
	a.emit("reply", r.view)
}

// learn stores what was found out about a message.
func (a *App) learn(id, message string, f func(*Message)) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out Message
	err := a.changeChat(id, func(c *Chat) error {
		i := c.find(message)
		if i < 0 {
			return errors.New("that message no longer exists")
		}
		m := &c.Messages[i]
		m.Files = slices.Clone(m.Files)
		f(m)
		out = *m
		return nil
	})
	if err == nil {
		a.emitMessage(id, out)
	}
	return err
}

// Only the newest pictures and sounds are shown to the model again.
const maxMedia = 4

// assist prepares the request for the next answer: it listens and searches
// first, where needed. The gate must be held.
func (a *App) assist(ctx context.Context, r *reply, id, until string, b backend.Backend, conn Conn, model ai.Streamer) (req backend.ChatRequest, note string, err error) {
	defer a.step(r, "")
	extra, _ := b.(voice)
	c, err := a.Chat(id)
	if err != nil {
		return
	}
	for _, m := range c.before(until) {
		for i, f := range m.Files {
			if f.Kind != "sound" || f.Heard || conn.Caps.Hear {
				continue
			}
			if extra == nil || !conn.Caps.Transcribe {
				return req, "", errNoEars
			}
			a.step(r, "Listening to "+f.Name)
			wav, err := os.ReadFile(filepath.Join(a.filesDir(id), f.ID))
			if err != nil {
				return req, "", errors.New("the sound " + f.Name + " no longer exists")
			}
			said, err := extra.Transcribe(ctx, wav)
			if err != nil {
				return req, "", fmt.Errorf("the sound could not be written down: %w", err)
			}
			if err := a.learn(id, m.ID, func(m *Message) { m.Files[i].Said, m.Files[i].Heard = said, true }); err != nil {
				return req, "", err
			}
		}
	}
	if c, err = a.Chat(id); err != nil {
		return
	}
	lines, question := a.said(c, until, conn)
	t := ai.Assist{Instructions: c.Orders, Lines: lines, Today: time.Now()}
	if question.Web {
		if question.Query == "" {
			if extra == nil || !conn.Caps.Search {
				return req, "", errNoSearch
			}
			a.step(r, "Searching the web")
			if question.Query, err = ai.Query(ctx, model, lines, t.Today); err != nil {
				return
			}
			if question.Query == "" {
				return req, "", errors.New("write what to search the web for")
			}
			a.step(r, "Searching the web for “"+question.Query+"”")
			if question.Found, err = extra.Search(ctx, question.Query); err != nil {
				return req, "", fmt.Errorf("the web could not be searched: %w", err)
			}
			if err = a.learn(id, question.ID, func(m *Message) { m.Query, m.Found = question.Query, question.Found }); err != nil {
				return
			}
		}
		t.Searched, t.Query, t.Found = true, question.Query, question.Found
	}
	req, note = t.Reply(conn.Caps.Context)
	return req, note, nil
}

// before is every message up to the one with the given ID, or all of them.
func (c Chat) before(until string) []Message {
	if i := c.find(until); until != "" && i >= 0 {
		return c.Messages[:i]
	}
	return c.Messages
}

// said is a chat the way the model gets to see it, and the last question in it.
func (a *App) said(c Chat, until string, conn Conn) (lines []ai.Said, question Message) {
	list := c.before(until)
	drawn := map[string]string{} // newest version by batch
	for _, im := range a.Lib.List() {
		if im.Owner == c.ID && drawn[im.Batch] == "" {
			drawn[im.Batch] = im.ID
		}
	}
	media := 0
	see := func(id string) []byte {
		if !conn.Caps.Vision || media >= maxMedia {
			return nil
		}
		b, err := a.Lib.Bytes(id)
		if err == nil {
			b, err = fix.Small(b, 1024)
		}
		if err != nil {
			return nil
		}
		media++
		return b
	}
	for i := len(list) - 1; i >= 0; i-- {
		m := list[i]
		if m.Who != "" {
			lines = append(lines, ai.Said{Model: true, Text: m.text()})
			continue
		}
		l := ai.Said{Text: m.text()}
		add := func(s string) { l.Text = trim(l.Text + "\n(" + s + ")") }
		if m.Picture {
			if b := see(drawn[m.ID]); b != nil {
				l.Images = append(l.Images, b)
				add("Genwell drew this picture for the request.")
			} else {
				add("Genwell drew a picture for the request. You cannot see it.")
			}
			lines = append(lines, l)
			continue
		}
		if question.ID == "" && !m.Draw {
			question = m
		}
		for _, f := range m.Files {
			path := filepath.Join(a.filesDir(c.ID), f.ID)
			switch f.Kind {
			case "picture":
				if b := see(f.ID); b != nil {
					l.Images = append(l.Images, b)
				} else {
					add("The picture " + f.Name + " was attached. You cannot see it any more.")
				}
			case "sound":
				b, err := []byte(nil), error(nil)
				if conn.Caps.Hear && media < maxMedia {
					b, err = os.ReadFile(path)
				}
				switch {
				case len(b) > 0 && err == nil:
					media++
					l.Sounds = append(l.Sounds, b)
				case f.Said != "" && m.text() == "" && len(m.Files) == 1: // a spoken question
					l.Text = f.Said
				case f.Said != "":
					l.Docs = append(l.Docs, ai.Doc{Name: "What is said in " + f.Name, Text: f.Said})
				case f.Heard:
					add("The sound " + f.Name + " was attached, but no speech was recognised in it.")
				default:
					add("The sound " + f.Name + " was attached. You cannot hear it any more.")
				}
			default:
				b, err := os.ReadFile(path + ".txt")
				if err != nil {
					add("The file " + f.Name + " was attached, but is gone.")
					continue
				}
				l.Docs = append(l.Docs, ai.Doc{Name: f.Name, Text: string(b)})
			}
		}
		lines = append(lines, l)
	}
	slices.Reverse(lines)
	return
}

// extras gives f koboldcpp for itself.
func (a *App) extras(ctx context.Context, can func(backend.Caps) bool, missing error, f func(voice) error) error {
	b, conn, err := a.online()
	if err != nil {
		return err
	}
	v, ok := b.(voice)
	if !ok || !can(conn.Caps) {
		return missing
	}
	if err := a.gate.acquire(ctx, prioPerson); err != nil {
		return err
	}
	defer a.gate.release()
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

// Voices lists who can read aloud.
func (a *App) Voices(ctx context.Context) (list []string, err error) {
	b, conn, err := a.online()
	if err != nil {
		return nil, err
	}
	v, ok := b.(voice)
	if !ok || !conn.Caps.Speak {
		return nil, errNoVoice
	}
	return v.Voices(ctx) // it answers while busy
}

// Aloud reads a message, and returns a WAV file.
func (a *App) Aloud(ctx context.Context, id, message, voiceName string) ([]byte, error) {
	c, err := a.Chat(id)
	if err != nil {
		return nil, err
	}
	i := c.find(message)
	if i < 0 {
		return nil, errors.New("that message no longer exists")
	}
	pieces := ai.Breaths(ai.Aloud(c.Messages[i].text()), 400)
	if len(pieces) == 0 {
		return nil, errors.New("there is nothing to read aloud in this answer")
	}
	var parts [][]byte
	err = a.extras(ctx, func(c backend.Caps) bool { return c.Speak }, errNoVoice, func(v voice) error {
		for _, p := range pieces {
			wav, err := v.Speak(ctx, p, voiceName)
			if err != nil {
				return err
			}
			parts = append(parts, wav)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return joinWAV(parts)
}

// ExportChat writes a whole chat as Markdown.
func (a *App) ExportChat(id string) (text, name string, err error) {
	c, err := a.Chat(id)
	if err != nil {
		return "", "", err
	}
	a.mu.Lock()
	me := a.prefs.Me.actor().Name
	a.mu.Unlock()
	title := c.Title
	if title == "" {
		title = "New chat"
	}
	var out strings.Builder
	out.WriteString("# " + title + "\n")
	var found []backend.Found
	for _, m := range c.Messages {
		who := me
		switch {
		case m.Picture:
			out.WriteString("\n*(A picture was drawn here.)*\n")
			continue
		case m.Who == Assistant:
			who = "Assistant"
		case m.Who != "":
			who = a.nameOf(c, m.Who)
		case c.Kind == Assistant:
			who = "You"
		}
		out.WriteString("\n## " + who + "\n\n")
		for _, f := range m.Files {
			out.WriteString("*(Attached: " + f.Name + ")*\n\n")
			if f.Said != "" {
				out.WriteString("> " + strings.ReplaceAll(f.Said, "\n", "\n> ") + "\n\n")
			}
		}
		if t := m.text(); t != "" {
			out.WriteString(t + "\n")
		}
		if m.Who == "" {
			found = m.Found
			continue
		}
		for i, f := range found {
			if i == 0 {
				out.WriteString("\nSources:\n\n")
			}
			out.WriteString(fmt.Sprintf("%d. %s <%s>\n", i+1, f.Title, f.URL))
		}
		found = nil
	}
	return out.String(), library.Slug(title) + ".md", nil
}
