package cards

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Lore is a lorebook: notes about the world that are shown to the text model
// when a chat mentions them. It is read from the card each time, and never
// written, so that a card keeps everything Genwell does not know.
type Lore struct {
	Depth     int  // how many of the latest messages are searched, 0 = not said
	Budget    int  // tokens, 0 = not said
	Recursive bool // entries can bring up other entries
	Entries   []Entry
}

// Entry is one note.
type Entry struct {
	Name     string
	Text     string
	Always   bool
	Order    float64 // lower comes first in the prompt
	Priority float64 // higher is kept when there is too little room
	Depth    int     // instead of the book's

	keys, second, not []pattern
	logic             int // how second counts
}

// How the second keys count, numbered as in SillyTavern.
const (
	anyOfThem = iota
	notAll
	noneOfThem
	allOfThem
)

type pattern struct {
	word string
	fold bool // upper and lower case are the same
	re   *regexp.Regexp
}

const (
	maxEntries = 2000
	maxBook    = 5 << 20
)

type rawEntry struct {
	Keys      []string `json:"keys"`
	Second    []string `json:"secondary_keys"`
	Selective bool     `json:"selective"`
	Content   string   `json:"content"`
	Name      string   `json:"name"`
	Comment   string   `json:"comment"`
	Enabled   *bool    `json:"enabled"`
	Constant  bool     `json:"constant"`
	Case      bool     `json:"case_sensitive"`
	Regex     bool     `json:"use_regex"`
	Order     float64  `json:"insertion_order"`
	Priority  float64  `json:"priority"`
	Ext       struct {
		Depth int  `json:"scan_depth"`
		Logic int  `json:"selectiveLogic"`
		Case  bool `json:"case_sensitive"`
	} `json:"extensions"`
}

type rawBook struct {
	Depth     int               `json:"scan_depth"`
	Budget    int               `json:"token_budget"`
	Recursive bool              `json:"recursive_scanning"`
	Entries   []json.RawMessage `json:"entries"`
}

// Lore reads the book of a card. Entries that are switched off are left out.
func (c Character) Lore() Lore { return ReadLore(c.Extra["character_book"]) }

// ReadLore reads a book as it is in a card.
func ReadLore(raw json.RawMessage) (out Lore) {
	var book rawBook
	_ = json.Unmarshal(raw, &book) // a field of the wrong type is skipped, the rest is still read
	out = Lore{Depth: max(0, book.Depth), Budget: max(0, book.Budget), Recursive: book.Recursive}
	for i, raw := range book.Entries {
		if i >= maxEntries {
			break
		}
		var r rawEntry
		_ = json.Unmarshal(raw, &r)
		if r.Enabled != nil && !*r.Enabled {
			continue
		}
		e := Entry{Name: r.Name, Always: r.Constant, Order: r.Order, Priority: r.Priority, Depth: r.Ext.Depth, logic: r.Ext.Logic}
		for _, name := range append([]string{r.Comment}, r.Keys...) {
			if strings.TrimSpace(e.Name) == "" {
				e.Name = name
			}
		}
		see := func(list []string) (out []pattern) {
			for _, k := range list {
				if p, ok := compile(k, r.Case || r.Ext.Case, r.Regex); ok {
					out = append(out, p)
				}
			}
			return
		}
		e.keys = see(r.Keys)
		if r.Selective {
			e.second = see(r.Second)
		}
		on := true
		e.Text = decorators(r.Content, func(name, value string) {
			list := strings.Split(value, ",")
			switch name {
			case "activate":
				e.Always = true
			case "dont_activate":
				on = false
			case "scan_depth":
				e.Depth, _ = strconv.Atoi(value)
			case "additional_keys":
				e.keys = append(e.keys, see(list)...)
			case "exclude_keys":
				e.not = append(e.not, see(list)...)
			}
		})
		if on && e.Text != "" && (e.Always || len(e.keys) > 0) {
			out.Entries = append(out.Entries, e)
		}
	}
	return
}

// decorators takes the lines beginning with @@ off the top of an entry, which
// are instructions for the program and not for the model.
func decorators(text string, f func(name, value string)) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "@@") {
		if name, value, _ := strings.Cut(strings.TrimSpace(lines[0][2:]), " "); !strings.HasPrefix(name, "@") { // @@@ is what to do if the line before is unknown
			f(name, strings.TrimSpace(value))
		}
		lines = lines[1:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

var slashed = regexp.MustCompile(`(?s)^/(.+)/([a-z]*)$`)

// compile reads a key. ok is false for an empty one, and for a pattern that Go
// cannot use, such as one that looks ahead.
func compile(key string, exact, isPattern bool) (p pattern, ok bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return p, false
	}
	source, flags := key, ""
	if m := slashed.FindStringSubmatch(key); m != nil {
		source, isPattern = m[1], true
		for _, f := range m[2] {
			if strings.ContainsRune("ims", f) {
				flags += string(f)
			}
		}
	} else if isPattern && !exact {
		flags = "i"
	}
	if !isPattern {
		if !exact {
			key = strings.ToLower(key)
		}
		return pattern{word: key, fold: !exact}, true
	}
	if flags != "" {
		source = "(?" + flags + ")" + source
	}
	re, err := regexp.Compile(source)
	return pattern{re: re}, err == nil
}

// Unusable returns those keys that are patterns Genwell cannot use.
func Unusable(keys []string, isPattern bool) []string {
	out := []string{}
	for _, k := range keys {
		if _, ok := compile(k, false, isPattern); !ok && strings.TrimSpace(k) != "" {
			out = append(out, k)
		}
	}
	return out
}

func (p pattern) in(text, lower string) bool {
	switch {
	case p.re != nil:
		return p.re.MatchString(text)
	case p.fold:
		return strings.Contains(lower, p.word)
	}
	return strings.Contains(text, p.word)
}

// Matches reports whether text brings up the entry.
func (e Entry) Matches(text string) bool {
	lower := strings.ToLower(text)
	count := func(list []pattern) (n int) {
		for _, p := range list {
			if p.in(text, lower) {
				n++
			}
		}
		return
	}
	if count(e.keys) == 0 || count(e.not) > 0 {
		return false
	}
	if len(e.second) == 0 {
		return true
	}
	n := count(e.second)
	switch e.logic {
	case notAll:
		return n < len(e.second)
	case noneOfThem:
		return n == 0
	case allOfThem:
		return n == len(e.second)
	}
	return n > 0
}

// CheckBook makes sure that a book can be read.
func CheckBook(book json.RawMessage) (json.RawMessage, bool) {
	var b map[string]json.RawMessage
	var entries []map[string]json.RawMessage
	if len(book) > maxBook || json.Unmarshal(book, &b) != nil || json.Unmarshal(b["entries"], &entries) != nil || len(entries) > maxEntries {
		return nil, false
	}
	if b["extensions"] == nil { // required by the format
		b["extensions"] = json.RawMessage("{}")
		book, _ = json.Marshal(b)
	}
	return book, true
}

// SetLore replaces the lorebook with an edited one. null takes it away.
func (c *Character) SetLore(book json.RawMessage) bool {
	extra := map[string]json.RawMessage{} // copies share the old one
	for k, v := range c.Extra {
		extra[k] = v
	}
	if string(book) == "null" {
		delete(extra, "character_book")
	} else {
		var ok bool
		if extra["character_book"], ok = CheckBook(book); !ok {
			return false
		}
	}
	c.Extra = extra
	return true
}
