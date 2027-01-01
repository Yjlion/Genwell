package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/export"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/models"
)

// Comic is kept as the window sent it. Rev tells an old copy from a new one.
type Comic struct {
	ComicInfo
	Doc json.RawMessage `json:"doc"`
}

// ComicInfo is what the list of comics shows.
type ComicInfo struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Pages   int       `json:"pages"`
	Cover   string    `json:"cover,omitempty"` // batch of the first panel
	Rev     int       `json:"rev"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

var errNoComic = errors.New("that comic no longer exists")

func (a *App) comicList() []ComicInfo {
	list := []ComicInfo{}
	for _, c := range a.comics.List() {
		list = append(list, c.ComicInfo)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Updated.After(list[j].Updated) })
	return list
}

// Comic returns one of them.
func (a *App) Comic(id string) (Comic, error) {
	c, ok := a.comics.Get(id)
	if !ok {
		return c, errNoComic
	}
	return c, nil
}

// SaveComic stores a comic, a new one if it has no ID.
func (a *App) SaveComic(c Comic) (ComicInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if c.ID == "" {
		c.ID, c.Created, c.Rev = library.NewID(), now, 0
	} else {
		old, ok := a.comics.Get(c.ID)
		if !ok {
			return c.ComicInfo, errNoComic
		}
		if c.Rev != old.Rev {
			return c.ComicInfo, errors.New("this comic was changed in another window. Reload to see the newer version")
		}
		c.Created = old.Created
	}
	c.Rev, c.Updated = c.Rev+1, now
	if err := a.comics.Put(c.ID, c); err != nil {
		return c.ComicInfo, errors.New("the comic could not be saved")
	}
	a.emit("comic", c.ComicInfo)
	return c.ComicInfo, nil
}

// Outline plans a comic.
func (a *App) Outline(ctx context.Context, idea string, pages int, cast []ai.Person) (out ai.Outline, err error) {
	if trim(idea) == "" {
		return out, errors.New("write an idea first")
	}
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, _ models.Profile) (err error) {
		out, err = ai.MakeOutline(ctx, t, idea, max(1, min(pages, 24)), cast)
		return
	})
	return
}

// WritePage writes the panels of one page.
func (a *App) WritePage(ctx context.Context, o ai.Outline, n, panels int, before string, rtl, captions bool) (out []ai.Panel, err error) {
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, _ models.Profile) (err error) {
		out, err = ai.WritePage(ctx, t, o, n, max(1, min(panels, 6)), before, rtl, captions)
		return
	})
	return
}

const (
	maxPages  = 60
	maxPieces = 500 // of a strip, which are much smaller

	// What Webtoon takes for one episode.
	episodePieces = 100
	episodeBytes  = 20_000_000
)

// ExportPage takes in one finished page, a JPEG or, for a folder of pictures, a PNG. The pages come one at a time,
// because together they can be very large. A strip comes in pieces instead.
func (a *App) ExportPage(id string, n int, page []byte, strip bool) error {
	if _, err := a.Comic(id); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if n == 0 {
		a.pages[id] = nil
	}
	most := maxPages
	if strip {
		most = maxPieces
	}
	if n >= most {
		delete(a.pages, id)
		return errors.New("this comic is too long to export at once. Move some of its pages to another comic")
	}
	if n != len(a.pages[id]) {
		delete(a.pages, id)
		return errors.New("the pages came in the wrong order. Export again")
	}
	a.pages[id] = append(a.pages[id], page)
	return nil
}

// unused adds a number to name if dir has something called that already, from
// an export in the same second.
func unused(dir, name string) string {
	for n, try := 2, name; ; n, try = n+1, fmt.Sprintf("%s-%d", name, n) {
		if found, _ := filepath.Glob(filepath.Join(dir, try+"*")); len(found) == 0 {
			return try
		}
	}
}

// episodes says in which part each piece of a strip goes, from 0.
func episodes(pieces [][]byte) []int {
	out := make([]int, len(pieces))
	part, count, size := 0, 0, 0
	for i, p := range pieces {
		if count > 0 && (count == episodePieces || size+len(p) > episodeBytes) {
			part, count, size = part+1, 0, 0
		}
		out[i], count, size = part, count+1, size+len(p)
	}
	return out
}

// ExportComic writes the pages as a PDF, a CBZ, or a folder of pictures, and
// returns where.
func (a *App) ExportComic(id, format string, width float64) (string, error) {
	c, err := a.Comic(id)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	pages := a.pages[id]
	delete(a.pages, id)
	a.mu.Unlock()
	if len(pages) == 0 {
		return "", errors.New("there are no pages to export")
	}
	dir := filepath.Join(a.DataDir, "exports")
	name := unused(dir, library.Slug(c.Title)+time.Now().Format("-2006-01-02-150405"))
	var doc struct {
		RTL bool `json:"rtl"`
	}
	_ = json.Unmarshal(c.Doc, &doc)
	var data []byte
	switch format {
	case "pdf":
		data, err = export.PDF(c.Title, pages, max(50, min(width, 1000)), doc.RTL)
	case "cbz":
		data, err = export.CBZ(c.Title, pages, doc.RTL)
	case "png", "webtoon":
		dir = filepath.Join(dir, name)
	default:
		return "", errors.New("unknown format")
	}
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, name+"."+format)
	if err = os.MkdirAll(dir, 0o755); err == nil {
		if format == "webtoon" {
			parts := episodes(pages)
			at := map[int]int{}
			for i, p := range pages {
				folder := dir
				if parts[len(parts)-1] > 0 {
					folder = filepath.Join(dir, fmt.Sprintf("part-%d", parts[i]+1))
				}
				at[parts[i]]++
				file := filepath.Join(folder, fmt.Sprintf("%03d.jpg", at[parts[i]]))
				if i == 0 {
					path = file
				}
				if err == nil {
					err = os.MkdirAll(folder, 0o755)
				}
				if err == nil {
					err = library.WriteFile(file, p, 0o644)
				}
			}
		} else if format == "png" {
			path = filepath.Join(dir, "page-01.png")
			for i, p := range pages {
				if err == nil {
					err = library.WriteFile(filepath.Join(dir, fmt.Sprintf("page-%02d.png", i+1)), p, 0o644)
				}
			}
		} else {
			err = library.WriteFile(path, data, 0o644)
		}
	}
	if err != nil {
		return "", fmt.Errorf("the comic could not be written: %w", err)
	}
	return path, nil
}
