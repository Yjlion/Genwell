package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/library"
)

// Branch copies a chat up to a message, so that it can go on in another way.
// The copy has pictures and files of its own: deleting one chat leaves the
// other whole.
func (a *App) Branch(id, message string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chats.Get(id)
	if !ok {
		return "", errNoChat
	}
	end := c.find(message)
	if end < 0 {
		return "", errors.New("that message no longer exists")
	}
	old := c.Messages[:end+1]
	n := c
	n.ID, n.Created, n.Updated = library.NewID(), time.Now(), time.Now()
	n.Title = short(c.Title + " (branch)")
	if c.Title == "" {
		n.Title = ""
	}
	// The memory may tell what only happens later.
	if upto := c.find(c.Upto); c.Upto != "" && upto > end {
		n.Memory, n.Upto, n.OwnMemory = "", "", false
	}
	if upto := c.find(c.LoreUpto); c.LoreUpto != "" && upto > end { // and so may what Genwell wrote
		n.Book, n.LoreUpto = cards.Theirs(c.Book), ""
	}
	batches := map[string]string{} // old to new
	n.Messages = make([]Message, len(old))
	for i, m := range old {
		m.ID = library.NewID()
		m.Texts, m.Files = slices.Clone(m.Texts), slices.Clone(m.Files)
		batches[old[i].ID] = m.ID
		if old[i].ID == c.Upto {
			n.Upto = m.ID
		}
		if old[i].ID == n.LoreUpto {
			n.LoreUpto = m.ID
		}
		n.Messages[i] = m
	}
	var made []library.Image
	fail := func(err error) (string, error) {
		for _, im := range made {
			a.dropCopy(im)
		}
		_ = os.RemoveAll(a.filesDir(n.ID)) // only what was copied just now
		return "", err
	}
	pics := map[string]string{} // old to new
	list := a.Lib.List()
	slices.Reverse(list) // oldest first, so that parents come before what was made from them
	for _, im := range list {
		batch := batches[im.Batch]
		if im.Owner != id || batch == "" {
			continue
		}
		b, err := a.Lib.Bytes(im.ID)
		if err != nil {
			return fail(errors.New("a picture of this chat could not be copied"))
		}
		was := im.ID
		im.Owner, im.Batch, im.Parent, im.Favourite = n.ID, batch, pics[im.Parent], false
		if im, err = a.Lib.Add(im, b); err != nil {
			return fail(errors.New("a picture of this chat could not be copied"))
		}
		pics[was] = im.ID
		made = append(made, im)
	}
	for i := range n.Messages {
		for k := range n.Messages[i].Files {
			f := &n.Messages[i].Files[k]
			if f.Kind == "picture" {
				f.ID = pics[f.ID]
				continue
			}
			was := f.ID
			f.ID = library.NewID()
			for _, end := range []string{"", ".txt"} {
				err := copyFile(filepath.Join(a.filesDir(id), was+end), filepath.Join(a.filesDir(n.ID), f.ID+end))
				if err != nil && !os.IsNotExist(err) {
					return fail(errors.New("a file of this chat could not be copied"))
				}
			}
		}
	}
	if a.chats.Put(n.ID, n) != nil {
		return fail(errors.New("the chat could not be saved"))
	}
	if len(made) > 0 {
		slices.Reverse(made)
		a.emit("images-back", made)
	}
	a.emit("chat", n.ChatInfo)
	return n.ID, nil
}

// dropCopy removes a picture that was only just added and never shown.
func (a *App) dropCopy(im library.Image) {
	for _, gone := range a.Lib.Forget(im.ID) {
		for _, f := range gone.Files() {
			_ = os.Remove(filepath.Join(a.Lib.Dir, filepath.FromSlash(f)))
		}
	}
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	b, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return library.WriteFile(to, b, 0o600)
}
