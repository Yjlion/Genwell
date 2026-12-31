package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/fakekobold"
)

// gone checks that something was deleted, and returns what it is in the trash.
func (r *rig) gone(bin string, err error) string {
	r.t.Helper()
	r.must(err)
	return bin
}

func text(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestChatComesBack(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id := r.assistant()
	r.ask(id, Question{Text: "Look", Files: []Upload{photo(t), sound(), {Name: "a.txt", Kind: "file", Data: []byte("words")}}})
	before, files := r.read(id), r.files(id)
	pic := r.Lib.List()[0].ID
	bin := r.gone(r.DeleteChat(id))
	if len(r.Lib.List()) != 0 || r.files(id) != 0 || len(r.trashList()) != 1 {
		t.Fatal("something stayed behind")
	}
	if v := r.trashList()[0]; v.Kind != binChat || !v.Picture || v.Size == 0 {
		t.Errorf("%+v", v)
	}
	if b, err := r.TrashThumb(bin); err != nil || len(b) == 0 {
		t.Error(err)
	}
	events, leave := r.Subscribe()
	defer leave()
	<-events
	r.must(r.Restore(bin))
	for _, want := range []string{"images-back", "trash", "chat"} {
		if got := string(<-events); !strings.Contains(got, `"type":"`+want+`"`) {
			t.Errorf("wanted %s: %.90s", want, got)
		}
	}
	if text(r.read(id)) != text(before) || r.files(id) != files || r.Lib.List()[0].ID != pic {
		t.Error("the chat is not what it was")
	}
	again, err := New(r.DataDir, "test")
	r.must(err)
	if c, err := again.Chat(id); err != nil || text(c.Messages) != text(before.Messages) || len(again.Lib.List()) != 1 || len(again.trashList()) != 0 {
		t.Error("not on the disk", err)
	}
	if r.Restore(bin) == nil {
		t.Error("restored twice")
	}
}

func TestMessagesComeBackInPlace(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id, _ := r.NewChat([]string{r.person("Mira")}, "")
	r.must(r.Say(id, "One"))
	r.wait("answer", r.quiet(id))
	r.must(r.DrawScene(id))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	before := text(r.read(id).Messages)
	var bins []string
	for _, n := range []int{1, 2, 0} { // leaves the greeting's place empty too
		bins = append(bins, r.gone(r.DeleteMessage(id, r.read(id).Messages[n].ID)))
	}
	if len(r.Lib.List()) != 0 || len(r.read(id).Messages) != 1 {
		t.Fatal("not deleted")
	}
	for i := len(bins) - 1; i >= 0; i-- {
		r.must(r.Restore(bins[i]))
	}
	if now := text(r.read(id).Messages); now != before {
		t.Errorf("%s\n%s", before, now)
	}
	// Without its chat, a message has nowhere to go.
	one := r.gone(r.DeleteMessage(id, r.read(id).Messages[1].ID))
	chat := r.gone(r.DeleteChat(id))
	if err := r.Restore(one); err == nil || !strings.Contains(err.Error(), "Restore that first") {
		t.Error(err)
	}
	r.must(r.Restore(chat))
	r.must(r.Restore(one))
	if now := text(r.read(id).Messages); now != before {
		t.Errorf("%s\n%s", before, now)
	}
	r.gone(r.DeleteMessage(id, r.read(id).Messages[1].ID))
	r.gone(r.DeleteChat(id))
	r.must(r.EmptyTrash())
	if left, _ := os.ReadDir(filepath.Join(r.DataDir, "trash")); len(left) != 0 || len(r.trashList()) != 0 {
		t.Error("left:", left)
	}
}

func TestCharacterAndComicComeBack(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{CleanChecks: true}, nil).connect()
	mira := r.person("Mira")
	comic, err := r.SaveComic(Comic{ComicInfo: ComicInfo{Title: "Tides", Pages: 1}, Doc: json.RawMessage(`{"idea":"x"}`)})
	r.must(err)
	r.must(r.Draw(DrawRequest{App: inCharacters, Owner: mira, Batch: mira, Prompt: "her", Count: 2}))
	r.must(r.Draw(DrawRequest{App: inComics, Owner: comic.ID, Batch: "panel", Prompt: "a pier"}))
	r.wait("pictures", func() bool { return r.idle() && len(r.Lib.List()) == 3 })
	a, b := r.gone(r.DeleteCharacter(mira)), r.gone(r.DeleteComic(comic.ID))
	if len(r.Lib.List()) != 0 || len(r.characters()) != 0 || len(r.comicList()) != 0 {
		t.Fatal("not deleted")
	}
	r.must(r.Restore(b))
	r.must(r.Restore(a))
	if c, err := r.Comic(comic.ID); err != nil || c.Rev != comic.Rev || len(r.Lib.List()) != 3 || r.avatar(mira) == "" {
		t.Error("not back:", err)
	}
	// One that was opened and left empty is not worth keeping.
	id, err := r.SaveCharacter(cards.Character{})
	r.must(err)
	if bin := r.gone(r.DeleteCharacter(id)); bin != "" || len(r.trashList()) != 0 {
		t.Error("an empty character is in the trash")
	}
}
