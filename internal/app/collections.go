package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yjlion/genwell/internal/library"
)

// Collection is a name for pictures that belong together. Which ones these are
// is written in the pictures.
type Collection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var errNoCollection = errors.New("this collection no longer exists")

func (a *App) collectionsFile() string { return filepath.Join(a.DataDir, "collections.json") }

func (a *App) loadCollections() {
	a.collections = []Collection{}
	if b, err := os.ReadFile(a.collectionsFile()); err == nil {
		_ = json.Unmarshal(b, &a.collections)
	}
}

// saveCollections must be called with a.mu held.
func (a *App) saveCollections() error {
	slices.SortFunc(a.collections, func(x, y Collection) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	b, err := json.MarshalIndent(a.collections, "", " ")
	if err == nil {
		err = library.WriteFile(a.collectionsFile(), b, 0o644)
	}
	if err != nil {
		return errors.New("the collections could not be saved")
	}
	a.emit("collections", slices.Clone(a.collections))
	return nil
}

func (a *App) collection(id string) *Collection {
	for i := range a.collections {
		if a.collections[i].ID == id {
			return &a.collections[i]
		}
	}
	return nil
}

// NameCollection renames a collection, or makes one if id is empty.
func (a *App) NameCollection(id, name string) (string, error) {
	name = trim(name)
	if name == "" {
		return id, errors.New("write a name first")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range a.collections {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return id, errors.New("there is a collection with this name already")
		}
	}
	was := slices.Clone(a.collections)
	if id == "" {
		id = library.NewID()
		a.collections = append(a.collections, Collection{id, name})
	} else if c := a.collection(id); c != nil {
		c.Name = name
	} else {
		return id, errNoCollection
	}
	if err := a.saveCollections(); err != nil {
		a.collections = was
		return id, err
	}
	return id, nil
}

// Collect puts pictures in a collection, or takes them out.
func (a *App) Collect(id string, images []string, on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collection(id) == nil {
		return errNoCollection
	}
	a.collect(id, images, on)
	return nil
}

func (a *App) collect(id string, images []string, on bool) {
	changed := []library.Image{}
	for _, x := range images {
		if im, ok := a.Lib.SetCollection(x, id, on); ok {
			changed = append(changed, im)
		}
	}
	a.emit("images", changed)
}

// DeleteCollection forgets a collection. Its pictures stay.
func (a *App) DeleteCollection(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collection(id) == nil {
		return errNoCollection
	}
	was := slices.Clone(a.collections)
	a.collections = slices.DeleteFunc(a.collections, func(c Collection) bool { return c.ID == id })
	if err := a.saveCollections(); err != nil {
		a.collections = was
		return err
	}
	var in []string
	for _, im := range a.Lib.List() {
		if slices.Contains(im.Collections, id) {
			in = append(in, im.ID)
		}
	}
	a.collect(id, in, false)
	return nil
}
