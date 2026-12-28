// Package library keeps pictures and their details as plain files.
package library

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/models"
)

// Check is the state of a picture's inspection.
type Check struct {
	Status   string        `json:"status"` // "done" or "failed"
	Error    string        `json:"error,omitempty"`
	Summary  string        `json:"summary,omitempty"`
	Issues   []ai.Issue    `json:"issues"`
	Proposal *fix.Proposal `json:"proposal,omitempty"`
}

// Image is one picture and everything needed to understand or repeat it.
type Image struct {
	ID        string          `json:"id"`
	File      string          `json:"file"` // relative to the images folder, with /
	Created   time.Time       `json:"created"`
	App       string          `json:"app,omitempty"`   // characters, chat (Roleplay), assistant (Chat) or comics; empty for Images
	Owner     string          `json:"owner,omitempty"` // the character, chat or comic it belongs to
	Batch     string          `json:"batch"`
	Index     int             `json:"index"`
	Enlarged  bool            `json:"enlarged,omitempty"` // larger than the model draws
	Favourite bool            `json:"favourite,omitempty"`
	Mode      string          `json:"mode"` // single, variations, sequence, or import for the person's own
	Title     string          `json:"title"`
	Request   string          `json:"request"` // the person's own words
	Prompt    string          `json:"prompt"`
	Negative  string          `json:"negative"`
	Seed      int64           `json:"seed"`
	Settings  models.Settings `json:"settings"`
	Model     string          `json:"model"`
	Parent    string          `json:"parent,omitempty"`
	FixKind   string          `json:"fixKind,omitempty"`
	FixNote   string          `json:"fixNote,omitempty"`
	// Changes the person asked for that were drawn onto the picture, oldest
	// first. The prompt does not mention them.
	Changes []string `json:"changes,omitempty"`
	Depth   int      `json:"depth"` // automatic fixes so far
	Check   *Check   `json:"check,omitempty"`
}

type Library struct {
	Dir      string
	thumbs   string
	mu       sync.RWMutex
	all      map[string]*Image
	building chan struct{} // limits how many thumbnails are made at once
}

func Open(dir string) (*Library, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	l := &Library{Dir: dir, thumbs: filepath.Join(filepath.Dir(dir), "thumbs"), all: map[string]*Image{}, building: make(chan struct{}, 3)}
	files, _ := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var im Image
		if json.Unmarshal(b, &im) != nil || im.ID == "" {
			continue
		}
		// Trust the location on disk over what the file claims.
		im.File = filepath.Base(filepath.Dir(f)) + "/" + strings.TrimSuffix(filepath.Base(f), ".json") + ".png"
		if _, err := os.Stat(l.path(im.File)); err != nil {
			continue
		}
		l.all[im.ID] = &im
	}
	return l, nil
}

func (l *Library) path(rel string) string { return filepath.Join(l.Dir, filepath.FromSlash(rel)) }

// NewID returns a short random identifier.
func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slug makes a safe file name out of a title.
func Slug(s string) string {
	s = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	if s == "" {
		s = "picture"
	}
	return s
}

// Add stores a new picture, filling in its ID, file and time.
func (l *Library) Add(im Image, png []byte) (Image, error) {
	im.ID, im.Created = NewID(), time.Now()
	name := im.Title
	if name == "" {
		name = im.Request
	}
	im.File = im.Created.Format("2006-01-02") + "/" + im.Created.Format("150405") + "-" + Slug(name) + "-" + im.ID + ".png"
	p := l.path(im.File)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return im, err
	}
	if err := WriteFile(p, png, 0o644); err != nil {
		return im, err
	}
	if err := l.save(im); err != nil {
		return im, err
	}
	l.mu.Lock()
	l.all[im.ID] = &im
	l.mu.Unlock()
	return im, nil
}

// WriteFile replaces a file in one step, so unplugging a USB disk cannot
// leave half a file under the real name.
func WriteFile(path string, data []byte, mode os.FileMode) error {
	tmp := path + "." + NewID() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync() // the contents must be on the disk before the name is
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func (l *Library) save(im Image) error {
	b, err := json.MarshalIndent(im, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(strings.TrimSuffix(l.path(im.File), ".png")+".json", b, 0o644)
}

func (l *Library) Get(id string) (Image, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	im, ok := l.all[id]
	if !ok {
		return Image{}, false
	}
	return *im, true
}

// Bytes returns the picture file.
func (l *Library) Bytes(id string) ([]byte, error) {
	im, ok := l.Get(id)
	if !ok {
		return nil, errors.New("that picture no longer exists")
	}
	return os.ReadFile(l.path(im.File))
}

func (l *Library) thumbPath(id string) string { return filepath.Join(l.thumbs, id+".jpg") }

// Thumb returns a small JPEG, made once and kept outside the images folder.
func (l *Library) Thumb(id string) ([]byte, error) {
	if _, ok := l.Get(id); !ok { // also keeps made-up IDs away from the disk
		return nil, errors.New("that picture no longer exists")
	}
	l.building <- struct{}{}
	defer func() { <-l.building }()
	if b, err := os.ReadFile(l.thumbPath(id)); err == nil && len(b) > 0 {
		return b, nil
	}
	b, err := l.Bytes(id)
	if err != nil {
		return nil, err
	}
	if b, err = fix.Small(b, 640); err != nil {
		return nil, err
	}
	// Not being able to keep it only costs time.
	if os.MkdirAll(l.thumbs, 0o755) == nil {
		_ = WriteFile(l.thumbPath(id), b, 0o644)
		if _, ok := l.Get(id); !ok { // deleted meanwhile
			_ = os.Remove(l.thumbPath(id))
		}
	}
	return b, nil
}

// Path is the picture's place on disk.
func (l *Library) Path(id string) (string, bool) {
	im, ok := l.Get(id)
	return l.path(im.File), ok
}

// update changes a picture's details. Saving happens under the lock, so that
// an older copy can never replace a newer one.
func (l *Library) update(id string, change func(*Image)) (Image, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	im, ok := l.all[id]
	if !ok {
		return Image{}, false
	}
	change(im)
	_ = l.save(*im)
	return *im, true
}

// SetCheck records an inspection.
func (l *Library) SetCheck(id string, c *Check) (Image, bool) {
	return l.update(id, func(im *Image) { im.Check = c })
}

// SetFavourite marks a picture, or removes the mark.
func (l *Library) SetFavourite(id string, on bool) (Image, bool) {
	return l.update(id, func(im *Image) { im.Favourite = on })
}

func (l *Library) Delete(id string) error {
	l.mu.Lock()
	im, ok := l.all[id]
	delete(l.all, id)
	l.mu.Unlock()
	if !ok {
		return nil
	}
	_ = os.Remove(l.thumbPath(id))
	p := l.path(im.File)
	_ = os.Remove(strings.TrimSuffix(p, ".png") + ".json")
	return os.Remove(p)
}

// List returns all pictures, newest first.
func (l *Library) List() []Image {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Image, 0, len(l.all))
	for _, im := range l.all {
		out = append(out, *im)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

// FirstOf returns the earliest picture of a batch that has the given index.
func (l *Library) FirstOf(batch string, index int) (Image, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, im := range l.all {
		if im.Batch == batch && im.Index == index && im.Parent == "" {
			return *im, true
		}
	}
	return Image{}, false
}
