package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/library"
)

// Me is how characters know the person.
type Me struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

func (m Me) actor() ai.Actor {
	name := trim(m.Name)
	if name == "" {
		name = "You"
	}
	return ai.Actor{Name: name, About: m.About}
}

// Persona is another way for characters to know the person, for some chats.
type Persona struct {
	ID string `json:"id"`
	Me
}

// me is who the person is in a chat. It must be called with a.mu held.
func (a *App) me(c Chat) Me {
	for _, p := range a.prefs.Personas {
		if p.ID == c.Persona {
			return p.Me
		}
	}
	return a.prefs.Me
}

// Message is one entry of a chat.
type Message struct {
	ID      string    `json:"id"`
	Who     string    `json:"who"`               // character ID, or empty for the person
	Texts   []string  `json:"texts"`             // regenerated answers are kept
	At      int       `json:"at"`                // which of them counts
	Picture bool      `json:"picture,omitempty"` // drawn, with this ID as its batch
	Created time.Time `json:"created"`

	// Only in regular chats.
	Files []Attachment    `json:"files,omitempty"`
	Draw  bool            `json:"draw,omitempty"`  // asked for a picture
	Web   bool            `json:"web,omitempty"`   // to be answered from the web
	Query string          `json:"query,omitempty"` // what was searched for
	Found []backend.Found `json:"found,omitempty"`
	Note  string          `json:"note,omitempty"` // what the model did not get to see

	// Only in roleplay: the entries of lorebooks that the model was shown.
	Lore []string `json:"lore,omitempty"`
}

func (m Message) text() string {
	if m.At < 0 || m.At >= len(m.Texts) {
		return ""
	}
	return m.Texts[m.At]
}

// ChatInfo is what the list of chats shows.
type ChatInfo struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind,omitempty"` // empty for roleplay, which came first
	Title     string            `json:"title"`
	Members   []string          `json:"members"` // character IDs
	Names     map[string]string `json:"names"`   // for when a character is deleted
	Scenario  string            `json:"scenario"`
	TakeTurns bool              `json:"takeTurns"` // everybody answers each message
	Style     string            `json:"style"`     // of its pictures
	Memory    string            `json:"memory"`
	OwnMemory bool              `json:"ownMemory"` // edited by the person
	Upto      string            `json:"upto"`      // the last message Memory covers
	Orders    string            `json:"instructions,omitempty"`
	Persona   string            `json:"persona,omitempty"`  // empty = Prefs.Me
	Length    string            `json:"length,omitempty"`   // of replies: short or long
	Mood      string            `json:"mood,omitempty"`     // calm or creative
	Note      string            `json:"note,omitempty"`     // how to go on
	Book      json.RawMessage   `json:"book"`               // the lorebook of this chat, as in a card
	AutoLore  bool              `json:"autoLore"`           // Genwell adds to Book by itself
	LoreUpto  string            `json:"loreUpto,omitempty"` // the last message that was looked through for Book
	LoreGone  []string          `json:"loreGone,omitempty"` // entries the person removed, by name
	Created   time.Time         `json:"created"`
	Updated   time.Time         `json:"updated"`
}

// Chat is a conversation with one or more characters, or a regular one. The store hands out
// copies that share Messages, so changes always go through a new slice.
type Chat struct {
	ChatInfo
	Messages []Message `json:"messages"`
}

// reply is a message being written.
type reply struct {
	view   replyView
	cancel context.CancelFunc
}

type replyView struct {
	Chat    string `json:"chat"`
	Who     string `json:"who"`
	Message string `json:"message,omitempty"` // being written anew
	Text    string `json:"text"`
	Step    string `json:"step,omitempty"` // what is done before writing
}

var (
	errNoChat  = errors.New("that chat no longer exists")
	errWriting = errors.New("a reply is still being written. Stop it first")
)

func (a *App) chatList() []ChatInfo {
	list := []ChatInfo{}
	for _, c := range a.chats.List() {
		list = append(list, c.ChatInfo)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Updated.After(list[j].Updated) })
	return list
}

// replyViews must be called with a.mu held.
func (a *App) replyViews() []replyView {
	out := []replyView{}
	for _, r := range a.replies {
		out = append(out, r.view)
	}
	return out
}

// Chat returns a whole conversation.
func (a *App) Chat(id string) (Chat, error) {
	c, ok := a.chats.Get(id)
	if !ok {
		return c, errNoChat
	}
	return c, nil
}

