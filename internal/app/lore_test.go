package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/cards"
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
	id, err := r.NewChat([]string{r.person("Mira")}, "")
	r.must(err)
	r.talkOn(id, 6)
	if c := r.read(id); c.AutoLore || len(cards.Items(c.Book)) != 0 || c.LoreUpto != "" {
		t.Fatalf("nobody asked for it: %s", c.Book)
	}
	yes, no := true, false
	r.must(r.ChangeChat(id, ChatChange{AutoLore: &yes}))
	r.talkOn(id, 1)
	c := r.read(id)
	l := cards.Items(c.Book)
	if len(l) != 2 || !l[0].Open || l[0].Name != "The Grey Gull" || c.LoreUpto != c.Messages[len(c.Messages)-1].ID {
		t.Fatalf("%s upto %s", c.Book, c.LoreUpto)
	}
	r.must(r.Say(id, "Where is the ship?"))
	r.wait("answer", r.quiet(id))
	_, chats := r.fake.Requests()
	if b, _ := json.Marshal(chats[len(chats)-1]); !strings.Contains(string(b), "holds it until a debt is paid") {
		t.Error("the entry was not used")
	}
	if c = r.read(id); !slices.Contains(c.Messages[len(c.Messages)-1].Lore, "The Grey Gull") {
		t.Error("not said which entries were used")
	}

	// A branch from before they were written does not know them, a later one does.
	early, err := r.Branch(id, c.Messages[2].ID)
	r.must(err)
	late, err := r.Branch(id, c.Messages[len(c.Messages)-1].ID)
	r.must(err)
	if e, l := r.read(early), r.read(late); len(cards.Items(e.Book)) != 0 || e.LoreUpto != "" || len(cards.Items(l.Book)) != 2 || l.find(l.LoreUpto) < 0 {
		t.Errorf("%s %s", e.Book, l.Book)
	}

	// What the person decides stays: they change one and remove the other.
	var b struct {
		Entries []map[string]any `json:"entries"`
	}
	r.must(json.Unmarshal(c.Book, &b))
	b.Entries = b.Entries[:1]
	b.Entries[0]["content"] = "It sank."
	mine, _ := json.Marshal(b)
	r.must(r.ChangeChat(id, ChatChange{Lore: &BookChange{mine, c.Book}}))
	if r.ChangeChat(id, ChatChange{Lore: &BookChange{json.RawMessage(`{"entries":3}`), c.Book}}) == nil {
		t.Error("took nonsense")
	}
	if _, err := r.UpdateLore(bg, id); err != nil {
		t.Fatal(err)
	}
	c = r.read(id)
	if l = cards.Items(c.Book); len(l) != 1 || l[0].Text != "It sank." || l[0].Open {
		t.Errorf("%s", c.Book)
	}
	if _, err := r.UpdateLore(bg, id); err == nil {
		t.Error("looked through nothing")
	}
	// The last message it read may go.
	_, err = r.DeleteMessage(id, c.LoreUpto)
	r.must(err)
	if c = r.read(id); c.find(c.LoreUpto) != len(c.Messages)-1 {
		t.Error("it would read everything again")
	}
	r.must(r.ChangeChat(id, ChatChange{AutoLore: &no}))
	r.talkOn(id, 6)
	if now := r.read(id); now.LoreUpto != c.LoreUpto {
		t.Error("it is switched off")
	}
}

func TestWriteLore(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	if _, err := r.WriteLore(bg, "", nil, nil); err == nil {
		t.Error("wrote about nobody")
	}
	if l, err := r.WriteLore(bg, "a smuggler", nil, nil); err != nil || len(l) != 2 || !strings.Contains(string(l[0]), "debt is paid") {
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
	id, _ := r.NewChat([]string{r.person("Mira")}, "")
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
