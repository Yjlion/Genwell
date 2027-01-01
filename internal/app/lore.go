package app

import (
	"context"
	"errors"
	"slices"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/models"
)

const (
	loreEvery = 10   // new messages before they are looked through
	loreRead  = 6000 // tokens looked through at once
	loreMost  = 200  // entries in a chat before Genwell stops adding to them
)

// LoreChange is one change to the lorebook of a chat. At is the place of the
// entry, one past the last for a new one, and Was its name until now, because
// Genwell may have changed the list meanwhile. Without Entry it is deleted.
type LoreChange struct {
	At    int         `json:"at"`
	Was   string      `json:"was"`
	Entry *cards.Lore `json:"entry"`
}

func (r LoreChange) apply(c *Chat) error {
	c.Lore = slices.Clone(c.Lore)
	if r.Was == "" && r.Entry != nil && r.At >= len(c.Lore) {
		e := *r.Entry
		e.Auto = false
		c.Lore = append(c.Lore, e)
		return nil
	}
	if r.At < 0 || r.At >= len(c.Lore) || c.Lore[r.At].Name != r.Was {
		return errors.New("the lorebook has changed meanwhile. Look at it and try again")
	}
	if trim(r.Was) != "" && (r.Entry == nil || !r.Entry.Same(r.Was)) { // or it would be written again
		c.LoreGone = append(slices.Clone(c.LoreGone), r.Was)
	}
	if r.Entry == nil {
		c.Lore = slices.Delete(c.Lore, r.At, r.At+1)
		return nil
	}
	c.Lore[r.At] = *r.Entry
	c.Lore[r.At].Auto = false // from now on it is the person's
	return nil
}

// lore is every entry that counts in a chat: its own, and those of everyone in
// it. It must be called with a.mu held.
func (a *App) lore(c Chat) []cards.Lore {
	me := a.prefs.Me.actor().Name
	out := slices.Clone(c.Lore)
	for _, id := range c.Members {
		p, ok := a.people.Get(id)
		if !ok {
			continue
		}
		fill := func(s string) string { return ai.Names(s, named(p.Name), me) }
		all := func(list []string) (out []string) {
			for _, s := range list {
				out = append(out, fill(s))
			}
			return
		}
		for _, e := range p.Lore {
			out = append(out, cards.Lore{Name: fill(e.Name), Keys: all(e.Keys), Also: all(e.Also), Text: fill(e.Text), Always: e.Always, Off: e.Off})
		}
	}
	return out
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
	if lines, _ := a.news(c); c.NoLore || len(lines) < loreEvery || len(c.Lore) >= loreMost {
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
	var open []cards.Lore // those Genwell may change
	fixed := slices.Clone(c.LoreGone)
	for _, e := range a.lore(c) {
		if e.Auto {
			open = append(open, e)
		} else if trim(e.Name) != "" {
			fixed = append(fixed, e.Name)
		}
	}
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
		changed = a.merge(c, found)
		if c.find(ids[n-1]) >= 0 {
			c.LoreUpto = ids[n-1]
		}
		return nil
	})
	return changed, len(lines) - n, err
}

// merge takes over what was found, except where the person has decided
// otherwise. It must be called with a.mu held.
func (a *App) merge(c *Chat, found []cards.Lore) (changed int) {
	c.Lore = slices.Clone(c.Lore)
	theirs := a.lore(Chat{ChatInfo: ChatInfo{Members: c.Members}})
	for _, e := range found {
		e.Auto = true
		same := func(x cards.Lore) bool { return x.Same(e.Name) }
		if slices.ContainsFunc(theirs, same) || slices.ContainsFunc(c.LoreGone, e.Same) {
			continue
		}
		switch i := slices.IndexFunc(c.Lore, same); {
		case i < 0 && len(c.Lore) < loreMost:
			c.Lore = append(c.Lore, e)
			changed++
		case i >= 0 && c.Lore[i].Auto && c.Lore[i].Text != e.Text:
			c.Lore[i] = e
			changed++
		}
	}
	return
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
