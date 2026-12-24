package kobold

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/yjlion/genwell/internal/backend"
)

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
