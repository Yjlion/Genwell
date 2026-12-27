package ai

import (
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/models"
)

func TestMissing(t *testing.T) {
	flux, pony := models.Get("flux3-klein", false, 0), models.Get("pony", false, 0)
	for _, c := range []struct {
		idea, prompt string
		p            models.Profile
		want         string
	}{
		{"an old fisherman holding a lantern on a wooden pier at dusk, wearing a yellow hat", "An old fisherman stands on a wooden pier at dusk with a brass lantern.", flux, "yellow hat"},
		{"an old fisherman wearing a yellow hat", "An old fisherman in a bright yellow hat.", flux, ""},
		{"three smiling dogs running, grey sky", "3 dogs smile as they run under a gray sky.", flux, ""},
		{"three dogs on a beach", "Dogs play on a sandy beach.", flux, "three"},
		{"a red car in a garage", "A car on a carpet in a garage.", flux, "red"},
		{`a shop with a sign "OPEN"`, "A small shop with a painted sign.", flux, `"OPEN"`},
		{`a shop with a sign “Open”`, `A small shop with a sign reading "OPEN".`, flux, ""},
		{"three children in striped scarves building a snowman beside a red tractor, one blue mitten on the ground", "Three cheerful children, each wearing a striped scarf, are building a snowman. A red tractor stands behind. A blue mitten rests on the snow.", flux, ""},
		{"a black cat sleeping on a green chair, rainy morning", "A black cat is fast asleep on a green chair, with rain on the glass.", flux, "morning"},
		{"waves and two women, wolves", "A wave breaks before 2 women and a wolf.", flux, ""},
		{"a quiet beach at noon, no people", "A quiet beach at noon.", flux, ""},
		{"a street without cars, blue door", "A quiet street.", flux, ""}, // most words differ
		{"two women, yellow hat", "2girls, yellow_hat, outdoors", pony, ""},
		{"ein alter Fischer mit gelbem Hut", "An old fisherman with a yellow hat.", flux, ""},
		{"黄色い帽子の漁師", "A fisherman in a yellow hat.", flux, ""},
		{"", "A fox.", flux, ""},
	} {
		lost, _ := missing(c.idea, c.prompt, c.p)
		if got := strings.Join(lost, ", "); got != c.want {
			t.Errorf("%q -> %q: got %q, want %q", c.idea, c.prompt, got, c.want)
		}
	}
}

func TestImproveAsksAgainForMissingDetails(t *testing.T) {
	idea := "an old fisherman on a pier, wearing a yellow hat"
	reply := func(p string) string { return `{"prompt":"` + p + `","negative":"","notes":"Added light."}` }
	without, with, half := reply("An old fisherman on a pier."), reply("An old fisherman in a yellow hat on a pier."), reply("A fisherman on a pier.")
	for name, c := range map[string]struct {
		replies      []string
		asked        int
		prompt, note string
	}{
		"complete at once":  {[]string{with}, 1, "An old fisherman in a yellow hat on a pier.", "Added light."},
		"complete on retry": {[]string{without, with}, 2, "An old fisherman in a yellow hat on a pier.", "Added light."},
		"never complete":    {[]string{without, without, with}, 2, "An old fisherman on a pier.", "Added light. Possibly left out: yellow hat."},
		"retry is worse":    {[]string{without, half}, 2, "An old fisherman on a pier.", "Added light. Possibly left out: yellow hat."},
		"retry fails":       {[]string{without}, 3, "An old fisherman on a pier.", "Added light. Possibly left out: yellow hat."},
	} {
		s := &script{replies: c.replies}
		p, err := Improve(bg, s, models.Get("flux3-klein", false, 0), idea)
		if err != nil || p.Prompt != c.prompt || p.Notes != c.note || len(s.seen) != c.asked {
			t.Errorf("%s: %+v %v, asked %d times", name, p, err, len(s.seen))
		}
		if len(s.seen) > 1 && !strings.Contains(s.seen[1].User, "It left out: yellow hat.") {
			t.Errorf("%s: the missing detail was not named: %s", name, s.seen[1].User)
		}
	}
	s := &script{replies: []string{reply("A shop with a sign."), reply("A shop with a sign reading 'OFFEN'.")}}
	if p, err := Improve(bg, s, models.Get("flux3-klein", false, 0), `ein Laden mit Schild "OFFEN"`); err != nil || !strings.Contains(p.Prompt, "OFFEN") || p.Notes != "Added light." {
		t.Errorf("translated idea with quoted text: %+v %v", p, err)
	}
}
