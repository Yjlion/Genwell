package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yjlion/genwell/internal/backup"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/store"
)

// about is what a backup says besides its files. Passwords, keys and addresses
// are left out on purpose.
type about struct {
	Genwell     string            `json:"genwell"` // the version that made it
	Me          Me                `json:"me"`
	Personas    []Persona         `json:"personas,omitempty"`
	Models      map[string]Choice `json:"models,omitempty"`
	Collections []Collection      `json:"collections,omitempty"`
}

// Backup writes everything the person made into one archive.
func (a *App) Backup(w io.Writer) error {
	a.mu.Lock()
	info := about{a.Version, a.prefs.Me, slices.Clone(a.prefs.Personas), map[string]Choice{}, slices.Clone(a.collections)}
	for k, v := range a.prefs.Models {
		info.Models[k] = v
	}
	var files []string
	for _, c := range a.people.List() {
		files = append(files, "characters/"+c.ID+".json")
	}
	for _, c := range a.comics.List() {
		files = append(files, "comics/"+c.ID+".json")
	}
	for _, c := range a.chats.List() {
		files = append(files, "chats/"+c.ID+".json")
		list, _ := os.ReadDir(a.filesDir(c.ID))
		for _, f := range list {
			files = append(files, "files/"+c.ID+"/"+f.Name())
		}
	}
	for _, im := range a.Lib.List() {
		for _, f := range im.Files() {
			files = append(files, "images/"+f)
		}
	}
	a.mu.Unlock()
	files = slices.DeleteFunc(files, func(f string) bool { return !backup.Known(f) }) // half-written ones
	return backup.Write(w, a.DataDir, info, files)
}

// Restored says what came out of a backup.
type Restored struct {
	Pictures   int `json:"pictures"`
	Characters int `json:"characters"`
	Chats      int `json:"chats"`
	Comics     int `json:"comics"`
	Known      int `json:"known"`   // things that were here already, and stayed as they were
	Damaged    int `json:"damaged"` // things that could not be read
}

// RestoreBackup adds what is in a backup. Nothing that is here is replaced.
func (a *App) RestoreBackup(from io.Reader) (out Restored, err error) {
	tmp, err := os.CreateTemp(a.DataDir, "restore-*.tmp")
	if err != nil {
		return out, errors.New("there is no room to unpack the backup")
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, from)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return out, errors.New("the backup could not be copied. Is there enough room on the disk?")
	}
	z, err := backup.Open(tmp.Name())
	if err != nil {
		return out, err
	}
	defer z.Close()
	var info about
	if b, err := z.Read(backup.About); err != nil || json.Unmarshal(b, &info) != nil || info.Genwell == "" {
		return out, backup.ErrNot
	}

	// Files first, because a chat without them would not be complete. Pictures
	// before their details, which is when they count.
	for _, name := range z.Names {
		dir, rest, _ := strings.Cut(name, "/")
		id := strings.TrimSuffix(path.Base(name), ".json")
		switch {
		case dir == "images" && path.Ext(name) == ".json":
			a.restorePicture(z, rest, &out)
		case dir == "characters":
			restoreOne(a, z, name, &out, &out.Characters, a.people.Load, has(a.people, id), nil)
		case dir == "comics":
			restoreOne(a, z, name, &out, &out.Comics, a.comics.Load, has(a.comics, id), nil)
		case dir == "chats":
			known := has(a.chats, id)
			if !known {
				for _, f := range z.Names {
					if strings.HasPrefix(f, "files/"+id+"/") {
						_ = z.Extract(f, a.DataDir)
					}
				}
			}
			restoreOne(a, z, name, &out, &out.Chats, a.chats.Load, known, soundChat)
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.prefs.Me == (Me{}) {
		a.prefs.Me = info.Me
	}
	for _, p := range info.Personas {
		if !slices.ContainsFunc(a.prefs.Personas, func(o Persona) bool { return o.ID == p.ID }) && p.ID != "" {
			a.prefs.Personas = append(a.prefs.Personas, p)
		}
	}
	for _, c := range info.Collections {
		if idRe.MatchString(c.ID) && a.collection(c.ID) == nil {
			a.collections = append(a.collections, c)
		}
	}
	if err := a.saveCollections(); err != nil {
		return out, err
	}
	for k, v := range info.Models {
		if _, ok := a.prefs.Models[k]; !ok {
			a.prefs.Models[k] = v
		}
	}
	a.savePrefs()
	a.emit("state", a.state())
	return out, nil
}

func (a *App) restorePicture(z *backup.Archive, name string, out *Restored) {
	var im library.Image
	b, err := z.Read("images/" + name)
	if err != nil || json.Unmarshal(b, &im) != nil || !strings.HasSuffix(strings.TrimSuffix(name, ".json"), "-"+im.ID) || im.ID == "" {
		out.Damaged++
		return
	}
	if _, ok := a.Lib.Get(im.ID); ok {
		out.Known++
		return
	}
	png := "images/" + strings.TrimSuffix(name, ".json") + ".png"
	b, err = z.Read(png)
	if err == nil {
		_, _, err = image.DecodeConfig(bytes.NewReader(b))
	}
	if err != nil {
		out.Damaged++
		return
	}
	for _, f := range []string{png, "images/" + name} {
		if err := z.Extract(f, a.DataDir); err != nil && !errors.Is(err, os.ErrExist) {
			out.Damaged++
			return
		}
	}
	if _, ok := a.Lib.Load(name); ok {
		out.Pictures++
	} else {
		out.Damaged++
	}
}

func has[T any](from *store.Store[T], id string) bool {
	_, ok := from.Get(id)
	return ok
}

var idRe = regexp.MustCompile(`^[a-f0-9]{12}$`)

// soundChat reports whether the IDs in a chat are ones that Genwell makes. Some
// become names of files, so any other could point anywhere.
func soundChat(c Chat) bool {
	for _, m := range c.Messages {
		for _, f := range m.Files {
			if !idRe.MatchString(f.ID) {
				return false
			}
		}
		if !idRe.MatchString(m.ID) {
			return false
		}
	}
	return true
}

// restoreOne takes in a character, chat or comic. What it is must fit the name
// of its file, because that is how Genwell finds it.
func restoreOne[T any](a *App, z *backup.Archive, name string, out *Restored, count *int, load func(string) (T, bool), known bool, sound func(T) bool) {
	if known {
		out.Known++
		return
	}
	id := strings.TrimSuffix(path.Base(name), ".json")
	var its struct {
		ID string `json:"id"`
	}
	var whole T
	b, err := z.Read(name)
	if err != nil || json.Unmarshal(b, &its) != nil || its.ID != id || json.Unmarshal(b, &whole) != nil || (sound != nil && !sound(whole)) {
		out.Damaged++
		return
	}
	if err := z.Extract(name, a.DataDir); err != nil && !errors.Is(err, os.ErrExist) {
		out.Damaged++
		return
	}
	if _, ok := load(id); ok {
		*count++
	} else {
		out.Damaged++
	}
}
