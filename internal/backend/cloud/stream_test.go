package cloud

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/fakekobold"
)

func TestStream(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		c, fake := client(t, id, fakekobold.CloudKey)
		talk := backend.ChatRequest{System: "You are Mira", Turns: []backend.Turn{{Text: "Hello"}, {Model: true, Text: "Well?"}}, User: "Sail!", Stop: []string{"\nYou:"}, MaxTokens: 100}
		pieces := 0
		text, err := c.Stream(bg, talk, func(string) { pieces++ })
		if err != nil || text != "*nods* As you wish." || pieces < 3 {
			t.Fatalf("%q in %d pieces, %v", text, pieces, err)
		}
		b, _ := json.Marshal(fake.Requests("")[0].Body)
		sent := string(b)
		if !strings.Contains(sent, `"content":"Well?","role":"assistant"`) || strings.Contains(sent, "JSON") || strings.Contains(sent, `"stop"`) {
			t.Error("sent", sent)
		}
		fake.Look(func(f *fakekobold.Cloud) { f.Cut = true })
		if text, err = c.Stream(bg, talk, func(string) {}); !isFinal(err) || text == "" {
			t.Errorf("a broken reply: %q %v", text, err)
		}
		if n := len(fake.Requests("")); n != 2 {
			t.Errorf("paid %d times", n)
		}
		fake.Look(func(f *fakekobold.Cloud) { f.Cut, f.Say = false, "" })
		if _, err = c.Stream(bg, talk, func(string) {}); !isFinal(err) || !strings.Contains(err.Error(), "refused") {
			t.Error("a refusal:", err)
		}
	})
}

func TestPicturesOfEarlierTurns(t *testing.T) {
	each(t, func(t *testing.T, id string) {
		c, fake := client(t, id, fakekobold.CloudKey)
		talk := backend.ChatRequest{System: "s", Turns: []backend.Turn{{Text: "Look", Images: [][]byte{picture()}}, {Model: true, Text: "Nice"}}, User: "And these?", Images: [][]byte{picture(), picture()}, MaxTokens: 100}
		if _, err := c.Stream(bg, talk, func(string) {}); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(fake.Requests("")[0].Body)
		if n := strings.Count(string(b), "data:image/png;base64,"); n != 3 {
			t.Errorf("%d pictures", n)
		}
	})
}
