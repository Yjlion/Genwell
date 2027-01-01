package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/models"
)

const (
	loreEvery = 10   // new messages before they are looked through
	loreRead  = 6000 // tokens looked through at once
	loreMost  = 200  // entries in a chat before Genwell stops adding to them
)

// BookChange is a lorebook as a person has edited it. Was is how it looked when
// they began, because Genwell may have added to it meanwhile.
type BookChange struct {
	Book json.RawMessage `json:"book"`
	Was  json.RawMessage `json:"was"`
}

func (r BookChange) apply(c *Chat) error {
	now, ok := cards.CheckBook(r.Book)
	if !ok {
		return errors.New("the lorebook could not be read, or is too large")
	}
	book, gone := cards.Edited(c.Book, r.Was, now)
	c.Book, c.LoreGone = book, append(slices.Clone(c.LoreGone), gone...) // or they would be written again
	return nil
}

// decided are the names of entries that Genwell must leave alone. It must be
// called with a.mu held.
func (a *App) decided(c Chat) []string {
	out, me := slices.Clone(c.LoreGone), a.me(c).actor().Name
	for _, i := range cards.Items(c.Book) {
		if !i.Open {
			out = append(out, i.Name)
			if i.First != "" && i.First != i.Name {
				out = append(out, i.First)
			}
		}
	}
	for _, id := range c.Members {
		if p, ok := a.people.Get(id); ok {
			for _, i := range cards.Items(p.Extra["character_book"]) {
				out = append(out, ai.Names(i.Name, named(p.Name), me))
			}
		}
	}
	return slices.DeleteFunc(out, func(s string) bool { return trim(s) == "" })
}

// news are the messages that were not looked through for the lorebook yet. It
// must be called with a.mu held.
func (a *App) news(c Chat) ([]ai.Line, []string) {
	c.Upto = c.LoreUpto
	return a.lines(c, "")
}

// learning adds to the lorebook, and is nil if there is too little to look
// through. It must be called with a.mu held.
func (a *App) learning(c Chat) func(context.Context, ai.Chatter) {
	if lines, _ := a.news(c); !c.AutoLore || len(lines) < loreEvery {
		return nil
	}
	return func(ctx context.Context, model ai.Chatter) { _, _, _ = a.learn1(ctx, model, c.ID) }
}

// learn1 looks through the next messages of a chat, as many as fit. left says
// how many remain.
func (a *App) learn1(ctx context.Context, model ai.Chatter, id string) (changed, left int, err error) {
	a.mu.Lock()
	c, ok := a.chats.Get(id)
	lines, ids := a.news(c)
	room := 2048
	if size := a.conn.Caps.Context; size > 0 {
		room = min(loreRead, size/2)
	}
	var open []cards.Note // those Genwell may change
	for _, i := range cards.Items(c.Book) {
		if i.Open {
			open = append(open, cards.Note{Name: i.First, Text: i.Text})
		}
	}
	fixed := a.decided(c)
	a.mu.Unlock()
	if !ok {
		return 0, 0, errNoChat
	}
	if len(lines) == 0 {
		return 0, 0, nil
	}
	n := 0
	for ; n < len(lines); n++ {
		if room -= ai.Tokens(lines[n].Text) + 6; room < 0 && n > 0 {
			break
		}
	}
	found, err := ai.Learn(ctx, model, open, fixed, lines[:n])
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return 0, 0, ctx.Err()
	}
	if err != nil {
		return 0, 0, err
	}
	err = a.changeChat(id, func(c *Chat) error {
		fixed := a.decided(*c) // the person may have been busy meanwhile
		found = slices.DeleteFunc(found, func(n cards.Note) bool {
			return slices.ContainsFunc(fixed, func(name string) bool { return strings.EqualFold(trim(name), n.Name) })
		})
		c.Book, changed = cards.AddNotes(c.Book, found, loreMost)
		if c.find(ids[n-1]) >= 0 {
			c.LoreUpto = ids[n-1]
		}
		return nil
	})
	return changed, len(lines) - n, err
}

// UpdateLore looks through everything new in a chat at once, and says how many
// entries were added or changed.
func (a *App) UpdateLore(ctx context.Context, id string) (changed int, err error) {
	c, err := a.Chat(id)
	if err != nil {
		return 0, err
	}
	if c.Kind != "" {
		return 0, errKind
	}
	a.mu.Lock()
	a.stopRecall(id) // or the same messages would be looked through twice
	lines, _ := a.news(c)
	a.mu.Unlock()
	if len(lines) == 0 {
		return 0, errors.New("there are no new messages to look through")
	}
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, _ models.Profile) error {
		// left always gets smaller, unless the chat goes on meanwhile.
		for before := len(lines) + 1; ; {
			n, left, err := a.learn1(ctx, t, id)
			if changed += n; err != nil || left == 0 || left >= before {
				return err
			}
			before = left
		}
	})
	return
}
