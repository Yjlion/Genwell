package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/trash"
)

// Kinds of things in the trash.
const (
	binPictures  = "pictures"
	binCharacter = "character"
	binChat      = "chat"
	binComic     = "comic"
	binMessages  = "messages"
)

var errKept = errors.New("this could not be deleted, and nothing was changed. Another program may be using one of its files")

// binView is what the window sees of the trash.
type binView struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Title   string    `json:"title"`
	Count   int       `json:"count,omitempty"`
	App     string    `json:"app,omitempty"`
	Deleted time.Time `json:"deleted"`
	Size    int64     `json:"size"`
	Picture bool      `json:"picture,omitempty"` // there is one to show
}

func (a *App) trashList() []binView {
	out := []binView{}
	for _, i := range a.trash.List() {
		out = append(out, binView{i.ID, i.Kind, i.Title, i.Count, i.App, i.Deleted, i.Size, i.Picture() != ""})
	}
	return out
}

// bin puts pictures and other files into the trash as one item. It must be
// called with a.mu held.
func (a *App) bin(i trash.Item, pictures ...string) (string, error) {
	gone := map[string]bool{}
	for _, id := range pictures {
		gone[id] = true
	}
	a.cancelLocked(func(j *job) bool { return gone[j.ImageID] })
	known := a.Lib.Forget(pictures...)
	for _, im := range known {
		for _, f := range im.Files() {
			i.Files = append(i.Files, "images/"+f)
		}
	}
	i, err := a.trash.Put(i)
	if err != nil {
		for _, im := range known {
			a.Lib.Load(im.Files()[1])
		}
		return "", errKept
	}
	// The window hears of all of them at once, because it would be dropped if
	// it fell too many events behind.
	if len(pictures) > 0 {
		a.emit("images-deleted", pictures)
	}
	a.emit("trash", a.trashList())
	return i.ID, nil
}

// owned are the pictures drawn for a character, chat or comic. What is still
// waiting to be drawn is stopped. It must be called with a.mu held.
func (a *App) owned(app, owner string, batches ...string) (ids []string) {
	mine := func(x, o, b string) bool {
		return x == app && o == owner && (len(batches) == 0 || slices.Contains(batches, b))
	}
	a.cancelLocked(func(j *job) bool { return mine(j.App, j.Owner, j.Batch) })
	for _, im := range a.Lib.List() {
		if mine(im.App, im.Owner, im.Batch) {
			ids = append(ids, im.ID)
		}
	}
	return
}

// Delete puts pictures into the trash, and returns the item they are now.
func (a *App) Delete(ids []string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := trash.Item{Kind: binPictures}
	for _, id := range ids {
		if im, ok := a.Lib.Get(id); ok {
			if i.Count++; i.Count == 1 {
				i.Title, i.App, i.Owner = im.Title, im.App, im.Owner
			}
		}
	}
	if i.Count == 0 { // already gone
		a.emit("images-deleted", ids)
		return "", nil
	}
	return a.bin(i, ids...)
}

// DeleteCharacter puts a character and their pictures into the trash. Chats
// keep what was said.
func (a *App) DeleteCharacter(id string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.people.Get(id)
	if !ok {
		return "", nil
	}
	pictures := a.owned(inCharacters, id)
	blank := len(pictures) == 0 && c.Name+c.Idea+c.About+c.Personality+c.Scenario+c.Greeting+c.Examples+c.Look == ""
	a.people.Forget(id)
	bin, err := a.bin(trash.Item{Kind: binCharacter, Title: named(c.Name), Count: len(pictures), App: inCharacters, Owner: id, Files: []string{"characters/" + id + ".json"}}, pictures...)
	if err != nil {
		a.people.Load(id)
		return "", err
	}
	a.emit("character-gone", id)
	if blank { // opened and left untouched
		return "", a.throwAway(bin)
	}
	return bin, nil
}

// DeleteChat puts a chat into the trash, with its pictures and files.
func (a *App) DeleteChat(id string) (string, error) {
	a.StopReply(id)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopRecall(id)
	c, ok := a.chats.Get(id)
	if !ok {
		return "", nil
	}
	pictures := a.owned(c.app(), id)
	files := []string{"chats/" + id + ".json"}
	_ = filepath.WalkDir(a.filesDir(id), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, "files/"+id+"/"+d.Name())
		}
		return nil
	})
	a.chats.Forget(id)
	bin, err := a.bin(trash.Item{Kind: binChat, Title: c.Title, Count: len(c.Messages), App: c.app(), Owner: id, Files: files}, pictures...)
	if err != nil {
		a.chats.Load(id)
		return "", err
	}
	_ = os.Remove(a.filesDir(id)) // it is empty now
	a.emit("chat-gone", id)
	if len(c.Messages) == 0 {
		return "", a.throwAway(bin)
	}
	return bin, nil
}

