package app

import (
	"sort"
	"strings"
	"unicode"
)

// Hit is a place in a chat where all the words were found.
type Hit struct {
	Chat    string `json:"chat"`
	Kind    string `json:"kind,omitempty"`
	Title   string `json:"title"`
	Message string `json:"message,omitempty"` // none if it is the title or who takes part
	Who     string `json:"who,omitempty"`
	Text    string `json:"text,omitempty"` // around the first word
}

const (
	mostHits   = 50
	hitsBefore = 40  // letters shown before the first word
	hitsLength = 160 // and in all
)

// Search looks for messages that have every word, in the version that is
// shown, and for chats that have them in their title or among those present.
func (a *App) Search(query string) []Hit {
	words := strings.Fields(strings.ToLower(query))
	hits := []Hit{}
	if len(words) == 0 {
		return hits
	}
	has := func(text string) bool {
		text = strings.ToLower(text)
		for _, w := range words {
			if !strings.Contains(text, w) {
				return false
			}
		}
		return true
	}
	list := a.chats.List()
	sort.Slice(list, func(i, j int) bool { return list[i].Updated.After(list[j].Updated) })
	for _, c := range list {
		title := c.Title
		if title == "" {
			title = "New chat"
		}
		names := title
		for _, m := range c.Members {
			names += "\n" + a.nameIn(c, m)
		}
		if has(names) {
			hits = append(hits, Hit{Chat: c.ID, Kind: c.Kind, Title: title})
		}
		for i := len(c.Messages) - 1; i >= 0; i-- { // the latest first
			m := c.Messages[i]
			if m.Picture || !has(m.text()) {
				continue
			}
			who := ""
			if m.Who != "" && m.Who != Assistant {
				who = a.nameIn(c, m.Who)
			}
			hits = append(hits, Hit{c.ID, c.Kind, title, m.ID, who, around(m.text(), words)})
			if len(hits) >= mostHits {
				return hits
			}
		}
	}
	return hits
}

// nameIn is what somebody in a chat is called, even if they were deleted.
func (a *App) nameIn(c Chat, id string) string {
	if p, ok := a.people.Get(id); ok && p.Name != "" {
		return p.Name
	}
	return c.Names[id]
}

// marks are what Markdown adds, and only get in the way in a short piece.
var marks = strings.NewReplacer("**", "", "#", "", "|", " ", "---", "", "`", "")

// around cuts out the part of a text where the first of the words is.
func around(text string, words []string) string {
	letters := []rune(strings.Join(strings.Fields(marks.Replace(text)), " "))
	small := make([]rune, len(letters)) // letter by letter, so that places stay the same
	for i, r := range letters {
		small[i] = unicode.ToLower(r)
	}
	at := len(letters)
	for _, w := range words {
		if i := strings.Index(string(small), w); i >= 0 {
			at = min(at, len([]rune(string(small)[:i])))
		}
	}
	if at == len(letters) {
		at = 0
	}
	from := max(0, at-hitsBefore)
	to := min(len(letters), from+hitsLength)
	out := string(letters[from:to])
	if from > 0 {
		out = "…" + out
	}
	if to < len(letters) {
		out += "…"
	}
	return out
}
