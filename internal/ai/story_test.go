package ai

import (
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/models"
)

var mira = Actor{Name: "Mira", About: "{{char}} smuggles things for {{user}}.", Personality: "Dry"}

func TestReplyTakesTurns(t *testing.T) {
	k := Talk{Speaker: mira, Me: Actor{Name: "Ann"}, Lines: []Line{{"Mira", "You're late."}, {"Ann", "Sorry."}, {"Ann", "Really."}}}
	r, dropped, _ := k.Reply(8192)
	if dropped != 0 || !strings.Contains(r.System, "Mira smuggles things for Ann.") {
		t.Error(dropped, r.System)
	}
	// Starts and ends with the person, and never has two in a row.
	if len(r.Turns) != 2 || r.Turns[0].Model || !r.Turns[1].Model || r.User != "Sorry.\n\nReally." {
		t.Errorf("%+v %q", r.Turns, r.User)
	}
	k.Lines = k.Lines[:1]
	if r, _, _ = k.Reply(8192); !strings.Contains(r.User, "goes on") {
		t.Errorf("last word was hers: %q", r.User)
	}
	k.Lines = nil
	if r, _, _ = k.Reply(8192); len(r.Turns) != 0 || r.User == "" {
		t.Errorf("empty chat: %+v", r)
	}
	k.Others = []Actor{{Name: "Tom"}}
	k.Lines = []Line{{"Ann", "Hi both."}, {"Tom", "Hello."}}
	if r, _, _ = k.Reply(8192); !strings.Contains(r.User, "Ann: Hi both.\n\nTom: Hello.") || len(r.Stop) != 2 {
		t.Errorf("group: %q %v", r.User, r.Stop)
	}
}

func TestReplyFitsTheModel(t *testing.T) {
	k := Talk{Speaker: mira, Me: Actor{Name: "Ann"}}
	for i := 0; i < 600; i++ {
		k.Lines = append(k.Lines, Line{"Ann", strings.Repeat("word ", 60)}, Line{"Mira", "Yes."})
	}
	for _, size := range []int{0, 1024, 4096, 32768} {
		r, dropped, _ := k.Reply(size)
		used := Tokens(r.System) + Tokens(r.User) + r.MaxTokens
		for _, x := range r.Turns {
			used += Tokens(x.Text)
		}
		if size == 0 {
			size = 4096
		}
		if used > size || dropped == 0 {
			t.Errorf("%d tokens for a model with %d, %d dropped", used, size, dropped)
		}
	}
}

func TestClean(t *testing.T) {
	k := Talk{Speaker: mira, Me: Actor{Name: "Ann"}, Others: []Actor{{Name: "Tom"}}}
	for in, want := range map[string]string{
		"Mira: Hello.":                          "Hello.",
		"<think>hm</think>Hello.":               "Hello.",
		"Hello.<think>and then":                 "Hello.",
		"<think>still going":                    "",
		"Hello.\nAnn: Hi!":                      "Hello.",
		"Hello.\n\n**Tom:** Hi!":                "Hello.",
		"I told Tom: go home.":                  "I told Tom: go home.",
		"**Mira:** *smiles* Fine.\n\nAnd so on": "*smiles* Fine.\n\nAnd so on",
	} {
		if got, _ := k.Clean(in); got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
}

func TestDepict(t *testing.T) {
	d := Depiction{Cast: []Person{{"Mira", "short black hair, red coat."}}, Scene: "Mira on a pier", Style: "ink comic", Shot: "close-up"}
	good := `{"prompt":"ink comic, close-up of a woman with short black hair","negative":"crowd","notes":""}`
	p, err := Depict(bg, &script{replies: []string{good}}, models.Get("sdxl", false, 0), d)
	if err != nil || !strings.Contains(p.Negative, "speech bubble") || !strings.HasPrefix(p.Prompt, "ink comic") {
		t.Errorf("%+v %v", p, err)
	}
	// A model that rambles is no reason to draw nothing.
	p, err = Depict(bg, &script{replies: []string{"no", "no"}}, models.Get("sdxl", false, 0), d)
	if err != nil || p.Prompt != "ink comic, close-up, short black hair, red coat, Mira on a pier" {
		t.Errorf("plain: %+v %v", p, err)
	}
	if p, _ = Depict(bg, &script{replies: []string{good}}, models.Get("flux-dev", false, 0), d); p.Negative != "" {
		t.Error("a negative prompt for a model without one")
	}
}

func TestFill(t *testing.T) {
	c := &script{replies: []string{`{"look":" red coat ","name":"Eve","about":""}`}}
	out, err := Fill(bg, c, "a smuggler", map[string]string{"name": "Mira"}, []string{"about", "look"})
	if err != nil || len(out) != 1 || out["look"] != "red coat" {
		t.Errorf("%v %v", out, err)
	}
	if !strings.Contains(c.seen[0].User, "Already decided, name:\nMira") || strings.Contains(string(c.seen[0].Schema), "greeting") {
		t.Error(c.seen[0].User, string(c.seen[0].Schema))
	}
	if _, err := Fill(bg, c, " ", nil, []string{"about"}); err == nil {
		t.Error("made somebody up from nothing")
	}
}

func TestScript(t *testing.T) {
	c := &script{replies: []string{`{"title":"T","cast":[{"name":"mira","look":"changed"},{"name":"Tom","look":"old"}],"pages":["a","b","c"]}`,
		`{"panels":[{"shot":"wide","scene":"pier","cast":["Mira"],"words":[{"kind":"speech","who":"Mira","text":" "}]},{"scene":""}]}`}}
	o, err := MakeOutline(bg, c, "idea", 2, []Person{{"Mira", "red coat"}})
	if err != nil || len(o.Pages) != 2 || len(o.Cast) != 2 || o.Cast[0].Look != "red coat" {
		t.Fatalf("%+v %v", o, err)
	}
	p, err := WritePage(bg, c, o, 1, 2, "", false, false)
	if err != nil || len(p) != 1 || p[0].Words == nil || len(p[0].Words) != 0 {
		t.Errorf("%+v %v", p, err)
	}
	if _, err := WritePage(bg, c, o, 2, 2, "", false, false); err == nil {
		t.Error("a page that does not exist")
	}
	if last := c.seen[len(c.seen)-1]; !strings.Contains(string(last.Schema), `"speech"`) {
		t.Error(string(last.Schema))
	}
}

func TestMagazineHasOnlyCaptions(t *testing.T) {
	c := &script{replies: []string{`{"panels":[{"shot":"wide","scene":"pier","cast":[],"words":[{"kind":"speech","who":"Mira","text":"She waits."}]}]}`}}
	p, err := WritePage(bg, c, Outline{Pages: []string{"a"}}, 0, 1, "", false, true)
	if err != nil || len(p) != 1 || len(p[0].Words) != 1 || p[0].Words[0] != (Words{"caption", "", "She waits."}) {
		t.Errorf("%+v %v", p, err)
	}
	if s := string(c.seen[0].Schema); strings.Contains(s, "speech") || !strings.Contains(s, `"caption"`) {
		t.Error(s)
	}
	if s := c.seen[0].System; strings.Contains(s, "speech") || !strings.Contains(s, "Never write dialogue") {
		t.Error(s)
	}
}
