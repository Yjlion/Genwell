package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/models"
)

type script struct {
	replies []string
	seen    []backend.ChatRequest
}

func (s *script) Chat(_ context.Context, r backend.ChatRequest) (string, error) {
	s.seen = append(s.seen, r)
	if len(s.replies) == 0 {
		return "", errors.New("empty")
	}
	out := s.replies[0]
	s.replies = s.replies[1:]
	return out, nil
}

var bg = context.Background()

func TestImproveSurvivesMessyReplies(t *testing.T) {
	good := `{"prompt":"a red fox, snow","negative":"dog","notes":"n"}`
	for name, replies := range map[string][]string{
		"clean":        {good},
		"fenced":       {"Sure! Here you go:\n```json\n" + good + "\n```\nEnjoy {friend}!"},
		"thinking":     {"<think>maybe {\"prompt\":\"wrong\"}</think>" + good},
		"second try":   {"I can't do that", good},
		"cut off once": {`{"prompt":"a red`, good},
	} {
		c := &script{replies: replies}
		p, err := Improve(bg, c, models.Get("sdxl", false, 0), "fox <lora:snow:0.8>")
		if err != nil || p.Prompt != "a red fox, snow <lora:snow:0.8>" || !strings.HasPrefix(p.Negative, "dog, low quality") {
			t.Errorf("%s: %+v %v", name, p, err)
		}
		if strings.Contains(c.seen[0].User, "<lora") {
			t.Error("lora tags should not reach the text model")
		}
	}
	if _, err := Improve(bg, &script{replies: []string{"no", "still no"}}, models.Get("sdxl", false, 0), "x"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("want ErrUnreadable, got %v", err)
	}
}

func TestStyleFollowsModel(t *testing.T) {
	reply := `{"prompt":"1girl, solo, score_9","negative":"x","notes":""}`
	p, _ := Improve(bg, &script{replies: []string{reply}}, models.Get("pony", false, 0), "girl")
	if p.Prompt != "score_8_up, score_7_up, 1girl, solo, score_9" {
		t.Errorf("quality tags: %q", p.Prompt)
	}
	c := &script{replies: []string{reply}}
	p, _ = Improve(bg, c, models.Get("flux-dev", false, 0), "girl")
	if p.Negative != "" || !strings.Contains(c.seen[0].System, "ignores negative prompts") {
		t.Errorf("flux must not get a negative prompt: %+v", p)
	}
}

func TestSDXSRules(t *testing.T) {
	p := models.Get("sdxs", true, 1)
	system := func(idea string) string {
		c := &script{replies: []string{`{"prompt":"photo, a cat","negative":"","notes":""}`}}
		if _, err := Improve(bg, c, p, idea); err != nil {
			t.Fatal(err)
		}
		return c.seen[0].System
	}
	for idea, photo := range map[string]bool{"a cat": true, "a party": true, "a castle, watercolour painting": false, "an anime girl": false, "a fox in the style of Klimt": false} {
		if s := system(idea); strings.Contains(s, `the word "photo"`) != photo || !strings.Contains(s, "must be large") {
			t.Errorf("%s: %s", idea, s)
		}
	}
	plan := func(mode, idea, vary string) (string, string) {
		c := &script{replies: []string{`{"shared":"old sailor, blue vest.","items":[{"title":"a","prompt":"close-up, opening a chest."},{"title":"b","prompt":"full view, smiling"}],"negative":""}`}}
		pl, err := MakePlan(bg, c, p, mode, idea, vary, 2)
		if err != nil {
			t.Fatal(err)
		}
		return pl.Items[0].Prompt, c.seen[0].System
	}
	// What comes first counts most, so the scene goes before the character.
	if got, s := plan("sequence", "a sailor", ""); got != "photo, close-up, opening a chest, old sailor, blue vest." || strings.Contains(s, "art style is what varies") {
		t.Errorf("%q", got)
	}
	if got, s := plan("variations", "a sailor", "art style"); strings.HasPrefix(got, "photo") || !strings.Contains(s, "art style is what varies") {
		t.Errorf("%q", got)
	}
	if got, _ := plan("sequence", "a sailor, comic book style", ""); strings.HasPrefix(got, "photo") {
		t.Errorf("%q", got)
	}
}

func TestPlan(t *testing.T) {
	c := &script{replies: []string{`{"shared":"A knight in blue armour.","items":[{"title":"","prompt":"He wakes."},{"title":"Ride","prompt":"He rides."},{"title":"x","prompt":" "}],"negative":""}`}}
	pl, err := MakePlan(bg, c, models.Get("flux-dev", false, 0), "sequence", "knight", "", 3)
	if err != nil || len(pl.Items) != 2 || pl.Items[1].Prompt != "A knight in blue armour. He rides." || pl.Items[0].Title != "Picture 1" {
		t.Errorf("%+v %v", pl, err)
	}
	if _, err := MakePlan(bg, &script{replies: []string{`{"items":[]}`, `{"items":[]}`}}, models.Get("sdxl", false, 0), "variations", "x", "", 4); err == nil {
		t.Error("an empty plan should fail")
	}
}

func TestCheckLetsLaterChangesWin(t *testing.T) {
	for request, changed := range map[string]bool{"a man in a yellow hat": false, "a man in a yellow hat\n" + Changed + "a red hat": true, Changed + "a red hat": true} {
		c := &script{replies: []string{`{"summary":"s","issues":[]}`}}
		if _, err := Check(bg, c, []byte{1}, request, ""); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(c.seen[0].User, "no longer counts") != changed {
			t.Errorf("%q: %s", request, c.seen[0].User)
		}
	}
}

func TestCheckCleansBoxes(t *testing.T) {
	c := &script{replies: []string{`{"summary":"s","issues":[
		{"problem":"six fingers","kind":"anatomy","severity":"major","confidence":"high","local":true,"box":{"left":10,"top":60,"right":25,"bottom":80}},
		{"problem":"bad box","local":true,"box":{"left":80,"top":10,"right":20,"bottom":900}},
		{"problem":"","local":true,"box":{"left":1,"top":1,"right":9,"bottom":9}}]}`}}
	r, err := Check(bg, c, []byte{1}, "a", "b")
	if err != nil || len(r.Issues) != 2 || !r.Issues[0].Local || r.Issues[1].Local {
		t.Errorf("%+v %v", r, err)
	}
	cut := `{"summary":"ok","issues":[{"problem":"x","box":{"left":1,"top":1,"right":9,"bottom":9}},{"pro`
	if r, err := Check(bg, &script{replies: []string{cut, cut}}, []byte{1}, "a", "b"); err == nil {
		t.Errorf("a cut-off review passed as clean: %+v", r)
	}
}
