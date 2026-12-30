package cloud

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/kobold"
)

// Stream answers piece by piece. Like Chat, it never asks twice, because each
// request can cost money.
func (c *Client) Stream(ctx context.Context, r backend.ChatRequest, piece func(string)) (string, error) {
	if err := c.covered(ctx); err != nil {
		return "", err
	}
	r.MaxTokens += c.room()
	url, body, read := c.chatBase()+"/chat/completions", map[string]any(nil), kobold.ReadDeltas
	if c.responds() {
		url, body, read = c.Base+"/v1/responses", c.respondBody(r), readResponse
	} else {
		body = c.chatBody(r)
	}
	body["stream"] = true
	var text, finish string
	collect := func(b io.Reader) (err error) {
		if !c.Service.Own {
			text, finish, err = read(b, piece)
			return err
		}
		out := aloud{piece: piece}
		_, finish, err = read(b, out.add)
		out.end()
		text = out.all.String()
		return err
	}
	err := c.do(ctx, "POST", url, body, collect, nil)
	if c.plainer(err, body) {
		body = c.chatBody(r)
		body["stream"] = true
		err = c.do(ctx, "POST", url, body, collect, nil)
	}
	switch {
	case ctx.Err() != nil:
		return text, ctx.Err()
	case err != nil && text != "", err == nil && finish == "":
		return text, final("the connection to %s broke before the answer was complete", c.Service.Name)
	case err != nil:
		return text, err
	case finish == "error":
		return text, final("%s could not finish the answer", c.Service.Name)
	}
	if _, err := c.answer(text, refused.MatchString(finish)); err != nil {
		return text, err
	}
	return text, nil
}

// readResponse collects a streamed reply of the newer interface.
func readResponse(r io.Reader, piece func(string)) (text, finish string, err error) {
	var all strings.Builder
	_, err = backend.ReadEvents(r, func(data []byte) bool {
		var e struct {
			Type     string `json:"type"`
			Delta    string `json:"delta"`
			Response struct {
				Incomplete struct {
					Reason string `json:"reason"`
				} `json:"incomplete_details"`
			} `json:"response"`
		}
		if json.Unmarshal(data, &e) != nil {
			return true
		}
		switch e.Type {
		case "response.output_text.delta":
			all.WriteString(e.Delta)
			piece(e.Delta)
		case "response.refusal.delta":
			finish = "content_filter"
		case "response.completed":
			if finish == "" {
				finish = "stop"
			}
			return false
		case "response.incomplete":
			finish = "length"
			if e.Response.Incomplete.Reason != "" {
				finish = e.Response.Incomplete.Reason
			}
			return false
		case "response.failed", "error":
			finish = "error"
			return false
		}
		return true
	})
	return all.String(), finish, err
}
