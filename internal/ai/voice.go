package ai

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
)

// MatchVoice chooses who of a speech model's voices suits a character. Those
// in taken belong to others in the same chat.
func MatchVoice(ctx context.Context, c Chatter, who Actor, look string, voices, taken []string) (string, error) {
	var user strings.Builder
	line := func(k, v string) {
		if v = strings.TrimSpace(v); len(v) > 0 {
			if r := []rune(v); len(r) > 1200 { // imported cards can be very long
				v = string(r[:1200])
			}
			user.WriteString(k + ": " + v + "\n")
		}
	}
	line("Name", who.Name)
	line("About", who.About)
	line("Personality", who.Personality)
	line("Looks", look)
	line("How they talk", who.Examples)
	free := slices.DeleteFunc(slices.Clone(voices), func(v string) bool { return slices.Contains(taken, v) })
	if len(free) == 0 {
		free = voices
	}
	user.WriteString("\nThe voices:\n" + strings.Join(free, "\n"))
	var out struct {
		Voice string `json:"voice"`
	}
	err := ask(ctx, c, backend.ChatRequest{
		System: `You cast voices for an audio play. Choose the voice from the list that suits the character best. What matters most is that it sounds like their gender, then their age, then the language they speak, then their manner.
You only have the names of the voices to go by. Many say something: a first name, a word such as "man", "girl" or "deep", or a language. Names that begin with two letters and "_" give the language or accent first (a = American, b = British, e = Spanish, f = French, h = Hindi, i = Italian, j = Japanese, p = Portuguese, z = Chinese) and then f = female or m = male. Known voices without such a hint: ash, ballad, cedar, echo, fable, onyx and verse sound male; alloy sounds neutral; coral, nova, sage, shimmer and marin sound female.
In "voice", copy one name from the list exactly.`,
		User:      user.String(),
		Schema:    schema(`{"type":"object","properties":{"voice":{"type":"string"}},"required":["voice"]}`),
		MaxTokens: 100, Temperature: 0.2,
	}, &out, func() error {
		for _, v := range free {
			if strings.EqualFold(v, strings.TrimSpace(out.Voice)) {
				out.Voice = v
				return nil
			}
		}
		return errors.New("no such voice")
	})
	return out.Voice, err
}
