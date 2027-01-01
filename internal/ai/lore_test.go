package ai

import (
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/cards"
)

func names(l []cards.Lore) string {
	var out []string
	for _, e := range l {
		out = append(out, e.Name)
	}
	return strings.Join(out, " ")
}

func TestRelevantLore(t *testing.T) {
	all := []cards.Lore{
		{Name: "ship", Keys: []string{"Ship", ""}, Text: "x"},
		{Name: "art", Keys: []string{"art"}, Text: "x"},
		{Name: "always", Text: "x", Always: true},
		{Name: "off", Text: "x", Always: true, Off: true},
		{Name: "both", Keys: []string{"ship"}, Also: []string{"storm"}, Text: "x"},
		{Name: "猫", Keys: []string{"猫"}, Text: "x"},
		{Name: "none", Text: "x"},
	}
	for said, want := range map[string]string{
		"A ship!":             "ship always",
		"We start at Warship": "always", // parts of words do not count
		"art, then starts":    "art always",
		"start the art":       "art always",
		"Ship in a STORM":     "ship always both",
		"黒い猫がいる":              "always 猫",
	} {
		if got := names(relevant(all, []Line{{"Ann", said}}, 1000)); got != want {
			t.Errorf("%q brings up %q, want %q", said, got, want)
		}
	}
	old := []Line{{"Ann", "the ship"}}
	for range loreLines {
		old = append(old, Line{"Ann", "hm"})
	}
	if got := names(relevant(all, old, 1000)); got != "always" {
		t.Error("long ago, but still there:", got)
	}
	// What was said last matters most when there is no room for all.
	long := strings.Repeat("word ", 60)
	two := []cards.Lore{{Name: "a", Keys: []string{"one"}, Text: long}, {Name: "b", Keys: []string{"two"}, Text: long}}
	if got := names(relevant(two, []Line{{"", "one"}, {"", "two"}}, 150)); got != "b" {
		t.Error(got)
	}
}

func TestLoreGoesLast(t *testing.T) {
	talk := Talk{Speaker: Actor{Name: "Mira"}, Me: Actor{Name: "Ann"}, Lines: []Line{{"Mira", "Hi."}, {"Ann", "Where is the ship?"}},
		Lore: []cards.Lore{{Name: "The Gull", Keys: []string{"ship"}, Text: "A wreck."}}}
	r, _, _ := talk.Reply(8192)
	if strings.Contains(r.System, "wreck") || !strings.Contains(r.User, "The Gull: A wreck.") || !strings.HasSuffix(r.User, "Where is the ship?") {
		t.Errorf("%+v", r)
	}
	talk.Lines = talk.Lines[:1]
	if r, _, _ = talk.Reply(8192); strings.Contains(r.User, "wreck") {
		t.Error("told without a reason:", r.User)
	}
}
