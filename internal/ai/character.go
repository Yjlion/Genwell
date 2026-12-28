package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
)

// Field is one part of a character's description.
type Field struct{ ID, Rule string }

// Fields are the parts Genwell can write, in the order they are best written.
var Fields = []Field{
	{"name", `a fitting name, nothing else`},
	{"about", `who they are: background, occupation, what they want and what they fear, 60 to 120 words, in the third person`},
	{"personality", `how they behave and talk: temperament, habits, manner of speaking, 20 to 50 words`},
	{"look", `only what can be seen: apparent age, build, skin, hair, eyes, face, clothing with colours, and one memorable detail. 25 to 50 words, as phrases. No name, no character traits, no action, no background`},
	{"scenario", `where and why the character meets the person they chat with, 1 to 3 sentences. Call that person {{user}}`},
	{"greeting", `the character's first message to {{user}}, in their own voice, 40 to 100 words. Put what they do between *asterisks*. It should invite an answer. Do not say what {{user}} does or says`},
	{"examples", `two short exchanges that show how the character talks. Each starts with a line that says <START>, then lines beginning "{{user}}: " and "{{char}}: "`},
}

// Fill writes the wanted fields of a character. idea is the person's own
// description, have what is already filled in and must be respected.
func Fill(ctx context.Context, c Chatter, idea string, have map[string]string, want []string) (map[string]string, error) {
	wanted := map[string]bool{}
	for _, w := range want {
		wanted[w] = true
	}
	var rules, user strings.Builder
	props, required := map[string]any{}, []string{}
	for _, f := range Fields {
		if text := strings.TrimSpace(have[f.ID]); text != "" {
			if wanted[f.ID] {
				user.WriteString("The current \"" + f.ID + "\", which you are to write anew and better:\n" + text + "\n\n")
			} else {
				user.WriteString("Already decided, " + f.ID + ":\n" + text + "\n\n")
			}
		}
		if wanted[f.ID] {
			rules.WriteString("\"" + f.ID + "\": " + f.Rule + ".\n")
			props[f.ID] = map[string]string{"type": "string"}
			required = append(required, f.ID)
		}
	}
	if len(required) == 0 {
		return nil, errors.New("everything is filled in already")
	}
	if strings.TrimSpace(idea) == "" && user.Len() == 0 {
		return nil, errors.New("describe the character in a few words first")
	}
	sch, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "required": required})
	var out map[string]string
	err := ask(ctx, c, backend.ChatRequest{
		System: "You create characters for stories and role-play. Make them specific and believable, with an edge or a contradiction, and avoid clichés. " +
			"Everything must agree with the idea and with what is already decided. Write in the language of the idea, but always write \"look\" in English.\nWrite these parts:\n" + rules.String(),
		User:      user.String() + "The idea:\n" + idea,
		Schema:    sch,
		MaxTokens: 300 + 300*len(required), Temperature: 0.9,
	}, &out, func() error {
		some := false
		for k, v := range out {
			out[k] = strings.TrimSpace(v)
			some = some || (wanted[k] && out[k] != "")
		}
		if !some {
			return errors.New("nothing was written")
		}
		return nil
	})
	if errors.Is(err, ErrUnreadable) {
		err = errors.New("the text model's answer made no sense. Try again, or use a larger model")
	}
	if err != nil {
		return nil, err
	}
	for k := range out {
		if !wanted[k] || out[k] == "" {
			delete(out, k)
		}
	}
	return out, nil
}

// LookOf describes the person in a picture, as Person.Look.
func LookOf(ctx context.Context, c Chatter, image []byte) (string, error) {
	var out struct {
		Look string `json:"look"`
	}
	err := ask(ctx, c, backend.ChatRequest{
		System: `You describe how a character looks, so that an artist can draw them again. In "look", write ` + Fields[3].Rule + `. Describe only what you can see, in English.`,
		User:   "Describe the main character in the attached picture.", Images: [][]byte{image},
		Schema:    schema(`{"type":"object","properties":{"look":{"type":"string"}},"required":["look"]}`),
		MaxTokens: 400, Temperature: 0.2,
	}, &out, func() error {
		if len(strings.TrimSpace(out.Look)) < 3 {
			return errors.New("empty")
		}
		return nil
	})
	if errors.Is(err, ErrUnreadable) {
		err = errors.New("the vision model's answer made no sense")
	}
	return strings.TrimSpace(out.Look), err
}
