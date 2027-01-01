package ai

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/cards"
)

const (
	loreLines  = 6    // how many of the latest messages can bring up an entry
	loreTokens = 2000 // the most that entries may take up
)

// unspaced are the scripts that do not put spaces between words.
var unspaced = []*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar}

func partOfWord(r rune) bool {
	return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !unicode.In(r, unspaced...)
}

// mentions reports whether text, in lower case, has one of the words.
func mentions(text string, words []string) bool {
	for _, w := range words {
		if w = strings.ToLower(strings.TrimSpace(w)); w == "" {
			continue
		}
		first, _ := utf8.DecodeRuneInString(w)
		last, _ := utf8.DecodeLastRuneInString(w)
		for from := 0; ; {
			i := strings.Index(text[from:], w)
			if i < 0 {
				break
			}
			i += from
			before, _ := utf8.DecodeLastRuneInString(text[:i])
			after, _ := utf8.DecodeRuneInString(text[i+len(w):])
			if !(partOfWord(first) && partOfWord(before)) && !(partOfWord(last) && partOfWord(after)) {
				return true
			}
			_, n := utf8.DecodeRuneInString(text[i:])
			from = i + n
		}
	}
	return false
}

// relevant picks the entries that matter now, as many as fit: first those that
// always do, then those brought up last.
func relevant(all []cards.Lore, lines []Line, room int) []cards.Lore {
	recent := lines[max(0, len(lines)-loreLines):]
	whole := ""
	for _, l := range recent {
		whole += strings.ToLower(l.Text) + "\n"
	}
	rank := map[int]int{} // by place in all, lower is better
	for i, e := range all {
		if e.Off || strings.TrimSpace(e.Text) == "" {
			continue
		}
		if e.Always {
			rank[i] = 0
			continue
		}
		if len(e.Also) > 0 && !mentions(whole, e.Also) {
			continue
		}
		for n := len(recent) - 1; n >= 0; n-- {
			if mentions(strings.ToLower(recent[n].Text), e.Keys) {
				rank[i] = len(recent) - n
				break
			}
		}
	}
	var order []int
	for i := range all {
		if _, ok := rank[i]; ok {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return rank[a] - rank[b] })
	var fits []int
	for _, i := range order {
		if n := Tokens(all[i].Name + all[i].Text); n <= room {
			room -= n
			fits = append(fits, i)
		}
	}
	slices.Sort(fits)
	var out []cards.Lore
	for _, i := range fits {
		out = append(out, all[i])
	}
	return out
}

// known is what the entries tell the model. It goes beside the last message,
// because services charge less for a request that begins like the one before.
func (t Talk) known(context int) string {
	var out strings.Builder
	for _, e := range relevant(t.Lore, t.Lines, min(loreTokens, context/5)) {
		text := strings.TrimSpace(e.Text)
		if name := strings.TrimSpace(e.Name); name != "" {
			text = name + ": " + text
		}
		out.WriteString("\n- " + text)
	}
	if out.Len() == 0 {
		return ""
	}
	return "(Background that matters now. Use it, but do not recite it:" + out.String() + ")"
}

const loreRules = `An entry has a "name", a "text" of at most 60 words in the third person, and "keys": 2 to 5 single words or short names that somebody would use when talking about it, singular and plural. ` +
	`Good keys are specific: never use everyday words, and never the names of those who are in every chat. `

const loreSchema = `{"type":"object","properties":{"entries":{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"},"keys":{"type":"array","items":{"type":"string"}},"text":{"type":"string"}},"required":["name","keys","text"]}}},"required":["entries"]}`

// entries asks for some, at most most of them.
func entries(ctx context.Context, c Chatter, system, user string, most int, some bool) ([]cards.Lore, error) {
	var out struct {
		Entries *[]cards.Lore `json:"entries"`
	}
	var good []cards.Lore
	err := ask(ctx, c, backend.ChatRequest{System: system, User: user, Schema: schema(loreSchema), MaxTokens: 200 + 160*most, Temperature: 0.5}, &out, func() error {
		if out.Entries == nil {
			return errors.New("no entries")
		}
		good = nil
		for _, e := range *out.Entries {
			l := cards.Lore{Name: strings.TrimSpace(e.Name)}
			l.Text, _ = clip(strings.TrimSpace(e.Text), 400)
			for _, k := range e.Keys {
				if k = strings.TrimSpace(k); k != "" && len(l.Keys) < 8 {
					l.Keys = append(l.Keys, k)
				}
			}
			if l.Name != "" && l.Text != "" && len(l.Keys) > 0 && len(good) < most {
				good = append(good, l)
			}
		}
		if some && len(good) == 0 {
			return errors.New("no usable entries")
		}
		return nil
	})
	if errors.Is(err, ErrUnreadable) {
		err = errors.New("the text model's answer made no sense. Try again, or use a larger model")
	}
	return good, err
}

// Learn finds what a chat has established that is new, or different from the
// entries in have. Those in fixed, by name, are not to be touched.
func Learn(ctx context.Context, c Chatter, have []cards.Lore, fixed []string, lines []Line) ([]cards.Lore, error) {
	var user strings.Builder
	if len(have) > 0 {
		user.WriteString("Entries so far:\n")
		room := 2500
		for i := len(have) - 1; i >= 0; i-- {
			line := have[i].Name + ": " + have[i].Text
			if room -= Tokens(line); room < 0 {
				line = have[i].Name
			}
			user.WriteString("- " + line + "\n")
		}
		user.WriteString("\n")
	}
	if len(fixed) > 0 {
		user.WriteString("Do not write about these again:\n- " + strings.Join(fixed, "\n- ") + "\n\n")
	}
	user.WriteString("What happened in the chat:\n")
	for _, l := range lines {
		user.WriteString(l.Who + ": " + l.Text + "\n")
	}
	return entries(ctx, c, `You keep the lorebook of a role-play chat: short entries about things that may matter again much later, such as places, people who are not in the room, objects, groups, customs, promises and secrets. `+
		loreRules+`Write only what the chat has established, and only what is new or has changed, at most 5 entries. To change one, use exactly its name and write its whole text anew. `+
		`Leave out small talk, moods and passing actions. If nothing is worth keeping, answer with an empty list. Write in the language of the chat.`, user.String(), 5, false)
}

// Lorebook writes entries for the world of a character. have is their
// description, and names are the entries there are already.
func Lorebook(ctx context.Context, c Chatter, idea string, have map[string]string, names []string) ([]cards.Lore, error) {
	var user strings.Builder
	for _, f := range Fields {
		if text := strings.TrimSpace(have[f.ID]); text != "" && f.ID != "examples" {
			user.WriteString(f.ID + ":\n" + text + "\n\n")
		}
	}
	if idea = strings.TrimSpace(idea); idea != "" {
		user.WriteString("The idea:\n" + idea + "\n\n")
	}
	if user.Len() == 0 {
		return nil, errors.New("describe the character in a few words first")
	}
	if len(names) > 0 {
		user.WriteString("There are entries about these already. Write about other things:\n- " + strings.Join(names, "\n- "))
	}
	return entries(ctx, c, `You write the lorebook of a character for role-play: short entries about their world, which are only looked up when they come up. `+loreRules+
		`Write 8 entries about places, people, objects, groups, customs and events that are part of this character's life. Make them specific, agree with the description, add to it instead of repeating it, and leave something to find out. `+
		`Write in the language of the description.`, user.String(), 10, true)
}
