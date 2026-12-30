package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/fakekobold"
	"github.com/yjlion/genwell/internal/library"
)

func (r *rig) person(name string) string {
	r.t.Helper()
	id, err := r.SaveCharacter(cards.Character{Name: name, Look: "a red coat", Greeting: "Hello, {{user}}."})
	if err != nil {
		r.t.Fatal(err)
	}
	return id
}

func (r *rig) quiet(id string) func() bool {
	return func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.replies[id] == nil && r.recalls[id] == nil
	}
}

func (r *rig) read(id string) Chat {
	r.t.Helper()
	c, err := r.Chat(id)
	r.must(err)
	return c
}

func TestAvatarAndComicPictures(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Model: "flux1-kontext-dev"}, nil).connect()
	mira := r.person("Mira")
	draw := DrawRequest{App: inCharacters, Owner: mira, Batch: mira, Apart: true, Title: "Mira", Cast: []Player{{"Mira", "a red coat", mira}}, Count: 2}
	r.must(r.Draw(draw))
	r.must(r.Draw(draw))
	r.wait("avatars", func() bool { return r.idle() && len(r.Lib.List()) == 4 })
	seen := map[int]bool{}
	for _, im := range r.Lib.List() {
		seen[im.Index] = true
		if im.Check != nil || im.App != inCharacters || !strings.Contains(im.Prompt, "a red coat") {
			t.Errorf("%+v", im)
		}
	}
	if len(seen) != 4 {
		t.Error("avatars replaced each other:", seen)
	}
	r.must(r.Draw(DrawRequest{App: inComics, Owner: "comic", Batch: "panel", Cast: []Player{{"Mira", "a red coat", mira}}, Scene: "on a pier", Shape: "wide"}))
	r.wait("panel", func() bool { return r.idle() && len(r.Lib.List()) == 5 })
	panel := r.Lib.List()[0]
	if panel.Check == nil {
		t.Error("comics are checked")
	}
	imgs, _ := r.fake.Requests()
	last := imgs[len(imgs)-1]
	if refs, _ := last["extra_images"].([]any); len(refs) != 1 || !strings.Contains(last["prompt"].(string), "picture 1 shows Mira") {
		t.Error("the avatar was not used:", last["prompt"])
	}
	r.must(r.More(panel.ID, 1))
	r.wait("another version", func() bool { return r.idle() && len(r.Lib.List()) == 6 })
	if im := r.Lib.List()[0]; im.Batch != "panel" || im.Owner != "comic" || im.App != inComics {
		t.Errorf("a version got lost: %+v", im)
	}
	r.gone(r.DeleteCharacter(mira))
	if n := len(r.Lib.List()); n != 2 {
		t.Error(n, "pictures left, want those of the comic")
	}
	if r.Draw(DrawRequest{App: "x", Owner: "y", Batch: "z", Scene: "s"}) == nil || r.Draw(DrawRequest{App: inComics, Owner: "y", Batch: "z"}) == nil {
		t.Error("drew something without a place or a description")
	}
}

func TestDrawWithoutText(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{NoText: true}, nil).connect()
	r.must(r.Draw(DrawRequest{App: inComics, Owner: "c", Batch: "p", Scene: "on a pier", Style: "ink", Cast: []Player{{Name: "Mira", Look: "red coat"}}}))
	r.wait("panel", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	if p := r.Lib.List()[0].Prompt; p != "ink, red coat, on a pier" {
		t.Error(p)
	}
}

func TestChat(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, func(a *App) { a.prefs.Me.Name = "Ann" }).connect()
	id, err := r.NewChat([]string{r.person("Mira")}, "")
	r.must(err)
	if c := r.read(id); c.Messages[0].text() != "Hello, Ann." {
		t.Errorf("%+v", c)
	}
	r.must(r.Say(id, "Where are we?"))
	if r.Say(id, "Hey?") == nil {
		t.Error("talked over her")
	}
	r.wait("answer", r.quiet(id))
	c := r.read(id)
	if len(c.Messages) != 3 || !strings.Contains(c.Messages[2].text(), "Where are we?") {
		t.Fatalf("%+v", c.Messages)
	}
	last := c.Messages[2].ID
	if r.Regenerate(id, c.Messages[0].ID) == nil {
		t.Error("rewrote history")
	}
	r.must(r.Regenerate(id, last))
	r.wait("another answer", r.quiet(id))
	c = r.read(id)
	if m := c.Messages[2]; len(c.Messages) != 3 || len(m.Texts) != 2 || m.At != 1 {
		t.Fatalf("%+v", c.Messages)
	}
	_, chats := r.fake.Requests()
	b, _ := json.Marshal(chats[len(chats)-1])
	if strings.Contains(string(b), "Answer 1") {
		t.Error("the first try was shown to the model")
	}
	zero, text := 0, "Edited."
	r.must(r.ChangeMessage(id, last, nil, &zero))
	r.must(r.ChangeMessage(id, last, &text, nil))
	r.gone(r.DeleteMessage(id, c.Messages[1].ID))
	again, err := New(r.DataDir, "test")
	r.must(err)
	c, _ = again.Chat(id)
	if len(c.Messages) != 2 || c.Messages[1].text() != "Edited." || len(c.Messages[1].Texts) != 2 {
		t.Errorf("after a restart: %+v", c.Messages)
	}
}

