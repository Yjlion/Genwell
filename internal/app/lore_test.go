package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/fakekobold"
)

func (r *rig) talkOn(id string, times int) {
	r.t.Helper()
	for range times {
		r.must(r.Say(id, "Go on."))
		r.wait("answer", r.quiet(id))
	}
}

func TestLoreIsWrittenAndUsed(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id, err := r.NewChat([]string{r.person("Mira")})
	r.must(err)
	r.talkOn(id, 4)
	if c := r.read(id); len(c.Lore) != 0 {
		t.Fatalf("too early: %+v", c.Lore)
	}
	r.talkOn(id, 1)
	c := r.read(id)
	if len(c.Lore) != 2 || !c.Lore[0].Auto || c.Lore[0].Name != "The Grey Gull" || c.LoreUpto != c.Messages[len(c.Messages)-1].ID {
		t.Fatalf("%+v upto %s", c.Lore, c.LoreUpto)
	}
	r.must(r.Say(id, "Where is the ship?"))
	r.wait("answer", r.quiet(id))
	_, chats := r.fake.Requests()
	if b, _ := json.Marshal(chats[len(chats)-1]); !strings.Contains(string(b), "holds it until a debt is paid") {
		t.Error("the entry was not used")
	}
	// What the person decides stays.
	mine := c.Lore[0]
	mine.Text = "It sank."
	r.must(r.ChangeChat(id, ChatChange{Lore: &LoreChange{At: 0, Was: mine.Name, Entry: &mine}}))
	r.must(r.ChangeChat(id, ChatChange{Lore: &LoreChange{At: 1, Was: "Harbour master"}}))
	if r.ChangeChat(id, ChatChange{Lore: &LoreChange{At: 0, Was: "Harbour master"}}) == nil {
		t.Error("deleted another entry")
	}
	if _, err := r.UpdateLore(bg, id); err != nil {
		t.Fatal(err)
	}
	if c = r.read(id); len(c.Lore) != 1 || c.Lore[0].Text != "It sank." || c.Lore[0].Auto {
		t.Errorf("%+v", c.Lore)
	}
	if _, err := r.UpdateLore(bg, id); err == nil {
		t.Error("looked through nothing")
	}
	no := false
	r.must(r.ChangeChat(id, ChatChange{AutoLore: &no}))
	upto := c.LoreUpto
	r.talkOn(id, 6)
	if c = r.read(id); c.LoreUpto != upto {
		t.Error("it is switched off")
	}
}

func TestOldCardsGetTheirLorebook(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "characters"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "characters", "m.json"), []byte(`{"id":"m","name":"Mira","extra":{"tags":["x"],"character_book":{"entries":[{"keys":["ship"],"content":"{{char}}'s"}]}}}`), 0o600)
	for range 2 { // and only once
		a, err := New(dir, "test")
		if err != nil {
			t.Fatal(err)
		}
		c, _ := a.people.Get("m")
		if len(c.Lore) != 1 || c.Extra["tags"] == nil {
			t.Fatalf("%+v", c)
		}
		if l := a.lore(Chat{ChatInfo: ChatInfo{Members: []string{"m"}}}); l[0].Text != "Mira's" {
			t.Error(l)
		}
	}
}

func TestWriteLore(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	if _, err := r.WriteLore(bg, "", nil, nil); err == nil {
		t.Error("wrote about nobody")
	}
	if l, err := r.WriteLore(bg, "a smuggler", nil, nil); err != nil || len(l) != 2 || l[0].Auto {
		t.Error(l, err)
	}
}

func TestModelsByPurpose(t *testing.T) {
	t.Parallel()
	r, paid := startCloud(t, fakekobold.Options{NoText: true}, nil)
	r.connect()
	ask := with("nanogpt")
	ask.ChatModel, ask.TalkModel, ask.EyeModel = "zai-org/glm-5.3", "maker/honest-7b", "google/gemini-3.8-flash"
	r.must(r.SetThinker(bg, ask))
	c, _ := r.now()
	if !c.Caps.Vision || c.Caps.TextModel != ask.ChatModel || c.Caps.TalkModel != ask.TalkModel || c.Caps.EyeModel != ask.EyeModel {
		t.Fatalf("%+v", c.Caps)
	}
	last := func() any {
		all := paid.Requests("chat")
		return all[len(all)-1].Body["model"]
	}
	if _, err := r.Improve(bg, "a fox"); err != nil || last() != ask.ChatModel {
		t.Error(last(), err)
	}
	id, _ := r.NewChat([]string{r.person("Mira")})
	r.talkOn(id, 1)
	if last() != ask.TalkModel {
		t.Error(last(), "played Mira")
	}
	r.generate(one("a fox"))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	r.must(r.CheckNow(r.Lib.List()[0].ID))
	r.wait("check", r.idle)
	if last() != ask.EyeModel {
		t.Error(last(), "looked at the picture")
	}
	r.ask(r.assistant(), Question{Text: "What is this?", Files: []Upload{photo(t)}})
	if last() != ask.EyeModel {
		t.Error(last(), "was shown a picture in Chat")
	}
	r.must(r.SetThinker(bg, CloudRequest{Service: "nanogpt", TalkModel: "none", EyeModel: "none"}))
	if c, _ := r.now(); c.Caps.Vision || c.Caps.TalkModel != "" || c.Caps.EyeModel != "" {
		t.Errorf("%+v", c.Caps)
	}
	r.talkOn(id, 1)
	if last() != ask.ChatModel {
		t.Error(last())
	}
}
