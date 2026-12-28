package app

import (
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/library"
)

func TestAskedLeavesOutAnOutdatedPrompt(t *testing.T) {
	im := library.Image{Request: "a man, yellow hat", Prompt: "A man in a yellow hat."}
	if r, p := asked(im); r != im.Request || p != im.Prompt {
		t.Errorf("%q %q", r, p)
	}
	im.Changes = []string{"a red hat"}
	if r, p := asked(im); !strings.HasSuffix(r, "\nThen changed to: a red hat") || p != "" {
		t.Errorf("%q %q", r, p)
	}
}