func TestStopKeepsWhatIsThere(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{StepTime: 10 * time.Millisecond}, nil).connect()
	id, _ := r.NewChat([]string{r.person("Mira")}, "")
	r.must(r.Say(id, "Tell me everything"))
	r.wait("some words", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.replies[id] != nil && len(r.replies[id].view.Text) > 20
	})
	r.StopReply(id)
	r.wait("the end", r.quiet(id))
	c := r.read(id)
	if len(c.Messages) != 3 || strings.Contains(c.Messages[2].text(), "every word of it") {
		t.Errorf("%+v", c.Messages)
	}
	r.wait("koboldcpp to stop", func() bool {
		r.fake.SetOptions(func(o *fakekobold.Options) {})
		return r.free()
	})
	// A reply that breaks off is kept as well, with an explanation.
	events, leave := r.Subscribe()
	defer leave()
	r.fake.SetOptions(func(o *fakekobold.Options) { o.BreakChat = true })
	r.wait("the connection", func() bool { return r.status() == "online" })
	r.must(r.Say(id, "Go on"))
	r.wait("the end", r.quiet(id))
	if c := r.read(id); len(c.Messages) != 5 {
		t.Errorf("%+v", c.Messages)
	}
	told := false
	for len(events) > 0 {
		told = told || strings.Contains(string(<-events), `"error":`)
	}
	if !told {
		t.Error("nobody was told")
	}
}

func TestGroupAndImpersonation(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Say: "Mira: Fine by me.\nTom: And by me!"}, nil).connect()
	mira, tom := r.person("Mira"), r.person("Tom")
	id, err := r.NewChat([]string{mira, tom}, "")
	r.must(err)
	r.must(r.Say(id, "Shall we?"))
	r.wait("both", r.quiet(id))
	c := r.read(id)
	// Tom's reply starts with Mira's name, so nothing of it is his.
	if len(c.Messages) != 3 || c.Messages[2].Who != mira || c.Messages[2].text() != "Fine by me." {
		t.Fatalf("%+v", c.Messages)
	}
	r.fake.SetOptions(func(o *fakekobold.Options) { o.Say = "" })
	r.must(r.Say(id, "And you?"))
	r.wait("both", r.quiet(id))
	if c = r.read(id); len(c.Messages) != 6 || c.Messages[4].Who != mira || c.Messages[5].Who != tom {
		t.Fatalf("%+v", c.Messages)
	}
	off := false
	r.must(r.ChangeChat(id, ChatChange{TakeTurns: &off}))
	r.must(r.Say(id, "Tom?"))
	r.must(r.Speak(id, tom))
	r.wait("Tom", r.quiet(id))
	if c = r.read(id); len(c.Messages) != 8 || c.Messages[7].Who != tom {
		t.Fatalf("%+v", c.Messages)
	}
	r.gone(r.DeleteCharacter(tom))
	r.must(r.Speak(id, tom))
	r.wait("nothing", r.quiet(id))
	if c = r.read(id); len(c.Messages) != 8 || c.Names[tom] != "Tom" {
		t.Error("a deleted character spoke, or was forgotten")
	}
}

func TestMemory(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Context: 2048}, nil).connect()
	id, _ := r.NewChat([]string{r.person("Mira")}, "")
	long := strings.Repeat("We sailed on and on. ", 40)
	for range 6 {
		r.must(r.Say(id, long))
		r.wait("answer", r.quiet(id))
	}
	c := r.read(id)
	if !strings.Contains(c.Memory, "sail at dawn") || c.find(c.Upto) < 1 {
		t.Fatalf("memory %q up to %d", c.Memory, c.find(c.Upto))
	}
	r.must(r.Say(id, "Remember?"))
	r.wait("answer", r.quiet(id))
	_, chats := r.fake.Requests()
	told := false
	for _, x := range chats {
		b, _ := json.Marshal(x["messages"])
		told = told || (x["stream"] == true && strings.Contains(string(b), "sail at dawn"))
	}
	if !told {
		t.Error("the memory was not used")
	}
	// Changing what it covers makes it wrong.
	text := "Something else."
	r.must(r.ChangeMessage(id, c.Messages[1].ID, &text, nil))
	if c = r.read(id); c.Memory != "" || c.Upto != "" {
		t.Error("an outdated memory was kept")
	}
	mine := "Ann is the captain."
	r.must(r.ChangeChat(id, ChatChange{Memory: &mine}))
	r.must(r.ChangeMessage(id, c.Messages[1].ID, &text, nil))
	if c = r.read(id); c.Memory != mine {
		t.Error("the person's own memory was thrown away")
	}
}