// changeChat applies f to a copy and saves it. It must be called with a.mu held.
func (a *App) changeChat(id string, f func(*Chat) error) error {
	c, ok := a.chats.Get(id)
	if !ok {
		return errNoChat
	}
	c.Messages = slices.Clone(c.Messages)
	if err := f(&c); err != nil {
		return err
	}
	c.Updated = time.Now()
	if a.chats.Put(id, c) != nil {
		return errors.New("the chat could not be saved")
	}
	a.emit("chat", c.ChatInfo)
	return nil
}

func (a *App) emitMessage(chat string, m Message) {
	a.emit("message", map[string]any{"chat": chat, "message": m})
}

// NewChat starts a conversation with the greeting of the first character.
func (a *App) NewChat(members []string, persona string) (string, error) {
	c := Chat{ChatInfo: ChatInfo{ID: library.NewID(), Persona: persona, Created: time.Now(), TakeTurns: true}, Messages: []Message{}}
	if err := a.setMembers(&c, members); err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	me := a.me(c).actor()
	first, _ := a.people.Get(members[0])
	if len(members) == 1 {
		c.Scenario = ai.Names(first.Scenario, first.Name, me.Name)
	}
	m := Message{ID: library.NewID(), Who: first.ID, Created: time.Now()}
	for _, g := range append([]string{first.Greeting}, first.Greetings...) {
		if g = trim(ai.Names(g, first.Name, me.Name)); g != "" {
			m.Texts = append(m.Texts, g)
		}
	}
	if len(m.Texts) > 0 {
		c.Messages = append(c.Messages, m)
	}
	c.Updated = time.Now()
	if a.chats.Put(c.ID, c) != nil {
		return "", errors.New("the chat could not be saved")
	}
	a.emit("chat", c.ChatInfo)
	return c.ID, nil
}

func (a *App) setMembers(c *Chat, members []string) error {
	if len(members) == 0 {
		return errors.New("choose a character first")
	}
	if len(members) > 8 {
		return errors.New("a chat can have at most 8 characters")
	}
	names := map[string]string{}
	for k, v := range c.Names { // of those who have left, too
		names[k] = v
	}
	var title []string
	for _, id := range members {
		p, ok := a.people.Get(id)
		if !ok && names[id] == "" {
			return errNoCharacter
		}
		if ok {
			names[id] = named(p.Name)
		}
		title = append(title, names[id])
	}
	if c.Title == "" {
		c.Title = short(strings.Join(title, ", "))
	}
	c.Members, c.Names = slices.Clone(members), names
	return nil
}

func named(s string) string {
	if s = trim(s); s == "" {
		return "Unnamed"
	}
	return s
}

// ChatChange is what a person can set for a chat. Nil means unchanged.
type ChatChange struct {
	Title     *string     `json:"title"`
	Members   []string    `json:"members"`
	Scenario  *string     `json:"scenario"`
	TakeTurns *bool       `json:"takeTurns"`
	Style     *string     `json:"style"`
	Memory    *string     `json:"memory"`
	Orders    *string     `json:"instructions"`
	Persona   *string     `json:"persona"`
	Length    *string     `json:"length"`
	Mood      *string     `json:"mood"`
	Note      *string     `json:"note"`
	AutoLore  *bool       `json:"autoLore"`
	Lore      *BookChange `json:"lore"`
}

// ChangeChat applies it.
func (a *App) ChangeChat(id string, r ChatChange) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.changeChat(id, func(c *Chat) error {
		if r.Title != nil && trim(*r.Title) != "" {
			c.Title = short(*r.Title)
		}
		if r.Scenario != nil {
			c.Scenario = *r.Scenario
		}
		if r.TakeTurns != nil {
			c.TakeTurns = *r.TakeTurns
		}
		if r.Style != nil {
			c.Style = *r.Style
		}
		if r.Memory != nil {
			a.stopRecall(id) // or it would be overwritten in a moment
			c.Memory, c.OwnMemory = trim(*r.Memory), trim(*r.Memory) != ""
		}
		if r.Orders != nil {
			c.Orders = trim(*r.Orders)
		}
		if r.AutoLore != nil {
			if c.AutoLore = *r.AutoLore; !c.AutoLore {
				a.stopRecall(id)
			}
		}
		if r.Lore != nil {
			if err := r.Lore.apply(c); err != nil {
				return err
			}
		}
		if r.Persona != nil {
			c.Persona = *r.Persona
		}
		for _, x := range []struct {
			to      *string
			now     *string
			allowed []string
		}{{&c.Length, r.Length, []string{"", "short", "long"}}, {&c.Mood, r.Mood, []string{"", "calm", "creative"}}} {
			if x.now != nil && slices.Contains(x.allowed, *x.now) {
				*x.to = *x.now
			}
		}
		if r.Note != nil {
			c.Note = *r.Note
		}
		if r.Members != nil && c.Kind == "" {
			return a.setMembers(c, r.Members)
		}
		return nil
	})
}

