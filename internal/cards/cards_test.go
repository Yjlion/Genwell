package cards

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"
)

func blank(t *testing.T) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 80, 80))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// with adds a text chunk to a PNG.
func with(pic []byte, key, text string) []byte {
	out := bytes.NewBuffer(append([]byte{}, signature...))
	_ = chunks(pic, func(kind string, data []byte) bool {
		write(out, kind, data)
		if kind == "IHDR" {
			write(out, "tEXt", []byte(key+"\x00"+text))
		}
		return true
	})
	return out.Bytes()
}

const v2 = `{"spec":"chara_card_v2","spec_version":"2.0","data":{"name":"Zoë","description":"A pilot\r\nwith a past","first_mes":"Hi {{user}}","alternate_greetings":["Yo"],"tags":["space"],"creator":"someone","character_book":{"entries":[{"keys":["ship"]}]},"extensions":{"depth_prompt":{"depth":4}}}}`

func TestRoundTrip(t *testing.T) {
	c, pic, err := Read([]byte("\xef\xbb\xbf" + v2))
	if err != nil || pic != nil || c.Name != "Zoë" || c.About != "A pilot\nwith a past" || c.Greetings[0] != "Yo" || len(c.Lore) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	c.Look, c.Style = "red hair", "ink"
	file, err := c.PNG(with(blank(t), "chara", "old"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(file)); err != nil {
		t.Fatal("not a picture any more:", err)
	}
	back, pic, err := Read(file)
	if err != nil || pic == nil || back.Look != "red hair" || back.Style != "ink" || back.About != c.About || len(back.Lore) != 1 {
		t.Fatalf("%+v %v", back, err)
	}
	for _, s := range []string{`"space"`, `"someone"`, `"depth_prompt"`} {
		if !strings.Contains(string(back.JSON()), s) {
			t.Error("lost", s)
		}
	}
}

func TestVersions(t *testing.T) {
	enc := func(name string) string {
		return base64.StdEncoding.EncodeToString([]byte(`{"name":"` + name + `","description":"d"}`))
	}
	both := with(with(blank(t), "chara", enc("Old")), "ccv3", enc("New"))
	if c, _, err := Read(both); err != nil || c.Name != "New" {
		t.Error("newer version ignored:", c.Name, err)
	}
	if c, _, err := Read(with(with(blank(t), "chara", enc("Old")), "ccv3", "%%%")); err != nil || c.Name != "Old" {
		t.Error("no way back to the older version:", c.Name, err)
	}
}

func TestBadFiles(t *testing.T) {
	good := with(blank(t), "chara", base64.StdEncoding.EncodeToString([]byte(v2)))
	huge := append([]byte{}, signature...)
	huge = append(huge, 0xff, 0xff, 0xff, 0xff, 't', 'E', 'X', 't', 0, 0, 0, 0)
	for name, f := range map[string][]byte{
		"nothing": nil, "words": []byte("hello"), "list": []byte("[1]"), "null": []byte("null"), "empty": []byte("{}"),
		"plain picture": blank(t), "signature": signature, "huge chunk": huge, "cut": good[:60], "too large": make([]byte, MaxFile+1),
		"wrong types": []byte(`{"name":5,"data":"x"}`),
	} {
		if _, _, err := Read(f); err == nil {
			t.Error(name, "was accepted")
		}
	}
	for i := range good { // never a crash, wherever it was cut off
		_, _, _ = Read(good[:i])
	}
	if c, _, err := Read([]byte(`{"name":"X","description":"` + strings.Repeat("é", maxText+5) + `"}`)); err != nil || len([]rune(c.About)) != maxText {
		t.Error("long text", err)
	}
	if !json.Valid((Character{Name: "X"}).JSON()) {
		t.Error("invalid JSON")
	}
}

func TestLorebook(t *testing.T) {
	c, _, err := Read([]byte(`{"data":{"name":"Zoë","description":"d","character_book":{"name":"World","scan_depth":4,"entries":[
		{"keys":["ship"],"content":"A wreck","comment":"The Gull","enabled":true,"selective":false,"secondary_keys":["x"],"insertion_order":7,"extensions":{"depth":2}},
		{"keys":["gate"],"content":"Shut","name":"Gate","enabled":false,"constant":true,"selective":true,"secondary_keys":["city"]}]}}}`))
	if err != nil || len(c.Lore) != 2 {
		t.Fatalf("%+v %v", c.Lore, err)
	}
	a, b := c.Lore[0], c.Lore[1]
	if a.Name != "The Gull" || a.Keys[0] != "ship" || a.Text != "A wreck" || a.Off || a.Always || a.Also != nil || !b.Off || !b.Always || b.Also[0] != "city" {
		t.Errorf("%+v", c.Lore)
	}
	c.Lore[0].Name = "The Grey Gull"
	c.Lore = append(c.Lore, Lore{Name: "New", Keys: []string{"n"}, Text: "t"})
	var card struct {
		Data struct {
			Book struct {
				Name    string
				Depth   int `json:"scan_depth"`
				Entries []map[string]any
			} `json:"character_book"`
		}
	}
	if err := json.Unmarshal(c.JSON(), &card); err != nil {
		t.Fatal(err)
	}
	book := card.Data.Book
	if book.Name != "World" || book.Depth != 4 || len(book.Entries) != 3 {
		t.Fatalf("%+v", book)
	}
	e := book.Entries[0]
	if e["comment"] != "The Grey Gull" || e["insertion_order"] != 7.0 || e["extensions"].(map[string]any)["depth"] != 2.0 || e["enabled"] != true || e["secondary_keys"] == nil || book.Entries[1]["enabled"] != false || book.Entries[2]["enabled"] != true {
		t.Errorf("%+v", book.Entries)
	}
	c.Lore = nil
	if strings.Contains(string(c.JSON()), "character_book") {
		t.Error("an empty lorebook was written")
	}
}