func TestScene(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id, _ := r.NewChat([]string{r.person("Mira")}, "")
	r.must(r.DrawScene(id))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	c, im := r.read(id), r.Lib.List()[0]
	m := c.Messages[len(c.Messages)-1]
	if !m.Picture || im.Batch != m.ID || im.App != inRoleplay || im.Check != nil {
		t.Errorf("%+v %+v", m, im)
	}
	r.must(r.Say(id, "Lovely"))
	r.wait("answer", r.quiet(id))
	r.gone(r.DeleteMessage(id, m.ID))
	if len(r.Lib.List()) != 0 {
		t.Error("the picture stayed behind")
	}
	r.must(r.DrawScene(id))
	r.gone(r.DeleteChat(id))
	r.wait("nothing left", func() bool { return r.idle() && len(r.Lib.List()) == 0 })
	if _, err := r.Chat(id); err == nil {
		t.Error("the chat is still there")
	}
}

func TestCards(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	var pic bytes.Buffer
	_ = png.Encode(&pic, image.NewNRGBA(image.Rect(0, 0, 100, 150)))
	card, err := (cards.Character{Name: "Zoë / ../x", About: "A pilot", Look: "red hair"}).PNG(pic.Bytes())
	r.must(err)
	id, note, err := r.ImportCharacter(card)
	r.must(err)
	if note != "" || r.avatar(id) == "" {
		t.Error("no avatar:", note)
	}
	b, name, err := r.ExportCharacter(id, true)
	r.must(err)
	back, _, err := cards.Read(b)
	if err != nil || back.Look != "red hair" || strings.ContainsAny(name, "/\\ ") {
		t.Error(name, back, err)
	}
	if _, _, err := r.ImportCharacter(pic.Bytes()); err == nil || len(r.characters()) != 1 {
		t.Error("a plain picture became a character")
	}
	look, err := r.LookAt(context.Background(), r.avatar(id))
	if err != nil || !strings.Contains(look, "red coat") {
		t.Error(look, err)
	}
}

func TestComicRevisionsAndExport(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	info, err := r.SaveComic(Comic{ComicInfo: ComicInfo{Title: "The / Harbour"}, Doc: json.RawMessage(`{"pages":[]}`)})
	r.must(err)
	c, err := r.Comic(info.ID)
	r.must(err)
	_, err = r.SaveComic(c)
	r.must(err)
	if _, err = r.SaveComic(c); err == nil {
		t.Error("an old copy replaced a newer one")
	}
	var page bytes.Buffer
	_ = jpeg.Encode(&page, image.NewGray(image.Rect(0, 0, 60, 90)), nil)
	seen := map[string]bool{}
	for _, f := range []string{"pdf", "cbz", "png", "png"} { // within a second, often
		r.must(r.ExportPage(info.ID, 0, page.Bytes(), false))
		if f == "pdf" && r.ExportPage(info.ID, 2, page.Bytes(), false) == nil {
			t.Error("skipped a page")
		}
		r.must(r.ExportPage(info.ID, 0, page.Bytes(), false))
		r.must(r.ExportPage(info.ID, 1, page.Bytes(), false))
		path, err := r.ExportComic(info.ID, f, 168)
		r.must(err)
		if st, err := os.Stat(path); err != nil || st.Size() == 0 || !strings.HasPrefix(path, r.DataDir) || seen[path] {
			t.Error(path, err)
		}
		seen[path] = true
	}
	if _, err := r.ExportComic(info.ID, "pdf", 168); err == nil {
		t.Error("exported nothing")
	}
}

func TestOldPicturesBelongToImages(t *testing.T) {
	var im library.Image
	_ = json.Unmarshal([]byte(`{"id":"a","batch":"b"}`), &im)
	if b, _ := json.Marshal(im); im.App != "" || strings.Contains(string(b), `"app"`) {
		t.Error("old pictures changed:", string(b))
	}
}