// Say adds a message from the person. Alone with one character, or when taking
// turns, it is answered at once.
func (a *App) Say(id, text string) error {
	if text = trim(text); text == "" {
		return errors.New("write something first")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.replies[id] != nil {
		return errWriting
	}
	if c, _ := a.chats.Get(id); c.Kind == Assistant {
		return errKind
	}
	m := Message{ID: library.NewID(), Texts: []string{text}, Created: time.Now()}
	var next []string
	if err := a.changeChat(id, func(c *Chat) error {
		c.Messages = append(c.Messages, m)
		if len(c.Members) == 1 || c.TakeTurns {
			next = c.Members
		}
		return nil
	}); err != nil {
		return err
	}
	a.emitMessage(id, m)
	if len(next) > 0 {
		a.startReply(id, next, "")
	}
	return nil
}

// Speak lets one character write the next message.
func (a *App) Speak(id, who string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chats.Get(id)
	switch {
	case !ok:
		return errNoChat
	case a.replies[id] != nil:
		return errWriting
	case c.Kind == Assistant && who == Assistant:
	case !slices.Contains(c.Members, who):
		return errors.New("that character is not in this chat")
	}
	a.startReply(id, []string{who}, "")
	return nil
}

// Regenerate writes another version of the last message.
func (a *App) Regenerate(id, message string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chats.Get(id)
	if !ok {
		return errNoChat
	}
	if a.replies[id] != nil {
		return errWriting
	}
	for i := len(c.Messages) - 1; i >= 0; i-- {
		m := c.Messages[i]
		if m.Picture {
			continue
		}
		if m.ID != message || m.Who == "" {
			break
		}
		a.startReply(id, []string{m.Who}, m.ID)
		return nil
	}
	return errors.New("only the last answer can be written again")
}

// StopReply ends the reply being written. What is there so far is kept.
func (a *App) StopReply(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r := a.replies[id]; r != nil {
		r.cancel()
	}
}

// ChangeMessage edits a message, or chooses another of its versions.
func (a *App) ChangeMessage(id, message string, text *string, at *int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.changeMessage(id, message, text, at)
}

// changeMessage must be called with a.mu held.
func (a *App) changeMessage(id, message string, text *string, at *int) error {
	if a.replies[id] != nil {
		return errWriting
	}
	var out Message
	err := a.changeChat(id, func(c *Chat) error {
		i := c.find(message)
		if i < 0 || c.Messages[i].Picture {
			return errors.New("that message no longer exists")
		}
		m := &c.Messages[i]
		m.Texts = slices.Clone(m.Texts)
		if at != nil && *at >= 0 && *at < len(m.Texts) {
			m.At = *at
		}
		if text != nil {
			if trim(*text) == "" {
				return errors.New("the message is empty. Delete it instead")
			}
			m.Texts[m.At] = trim(*text)
		}
		a.forget(c, i)
		out = *m
		return nil
	})
	if err == nil {
		a.emitMessage(id, out)
	}
	return err
}

func (c *Chat) find(message string) int {
	return slices.IndexFunc(c.Messages, func(m Message) bool { return m.ID == message })
}

// forget drops a summary that covers message i, which is about to change. It is
// written anew once it is needed. The person's own is never thrown away.
func (a *App) forget(c *Chat, i int) {
	a.stopRecall(c.ID)
	if upto := c.find(c.Upto); !c.OwnMemory && !c.Messages[i].Picture && i <= upto {
		c.Memory, c.Upto = "", ""
	}
}

// lines are the messages not yet covered by the memory, up to the one with
// the given ID. It must be called with a.mu held.
func (a *App) lines(c Chat, until string) (out []ai.Line, ids []string) {
	me := a.me(c).actor().Name
	for _, m := range c.Messages[c.find(c.Upto)+1:] {
		if m.ID == until {
			break
		}
		if m.Picture || m.text() == "" {
			continue
		}
		who := me
		if m.Who != "" {
			who = a.nameOf(c, m.Who)
		}
		out, ids = append(out, ai.Line{Who: who, Text: m.text()}), append(ids, m.ID)
	}
	return
}

func (a *App) nameOf(c Chat, id string) string {
	if p, ok := a.people.Get(id); ok {
		return named(p.Name)
	}
	return named(c.Names[id])
}

// talk must be called with a.mu held.
func (a *App) talk(c Chat, who, until string) (ai.Talk, error) {
	t := ai.Talk{Me: a.me(c).actor(), Scenario: c.Scenario, Memory: c.Memory, Length: c.Length, Mood: c.Mood, Note: c.Note}
	found := false
	for _, id := range append(slices.Clone(c.Members), who) {
		p, ok := a.people.Get(id)
		if !ok || (id == who && found) {
			continue
		}
		act := ai.Actor{Name: named(p.Name), About: p.About, Personality: p.Personality, Examples: p.Examples, Lore: p.Lore()}
		if id == who {
			t.Speaker, found = act, true
		} else {
			t.Others = append(t.Others, act)
		}
	}
	if !found {
		return t, errors.New("this character was deleted, so they cannot answer any more")
	}
	t.Lines, _ = a.lines(c, until)
	t.Lore = cards.ReadLore(c.Book)
	return t, nil
}

// startReply must be called with a.mu held and no reply being written.
func (a *App) startReply(id string, who []string, message string) {
	a.stopRecall(id)
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Minute)
	r := &reply{view: replyView{Chat: id, Who: who[0], Message: message}, cancel: cancel}
	a.replies[id] = r
	a.emit("reply", r.view)
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer cancel()
		var err error
		for _, w := range who {
			if err = a.answer(ctx, r, w, message); err != nil || ctx.Err() != nil {
				break
			}
		}
		stopped := errors.Is(ctx.Err(), context.Canceled)
		a.mu.Lock()
		delete(a.replies, id)
		note := map[string]string{"chat": id}
		if err != nil && !stopped {
			note["error"] = err.Error()
		}
		a.emit("reply-gone", note)
		if err == nil && !stopped {
			a.startRecall(id)
		}
		a.mu.Unlock()
	}()
}