// DeleteComic puts a comic and its pictures into the trash.
func (a *App) DeleteComic(id string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.comics.Get(id)
	if !ok {
		return "", nil
	}
	pictures := a.owned(inComics, id)
	a.comics.Forget(id)
	delete(a.pages, id)
	bin, err := a.bin(trash.Item{Kind: binComic, Title: c.Title, Count: c.Pages, App: inComics, Owner: id, Files: []string{"comics/" + id + ".json"}}, pictures...)
	if err != nil {
		a.comics.Load(id)
		return "", err
	}
	a.emit("comic-gone", id)
	return bin, nil
}

// cut are messages that were taken out of a chat.
type cut struct {
	After    string    `json:"after"` // the message before them, if any
	Messages []Message `json:"messages"`
}

// attached are the pictures and files of messages. It must be called with a.mu
// held.
func (a *App) attached(app, chat string, list []Message) (pictures, files []string) {
	var batches []string
	for _, m := range list {
		if m.Picture {
			batches = append(batches, m.ID)
		}
		for _, f := range m.Files {
			if f.Kind == "picture" {
				batches = append(batches, m.ID)
				continue
			}
			files = append(files, "files/"+chat+"/"+f.ID)
			if f.Kind == "file" { // what it says
				files = append(files, "files/"+chat+"/"+f.ID+".txt")
			}
		}
	}
	if len(batches) > 0 {
		pictures = a.owned(app, chat, batches...)
	}
	return
}

// binMessages puts messages that are leaving a chat into the trash. It must be
// called with a.mu held.
func (a *App) binMessages(c Chat, gone []Message, after string) (string, error) {
	if len(gone) == 0 {
		return "", nil
	}
	data, err := json.Marshal(cut{after, gone})
	if err != nil {
		return "", err
	}
	pictures, files := a.attached(c.app(), c.ID, gone)
	bin, err := a.bin(trash.Item{Kind: binMessages, Title: c.Title, Count: len(gone), App: c.app(), Owner: c.ID, Files: files, Data: data}, pictures...)
	_ = os.Remove(a.filesDir(c.ID)) // only works once it is empty
	return bin, err
}

// undo removes the files of a message that was never sent.
func (a *App) undo(app, chat string, m Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if bin, err := a.binMessages(Chat{ChatInfo: ChatInfo{ID: chat, Kind: kindOf(app)}}, []Message{m}, ""); err == nil {
		_ = a.throwAway(bin)
	}
}

func kindOf(app string) string {
	if app == inAssistant {
		return Assistant
	}
	return ""
}

// DeleteMessage puts a message into the trash, with its picture and files.
func (a *App) DeleteMessage(id, message string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.replies[id] != nil {
		return "", errWriting
	}
	c, ok := a.chats.Get(id)
	if !ok {
		return "", errNoChat
	}
	i, after := c.find(message), ""
	if i < 0 {
		return "", nil
	}
	if i > 0 {
		after = c.Messages[i-1].ID
	}
	bin, err := a.binMessages(c, []Message{c.Messages[i]}, after)
	if err != nil {
		return "", err
	}
	err = a.changeChat(id, func(c *Chat) error {
		a.forget(c, i)
		if c.Upto == message { // OwnMemory still covers all before it
			c.Upto = after
		}
		if c.LoreUpto == message {
			c.LoreUpto = after
		}
		c.Messages = slices.Delete(c.Messages, i, i+1)
		return nil
	})
	if err != nil { // it is still in the chat
		if back, e := a.trash.Restore(bin); e == nil {
			a.settle(back.Files)
		}
		return "", err
	}
	a.emit("message-gone", map[string]string{"chat": id, "message": message})
	return bin, nil
}

