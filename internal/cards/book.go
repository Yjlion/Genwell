package cards

import (
	"crypto/rand"
	"encoding/json"
	"strings"
)

// Note is an entry as the text model writes it.
type Note struct {
	Name string   `json:"name"`
	Keys []string `json:"keys"`
	Text string   `json:"text"`
}

// mark is how Genwell knows an entry it wrote by itself. As long as the entry
// still says Text, nobody has changed it, and Genwell may.
type mark struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
}

// Item is what Genwell needs to know about an entry to add to a book.
type Item struct {
	Name, Text string
	First      string // the name Genwell gave it, if it did
	ID         string // empty if a person wrote it
	Open       bool   // Genwell may write it anew
	raw        json.RawMessage
}

// Is reports whether the entry is the one with that name.
func (i Item) Is(name string) bool {
	same := func(s string) bool {
		s = strings.TrimSpace(s)
		return s != "" && strings.EqualFold(s, strings.TrimSpace(name))
	}
	return same(i.Name) || same(i.First)
}

// Items lists the entries of a book, also those that are switched off.
func Items(book json.RawMessage) (out []Item) {
	var b rawBook
	_ = json.Unmarshal(book, &b)
	for _, raw := range b.Entries {
		var r struct {
			rawEntry
			Ext struct {
				Mark *mark `json:"genwell"`
			} `json:"extensions"`
		}
		_ = json.Unmarshal(raw, &r)
		i := Item{Name: r.Name, Text: r.Content, raw: raw}
		for _, name := range append([]string{r.Comment}, r.Keys...) {
			if strings.TrimSpace(i.Name) == "" {
				i.Name = name
			}
		}
		if m := r.Ext.Mark; m != nil && m.ID != "" {
			i.ID, i.First, i.Open = m.ID, m.Name, m.Text == r.Content && (r.Enabled == nil || *r.Enabled)
		}
		out = append(out, i)
	}
	return
}

// Entry is the note as it is in a card. order is its place in the prompt.
func (n Note) Entry(order int) json.RawMessage { return n.entry(order, map[string]any{}) }

func (n Note) entry(order int, ext map[string]any) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"name": n.Name, "keys": n.Keys, "content": n.Text, "enabled": true, "insertion_order": order, "extensions": ext})
	return b
}

// withEntries returns the book with other entries.
func withEntries(book json.RawMessage, list []json.RawMessage) json.RawMessage {
	b := map[string]json.RawMessage{}
	_ = json.Unmarshal(book, &b)
	if b == nil { // the book was null
		b = map[string]json.RawMessage{}
	}
	if list == nil {
		list = []json.RawMessage{}
	}
	b["entries"], _ = json.Marshal(list)
	if b["extensions"] == nil {
		b["extensions"] = json.RawMessage("{}")
	}
	out, _ := json.Marshal(b)
	return out
}

// AddNotes puts notes into a book, up to most entries. An entry with the same
// name is written anew, unless a person wrote or changed it.
func AddNotes(book json.RawMessage, notes []Note, most int) (out json.RawMessage, changed int) {
	items := Items(book)
next:
	for _, n := range notes {
		for k, i := range items {
			if !i.Is(n.Name) {
				continue
			}
			if i.Open && i.Text != n.Text {
				e, ext := map[string]json.RawMessage{}, map[string]json.RawMessage{}
				_ = json.Unmarshal(i.raw, &e)
				_ = json.Unmarshal(e["extensions"], &ext)
				ext["genwell"], _ = json.Marshal(mark{i.ID, i.First, n.Text})
				e["extensions"], _ = json.Marshal(ext)
				e["content"], _ = json.Marshal(n.Text)
				items[k].raw, _ = json.Marshal(e)
				items[k].Text = n.Text
				changed++
			}
			continue next
		}
		if len(items) < most {
			id := rand.Text()
			items = append(items, Item{Name: n.Name, Text: n.Text, First: n.Name, ID: id, Open: true,
				raw: n.entry(len(items)+1, map[string]any{"genwell": mark{id, n.Name, n.Text}})})
			changed++
		}
	}
	if changed == 0 {
		return book, 0
	}
	return withEntries(book, raws(items)), changed
}

func raws(items []Item) (out []json.RawMessage) {
	for _, i := range items {
		out = append(out, i.raw)
	}
	return
}

// Theirs is the book without what Genwell wrote and nobody changed.
func Theirs(book json.RawMessage) json.RawMessage {
	var keep []Item
	items := Items(book)
	for _, i := range items {
		if !i.Open {
			keep = append(keep, i)
		}
	}
	if len(keep) == len(items) {
		return book
	}
	return withEntries(book, raws(keep))
}

// Edited is the book after a person changed it from was to now, while Genwell
// may have added to it. gone are the names of Genwell's entries they removed.
func Edited(book, was, now json.RawMessage) (out json.RawMessage, gone []string) {
	ids := func(b json.RawMessage) map[string]bool {
		m := map[string]bool{}
		for _, i := range Items(b) {
			m[i.ID] = true
		}
		return m
	}
	had, has := ids(was), ids(now)
	var late []json.RawMessage
	for _, i := range Items(book) {
		switch {
		case i.ID == "" || has[i.ID]:
		case had[i.ID]:
			gone = append(gone, i.First)
		default:
			late = append(late, i.raw)
		}
	}
	if late == nil {
		return now, gone
	}
	return withEntries(now, append(raws(Items(now)), late...)), gone
}
