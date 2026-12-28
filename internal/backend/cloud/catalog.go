package cloud

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/backend"
)

// OpenRouter and Plugsky pass requests on to many models. Their lists say what
// each model can do, which decides what may be sent to it.

// drawer is what is known about an image model.
type drawer struct {
	refs        int // most pictures it takes along with a prompt
	seed        bool
	shapes      []string
	resolutions []string
	formats     []string
}

// writer is what is known about a text model.
type writer struct {
	low         bool // it can be told to think only a little
	temperature bool
	schema      bool
	json        bool // valid JSON, but without a schema
	most        int  // tokens it can write, 0 if unknown
}

type catalog struct {
	caps    backend.Caps
	drawers map[string]drawer
	writers map[string]writer
}

func (c *Client) drawer(model string) drawer {
	if l := c.list.Load(); l != nil {
		return l.drawers[model]
	}
	return drawer{}
}

func (c *Client) writer() writer {
	if l := c.list.Load(); l != nil {
		return l.writers[c.ChatModel()]
	}
	return writer{}
}

// openRouter tests the key, which its public lists do not, and reads them once.
func (c *Client) openRouter(ctx context.Context) (backend.Caps, error) {
	var key struct{}
	if err := c.do(ctx, "GET", c.Base+"/v1/key", nil, &key, nil); err != nil {
		return backend.Caps{}, err
	}
	if l := c.list.Load(); l != nil {
		return l.caps, nil
	}
	var text struct {
		Data []struct {
			ID           string `json:"id"`
			Architecture struct {
				In  []string `json:"input_modalities"`
				Out []string `json:"output_modalities"`
			} `json:"architecture"`
			Takes     []string `json:"supported_parameters"`
			Reasoning struct {
				Efforts []string `json:"supported_efforts"`
			} `json:"reasoning"`
			Provider struct {
				Most int `json:"max_completion_tokens"`
			} `json:"top_provider"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.Base+"/v1/models", nil, &text, nil); err != nil {
		return backend.Caps{}, err
	}
	type values struct {
		Values []string `json:"values"`
	}
	var pictures struct {
		Data []struct {
			ID    string `json:"id"`
			Takes struct {
				Refs *struct {
					Min int `json:"min"`
					Max int `json:"max"`
				} `json:"input_references"`
				Seed        *struct{} `json:"seed"`
				Shapes      values    `json:"aspect_ratio"`
				Resolutions values    `json:"resolution"`
				Formats     values    `json:"output_format"`
			} `json:"supported_parameters"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.Base+"/v1/images/models", nil, &pictures, nil); err != nil {
		return backend.Caps{}, err
	}
	l := &catalog{drawers: map[string]drawer{}, writers: map[string]writer{}}
	for _, m := range text.Data {
		// Batch models answer hours later. A ~ marks a name that moves on to
		// newer models by itself.
		if strings.HasSuffix(m.ID, ":batch") || strings.HasPrefix(m.ID, "~") ||
			!slices.Contains(m.Architecture.In, "image") || !slices.Equal(m.Architecture.Out, []string{"text"}) {
			continue
		}
		l.writers[m.ID] = writer{low: slices.Contains(m.Reasoning.Efforts, "low"), temperature: slices.Contains(m.Takes, "temperature"),
			schema: slices.Contains(m.Takes, "structured_outputs"), most: m.Provider.Most}
	}
	for _, m := range pictures.Data {
		t := m.Takes
		// Genwell needs models that can both draw something new and change a
		// picture. Some only make drawings of lines (SVG), which it cannot show.
		if t.Refs == nil || t.Refs.Min > 0 || t.Refs.Max < 1 || len(t.Formats.Values) > 0 && !slices.Contains(t.Formats.Values, "png") {
			continue
		}
		l.drawers[m.ID] = drawer{refs: t.Refs.Max, seed: t.Seed != nil, shapes: t.Shapes.Values, resolutions: t.Resolutions.Values, formats: t.Formats.Values}
	}
	return c.settle(l), nil
}

// plugsky does the same. It has no address for testing a key, but it looks at
// the key before it finds that a request is empty.
func (c *Client) plugsky(ctx context.Context) (backend.Caps, error) {
	if l := c.list.Load(); l != nil { // a free key only gets a few requests a day
		return l.caps, nil
	}
	if err := c.testKey(ctx, c.chatBase()+"/chat/completions"); err != nil {
		return backend.Caps{}, err
	}
	var text struct {
		Data []struct {
			ID       string   `json:"id"`
			Vision   bool     `json:"vision"`
			Legacy   bool     `json:"legacy"`
			Features []string `json:"features"`
			Most     int      `json:"max_output_tokens"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.chatBase()+"/models", nil, &text, nil); err != nil {
		return backend.Caps{}, err
	}
	// Its list leaves out the image models. The second is its name for FLUX dev.
	l := &catalog{writers: map[string]writer{}, drawers: map[string]drawer{"plugsky-flux": {refs: 1}, "dall-e-3": {refs: 1}}}
	for _, m := range text.Data {
		if m.Vision && !m.Legacy && slices.Contains(m.Features, "chat") && slices.Contains(m.Features, "streaming") {
			l.writers[m.ID] = writer{temperature: true, json: slices.Contains(m.Features, "json-mode"), most: m.Most}
		}
	}
	return c.settle(l), nil
}

// settle decides on the models and remembers the lists.
func (c *Client) settle(l *catalog) backend.Caps {
	caps := backend.Caps{Kind: "cloud", Image: true, Text: true, Vision: true, Context: 32768}
	for id := range l.drawers {
		caps.Models = append(caps.Models, id)
	}
	for id := range l.writers {
		caps.TextModels = append(caps.TextModels, id)
	}
	c.choose(&caps)
	caps.Refs = l.drawers[caps.ImageModel].refs
	l.caps = caps
	c.list.Store(l)
	return caps
}

// testKey sends an empty request, which is refused without doing any work.
func (c *Client) testKey(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, err := c.http.Do(req)
	if err != nil {
		return backend.ErrOffline
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err = c.problem(res.StatusCode, data); errors.Is(err, backend.ErrPassword) || res.StatusCode >= 300 && res.StatusCode < 400 {
		return err
	}
	return nil
}

// patience is the longest wait a busy service may ask for. A plan that is used
// up asks for hours.
const patience = time.Minute
