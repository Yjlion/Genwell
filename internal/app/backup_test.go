package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/backup"
	"github.com/yjlion/genwell/internal/fakekobold"
)

func unzip(t *testing.T, b []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		all, _ := io.ReadAll(r)
		out[f.Name] = string(all)
	}
	return out
}

func TestBackupAndRestore(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, func(a *App) {
		a.password, a.prefs.Password, a.prefs.AdminPassword = "secret-one", "secret-one", "secret-two"
		a.prefs.Services["openai"] = Saved{OK: true, Key: "secret-three"}
		a.prefs.Services["own"] = Saved{OK: true, Address: "http://secret-four"}
	}).connect()
	id := r.assistant()
	r.ask(id, Question{Text: "Look", Files: []Upload{photo(t), sound()}})
	ann := r.person("Ann")
	play, err := r.NewChat([]string{ann}, "")
	r.must(err)
	strip, err := r.SaveComic(Comic{ComicInfo: ComicInfo{Title: "Harbour"}, Doc: json.RawMessage(`{"pages":[]}`)})
	r.must(err)
	r.SetOptions(Options{Me: &Me{Name: "Sam"}, Personas: &[]Persona{{Me: Me{Name: "Vane"}}}})
	var file bytes.Buffer
	r.must(r.Backup(&file))
	files := unzip(t, file.Bytes())
	for name, text := range files {
		if strings.Contains(text, "secret-") || strings.Contains(name, "queue") || strings.Contains(name, "settings") {
			t.Error("this should have stayed here:", name)
		}
	}
	if files[backup.About] == "" {
		t.Error("no description")
	}

	// Into an empty one: everything is there.
	o := start(t, fakekobold.Options{}, nil)
	got, err := o.RestoreBackup(bytes.NewReader(file.Bytes()))
	r.must(err)
	if got.Characters != 1 || got.Chats != 2 || got.Comics != 1 || got.Pictures != len(r.Lib.List()) || got.Known+got.Damaged != 0 {
		t.Fatalf("%+v", got)
	}
	a, b := r.read(id), o.read(id)
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	if string(x) != string(y) || o.files(id) != r.files(id) || o.files(id) == 0 {
		t.Error("the chat is not the same")
	}
	for _, im := range r.Lib.List() {
		p, err := r.Lib.Bytes(im.ID)
		r.must(err)
		if q, err := o.Lib.Bytes(im.ID); err != nil || !bytes.Equal(p, q) {
			t.Error("the picture is not the same", err)
		}
	}
	if _, prefs := o.now(); prefs.Me.Name != "Sam" || len(prefs.Personas) != 1 {
		t.Errorf("%+v", prefs)
	}
	if _, err := o.Comic(strip.ID); err != nil {
		t.Error(err)
	}

	// Again: nothing changes, not even what was changed since.
	title := "Mine now"
	r.must(o.ChangeChat(play, ChatChange{Title: &title}))
	again, err := o.RestoreBackup(bytes.NewReader(file.Bytes()))
	r.must(err)
	if again.Pictures+again.Characters+again.Chats+again.Comics+again.Damaged != 0 || again.Known != 4+got.Pictures || o.read(play).Title != title {
		t.Errorf("%+v", again)
	}
	if _, prefs := o.now(); len(prefs.Personas) != 1 {
		t.Error("the persona came twice")
	}
}

func TestRestoreRefuses(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil)
	if _, err := r.RestoreBackup(strings.NewReader("no")); err == nil {
		t.Error("took nonsense")
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range map[string]string{
		backup.About:                            `{"genwell":"1"}`,
		"chats/0123456789ab.json":               `{"id":"0123456789ab","messages":[{"id":"0123456789ab","files":[{"id":"../../settings.json","kind":"file"}]}]}`,
		"characters/0123456789ab.json":          `{"id":"ffffffffffff","name":"Other"}`,
		"images/2026-01-01/x-0123456789ab.json": `{"id":"0123456789ab"}`,
		"images/2026-01-01/x-0123456789ab.png":  "no picture",
	} {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(text))
	}
	_ = z.Close()
	got, err := r.RestoreBackup(&b)
	r.must(err)
	if got.Damaged != 3 || got.Chats+got.Characters+got.Pictures != 0 {
		t.Errorf("%+v", got)
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id := r.assistant()
	r.ask(id, Question{Text: "Where does the İstanbul ferry leave? " + strings.Repeat("Tell me all. ", 30) + "The LIGHTHOUSE is near."})
	ann := r.person("Ann")
	play, err := r.NewChat([]string{ann}, "")
	r.must(err)
	hits := r.Search("lighthouse  NEAR")
	if len(hits) != 2 || hits[1].Chat != id || hits[1].Message != r.read(id).Messages[0].ID || !strings.Contains(hits[1].Text, "LIGHTHOUSE is near") || !strings.HasPrefix(hits[1].Text, "…") {
		t.Errorf("%+v", hits)
	}
	if hits := r.Search("ann"); len(hits) != 1 || hits[0].Chat != play || hits[0].Message != "" {
		t.Errorf("%+v", hits)
	}
	if len(r.Search("  ")) != 0 || len(r.Search("lighthouse nowhere")) != 0 {
		t.Error("found too much")
	}
	// Only the version that is shown counts.
	msgs := r.read(id).Messages
	first := "about whales"
	r.must(r.ChangeMessage(id, msgs[1].ID, &first, nil))
	if hits := r.Search("whales"); len(hits) != 1 {
		t.Errorf("%+v", hits)
	}
}
