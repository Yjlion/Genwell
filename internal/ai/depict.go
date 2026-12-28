package ai

import (
	"context"
	"errors"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/models"
)

// Person is someone who appears in a picture.
type Person struct {
	Name string `json:"name"`
	Look string `json:"look"`
}

// Depiction is a picture described without any image model in mind.
type Depiction struct {
	Cast  []Person `json:"cast"`
	Scene string   `json:"scene"`
	Style string   `json:"style"` // such as "ink and watercolour comic"
	Shot  string   `json:"shot"`  // such as "close-up"
	// Moment means Scene is a conversation, of which the end is to be drawn.
	Moment bool `json:"moment"`
	// Asked means Scene is what the person asked for in a chat, after Before.
	Asked  bool   `json:"asked"`
	Before string `json:"before"`
}

// Plain puts the parts together as they are.
func (d Depiction) Plain(p models.Profile) string {
	var parts []string
	add := func(s string) {
		if s = strings.Trim(strings.TrimSpace(s), ".,"); s != "" {
			parts = append(parts, s)
		}
	}
	add(d.Style)
	add(d.Shot)
	for _, c := range d.Cast {
		add(c.Look)
	}
	add(d.Scene)
	join := ", "
	if p.Style == models.Sentences {
		join = ". "
	}
	return Finish(strings.Join(parts, join), p)
}

// Depict writes the prompt for a picture the way this image model likes it.
func Depict(ctx context.Context, c Chatter, p models.Profile, d Depiction) (Prompt, error) {
	var user strings.Builder
	line := func(k, v string) {
		if v = strings.TrimSpace(v); v != "" {
			user.WriteString(k + v + "\n")
		}
	}
	line("Art style: ", d.Style)
	line("View: ", d.Shot)
	for _, c := range d.Cast {
		line(c.Name+" looks like this: ", c.Look)
	}
	task := "Write one prompt for the scene you are given."
	if d.Moment {
		task = "You are given a conversation. Write one prompt that shows its very last moment: who is there, what they are doing, their expressions, and the place."
		line("\nThe conversation:\n", d.Scene)
	} else if d.Asked {
		task = "Write one prompt for the picture that is asked for."
		line("What was said before, in case the request refers to it:\n", d.Before)
		line("The request: ", d.Scene)
	} else {
		line("Scene: ", d.Scene)
	}
	silent := "The picture must contain no writing, no speech bubbles and no captions. Do not mention speech or sounds; show them as expressions and gestures. "
	if d.Asked {
		silent = ""
	}
	var out Prompt
	err := ask(ctx, c, backend.ChatRequest{
		System: "You write prompts for the image generation model " + p.Name + ". " + task + " " + styleRules(p, d.Style+" "+d.Scene) + `
Begin with the art style, if one is given. The image model knows nobody by name: never write a name, but describe each person who is in the scene, keeping every detail of their hair, face, build and clothing. Leave out people who are not in the scene.
` + silent + `Write in English.
` + negRules(p) + ` Leave "notes" empty.`,
		User:      user.String(),
		Schema:    schema(`{"type":"object","properties":{"prompt":{"type":"string"},"negative":{"type":"string"},"notes":{"type":"string"}},"required":["prompt","negative","notes"]}`),
		MaxTokens: 900, Temperature: 0.5,
	}, &out, func() error {
		if len(strings.TrimSpace(out.Prompt)) < 3 {
			return errors.New("empty prompt")
		}
		return nil
	})
	if errors.Is(err, ErrUnreadable) && !d.Moment {
		out, err = Prompt{Prompt: d.Plain(p)}, nil
	}
	if err != nil {
		return Prompt{}, err
	}
	out.Prompt = Finish(out.Prompt, p)
	if !d.Asked {
		out.Negative += ", text, speech bubble"
	}
	out.Negative = MergeNegative(out.Negative, p)
	return out, nil
}
