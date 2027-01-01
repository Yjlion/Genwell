package ai

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/cards"
)

func lore(s string) cards.Lore {
	return cards.Character{Extra: map[string]json.RawMessage{"character_book": json.RawMessage(s)}}.Lore()
}

func TestLoreInReply(t *testing.T) {
	talk := Talk{Speaker: Actor{Name: "Ann", Lore: lore(`{"recursive_scanning":true,"entries":[
		{"keys":["lamp"],"content":"{{char}}'s lamp needs whale oil.","name":"Lamp","insertion_order":2},
		{"keys":["whale oil"],"content":"Whale oil is forbidden.","name":"Oil","insertion_order":1},
		{"keys":["sword"],"content":"The sword sings.","name":"Sword"}]}`)},
		Others: []Actor{{Name: "Bo", Lore: lore(`{"entries":[{"constant":true,"content":"It always rains.","name":"Rain","insertion_order":3}]}`)}},
		Me:     Actor{Name: "Sam"}, Lines: []Line{{"Sam", "Light the lamp"}}}
	r, _, _ := talk.Reply(8192)
	if !strings.HasSuffix(r.System, "What is true in this world:\nWhale oil is forbidden.\n\nAnn's lamp needs whale oil.\n\nIt always rains.") {
		t.Error(r.System)
	}
	if used := fmt.Sprint(talk.LoreUsed(8192)); used != "[Oil Lamp Rain]" {
		t.Error(used)
	}
	talk.Lines = append(talk.Lines, Line{"Sam", "1"}, Line{"Sam", "2"}, Line{"Sam", "3"}, Line{"Sam", "4"})
	if used := fmt.Sprint(talk.LoreUsed(8192)); used != "[Rain]" {
		t.Error("the lamp was mentioned too long ago:", used)
	}
}

func TestLoreHasLimits(t *testing.T) {
	long := strings.Repeat("word ", 300) // about 500 tokens
	entries := `{"constant":true,"content":"First.","name":"first"},`
	for i := range 20 {
		entries += fmt.Sprintf(`{"keys":["go"],"content":"%d %s","name":"n%d","priority":%d},`, i, long, i, i)
	}
	talk := Talk{Speaker: Actor{Name: "Ann", Lore: lore(`{"entries":[` + strings.TrimSuffix(entries, ",") + `]}`)}, Me: Actor{Name: "Sam"}, Lines: []Line{{"Sam", "go"}}}
	for _, context := range []int{0, 2048, 8192, 32768} {
		size := context
		if size == 0 {
			size = unknownContext
		}
		text, used := talk.lore(size)
		if Tokens(text) > size/loreShare+20 || used[0] != "first" {
			t.Errorf("%d: %d tokens, %v", context, Tokens(text), used)
		}
		if size >= 8192 && used[1] != "n19" && used[len(used)-1] != "n19" {
			t.Error("the most important one was left out", used)
		}
		if r, _, _ := talk.Reply(context); r.User != "go" {
			t.Error("the message itself was lost")
		}
	}
	talk.Speaker.Lore.Budget = 600
	if text, _ := talk.lore(32768); Tokens(text) > 620 {
		t.Error(Tokens(text))
	}
}

func TestReplySettings(t *testing.T) {
	talk := Talk{Speaker: Actor{Name: "Ann"}, Me: Actor{Name: "Sam"}, Lines: []Line{{"Sam", "Hi"}}}
	plain, _, _ := talk.Reply(8192)
	if plain.MaxTokens != 700 || plain.Temperature != 0.9 || plain.User != "Hi" || !strings.Contains(plain.System, "one to three short paragraphs") {
		t.Errorf("%+v", plain)
	}
	talk.Length, talk.Mood, talk.Note = "long", "creative", "{{char}} loses her temper"
	r, _, _ := talk.Reply(8192)
	if r.MaxTokens != 1400 || r.Temperature != 1.1 || !strings.Contains(r.User, "Ann loses her temper") || r.System == plain.System {
		t.Errorf("%+v", r)
	}
	if r, _, _ = talk.Reply(2048); r.MaxTokens != 512 {
		t.Error("no room is left for the chat", r.MaxTokens)
	}
	talk.Length, talk.Mood = "epic", "wild"
	if r, _, _ = talk.Reply(8192); r.MaxTokens != 700 || r.Temperature != 0.9 {
		t.Errorf("%+v", r)
	}
	talk.Lines = append(talk.Lines, Line{"Ann", "Hello"})
	if r, _, _ = talk.Reply(8192); !strings.HasPrefix(r.User, "(Ann goes on.)") || !strings.Contains(r.User, "temper") {
		t.Error(r.User)
	}
}

func TestChatLore(t *testing.T) {
	book, _ := cards.AddNotes(nil, []cards.Note{{Name: "Gull", Keys: []string{"ship"}, Text: "{{char}} lost the Gull."}}, 9)
	talk := Talk{Speaker: Actor{Name: "Mira"}, Me: Actor{Name: "Ann"}, Lines: []Line{{"Ann", "Where is the ship?"}}, Lore: cards.ReadLore(book)}
	r, _, _ := talk.Reply(8192)
	if !strings.Contains(r.System, "Mira lost the Gull.") || len(talk.LoreUsed(8192)) != 1 {
		t.Error(r.System)
	}
}
