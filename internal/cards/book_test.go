package cards

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNotes(t *testing.T) {
	gull, inn := Note{"The Gull", []string{"ship"}, "A wreck."}, Note{"Inn", []string{"inn"}, "It burnt."}
	book, n := AddNotes(nil, []Note{gull}, 10)
	if l := ReadLore(book); n != 1 || len(l.Entries) != 1 || !l.Entries[0].Matches("Two ships") {
		t.Fatalf("%d %s", n, book)
	}
	if _, ok := CheckBook(book); !ok {
		t.Error("not a good book")
	}
	// Written anew under its first name, and everything else is kept.
	book = json.RawMessage(strings.Replace(string(book), `,"name":"The Gull"}`, `}`, 1))
	book = json.RawMessage(strings.Replace(string(book), `"enabled":true`, `"enabled":true,"probability":7`, 1))
	gull.Name, gull.Text = "the gull", "It was raised."
	if book, n = AddNotes(book, []Note{gull, inn}, 10); n != 2 || !strings.Contains(string(book), `"probability":7`) || Items(book)[0].Text != "It was raised." || !Items(book)[0].Open {
		t.Errorf("%d %s", n, book)
	}
	if _, n = AddNotes(book, []Note{{"More", []string{"more"}, "x"}, gull}, 2); n != 0 {
		t.Error("full, and nothing new")
	}

	// The person removes one and changes the other, while Genwell adds a third.
	was := book
	mine := json.RawMessage(strings.Replace(string(withEntries(book, raws(Items(book)[:1]))), `"content":"It was raised."`, `"content":"It sank."`, 1))
	book, _ = AddNotes(book, []Note{{"Debt", []string{"debt"}, "Unpaid."}}, 10)
	book, gone := Edited(book, was, mine)
	l := Items(book)
	if len(l) != 2 || l[0].Text != "It sank." || l[0].Open || l[1].Name != "Debt" || len(gone) != 1 || gone[0] != "Inn" {
		t.Errorf("%s, gone %q", book, gone)
	}
	if _, n = AddNotes(book, []Note{gull}, 10); n != 0 {
		t.Error("changed what the person wrote")
	}
	if l = Items(Theirs(book)); len(l) != 1 || l[0].Text != "It sank." {
		t.Errorf("%+v", l)
	}
}
