package kobold

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/backend"
)

// Delta is one event of a streamed OpenAI-style reply.
type Delta struct {
	Choices []struct {
		Finish string `json:"finish_reason"`
		Delta  struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
	Error json.RawMessage `json:"error"`
}

// ReadDeltas collects a streamed OpenAI-style reply. finish is the reason it
// ended, or empty if the connection broke first.
func ReadDeltas(r io.Reader, piece func(string)) (text, finish string, err error) {
	var all strings.Builder
	done, err := backend.ReadEvents(r, func(data []byte) bool {
		var d Delta
		if json.Unmarshal(data, &d) != nil {
			return true
		}
		if len(d.Error) > 0 && string(d.Error) != "null" {
			finish = "error"
			return false
		}
		for _, c := range d.Choices {
			if c.Finish != "" {
				finish = c.Finish
			}
			if c.Delta.Content != "" {
				all.WriteString(c.Delta.Content)
				piece(c.Delta.Content)
			}
		}
		return true
	})
	if done && finish == "" {
		finish = "stop"
	}
	return all.String(), finish, err
}

// Stream answers piece by piece. Cancelling ctx makes koboldcpp stop writing.
func (c *Client) Stream(ctx context.Context, r backend.ChatRequest, piece func(string)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	key := make([]byte, 8)
	_, _ = rand.Read(key)
	genkey := "GW" + hex.EncodeToString(key)
	body := ChatBody(r)
	body["stream"], body["genkey"] = true, genkey
	body["chat_template_kwargs"] = map[string]any{"enable_thinking": false}
	b, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, "POST", c.Base+"/v1/chat/completions", bytes.NewReader(b))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		if c.Password != "" {
			req.Header.Set("Authorization", "Bearer "+c.Password)
		}
		res, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				c.abort(genkey)
				return "", ctx.Err()
			}
			return "", fmt.Errorf("%w (%s)", backend.ErrOffline, shortNetError(err))
		}
		if res.StatusCode != http.StatusOK {
			data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
			res.Body.Close()
			switch {
			case res.StatusCode == 401 || res.StatusCode == 403:
				return "", backend.ErrPassword
			case res.StatusCode == 502 || res.StatusCode == 504: // tunnel up, koboldcpp down
				return "", backend.ErrOffline
			case res.StatusCode == 503 && try < 60: // busy with someone else
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(2 * time.Second):
					continue
				}
			}
			return "", &statusError{res.StatusCode, detail(data)}
		}
		text, finish, err := ReadDeltas(res.Body, piece)
		res.Body.Close()
		switch {
		case ctx.Err() != nil:
			c.abort(genkey)
			return text, ctx.Err()
		case finish == "error":
			return text, errors.New("koboldcpp could not finish the reply")
		case err != nil || finish == "":
			return text, fmt.Errorf("%w (the reply broke off)", backend.ErrOffline)
		case strings.TrimSpace(text) == "":
			return "", errors.New("the text model gave an empty reply")
		}
		return text, nil
	}
}

// abort is for when koboldcpp does not notice that nobody is listening.
func (c *Client) abort(genkey string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = c.do(ctx, "POST", "/api/extra/abort", map[string]any{"genkey": genkey}, nil)
}