// answer writes one message and stores it, even if it is stopped half way.
func (a *App) answer(ctx context.Context, r *reply, who, message string) error {
	a.mu.Lock()
	r.view.Who, r.view.Text = who, ""
	a.emit("reply", r.view)
	a.mu.Unlock()
	b, conn, err := a.online()
	if err != nil {
		return err
	}
	if !conn.Caps.Text {
		return conn.needs("chatting needs a text model in koboldcpp, or an online service under Connection")
	}
	id := r.view.Chat
	l := &lease{prio: prioPerson}
	defer l.off()
	a.mu.Lock()
	c, ok := a.chats.Get(id)
	model, g := a.think(), a.gates()
	a.mu.Unlock()
	if !ok {
		return errNoChat
	}
	var req backend.ChatRequest
	var note string
	var lore []string
	var clean func(string) (string, bool)
	if c.Kind == Assistant {
		if req, note, err = a.assist(ctx, r, id, message, b, conn, model, l, g); err != nil {
			return err
		}
		clean = func(s string) (string, bool) { return ai.Answer(s), false }
	} else {
		if err := l.on(ctx, g.write); err != nil {
			return err
		}
		a.mu.Lock()
		if c, ok = a.chats.Get(id); !ok { // it may have waited long
			a.mu.Unlock()
			return errNoChat
		}
		talk, err := a.talk(c, who, message)
		a.mu.Unlock()
		if err != nil {
			return err
		}
		req, _, _ = talk.Reply(conn.Caps.Context)
		lore = talk.LoreUsed(conn.Caps.Context)
		clean = talk.Clean
	}
	req.Talk = true

	// Once it speaks for somebody else, there is no point in reading on.
	inner, stop := context.WithCancel(ctx)
	defer stop()
	var raw strings.Builder
	var shown time.Time
	over := false
	_, err = model.Stream(inner, req, func(piece string) {
		if over {
			return
		}
		raw.WriteString(piece)
		if !strings.Contains(piece, ":") && time.Since(shown) < 80*time.Millisecond {
			return
		}
		shown = time.Now()
		text, end := clean(raw.String())
		if over = end && text != ""; over {
			stop()
		}
		a.mu.Lock()
		r.view.Text = text
		a.emit("reply", r.view)
		a.mu.Unlock()
	})
	if over && ctx.Err() == nil {
		err = nil
	}
	text, _ := clean(raw.String())
	if text == "" {
		if err == nil {
			err = errors.New("the text model gave an empty reply. Try again")
		}
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	m := Message{ID: library.NewID(), Who: who, Texts: []string{text}, Note: note, Lore: lore, Created: time.Now()}
	saved := a.changeChat(id, func(c *Chat) error {
		if i := c.find(message); message != "" && i >= 0 {
			m = c.Messages[i]
			m.Texts = append(slices.Clone(m.Texts), text)
			m.At, m.Note, m.Lore = len(m.Texts)-1, note, lore
			c.Messages[i] = m
		} else {
			c.Messages = append(c.Messages, m)
		}
		return nil
	})
	if errors.Is(saved, errNoChat) { // deleted meanwhile
		return nil
	}
	a.emitMessage(id, m)
	r.view.Text = ""
	if err == nil {
		err = saved
	}
	return err
}

// stopRecall must be called with a.mu held.
func (a *App) stopRecall(id string) {
	if stop := a.recalls[id]; stop != nil {
		stop()
		delete(a.recalls, id)
	}
}

// fullEnough is how much of the model's room may be used before older messages
// are summarised.
const fullEnough = 0.7

// startRecall looks after what a chat remembers, once it is quiet. It must be
// called with a.mu held.
func (a *App) startRecall(id string) {
	c, ok := a.chats.Get(id)
	if !ok || c.Kind != "" || len(c.Members) == 0 || a.conn.Status != "online" {
		return
	}
	var work []func(context.Context, ai.Chatter)
	for _, f := range []func(context.Context, ai.Chatter){a.summing(c), a.learning(c)} {
		if f != nil {
			work = append(work, f)
		}
	}
	if len(work) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	a.recalls[id] = cancel
	model, gate := a.think(), a.gates().write
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer cancel()
		for _, f := range work {
			if gate.acquire(ctx, prioAutoCheck) != nil {
				break
			}
			f(ctx, model)
			gate.release()
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if ctx.Err() == nil { // otherwise there may be another one already
			delete(a.recalls, id)
		}
	}()
}

// summing summarises older messages if they are about to be forgotten, and is
// nil if they are not. It must be called with a.mu held.
func (a *App) summing(c Chat) func(context.Context, ai.Chatter) {
	talk, err := a.talk(c, c.Members[0], "")
	if err != nil {
		return nil
	}
	size := a.conn.Caps.Context
	if _, dropped, full := talk.Reply(size); dropped == 0 && full < fullEnough {
		return nil
	}
	lines, ids := a.lines(c, "")
	// The older half, but never more than the model can read at once.
	n, used := 0, 0
	if size <= 0 {
		size = 4096
	}
	for n < len(lines)-2 && n < (len(lines)+1)/2 {
		t := ai.Tokens(lines[n].Text) + 6
		if n > 0 && used+t > size/2 {
			break
		}
		used, n = used+t, n+1
	}
	if n == 0 {
		return nil
	}
	return func(ctx context.Context, model ai.Chatter) {
		text, err := ai.Remember(ctx, model, c.Memory, lines[:n])
		a.mu.Lock()
		defer a.mu.Unlock()
		// The chat went on or was changed, or the oldest messages are left out
		// until it works.
		if ctx.Err() != nil || err != nil {
			return
		}
		_ = a.changeChat(c.ID, func(c *Chat) error {
			c.Memory, c.Upto = text, ids[n-1]
			return nil
		})
	}
}

// DrawScene puts a picture of what is happening into a chat.
func (a *App) DrawScene(id string) error {
	_, conn, err := a.online()
	if err != nil {
		return err
	}
	if !conn.Caps.Text {
		return conn.needs("this needs a text model in koboldcpp")
	}
	c, err := a.Chat(id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	c.Upto = "" // what was summarised can still be drawn
	lines, _ := a.lines(c, "")
	me := a.me(c)
	a.mu.Unlock()
	if len(lines) == 0 {
		return errors.New("nothing has happened in this chat yet")
	}
	scene := ""
	if c.Scenario != "" {
		scene = "(" + c.Scenario + ")\n"
	}
	for _, l := range lines[max(0, len(lines)-6):] {
		scene += l.Who + ": " + l.Text + "\n"
	}
	var cast []Player
	for _, m := range c.Members {
		if p, ok := a.people.Get(m); ok {
			look := p.Look
			if look == "" {
				look = p.About
			}
			cast = append(cast, Player{Name: named(p.Name), Look: look, Character: m})
			if c.Style == "" {
				c.Style = p.Style
			}
		}
	}
	if me.About != "" {
		cast = append(cast, Player{Name: me.actor().Name, Look: me.About})
	}
	m := Message{ID: library.NewID(), Texts: []string{}, Picture: true, Created: time.Now()}
	if c.Kind == Assistant {
		return errKind
	}
	if err := a.Draw(DrawRequest{App: inRoleplay, Owner: id, Batch: m.ID, Title: c.Title, Cast: cast, Scene: scene,
		Style: c.Style, Shape: "landscape", moment: true, urgent: true}); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.changeChat(id, func(c *Chat) error { c.Messages = append(c.Messages, m); return nil }); err != nil {
		return err
	}
	a.emitMessage(id, m)
	return nil
}
