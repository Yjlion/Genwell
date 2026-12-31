// Package trash keeps deleted things for a while. What was deleted together is
// one item, which is put back or thrown away as a whole.
package trash

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yjlion/genwell/internal/library"
)

// Keep is how long things stay before they are deleted for good.
const Keep = 30 * 24 * time.Hour

// Item is something that was deleted.
type Item struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // pictures, character, chat, comic or messages
	Title   string    `json:"title"`
	Count   int       `json:"count,omitempty"` // of pictures or messages
	App     string    `json:"app,omitempty"`   // as in library.Image
	Owner   string    `json:"owner,omitempty"` // the character, chat or comic it is, or belonged to
	Deleted time.Time `json:"deleted"`
	Size    int64     `json:"size"`
	// Files are its places in the data folder, with /.
	Files []string `json:"files"`
	// Data is what else is needed to put it back.
	Data json.RawMessage `json:"data,omitempty"`
	// State is set while files are being moved, in case that is interrupted.
	State string `json:"state,omitempty"`
}

const (
	moving    = "moving"
	restoring = "restoring"
	leaving   = ".gone" // ends the names of folders that are being deleted
)

// Picture is the first picture in it, as a place in the data folder.
func (i Item) Picture() string {
	for _, f := range i.Files {
		if strings.HasSuffix(f, ".png") {
			return f
		}
	}
	return ""
}

// Trash is the folder "trash" in the data folder.
type Trash struct {
	root string // the data folder
	mu   sync.Mutex
	all  map[string]Item
}

var errGone = errors.New("that is no longer in the trash")

// Open reads the trash, and first finishes whatever was interrupted. It must
// come before anything else reads the data folder.
func Open(root string) (*Trash, error) {
	t := &Trash{root: root, all: map[string]Item{}}
	if err := os.MkdirAll(t.dir(), 0o700); err != nil {
		return nil, err
	}
	list, err := os.ReadDir(t.dir())
	if err != nil {
		return nil, err
	}
	for _, d := range list {
		if strings.HasSuffix(d.Name(), leaving) {
			_ = os.RemoveAll(filepath.Join(t.dir(), d.Name()))
			continue
		}
		var i Item
		b, err := os.ReadFile(t.note(d.Name()))
		if err != nil || json.Unmarshal(b, &i) != nil || i.ID != d.Name() || !i.sound() {
			continue
		}
		switch i.State {
		case moving:
			if t.move(i, true) != nil {
				continue // it is tried again next time
			}
			i.State = ""
			if t.save(i) != nil {
				continue
			}
		case restoring:
			if t.move(i, false) == nil {
				_ = t.remove(i.ID)
			}
			continue
		}
		t.all[i.ID] = i
	}
	return t, nil
}

// sound makes sure that a changed note cannot lead outside the data folder.
func (i Item) sound() bool {
	for _, f := range i.Files {
		if !filepath.IsLocal(filepath.FromSlash(f)) || path.Clean(f) != f {
			return false
		}
	}
	return true
}

func (t *Trash) dir() string           { return filepath.Join(t.root, "trash") }
func (t *Trash) note(id string) string { return filepath.Join(t.dir(), id, "item.json") }
func (t *Trash) place(f string) string { return filepath.Join(t.root, filepath.FromSlash(f)) }
func (t *Trash) kept(id, f string) string {
	return filepath.Join(t.dir(), id, "files", filepath.FromSlash(f))
}

func (t *Trash) save(i Item) error {
	b, err := json.MarshalIndent(i, "", " ")
	if err != nil {
		return err
	}
	return library.WriteFile(t.note(i.ID), b, 0o600)
}

// move takes the files of an item in, or back out. Those that are where they
// should be already, or nowhere, are passed over.
func (t *Trash) move(i Item, in bool) error {
	for _, f := range i.Files {
		from, to := t.place(f), t.kept(i.ID, f)
		if !in {
			from, to = to, from
		}
		if _, err := os.Lstat(from); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			return fmt.Errorf("%s is already there", to)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := rename(from, to); err != nil {
			return err
		}
	}
	return nil
}

// rename tries for a moment, because Windows refuses while a file is being
// read, for example to show it.
func rename(from, to string) (err error) {
	for range 4 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(40 * time.Millisecond)
	}
	return err
}

// Put moves the files of an item into the trash. If one of them cannot be
// moved, all of them stay where they were.
func (t *Trash) Put(i Item) (Item, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i.ID, i.Deleted, i.State, i.Size = library.NewID(), time.Now(), moving, 0
	if !i.sound() {
		return i, errors.New("a file lies outside the data folder")
	}
	for _, f := range i.Files {
		if s, err := os.Stat(t.place(f)); err == nil {
			i.Size += s.Size()
		}
	}
	err := os.MkdirAll(filepath.Join(t.dir(), i.ID), 0o700)
	if err == nil {
		err = t.save(i)
	}
	if err != nil {
		_ = os.RemoveAll(filepath.Join(t.dir(), i.ID))
		return i, err
	}
	if err = t.move(i, true); err != nil {
		if t.move(i, false) == nil {
			_ = t.remove(i.ID)
		}
		return i, err
	}
	i.State = ""
	// Failing now does no harm: the next start finds nothing left to move.
	_ = t.save(i)
	t.all[i.ID] = i
	return i, nil
}

// Get returns an item.
func (t *Trash) Get(id string) (Item, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i, ok := t.all[id]
	if !ok {
		return i, errGone
	}
	return i, nil
}

// List returns everything, the latest first.
func (t *Trash) List() []Item {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Item, 0, len(t.all))
	for _, i := range t.all {
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Deleted.After(out[b].Deleted) })
	return out
}

// Restore moves the files back to where they were. Nothing is ever replaced.
func (t *Trash) Restore(id string) (Item, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i, ok := t.all[id]
	if !ok {
		return i, errGone
	}
	for _, f := range i.Files {
		if _, err := os.Lstat(t.place(f)); err == nil {
			return i, errors.New("this cannot be put back, because there is something with the same name already")
		}
	}
	i.State = restoring
	if err := t.save(i); err != nil {
		return i, err
	}
	if err := t.move(i, false); err != nil {
		if t.move(i, true) == nil {
			i.State = ""
			_ = t.save(i)
		}
		return i, err
	}
	delete(t.all, id)
	_ = t.remove(id)
	i.State = ""
	return i, nil
}

// Remove deletes items for good.
func (t *Trash) Remove(ids ...string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var failed error
	for _, id := range ids {
		if _, ok := t.all[id]; !ok {
			continue
		}
		if err := t.remove(id); err != nil {
			failed = err
			continue
		}
		delete(t.all, id)
	}
	return failed
}

// remove first gives the folder a name that says it is on its way out, so that
// half of it is never taken for the whole.
func (t *Trash) remove(id string) error {
	from := filepath.Join(t.dir(), id)
	if err := rename(from, from+leaving); err != nil {
		return err
	}
	_ = os.RemoveAll(from + leaving) // or at the next start
	return nil
}

// Old lists what has been here for longer than Keep.
func (t *Trash) Old(now time.Time) (ids []string) {
	for _, i := range t.List() {
		if now.Sub(i.Deleted) > Keep {
			ids = append(ids, i.ID)
		}
	}
	return
}

// File reads one of the files of an item.
func (t *Trash) File(id, f string) ([]byte, error) {
	i, err := t.Get(id)
	if err != nil {
		return nil, err
	}
	for _, x := range i.Files {
		if x == f {
			return os.ReadFile(t.kept(id, f))
		}
	}
	return nil, errGone
}
