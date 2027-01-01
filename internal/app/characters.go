package app

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/models"
)

var errNoCharacter = errors.New("that character no longer exists")

// characters lists them all, the latest first.
func (a *App) characters() []cards.Character {
	list := a.people.List()
	sort.Slice(list, func(i, j int) bool { return list[i].Created.After(list[j].Created) })
	return list
}

// avatar is the picture of a character: the chosen one, or else the first.
func (a *App) avatar(id string) string {
	c, ok := a.people.Get(id)
	if !ok {
		return ""
	}
	if _, ok := a.Lib.Get(c.Avatar); ok {
		return c.Avatar
	}
	first := ""
	for _, im := range a.Lib.List() { // newest first
		if im.App == inCharacters && im.Owner == id {
			first = im.ID
		}
	}
	return first
}

// SaveCharacter stores a character, a new one if it has no ID.
func (a *App) SaveCharacter(c cards.Character) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if c.ID == "" {
		c.ID, c.Created, c.Matched = library.NewID(), now, nil
	} else {
		old, ok := a.people.Get(c.ID)
		if !ok {
			return "", errNoCharacter
		}
		c.Created, c.Extra, c.Matched = old.Created, old.Extra, old.Matched
		if c.Name != old.Name || c.About != old.About || c.Personality != old.Personality || c.Look != old.Look {
			c.Matched = nil // someone else may need another voice
		}
	}
	c.Updated = now
	if err := a.people.Put(c.ID, c); err != nil {
		return "", errors.New("the character could not be saved")
	}
	a.emit("character", c)
	return c.ID, nil
}

// DeleteCharacter removes a character and their pictures. Chats keep what was
// said.
func (a *App) DeleteCharacter(id string) error {
	err := a.deleteOwned(inCharacters, id, "")
	if e := a.people.Delete(id); e != nil {
		err = e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.emit("character-gone", id)
	return err
}

// ImportCharacter reads a character card.
func (a *App) ImportCharacter(file []byte) (id, note string, err error) {
	c, picture, err := cards.Read(file)
	if err != nil {
		return "", "", err
	}
	if id, err = a.SaveCharacter(c); err != nil {
		return "", "", err
	}
	if picture != nil {
		if _, err := a.bring(library.Image{App: inCharacters, Owner: id, Batch: id, Title: c.Name}, picture); err != nil {
			note = "The character was added, but not the picture: " + err.Error() + "."
		}
	}
	if len(c.Lore) > 0 {
		note = trim(note + " This card came with a lorebook, which is used in chats. You find it below the description.")
	}
	return id, note, nil
}

// Portrait adds a person's own picture to a character.
func (a *App) Portrait(id string, picture []byte) (string, error) {
	c, ok := a.people.Get(id)
	if !ok {
		return "", errNoCharacter
	}
	index := 0
	for _, im := range a.Lib.List() {
		if im.Batch == id {
			index = max(index, im.Index+1)
		}
	}
	im, err := a.bring(library.Image{App: inCharacters, Owner: id, Batch: id, Index: index, Title: c.Name}, picture)
	return im.ID, err
}

// ExportCharacter returns a card: a PNG if there is an avatar and png is true.
func (a *App) ExportCharacter(id string, png bool) (file []byte, name string, err error) {
	c, ok := a.people.Get(id)
	if !ok {
		return nil, "", errNoCharacter
	}
	name = library.Slug(c.Name)
	if !png {
		return c.JSON(), name + ".json", nil
	}
	pic := a.avatar(id)
	if pic == "" {
		return nil, "", errors.New("draw or add a picture first, or export the card as JSON")
	}
	b, err := a.Lib.Bytes(pic)
	if err != nil {
		return nil, "", err
	}
	file, err = c.PNG(b)
	return file, name + ".png", err
}

// FillCharacter writes parts of a character.
func (a *App) FillCharacter(ctx context.Context, idea string, have map[string]string, want []string) (out map[string]string, err error) {
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, _ models.Profile) (err error) {
		out, err = ai.Fill(ctx, t, idea, have, want)
		return
	})
	return
}

// WriteLore writes entries about the world of a character.
func (a *App) WriteLore(ctx context.Context, idea string, have map[string]string, names []string) (out []cards.Lore, err error) {
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, _ models.Profile) (err error) {
		out, err = ai.Lorebook(ctx, t, idea, have, names)
		return
	})
	return
}

// LookAt describes the person in a picture.
func (a *App) LookAt(ctx context.Context, picture string) (look string, err error) {
	_, conn, err := a.online()
	if err != nil {
		return "", err
	}
	if !conn.Caps.Vision {
		return "", conn.needs("this needs a vision model in koboldcpp")
	}
	b, err := a.Lib.Bytes(picture)
	if err != nil {
		return "", err
	}
	if b, err = fix.Small(b, 1024); err != nil {
		return "", err
	}
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, _ models.Profile) (err error) {
		look, err = ai.LookOf(ctx, t, b)
		return
	})
	return
}
