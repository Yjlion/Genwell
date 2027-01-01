package ai

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/cards"
)

// Actor is a character as the text model needs to know them.
type Actor struct {
	Name, About, Personality, Examples string
	Lore                               cards.Lore
}

// Line is one message of a chat. Who is a name.
type Line struct{ Who, Text string }

// Talk is a chat, of which Speaker is to write the next message.
type Talk struct {
	Speaker  Actor
	Others   []Actor // further characters in the room
	Me       Actor   // the person
	Scenario string
	Memory   string // what happened before Lines
	Lines    []Line
	Lore     cards.Lore // what this chat has established
	Length   string     // short, long, or empty for normal
	Mood     string     // calm, creative, or empty for normal
	Note     string     // how to go on, in the person's words
}

// lengths are what to write, and the tokens it may take.
var lengths = map[string]struct {
	what   string
	tokens int
}{
	"short": {"one message of a few sentences, in a single paragraph", 250},
	"":      {"one message of one to three short paragraphs", 700},
	"long":  {"one long message of four to seven paragraphs, with plenty of detail", 1400},
}

var moods = map[string]float64{"calm": 0.6, "": 0.9, "creative": 1.1}

const (
	unknownContext = 4096 // the least a text model is likely to have
)

var (
	charRe = regexp.MustCompile(`(?i)\{\{char\}\}|<bot>`)
	userRe = regexp.MustCompile(`(?i)\{\{user\}\}|<user>`)
)

// Names fills in the placeholders that character descriptions use.
func Names(text, char, user string) string {
	text = charRe.ReplaceAllLiteralString(text, char)
	return userRe.ReplaceAllLiteralString(text, user)
}

// Tokens is a cautious guess, because every model counts differently.
func Tokens(s string) int {
	plain := 0
	for _, r := range s {
		if r < unicode.MaxASCII {
			plain++
		}
	}
	return plain/3 + (utf8.RuneCountInString(s) - plain) + 4
}

// Reply is the request for the next message. dropped says how many of the
// oldest lines did not fit, and full how much of the room is used (0 to 1).
func (t Talk) Reply(context int) (r backend.ChatRequest, dropped int, full float64) {
	name, me := t.Speaker.Name, t.Me.Name
	length, ok := lengths[t.Length]
	if !ok {
		length = lengths[""]
	}
	if context <= 0 {
		context = unknownContext
	}
	fill := func(s string) string { return strings.TrimSpace(Names(s, name, me)) }
	var sys strings.Builder
	part := func(title, text string) {
		if text = strings.TrimSpace(text); text != "" {
			sys.WriteString("\n\n" + title + "\n" + text)
		}
	}
	sys.WriteString("This is a role-play chat. You are " + name + ", and you write only " + name + "'s next message. " +
		"Stay in character, and use " + name + "'s own way of speaking. Write what " + name + " says, and put what they do between *asterisks*. " +
		"Move things along instead of repeating what was said. Never speak, act or decide for " + me + others(t.Others) + ". Write " + length.what + ", in the language of the chat.")
	part("About "+name+":", fill(t.Speaker.About))
	part("Personality of "+name+":", fill(t.Speaker.Personality))
	for _, o := range t.Others {
		part("Also here: "+o.Name, Names(o.About+"\n"+o.Personality, o.Name, me))
	}
	part("About "+me+":", fill(t.Me.About))
	part("The situation:", fill(t.Scenario))
	part("What happened earlier:", t.Memory)
	part("Examples of how "+name+" talks. They are not part of this chat:", fill(t.Speaker.Examples))
	// Last, because it changes most: a server keeps what it has read up to the
	// first difference.
	world, _ := t.lore(context)
	part("What is true in this world:", world)
	r.System = sys.String()

	note := ""
	if s := fill(t.Note); s != "" {
		note = "\n\n(How to go on. This is not part of the story, so do not mention it: " + s + ")"
	}
	r.MaxTokens = min(length.tokens, context/4)
	room := max(context-r.MaxTokens-Tokens(r.System)-Tokens(note)+Tokens("")-context/20, 200)
	used, from := 0, len(t.Lines)
	for i := len(t.Lines) - 1; i >= 0; i-- {
		n := Tokens(t.Lines[i].Text) + 6
		if used+n > room && from < len(t.Lines) {
			break
		}
		used, from = used+n, i
	}
	dropped = from

	// Some models insist on strict turns, starting and ending with the person.
	turns := []backend.Turn{{Text: "(The chat begins.)"}}
	for i, l := range t.Lines[from:] {
		mine, text := l.Who == name, l.Text
		if !mine && (len(t.Others) > 0 || l.Who != me) {
			text = l.Who + ": " + text
		}
		last := &turns[len(turns)-1]
		switch {
		case i == 0 && !mine:
			last.Text = text
		case last.Model == mine:
			last.Text += "\n\n" + text
		default:
			turns = append(turns, backend.Turn{Model: mine, Text: text})
		}
	}
	if last := turns[len(turns)-1]; last.Model {
		turns = append(turns, backend.Turn{Text: "(" + name + " goes on.)" + note})
	} else if len(t.Others) > 0 {
		turns[len(turns)-1].Text += note + "\n\n(Now write " + name + "'s message.)"
	} else {
		turns[len(turns)-1].Text += note
	}
	r.Turns, r.User = turns[:len(turns)-1], turns[len(turns)-1].Text
	r.Stop = []string{"\n" + me + ":"}
	for _, o := range t.Others {
		if len(r.Stop) < 4 { // services allow only a few
			r.Stop = append(r.Stop, "\n"+o.Name+":")
		}
	}
	if r.Temperature, ok = moods[t.Mood]; !ok {
		r.Temperature = moods[""]
	}
	return r, dropped, float64(used) / float64(room)
}

