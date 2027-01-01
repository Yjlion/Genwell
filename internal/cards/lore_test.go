package cards

import (
	"encoding/json"
	"strings"
	"testing"
)

func book(s string) Character {
	return Character{Name: "Ann", About: "x", Extra: map[string]json.RawMessage{"character_book": json.RawMessage(s)}}
}

func TestLoreMatches(t *testing.T) {
	for _, c := range []struct {
		name, entry, text string
		want              bool
	}{
		{"any case", `"keys":["Lamp"]`, "the LAMP is lit", true},
		{"this case", `"keys":["Lamp"],"case_sensitive":true`, "the lamp is lit", false},
		{"absent", `"keys":["lamp"]`, "the light", false},
		{"both", `"keys":["lamp"],"selective":true,"secondary_keys":["oil"]`, "lamp and oil", true},
		{"only one", `"keys":["lamp"],"selective":true,"secondary_keys":["oil"]`, "lamp", false},
		{"not selective", `"keys":["lamp"],"selective":false,"secondary_keys":["oil"]`, "lamp", true},
		{"none of them", `"keys":["lamp"],"selective":true,"secondary_keys":["oil"],"extensions":{"selectiveLogic":2}`, "lamp and oil", false},
		{"all of them", `"keys":["lamp"],"selective":true,"secondary_keys":["oil","wick"],"extensions":{"selectiveLogic":3}`, "lamp and oil", false},
		{"pattern", `"keys":["lamps?\\b"],"use_regex":true`, "two Lamps here", true},
		{"slashes", `"keys":["/^the lamp$/im"]`, "so\nThe Lamp\nis", true},
		{"slashes, this case", `"keys":["/Lamp/"]`, "the lamp", false},
		{"looks ahead, but has a plain key", `"keys":["/lamp(?=oil)/","oil"]`, "oil", true},
		{"decorated", `"keys":["x"],"content":"@@additional_keys wick, oil\n@@depth 3\nIt is brass"`, "the wick", true},
		{"excluded", `"keys":["lamp"],"content":"@@exclude_keys oil\nIt is brass"`, "lamp oil", false},
		{"Japanese", `"keys":["ランプ"]`, "そのランプは", true},
	} {
		e := c.entry
		if !strings.Contains(e, `"content"`) {
			e += `,"content":"It is brass"`
		}
		l := book(`{"entries":[{` + e + `}]}`).Lore()
		if len(l.Entries) != 1 || l.Entries[0].Text != "It is brass" || l.Entries[0].Matches(c.text) != c.want {
			t.Errorf("%s: %+v", c.name, l)
		}
	}
}

func TestLoreIsReadWithCare(t *testing.T) {
	l := book(`{"scan_depth":"many","token_budget":50,"recursive_scanning":true,"entries":[
		{"keys":["a"],"content":"off","enabled":false},{"keys":[],"content":"never"},{"keys":["a"],"content":""},
		{"keys":["a"],"content":"@@dont_activate\nx"},{"keys":["/(?=a)/"],"content":"cannot be used"}, 7,
		{"keys":["a"],"content":"kept","name":5,"comment":"By comment"},{"content":"@@activate\nalways"}]}`).Lore()
	if l.Depth != 0 || l.Budget != 50 || !l.Recursive || len(l.Entries) != 2 {
		t.Fatalf("%+v", l)
	}
	if l.Entries[0].Name != "By comment" || !l.Entries[1].Always {
		t.Errorf("%+v", l.Entries)
	}
	if n := len(book(`"nonsense"`).Lore().Entries) + len((Character{}).Lore().Entries); n != 0 {
		t.Error(n)
	}
	if u := Unusable([]string{"/(?=a)/", "(", "fine"}, false); len(u) != 1 {
		t.Error(u)
	}
	if u := Unusable([]string{"("}, true); len(u) != 1 {
		t.Error(u)
	}
}

func TestLoreIsKeptWhole(t *testing.T) {
	card := `{"spec":"chara_card_v2","data":{"name":"Ann","description":"x","character_book":{"name":"World","mystery":{"a":1},"entries":[{"keys":["lamp"],"content":"brass","extensions":{"other":true},"id":4}]}}}`
	c, _, err := Read([]byte(card))
	if err != nil {
		t.Fatal(err)
	}
	old := c
	if !c.SetLore(json.RawMessage(`{"name":"World","mystery":{"a":1},"entries":[{"keys":["lamp"],"content":"gold","extensions":{"other":true},"id":4}]}`)) {
		t.Fatal("refused")
	}
	if strings.Contains(string(old.Extra["character_book"]), "gold") {
		t.Error("the old copy changed too")
	}
	out := string(c.JSON())
	for _, want := range []string{"mystery", `"other": true`, "gold", `"extensions": {}`} {
		if !strings.Contains(out, want) {
			t.Errorf("%s is missing: %s", want, out)
		}
	}
	for _, bad := range []string{`{}`, `{"entries":5}`, `[]`, `{"entries":["x"]}`} {
		if c.SetLore(json.RawMessage(bad)) {
			t.Error("took", bad)
		}
	}
	if !c.SetLore(json.RawMessage("null")) || c.HasLore() {
		t.Error("not taken away")
	}
}
