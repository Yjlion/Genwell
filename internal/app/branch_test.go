package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/fakekobold"
)

func TestBranchStandsByItself(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id := r.assistant()
	r.ask(id, Question{Text: "Look", Files: []Upload{photo(t), sound(), {Name: "a.txt", Kind: "file", Data: []byte("words")}}})
	r.must(r.Ask(id, Question{Text: "Draw a ship", Draw: true}))
	r.wait("the picture", r.idle)
	c := r.read(id)
	r.ask(id, Question{Text: "Later"})
	pics, files := len(r.Lib.List()), r.files(id)
	copied, err := r.Branch(id, c.Messages[len(c.Messages)-1].ID)
	r.must(err)
	n := r.read(copied)
	if len(n.Messages) != len(c.Messages) || r.files(copied) != files || len(r.Lib.List()) != 2*pics || !strings.HasSuffix(n.Title, "(branch)") {
		t.Fatal(len(n.Messages), r.files(copied), len(r.Lib.List()), n.Title)
	}
	for i, m := range n.Messages {
		if m.ID == c.Messages[i].ID || m.text() != c.Messages[i].text() {
			t.Error("message", i, m)
		}
	}
	_, err = r.DeleteChat(id)
	r.must(err)
	r.must(r.EmptyTrash())
	if r.files(copied) != files || len(r.Lib.List()) != pics {
		t.Error("the branch lost something")
	}
	for _, f := range n.Messages[0].Files {
		if f.Kind == "picture" {
			if _, err := r.Lib.Bytes(f.ID); err != nil {
				t.Error(err)
			}
		}
	}
	r.ask(copied, Question{Text: "And now?"})
	if _, err := r.Branch(copied, "nothing"); err == nil {
		t.Error("branched from nowhere")
	}
}

func TestBranchMemory(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id, err := r.NewChat([]string{r.person("Ann")}, "")
	r.must(err)
	for _, s := range []string{"one", "two", "three"} {
		r.must(r.Say(id, s))
		r.wait("reply", r.quiet(id))
	}
	c := r.read(id)
	r.mu.Lock()
	r.must(r.changeChat(id, func(c *Chat) error { c.Memory, c.Upto = "They met.", c.Messages[3].ID; return nil }))
	r.mu.Unlock()
	early, err := r.Branch(id, c.Messages[2].ID)
	r.must(err)
	late, err := r.Branch(id, c.Messages[4].ID)
	r.must(err)
	if e := r.read(early); e.Memory != "" || e.Upto != "" {
		t.Error("it remembers what has not happened:", e.Memory)
	}
	if l := r.read(late); l.Memory != "They met." || l.Upto != l.Messages[3].ID {
		t.Error(l.Memory, l.Upto)
	}
}

func TestPersonasAndSettings(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	list := []Persona{{Me: Me{Name: "Captain Vane", About: "wanted in three ports"}}}
	r.SetOptions(Options{Me: &Me{Name: "Sam"}, Personas: &list})
	_, prefs := r.now()
	vane := prefs.Personas[0].ID
	ann := r.person("Ann")
	id, err := r.NewChat([]string{ann}, vane)
	r.must(err)
	if got := r.read(id).Messages[0].text(); got != "Hello, Captain Vane." {
		t.Error(got)
	}
	say := func() string {
		r.must(r.Say(id, "Hi"))
		r.wait("reply", r.quiet(id))
		return r.sent()
	}
	if s := say(); !strings.Contains(s, "wanted in three ports") || strings.Contains(s, "Sam") {
		t.Error(s)
	}
	long, calm, note, odd := "long", "calm", "Ann is in a hurry", "wild"
	r.must(r.ChangeChat(id, ChatChange{Length: &long, Mood: &calm, Note: &note}))
	r.must(r.ChangeChat(id, ChatChange{Length: &odd}))
	if s := say(); !strings.Contains(s, "Ann is in a hurry") || !strings.Contains(s, "four to seven paragraphs") {
		t.Error(s)
	}
	list = nil
	r.SetOptions(Options{Personas: &list}) // deleted: the usual one again
	if s := say(); !strings.Contains(s, "Never speak, act or decide for Sam") {
		t.Error(s)
	}
}

func TestLoreIsUsedAndShown(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	ann := r.person("Ann")
	c, _ := r.people.Get(ann)
	c.Book = json.RawMessage(`{"entries":[{"keys":["lamp"],"content":"The lamp is haunted.","name":"The lamp"}]}`)
	_, err := r.SaveCharacter(c)
	r.must(err)
	if c, _ = r.people.Get(ann); c.Book != nil || !c.HasLore() {
		t.Fatalf("%+v", c)
	}
	_, err = r.SaveCharacter(cards.Character{ID: ann, Name: "Ann"}) // the window does not send it each time
	r.must(err)
	id, err := r.NewChat([]string{ann}, "")
	r.must(err)
	r.must(r.Say(id, "Is that a LAMP?"))
	r.wait("reply", r.quiet(id))
	msgs := r.read(id).Messages
	if last := msgs[len(msgs)-1]; len(last.Lore) != 1 || last.Lore[0] != "The lamp" || !strings.Contains(r.sent(), "haunted") {
		t.Errorf("%+v", last)
	}
	c.Book = json.RawMessage(`{"entries":7}`)
	if _, err := r.SaveCharacter(c); err == nil {
		t.Error("took nonsense")
	}
}
