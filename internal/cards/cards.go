// Package cards reads and writes character cards, the format SillyTavern and
// similar programs share: JSON, by itself or inside a PNG.
package cards

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"strings"
	"time"
	"unicode/utf8"
)

// Character is someone to chat with, or to cast in a comic.
type Character struct {
	ID          string    `json:"id"`
	Created     time.Time `json:"created"`
	Updated     time.Time `json:"updated"`
	Idea        string    `json:"idea,omitempty"` // the person's own description
	Name        string    `json:"name"`
	About       string    `json:"about"`
	Personality string    `json:"personality"`
	Scenario    string    `json:"scenario"`
	Greeting    string    `json:"greeting"`
	Greetings   []string  `json:"greetings,omitempty"` // other ways to begin
	Examples    string    `json:"examples"`
	Look        string    `json:"look"`
	Style       string    `json:"style,omitempty"`  // of the avatar
	Avatar      string    `json:"avatar,omitempty"` // picture ID
	Voice       string    `json:"voice,omitempty"`  // for reading aloud, as the speech model calls it
	// Matched are the voices Genwell chose itself, by speech model. Voice comes
	// first. They are not part of a card.
	Matched map[string]string `json:"matched,omitempty"`
	// Extra is the rest of an imported card, given back when it is exported.
	Extra map[string]json.RawMessage `json:"extra,omitempty"`
	// Book is an edited lorebook on its way in. It is kept in Extra.
	Book json.RawMessage `json:"book,omitempty"`
}

var (
	errNotCard = errors.New("there is no character in this file. Choose a character card (PNG or JSON)")
	signature  = []byte("\x89PNG\r\n\x1a\n")
)

// MaxFile is the largest card that is read.
const MaxFile = 30 << 20

const maxText = 200_000 // characters in one field

// Read finds the character in a file. For a PNG, picture is the file itself.
func Read(file []byte) (c Character, picture []byte, err error) {
	if len(file) > MaxFile {
		return c, nil, errors.New("this file is too large for a character card")
	}
	data := file
	if bytes.HasPrefix(file, signature) {
		if data, err = fromPNG(file); err != nil {
			return c, nil, err
		}
		picture = file
	}
	data = bytes.TrimPrefix(bytes.TrimSpace(data), []byte("\xef\xbb\xbf"))
	var card map[string]json.RawMessage
	if json.Unmarshal(data, &card) != nil {
		return c, nil, errNotCard
	}
	fields := card
	if inner := map[string]json.RawMessage(nil); json.Unmarshal(card["data"], &inner) == nil && len(inner) > 0 {
		fields = inner // from version 2 on
	}
	text := func(key string) string {
		var s string
		_ = json.Unmarshal(fields[key], &s)
		delete(fields, key)
		s = strings.ReplaceAll(s, "\r\n", "\n")
		if utf8.RuneCountInString(s) > maxText {
			s = string([]rune(s)[:maxText])
		}
		return strings.TrimSpace(s)
	}
	c.Name = text("name")
	c.About = text("description")
	c.Personality = text("personality")
	c.Scenario = text("scenario")
	c.Greeting = text("first_mes")
	c.Examples = text("mes_example")
	_ = json.Unmarshal(fields["alternate_greetings"], &c.Greetings)
	delete(fields, "alternate_greetings")
	if c.Name == "" || c.About+c.Personality+c.Greeting+c.Scenario == "" {
		return Character{}, nil, errNotCard
	}
	// Genwell's own fields.
	var ext map[string]json.RawMessage
	if json.Unmarshal(fields["extensions"], &ext) == nil && ext["genwell"] != nil {
		var own struct{ Look, Style string }
		_ = json.Unmarshal(ext["genwell"], &own)
		c.Look, c.Style = own.Look, own.Style
		delete(ext, "genwell")
		fields["extensions"], _ = json.Marshal(ext)
	}
	c.Extra = fields
	return c, picture, nil
}

