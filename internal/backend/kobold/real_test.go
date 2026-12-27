package kobold

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/yjlion/genwell/internal/backend"
)

// Runs only when pointed at a real koboldcpp with an image model, such as
// picx_real, whose tokenizer cannot read accents. It needs no password.
func TestRealAccents(t *testing.T) {
	url := os.Getenv("KOBOLDCPP_URL")
	if url == "" {
		t.Skip("KOBOLDCPP_URL is not set")
	}
	for _, prompt := range []string{"a modern city, Bamiléké architecture, sunset", `a shop with a sign "CAFÉ"`, `a shop with a sign "OPEN"`} {
		img, err := New(url, os.Getenv("KOBOLDCPP_PASSWORD")).Generate(context.Background(),
			backend.ImageRequest{Prompt: prompt, Negative: "blurry", Width: 768, Height: 448, Steps: 4, CFG: 7, Seed: 5}, nil)
		if err != nil || len(img) == 0 {
			t.Errorf("%s: %d bytes, %v", prompt, len(img), err)
		}
	}
}

// Runs only when pointed at a real koboldcpp started with --password hunter2.
func TestRealServer(t *testing.T) {
	url := os.Getenv("KOBOLDCPP_URL")
	if url == "" {
		t.Skip("KOBOLDCPP_URL is not set")
	}
	if _, err := New(url, "wrong").Probe(context.Background()); !errors.Is(err, backend.ErrPassword) {
		t.Errorf("wrong password: %v", err)
	}
	c, err := New(url, "hunter2").Probe(context.Background())
	if err != nil || c.Version == "" {
		t.Fatalf("%+v %v", c, err)
	}
	t.Logf("%+v", c)
	_, err = New(url, "hunter2").Generate(context.Background(), backend.ImageRequest{Prompt: "x", Width: 64, Height: 64, Steps: 1, CFG: 1}, nil)
	t.Logf("generate: %v", err)
	_, err = New(url, "hunter2").Chat(context.Background(), backend.ChatRequest{User: "x", MaxTokens: 5})
	t.Logf("chat: %v", err)
}
