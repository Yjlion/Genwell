package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/backend"
)

// OpenRouter, Plugsky and NanoGPT pass requests on to many models. Their lists
// say what each model can do, which decides what may be sent to it.

// fresh is how long a list is used. The free models change from day to day.
const fresh = 5 * time.Hour

// drawer is what is known about an image model.
type drawer struct {
	refs        int // most pictures it takes along with a prompt, 0 = none
	seed        bool
	shapes      []string
	resolutions []string
	formats     []string
	longest     int // characters in a prompt, 0 if unknown
}

// writer is what is known about a text model.
type writer struct {
	sees        bool // it can look at pictures
	free        bool
	included    bool // in a subscription
	low         bool // it can be told to think only a little
	temperature bool
	schema      bool
	json        bool // valid JSON, but without a schema
	most        int  // tokens it can write, 0 if unknown
}

type catalog struct {
	at      time.Time
	caps    backend.Caps
	drawers map[string]drawer
	writers map[string]writer

	adult      []string
	subscribed bool
}

func (c *Client) drawer(model string) drawer {
	if l := c.list.Load(); l != nil {
		return l.drawers[model]
	}
	return drawer{}
}

func (c *Client) writer(model string) writer {
	if l := c.list.Load(); l != nil {
		return l.writers[model]
	}
	return writer{}
}

// recent is the list, unless it has to be read (again).
func (c *Client) recent() *catalog {
	if l := c.list.Load(); l != nil && time.Since(l.at) < fresh {
		return l
	}
	return nil
}

// checkKey tests the key of a service whose lists are public.
func (c *Client) checkKey(ctx context.Context) error {
	if c.Service.ID == "nanogpt" {
		return c.testKey(ctx, c.Base+"/check-balance")
	}
	var key struct{}
	return c.do(ctx, "GET", c.Base+"/v1/key", nil, &key, nil)
}

// costless reports whether every price in a list is zero. Some have further
// prices for long questions, and some a price of -1 for "it depends".
func costless(prices map[string]json.RawMessage) bool {
	if prices["prompt"] == nil || prices["completion"] == nil {
		return false
	}
	for _, p := range prices {
		var s string
		if string(p) == "null" {
			continue
		}
		if json.Unmarshal(p, &s) != nil {
			return false
		}
		if f, err := strconv.ParseFloat(s, 64); err != nil || f != 0 {
			return false
		}
	}
	return true
}

