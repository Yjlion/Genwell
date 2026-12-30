package cloud

import (
	"bytes"
	"encoding/json"
	"io"
)

// spent tells whoever wants to know what a request cost. Only OpenRouter says
// so in its answers, in dollars.
func (c *Client) spent(in any, answer []byte) {
	if c.Spent == nil || c.Service.Own {
		return
	}
	if free(in) {
		c.Spent(0, true)
		return
	}
	cost, ok := costIn(answer)
	c.Spent(cost, ok && c.Service.ID == "openrouter")
}

// costIn finds the cost in an answer, or in the last events of a stream.
func costIn(answer []byte) (float64, bool) {
	look := func(b []byte) (float64, bool) {
		var v struct {
			Usage struct {
				Cost *float64 `json:"cost"`
			} `json:"usage"`
		}
		if json.Unmarshal(b, &v) != nil || v.Usage.Cost == nil || *v.Usage.Cost < 0 {
			return 0, false
		}
		return *v.Usage.Cost, true
	}
	if cost, ok := look(answer); ok {
		return cost, true
	}
	lines := bytes.Split(answer, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if data, ok := bytes.CutPrefix(lines[i], []byte("data:")); ok && bytes.Contains(data, []byte(`"usage"`)) {
			if cost, ok := look(bytes.TrimSpace(data)); ok {
				return cost, true
			}
		}
	}
	return 0, false
}

// tail remembers the end of what is read through it.
type tail struct {
	io.Reader
	last []byte
}

const tailSize = 64 << 10

func (t *tail) Read(p []byte) (int, error) {
	n, err := t.Reader.Read(p)
	t.last = append(t.last, p[:n]...)
	if len(t.last) > 2*tailSize {
		t.last = append([]byte(nil), t.last[len(t.last)-tailSize:]...)
	}
	return n, err
}
