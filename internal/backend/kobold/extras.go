package kobold

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/backend"
)

// ask is do, with patience for a koboldcpp that is busy with someone else.
func (c *Client) ask(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	for try := 0; ; try++ {
		err := c.do(ctx, method, path, in, out)
		var se *statusError
		if !errors.As(err, &se) || se.code != 503 || try >= 60 {
			return err
		}
		// Without a model for it, koboldcpp gives the same answer as when it is busy.
		if !c.offers(ctx, path) {
			return errors.New("koboldcpp no longer has a model for this")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// offers reports whether koboldcpp still has a model for one of its extras. In
// doubt it does.
func (c *Client) offers(ctx context.Context, path string) bool {
	var v map[string]any
	if c.do(ctx, "GET", "/api/extra/version", nil, &v) != nil {
		return true
	}
	what := path[strings.LastIndex(path, "/")+1:] // the names are the same
	return v[what] != false || what == "transcribe" && v["audio"] == true
}

// Transcribe writes down what is said in a WAV file.
func (c *Client) Transcribe(ctx context.Context, wav []byte) (string, error) {
	var out struct {
		Text string `json:"text"`
	}
	err := c.ask(ctx, "POST", "/api/extra/transcribe", map[string]any{"audio_data": b64(wav), "langcode": "auto"}, &out)
	return strings.TrimSpace(out.Text), err
}

// Voices lists the names Speak knows.
func (c *Client) Voices(ctx context.Context) (list []string, err error) {
	err = c.do(ctx, "GET", "/api/extra/speakers_list", nil, &list)
	return
}

// Speak reads text aloud, and returns a WAV file.
func (c *Client) Speak(ctx context.Context, text, voice string) ([]byte, error) {
	var wav []byte
	err := c.ask(ctx, "POST", "/api/extra/tts", map[string]any{"input": text, "voice": voice}, &wav)
	if err == nil && !bytes.HasPrefix(wav, []byte("RIFF")) {
		err = errors.New("koboldcpp could not say this")
	}
	return wav, err
}

// Search looks something up on the web. koboldcpp does not tell a search that
// failed from one without results.
func (c *Client) Search(ctx context.Context, query string) ([]backend.Found, error) {
	var list []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Desc    string `json:"desc"`
		Content string `json:"content"`
	}
	if err := c.ask(ctx, "POST", "/api/extra/websearch", map[string]any{"q": query}, &list); err != nil {
		return nil, err
	}
	out := []backend.Found{}
	for _, f := range list {
		if !strings.HasPrefix(f.URL, "https://") && !strings.HasPrefix(f.URL, "http://") {
			continue
		}
		text := strings.TrimSpace(f.Content)
		if text == "" {
			text = strings.TrimSpace(f.Desc)
		}
		out = append(out, backend.Found{Title: strings.TrimSpace(f.Title), URL: f.URL, Text: text})
	}
	return out, nil
}