// openRouter tests the key, which its public lists do not, and reads them.
func (c *Client) openRouter(ctx context.Context) (backend.Caps, error) {
	if err := c.checkKey(ctx); err != nil {
		return backend.Caps{}, err
	}
	if l := c.recent(); l != nil {
		return l.caps, nil
	}
	var text struct {
		Data []struct {
			ID           string `json:"id"`
			Architecture struct {
				In  []string `json:"input_modalities"`
				Out []string `json:"output_modalities"`
			} `json:"architecture"`
			Pricing   map[string]json.RawMessage `json:"pricing"`
			Takes     []string                   `json:"supported_parameters"`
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
			!slices.Contains(m.Architecture.In, "text") || !slices.Equal(m.Architecture.Out, []string{"text"}) {
			continue
		}
		l.writers[m.ID] = writer{sees: slices.Contains(m.Architecture.In, "image"), free: costless(m.Pricing), low: slices.Contains(m.Reasoning.Efforts, "low"), temperature: slices.Contains(m.Takes, "temperature"),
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
	if l := c.recent(); l != nil { // a free key only gets a few requests a day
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
			l.writers[m.ID] = writer{sees: true, temperature: true, json: slices.Contains(m.Features, "json-mode"), most: m.Most}
		}
	}
	return c.settle(l), nil
}

// tools finds models that do not draw from words: they only change a picture
// they are given, need a file of their own, or make something Genwell cannot
// show, such as drawings of lines (SVG).
var tools = regexp.MustCompile(`(?i)\bedit|-edit\b|image-to-image|upscale|cropper|restore|denoise|super-focus|image-sr|seedvr|vosr` +
	`|layer|inpaint|erase|expand|remove|rmbg|birefnet|cutout|segment|\bsam-?\d` +
	`|try-on|\bvto\b|product-holding|pulid|ideogram-character|ghiblify|hidream-e1` +
	`|lora|persona:|civitai|vector|svg|depth-pro|marigold|image-to-material`)

// options is a list of words. One of the models gives a range in its place,
// which must not make the other models unreadable.
type options []string

func (w *options) UnmarshalJSON(b []byte) error {
	var l []string
	if json.Unmarshal(b, &l) == nil {
		*w = l
	}
	return nil
}

// nanoText is an entry in one of NanoGPT's lists of text models.
type nanoText struct {
	ID           string `json:"id"`
	Available    *bool  `json:"available"`
	Category     string `json:"category"`
	Capabilities struct {
		Vision bool `json:"vision"`
		Schema bool `json:"structured_output"`
	} `json:"capabilities"`
	Takes        []string `json:"supported_parameters"`
	Efforts      []string `json:"reasoning_efforts"`
	Most         int      `json:"max_output_tokens"`
	Subscription struct {
		Included bool `json:"included"`
	} `json:"subscription"`
}

// nanoTexts reads NanoGPT's text models. The usual list leaves some out, and
// for subscribers it can leave out everything that costs money. The other two
// complete it, and can be done without.
func (c *Client) nanoTexts(ctx context.Context) (all []nanoText, err error) {
	seen := map[string]bool{}
	for i, path := range []string{"/v1/models", "/subscription/v1/models", "/paid/v1/models"} {
		var list struct {
			Data []nanoText `json:"data"`
		}
		if err := c.do(ctx, "GET", c.Base+path+"?detailed=true", nil, &list, nil); err != nil {
			if i == 0 || ctx.Err() != nil {
				return nil, err
			}
			continue
		}
		for _, m := range list.Data {
			if !seen[m.ID] {
				seen[m.ID] = true
				all = append(all, m)
			}
		}
	}
	return all, nil
}

// nanoGPT does the same.
func (c *Client) nanoGPT(ctx context.Context) (backend.Caps, error) {
	if l := c.recent(); l != nil {
		return l.caps, nil
	}
	if err := c.checkKey(ctx); err != nil {
		return backend.Caps{}, err
	}
	text, err := c.nanoTexts(ctx)
	if err != nil {
		return backend.Caps{}, err
	}
	var pictures struct {
		Data []struct {
			ID           string `json:"id"`
			Architecture struct {
				In []string `json:"input_modalities"`
			} `json:"architecture"`
			Capabilities struct {
				Draws bool `json:"image_generation"`
				Edits bool `json:"image_to_image"`
				Adult bool `json:"nsfw"`
			} `json:"capabilities"`
			Takes struct {
				Refs        int             `json:"max_input_images"`
				Seed        json.RawMessage `json:"seed"`
				Shapes      options         `json:"aspect_ratio"`
				Resolutions options         `json:"resolutions"`
				Longest     int             `json:"max_prompt_characters"`
			} `json:"supported_parameters"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.Base+"/v1/image-models?detailed=true", nil, &pictures, nil); err != nil {
		return backend.Caps{}, err
	}
	var plan struct {
		Active bool `json:"active"`
	}
	_ = c.do(ctx, "GET", c.Base+"/subscription/v1/usage", nil, &plan, nil) // only decides what is offered
	l := &catalog{drawers: map[string]drawer{}, writers: map[string]writer{}, subscribed: plan.Active}
	included := 0
	for _, m := range text {
		if m.Available != nil && !*m.Available {
			continue
		}
		if m.Category == "Uncensored" {
			l.adult = append(l.adult, m.ID)
		}
		if m.Subscription.Included {
			included++
		}
		l.writers[m.ID] = writer{sees: m.Capabilities.Vision, low: slices.Contains(m.Efforts, "low"), included: m.Subscription.Included,
			temperature: slices.Contains(m.Takes, "temperature"), schema: m.Capabilities.Schema, most: m.Most}
	}
	if c.chosen.Included && included == 0 {
		return backend.Caps{}, final("%s does not say which models your subscription includes. Try again later", c.Service.Name)
	}
	for _, m := range pictures.Data {
		t := m.Takes
		if !m.Capabilities.Draws || tools.MatchString(m.ID) || len(m.Architecture.In) > 0 && !slices.Contains(m.Architecture.In, "text") {
			continue
		}
		if m.Capabilities.Adult {
			l.adult = append(l.adult, m.ID)
		}
		if !m.Capabilities.Edits {
			t.Refs = 0
		} else if t.Refs < 1 { // it does not say how many
			t.Refs = 1
		}
		l.drawers[m.ID] = drawer{refs: t.Refs, seed: len(t.Seed) > 0 && string(t.Seed) != "null" && string(t.Seed) != "false",
			shapes: t.Shapes, resolutions: t.Resolutions, longest: t.Longest}
	}
	return c.settle(l), nil
}

// settle decides on the models and remembers the lists.
func (c *Client) settle(l *catalog) backend.Caps {
	caps := backend.Caps{Kind: "cloud", Image: true, Text: true, Vision: true, Context: 32768, Adult: slices.Clone(l.adult), Subscribed: l.subscribed}
	for id := range l.drawers {
		caps.Models = append(caps.Models, id)
	}
	for id, w := range l.writers {
		if c.chosen.Free && !w.free || c.chosen.Included && !w.included {
			continue
		}
		caps.TextModels = append(caps.TextModels, id)
		if !w.sees {
			caps.Blind = append(caps.Blind, id)
		}
	}
	slices.Sort(caps.Blind)
	c.choose(&caps)
	caps.Vision = caps.EyeModel != "" || !slices.Contains(caps.Blind, caps.TextModel)
	l.at = time.Now()
	d, known := l.drawers[caps.ImageModel]
	caps.Refs, caps.WordsOnly = d.refs, known && d.refs == 0
	caps.MarkAdult()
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
