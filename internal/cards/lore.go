package cards

import (
	"encoding/json"
	"strings"
)

// Lore is one entry of a lorebook: something that is only told to the text
// model when it matters.
type Lore struct {
	Name   string   `json:"name"`
	Keys   []string `json:"keys"`           // any of these words brings it up
	Also   []string `json:"also,omitempty"` // but only together with one of these, if there are any
	Text   string   `json:"text"`
	Always bool     `json:"always,omitempty"`
	Off    bool     `json:"off,omitempty"`
	// Auto: written by Genwell during a chat, which may still change it.
	Auto bool `json:"auto,omitempty"`
	// Extra is what else a card says about it, given back when it is exported.
	Extra map[string]json.RawMessage `json:"extra,omitempty"`
}

const bookKey = "character_book"

// TakeLore moves the entries of an imported lorebook from Extra to Lore, and
// reports whether there were any. What else the book says stays in Extra.
func (c *Character) TakeLore() bool {
	var book map[string]json.RawMessage
	var entries []map[string]json.RawMessage
	if json.Unmarshal(c.Extra[bookKey], &book) != nil || json.Unmarshal(book["entries"], &entries) != nil || len(entries) == 0 {
		return false
	}
	for _, e := range entries {
		if e == nil {
			continue
		}
		var l Lore
		take := func(key string, to any) {
			if json.Unmarshal(e[key], to) == nil {
				delete(e, key)
			}
		}
		on, selective, comment := true, false, ""
		take("name", &l.Name)
		_ = json.Unmarshal(e["comment"], &comment)
		if l.Name == "" {
			l.Name = comment
		}
		if l.Name == comment {
			delete(e, "comment")
		}
		take("keys", &l.Keys)
		take("content", &l.Text)
		take("constant", &l.Always)
		take("enabled", &on)
		if take("selective", &selective); selective {
			take("secondary_keys", &l.Also)
		}
		l.Off, l.Extra = !on, e
		c.Lore = append(c.Lore, l)
	}
	delete(book, "entries")
	extra := map[string]json.RawMessage{} // the old one may be shared
	for k, v := range c.Extra {
		extra[k] = v
	}
	extra[bookKey], _ = json.Marshal(book)
	c.Extra = extra
	return true
}

// book is the lorebook as cards have it, or nil if there is none.
func (c Character) book() map[string]any {
	if len(c.Lore) == 0 {
		return nil
	}
	book := map[string]any{"extensions": map[string]any{}}
	_ = json.Unmarshal(c.Extra[bookKey], &book)
	entries := []any{}
	for i, l := range c.Lore {
		keys := l.Keys
		if keys == nil {
			keys = []string{}
		}
		e := map[string]any{"extensions": map[string]any{}, "insertion_order": i, "comment": l.Name}
		for k, v := range l.Extra {
			e[k] = v
		}
		e["name"], e["keys"], e["content"] = l.Name, keys, l.Text
		e["constant"], e["enabled"], e["selective"] = l.Always, !l.Off, len(l.Also) > 0
		if len(l.Also) > 0 {
			e["secondary_keys"] = l.Also
		}
		entries = append(entries, e)
	}
	book["entries"] = entries
	return book
}

// Same reports whether two names mean the same entry.
func (l Lore) Same(name string) bool {
	return strings.EqualFold(strings.TrimSpace(l.Name), strings.TrimSpace(name))
}