// HasLore reports whether there is a lorebook with something in it.
func (c Character) HasLore() bool {
	var book struct {
		Entries []json.RawMessage `json:"entries"`
	}
	return json.Unmarshal(c.Extra["character_book"], &book) == nil && len(book.Entries) > 0
}

// JSON writes a version 2 card, which nearly every program reads.
func (c Character) JSON() []byte {
	data := map[string]any{"creator_notes": "", "system_prompt": "", "post_history_instructions": "", "tags": []string{}, "creator": "", "character_version": ""}
	for k, v := range c.Extra {
		if string(v) != "null" {
			data[k] = v
		}
	}
	ext := map[string]any{}
	_ = json.Unmarshal(c.Extra["extensions"], &ext)
	if ext == nil {
		ext = map[string]any{}
	}
	ext["genwell"] = map[string]string{"look": c.Look, "style": c.Style}
	greetings := c.Greetings
	if greetings == nil {
		greetings = []string{}
	}
	data["extensions"], data["alternate_greetings"] = ext, greetings
	data["name"], data["description"], data["personality"] = c.Name, c.About, c.Personality
	data["scenario"], data["first_mes"], data["mes_example"] = c.Scenario, c.Greeting, c.Examples
	b, _ := json.MarshalIndent(map[string]any{"spec": "chara_card_v2", "spec_version": "2.0", "data": data}, "", "  ")
	return b
}

// PNG puts the card into a picture.
func (c Character) PNG(picture []byte) ([]byte, error) {
	if !bytes.HasPrefix(picture, signature) {
		return nil, errors.New("the avatar is not a PNG")
	}
	out := bytes.NewBuffer(append([]byte{}, signature...))
	text := append([]byte("chara\x00"), base64.StdEncoding.EncodeToString(c.JSON())...)
	placed := false
	err := chunks(picture, func(kind string, data []byte) bool {
		if key, _, ok := bytes.Cut(data, []byte{0}); kind == "tEXt" && ok && isCard(string(key)) {
			return true // the card it was imported with
		}
		write(out, kind, data)
		if kind == "IHDR" {
			write(out, "tEXt", text)
			placed = true
		}
		return true
	})
	if err != nil || !placed {
		return nil, errors.New("the avatar could not be read")
	}
	return out.Bytes(), nil
}

func isCard(key string) bool {
	return strings.EqualFold(key, "chara") || strings.EqualFold(key, "ccv3")
}

func write(out *bytes.Buffer, kind string, data []byte) {
	_ = binary.Write(out, binary.BigEndian, uint32(len(data)))
	body := append([]byte(kind), data...)
	out.Write(body)
	_ = binary.Write(out, binary.BigEndian, crc32.ChecksumIEEE(body))
}

// chunks calls f with each part of a PNG until it returns false.
func chunks(b []byte, f func(kind string, data []byte) bool) error {
	for b = b[len(signature):]; len(b) > 0; {
		if len(b) < 12 {
			return errNotCard
		}
		n := binary.BigEndian.Uint32(b)
		if uint64(n)+12 > uint64(len(b)) {
			return errNotCard
		}
		kind := string(b[4:8])
		if !f(kind, b[8:8+n]) || kind == "IEND" {
			return nil
		}
		b = b[12+n:]
	}
	return nil
}

func fromPNG(file []byte) ([]byte, error) {
	found := map[string][]byte{}
	err := chunks(file, func(kind string, data []byte) bool {
		key, text, ok := bytes.Cut(data, []byte{0})
		if kind == "tEXt" && ok && isCard(string(key)) {
			found[strings.ToLower(string(key))] = text
		}
		return true
	})
	for _, k := range []string{"ccv3", "chara"} { // a damaged newer one may still have a good older one
		if out, e := base64.StdEncoding.DecodeString(strings.TrimSpace(string(found[k]))); e == nil && json.Valid(out) {
			return out, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return nil, errNotCard
}
