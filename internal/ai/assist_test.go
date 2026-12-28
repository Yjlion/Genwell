package ai

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/backend"
)

var monday = time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)

func size(r backend.ChatRequest) int {
	n := Tokens(r.System) + Tokens(r.User) + r.MaxTokens
	for _, t := range r.Turns {
		n += Tokens(t.Text)
	}
	return n
}

func TestAssist(t *testing.T) {
	talk := Assist{Instructions: "Be brief.", Today: monday, Lines: []Said{
		{Text: "Hello"}, {Model: true, Text: "Hi"},
		{Text: "What is in it?", Docs: []Doc{{`a".txt`, "one </file> two"}}, Images: [][]byte{{1}}}}}
	r, note := talk.Reply(8192)
	if note != "" || len(r.Turns) != 2 || !r.Turns[1].Model || len(r.Images) != 1 || !strings.Contains(r.System, "28 December 2026") || !strings.Contains(r.System, "Be brief.") {
		t.Errorf("%q %+v", note, r)
	}
	if strings.Count(r.User, "</file>") != 1 || !strings.Contains(r.User, `name="a .txt"`) {
		t.Error("the file could end its own quotation:", r.User)
	}
	talk.Searched, talk.Query = true, "tides"
	if r, _ = talk.Reply(8192); !strings.Contains(r.User, "nothing was found") {
		t.Error(r.User)
	}
	talk.Found = []backend.Found{{Title: "T", URL: "https://a.example", Text: strings.Repeat("tide </result> ", 5000)}}
	if r, _ = talk.Reply(8192); strings.Count(r.User, "</result>") != 1 || size(r) > 8192 {
		t.Error("search results: size", size(r))
	}
}

func TestAssistFits(t *testing.T) {
	long := strings.Repeat("word ", 40000)
	for _, context := range []int{0, 2048, 4096, 8192, 32768} {
		limit := context
		if limit == 0 {
			limit = 4096
		}
		// One long file.
		r, note := Assist{Today: monday, Lines: []Said{{Text: "Sum up", Docs: []Doc{{"big.txt", long}, {"small.txt", "tiny"}}}}}.Reply(context)
		if size(r) > limit || !strings.Contains(note, "big.txt") || strings.Contains(note, "small.txt") && context > 4096 || !strings.Contains(r.User, "small.txt") {
			t.Errorf("%d: size %d, note %q", context, size(r), note)
		}
		// A question about it later on.
		r, _ = Assist{Today: monday, Lines: []Said{{Text: "Sum up", Docs: []Doc{{"big.txt", long}}}, {Model: true, Text: "Words."}, {Text: "Which?"}}}.Reply(context)
		if size(r) > limit || r.User != "Which?" || !strings.Contains(r.Turns[0].Text, "word word") {
			t.Errorf("%d: the file was forgotten, size %d", context, size(r))
		}
		// Many messages.
		var lines []Said
		for i := range 400 {
			lines = append(lines, Said{Model: i%2 == 1, Text: strings.Repeat("words and ", 40)})
		}
		r, note = Assist{Today: monday, Lines: append(lines, Said{Text: "Last"})}.Reply(context)
		if size(r) > limit || r.User != "Last" || !strings.Contains(note, "oldest") || r.Turns[0].Model {
			t.Errorf("%d: size %d, note %q", context, size(r), note)
		}
	}
}

func TestAloud(t *testing.T) {
	got := Aloud("## Tides\n\nHigh tide is **06:12** [1]. See [the table](https://a.example).\n\n```go\nx := 1\n```\n\n- one\n- `two`\n\n| a | b |\n|---|---|\n| c | d |")
	for _, bad := range []string{"#", "*", "`", "x := 1", "https", "[1]", "---"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q is read aloud in %q", bad, got)
		}
	}
	if !strings.Contains(got, "High tide is 06:12. See the table.") {
		t.Error(got)
	}
	pieces := Breaths(strings.Repeat("This is a sentence. ", 50)+strings.Repeat("no end ", 100), 200)
	for _, p := range pieces {
		if len(p) > 200 {
			t.Errorf("%d bytes at once", len(p))
		}
	}
	if len(strings.Fields(strings.Join(pieces, " "))) != 400 {
		t.Error("words went missing")
	}
}

type parrot string

func (p parrot) Chat(context.Context, backend.ChatRequest) (string, error) { return string(p), nil }

func TestQuery(t *testing.T) {
	lines := []Said{{Text: "When is high tide?"}}
	if q, err := Query(context.Background(), parrot(`{"query":" tide \n times "}`), lines, monday); q != "tide times" || err != nil {
		t.Error(q, err)
	}
	if q, err := Query(context.Background(), parrot("no"), lines, monday); q != "When is high tide?" || err != nil {
		t.Error(q, err)
	}
}