func others(list []Actor) string {
	out := ""
	for _, o := range list {
		out += " or " + o.Name
	}
	return out
}

var openThink = regexp.MustCompile(`(?s)<think(?:ing)?>.*$`)

// LoreUsed names the entries of lorebooks that Reply shows the model.
func (t Talk) LoreUsed(context int) []string {
	if context <= 0 {
		context = unknownContext
	}
	_, used := t.lore(context)
	return used
}

// Clean turns what the model has written so far into a message. over means it
// began to speak for somebody else, so the rest is not wanted.
func (t Talk) Clean(text string) (out string, over bool) {
	text = openThink.ReplaceAllString(thinkRe.ReplaceAllString(text, ""), "")
	text = strings.TrimSpace(text)
	for _, p := range []string{t.Speaker.Name + ":", "**" + t.Speaker.Name + ":**", "**" + t.Speaker.Name + "**:"} {
		if len(text) >= len(p) && strings.EqualFold(text[:len(p)], p) {
			text = strings.TrimSpace(text[len(p):])
		}
	}
	for _, o := range append([]Actor{t.Me}, t.Others...) {
		for _, p := range []string{o.Name + ":", "**" + o.Name + ":**", "**" + o.Name + "**:"} {
			if i := strings.Index("\n"+text, "\n"+p); o.Name != "" && i >= 0 {
				text, over = strings.TrimSpace(text[:max(0, i-1)]), true
			}
		}
	}
	return text, over
}

// Remember shortens lines to what matters later on, together with what was
// remembered before.
func Remember(ctx context.Context, c Chatter, memory string, lines []Line) (string, error) {
	var user strings.Builder
	if memory != "" {
		user.WriteString("Summary so far:\n" + memory + "\n\n")
	}
	user.WriteString("What happened next:\n")
	for _, l := range lines {
		user.WriteString(l.Who + ": " + l.Text + "\n")
	}
	var out struct {
		Summary string `json:"summary"`
	}
	err := ask(ctx, c, backend.ChatRequest{
		System: `You keep the memory of a role-play chat. Write a new summary that replaces the old one and covers everything up to now, at most 250 words. ` +
			`Keep facts that matter later: who people are to each other, promises, plans, secrets, injuries, objects, places, and how things stand at the end. Leave out small talk. ` +
			`Write in the past tense and the third person, in the language of the chat. Put it in "summary".`,
		User:      user.String(),
		Schema:    schema(`{"type":"object","properties":{"summary":{"type":"string"}},"required":["summary"]}`),
		MaxTokens: 700, Temperature: 0.3,
	}, &out, func() error {
		if strings.TrimSpace(out.Summary) == "" {
			return errors.New("empty summary")
		}
		return nil
	})
	return strings.TrimSpace(out.Summary), err
}