// settle takes in files that have come back. It must be called with a.mu held.
func (a *App) settle(files []string) {
	back := []library.Image{}
	for _, f := range files {
		if name, ok := strings.CutPrefix(f, "images/"); ok && strings.HasSuffix(f, ".json") {
			if im, ok := a.Lib.Load(name); ok {
				back = append(back, im)
			}
		}
	}
	if len(back) > 0 {
		a.emit("images-back", back)
	}
	a.emit("trash", a.trashList())
}

// Restore takes something out of the trash and puts it back where it was.
func (a *App) Restore(bin string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	i, err := a.trash.Get(bin)
	if err != nil {
		return err
	}
	if i.Kind == binPictures || i.Kind == binMessages {
		if err := a.ownerIsThere(i); err != nil {
			return err
		}
	}
	var back cut
	var before Chat
	if i.Kind == binMessages {
		if a.replies[i.Owner] != nil {
			return errWriting
		}
		if json.Unmarshal(i.Data, &back) != nil {
			return errors.New("these messages can no longer be read")
		}
		before, _ = a.chats.Get(i.Owner)
		// Before the files, so that stopping in between does not lose the words.
		if err := a.changeChat(i.Owner, func(c *Chat) error {
			list := slices.DeleteFunc(slices.Clone(back.Messages), func(m Message) bool { return c.find(m.ID) >= 0 })
			at := c.find(back.After) + 1
			if at == 0 && back.After != "" {
				at = len(c.Messages)
			}
			if at < len(c.Messages) {
				a.forget(c, at)
			}
			c.Messages = slices.Insert(c.Messages, at, list...)
			return nil
		}); err != nil {
			return err
		}
	}
	i, err = a.trash.Restore(bin)
	if err != nil {
		if i.Kind == binMessages {
			_ = a.chats.Put(i.Owner, before)
			a.emit("chat", before.ChatInfo)
		}
		return errors.New("this could not be put back: " + err.Error())
	}
	a.settle(i.Files)
	switch i.Kind {
	case binCharacter:
		if c, ok := a.people.Load(i.Owner); ok {
			a.emit("character", c)
		}
	case binChat:
		if c, ok := a.chats.Load(i.Owner); ok {
			a.emit("chat", c.ChatInfo)
		}
	case binComic:
		if c, ok := a.comics.Load(i.Owner); ok {
			a.emit("comic", c.ComicInfo)
		}
	case binMessages:
		a.emit("chat-changed", i.Owner)
	}
	return nil
}

// ownerIsThere explains why something cannot go back to a chat, character or
// comic that is gone itself.
func (a *App) ownerIsThere(i trash.Item) error {
	ok, what := true, ""
	switch i.App {
	case inCharacters:
		_, ok = a.people.Get(i.Owner)
		what = "character"
	case inComics:
		_, ok = a.comics.Get(i.Owner)
		what = "comic"
	case inRoleplay, inAssistant:
		_, ok = a.chats.Get(i.Owner)
		what = "chat"
	}
	if ok {
		return nil
	}
	for _, o := range a.trash.List() {
		if o.Owner == i.Owner && o.Kind != binPictures && o.Kind != binMessages {
			return errors.New("the " + what + " this belongs to is in the trash too. Restore that first")
		}
	}
	if i.Kind == binMessages {
		return errors.New("the chat these messages belong to no longer exists")
	}
	return nil // pictures can be seen in Images
}

// ThrowAway deletes something from the trash for good.
func (a *App) ThrowAway(bin string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.throwAway(bin)
}

// EmptyTrash deletes everything in it for good.
func (a *App) EmptyTrash() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var all []string
	for _, i := range a.trash.List() {
		all = append(all, i.ID)
	}
	return a.throwAway(all...)
}

// throwAway must be called with a.mu held.
func (a *App) throwAway(bins ...string) error {
	err := a.trash.Remove(bins...)
	a.emit("trash", a.trashList())
	if err != nil {
		return errors.New("some of it could not be deleted. Another program may be using one of the files")
	}
	return nil
}

// sweep deletes what has been in the trash for long.
func (a *App) sweep() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if old := a.trash.Old(time.Now()); len(old) > 0 {
		_ = a.throwAway(old...)
	}
}

// TrashThumb is a small picture of something in the trash.
func (a *App) TrashThumb(bin string) ([]byte, error) {
	i, err := a.trash.Get(bin)
	if err != nil {
		return nil, err
	}
	b, err := a.trash.File(bin, i.Picture())
	if err != nil {
		return nil, err
	}
	return fix.Small(b, 160)
}
