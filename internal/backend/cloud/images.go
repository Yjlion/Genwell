package cloud

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/backend"
)

func dataURL(b []byte) string { return backend.DataURL(base64.StdEncoding.EncodeToString(b)) }

var loraRe = regexp.MustCompile(`<lora:[^>]+>`)

// words is the prompt. These services take a picture and an instruction, not a
// starting picture with a strength, so the wish is put in words.
func words(r backend.ImageRequest) string {
	prompt := strings.TrimSpace(loraRe.ReplaceAllString(r.Prompt, ""))
	if len(r.Refs) > 0 || len(r.Init) == 0 {
		return prompt
	}
	how := "Make only the changes this needs, and keep everything else as it is."
	if r.Denoise > 0.7 {
		how = "Change its contents freely to do so."
	}
	return "Redraw the attached picture so that it shows this: " + strings.TrimRight(prompt, ". ") + ". " + how +
		" Keep exactly the same framing, scale, light and style, because the result is put back in the same place."
}

// Generate asks for one picture. It is never repeated after a failure.
func (c *Client) Generate(ctx context.Context, r backend.ImageRequest, progress func(backend.Progress)) ([]byte, error) {
	name := c.Service.Name
	inputs := r.Refs
	if len(inputs) == 0 && len(r.Init) > 0 {
		inputs = [][]byte{r.Init}
	}
	busy := func() {}
	if progress != nil {
		begun, done := time.Now(), make(chan struct{})
		defer close(done)
		progress(backend.Progress{Note: name + " is drawing"})
		busy = func() { progress(backend.Progress{Note: "Waiting until " + name + " takes more requests"}) }
		go func() { // none of them says how far it is
			for {
				select {
				case <-done:
					return
				case <-time.After(2 * time.Second):
					t := time.Since(begun).Seconds()
					progress(backend.Progress{Note: name + " is drawing", Fraction: t / (t + 30)})
				}
			}
		}()
	}
	if r.Model == "" {
		r.Model = *c.image.Load()
	}
	switch c.Service.ID {
	case "gemini":
		return c.gemini(ctx, r, inputs, busy)
	case "qwen":
		return c.qwen(ctx, r, inputs, busy)
	case "openrouter", "nanogpt":
		return c.viaOpenRouter(ctx, r, inputs, busy)
	case "plugsky":
		return c.viaPlugsky(ctx, r, inputs, busy)
	}
	return c.openAI(ctx, r, inputs, busy)
}

// openAI covers Grok too, which copies the addresses but not all the fields.
func (c *Client) openAI(ctx context.Context, r backend.ImageRequest, inputs [][]byte, busy func()) ([]byte, error) {
	body := map[string]any{"model": r.Model, "prompt": words(r), "n": 1}
	path := "/v1/images/generations"
	var list []any
	if len(inputs) > 0 {
		path = "/v1/images/edits"
	}
	if c.Service.ID == "grok" {
		body["response_format"] = "b64_json"
		body["resolution"] = "1k"
		if max(r.Width, r.Height) >= large {
			body["resolution"] = "2k"
		}
		if len(inputs) == 0 { // an edited picture keeps its own shape
			body["aspect_ratio"] = nearest(r.Width, r.Height, "1:1", "3:4", "4:3", "9:16", "16:9", "2:3", "3:2", "1:2", "2:1")
		}
		for _, b := range inputs {
			list = append(list, map[string]any{"type": "image_url", "url": dataURL(b)})
		}
		if len(list) == 1 {
			body["image"] = list[0]
		} else if len(list) > 1 {
			body["images"] = list
		}
	} else {
		w, h := within(r.Width, r.Height, 655360, 8294400, 3)
		body["size"] = size(w, h, "x")
		for _, b := range inputs {
			list = append(list, map[string]any{"image_url": dataURL(b)})
		}
		if len(list) > 0 {
			body["images"] = list
		}
	}
	return c.draw(ctx, path, body, busy)
}

// draw sends a request that is answered the way OpenAI does.
func (c *Client) draw(ctx context.Context, path string, body any, busy func()) ([]byte, error) {
	var out struct {
		Data []struct {
			B64 string `json:"b64_json"`
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := c.do(ctx, "POST", c.Base+path, body, &out, busy); err != nil {
		return nil, err
	}
	for _, d := range out.Data {
		if d.B64 != "" {
			return c.decode(d.B64)
		}
		if d.URL != "" {
			return c.download(ctx, d.URL)
		}
	}
	return nil, c.nothing("")
}

// viaOpenRouter only sends what the model is listed to understand, because some
// refuse anything else. NanoGPT takes the same fields.
func (c *Client) viaOpenRouter(ctx context.Context, r backend.ImageRequest, inputs [][]byte, busy func()) ([]byte, error) {
	d := c.drawer(r.Model)
	body := map[string]any{"model": r.Model, "prompt": shorten(words(r), d.longest), "n": 1}
	if slices.Contains(d.formats, "png") {
		body["output_format"] = "png"
	}
	res := "1K"
	if max(r.Width, r.Height) >= large {
		res = "2K"
	}
	for _, known := range d.resolutions {
		if strings.EqualFold(known, res) { // NanoGPT writes them small
			body["resolution"] = known
		}
	}
	if len(d.shapes) == 0 { // the size and the shape are one
		if s := fit(r.Width, r.Height, d.resolutions); s != "" {
			body["resolution"] = s
		}
	}
	if d.seed && r.Seed > 0 {
		body["seed"] = r.Seed
	}
	if len(inputs) == 0 && len(d.shapes) > 0 { // an edited picture keeps its own shape
		body["aspect_ratio"] = nearest(r.Width, r.Height, d.shapes...)
	}
	var list []any
	for _, b := range inputs {
		list = append(list, map[string]any{"type": "image_url", "image_url": map[string]any{"url": dataURL(b)}})
	}
	if len(list) > 0 {
		body["input_references"] = list
	}
	return c.draw(ctx, "/v1/images", body, busy)
}

// viaPlugsky changes one picture at a time, with a model of its own choosing.
func (c *Client) viaPlugsky(ctx context.Context, r backend.ImageRequest, inputs [][]byte, busy func()) ([]byte, error) {
	if len(inputs) == 0 {
		shape := map[string]string{"1:1": "1024x1024", "16:9": "1792x1024", "9:16": "1024x1792"}[nearest(r.Width, r.Height, "1:1", "16:9", "9:16")]
		return c.draw(ctx, "/v1/images/generations", map[string]any{"model": r.Model, "prompt": words(r), "n": 1,
			"size": shape, "response_format": "b64_json"}, busy)
	}
	kind := http.DetectContentType(inputs[0])
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	_ = w.WriteField("prompt", words(r))
	part, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {kind},
		"Content-Disposition": {`form-data; name="image"; filename="picture.` + strings.TrimPrefix(kind, "image/") + `"`}})
	if err != nil {
		return nil, err
	}
	_, _ = part.Write(inputs[0])
	if err = w.Close(); err != nil {
		return nil, err
	}
	return c.draw(ctx, "/v1/images/edits", upload{w.FormDataContentType(), b.Bytes()}, busy)
}

func (c *Client) gemini(ctx context.Context, r backend.ImageRequest, inputs [][]byte, busy func()) ([]byte, error) {
	input := []any{map[string]any{"type": "text", "text": words(r)}}
	for _, b := range inputs {
		input = append(input, map[string]any{"type": "image", "mime_type": http.DetectContentType(b), "data": base64.StdEncoding.EncodeToString(b)})
	}
	format := map[string]any{"type": "image", "mime_type": "image/png", "image_size": "1K"}
	if max(r.Width, r.Height) >= large {
		format["image_size"] = "2K"
	}
	if len(inputs) == 0 {
		format["aspect_ratio"] = nearest(r.Width, r.Height, "1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "16:9", "21:9")
	}
	var out struct {
		Steps []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
				Data string `json:"data"`
			} `json:"content"`
		} `json:"steps"`
	}
	body := map[string]any{"model": r.Model, "input": input, "response_format": format, "store": false}
	if err := c.do(ctx, "POST", c.Base+"/v1beta/interactions", body, &out, busy); err != nil {
		return nil, err
	}
	picture, said := "", ""
	for _, s := range out.Steps {
		if s.Type != "model_output" {
			continue
		}
		for _, p := range s.Content {
			switch p.Type {
			case "image":
				picture = p.Data
			case "text":
				said += p.Text
			}
		}
	}
	if picture == "" {
		return nil, c.nothing(said)
	}
	return c.decode(picture)
}

func (c *Client) qwen(ctx context.Context, r backend.ImageRequest, inputs [][]byte, busy func()) ([]byte, error) {
	var content []any
	for _, b := range inputs {
		content = append(content, map[string]any{"image": dataURL(b)})
	}
	content = append(content, map[string]any{"text": words(r)})
	w, h := within(r.Width, r.Height, 512*512, 2048*2048, 8)
	params := map[string]any{"size": size(w, h, "*"), "n": 1, "prompt_extend": false, "watermark": false}
	if r.Seed > 0 {
		params["seed"] = r.Seed
	}
	var out struct {
		Output struct {
			Choices []struct {
				Message struct {
					Content []struct {
						Image string `json:"image"`
						Text  string `json:"text"`
					} `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		} `json:"output"`
	}
	body := map[string]any{"model": r.Model, "parameters": params,
		"input": map[string]any{"messages": []any{map[string]any{"role": "user", "content": content}}}}
	if err := c.do(ctx, "POST", c.Base+"/api/v1/services/aigc/multimodal-generation/generation", body, &out, busy); err != nil {
		return nil, err
	}
	said := ""
	for _, ch := range out.Output.Choices {
		for _, p := range ch.Message.Content {
			if p.Image != "" {
				return c.download(ctx, p.Image)
			}
			said += p.Text
		}
	}
	return nil, c.nothing(said)
}

// large is the longest side from which the bigger of two sizes is asked for.
const large = 1800

func (c *Client) nothing(said string) error {
	if said = c.clean(said); said != "" {
		return final("%s sent no picture. It said: %s", c.Service.Name, said)
	}
	return final("%s sent no picture. It may have refused for safety reasons", c.Service.Name)
}

func (c *Client) decode(s string) ([]byte, error) {
	if _, after, ok := strings.Cut(s, ";base64,"); ok {
		s = after
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) == 0 {
		return nil, final("%s sent a picture Genwell could not read", c.Service.Name)
	}
	return b, nil
}

// download fetches a finished picture. It is paid for, so a few tries are worth
// it. The address is not the service's own, so the key stays out of it.
func (c *Client) download(ctx context.Context, from string) ([]byte, error) {
	if strings.HasPrefix(from, "data:") {
		return c.decode(from)
	}
	u, err := url.Parse(from)
	if err != nil || u.Host == "" {
		return nil, final("%s sent a picture Genwell could not read", c.Service.Name)
	}
	if !backend.IsLoopback(c.Base) { // the same files are always served securely
		u.Scheme = "https"
	}
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		if err == nil {
			var res *http.Response
			if res, err = c.plain.Do(req); err == nil {
				b, err := io.ReadAll(io.LimitReader(res.Body, 128<<20))
				res.Body.Close()
				if err == nil && res.StatusCode == http.StatusOK && len(b) > 0 {
					return b, nil
				}
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if try == 3 {
			return nil, final("%s made the picture, but it could not be downloaded", c.Service.Name)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.Pause / 5 << try):
		}
	}
}

// within scales a size so that its area and shape are allowed, in steps of 16.
func within(w, h, least, most int, ratio float64) (int, int) {
	fw, fh := float64(max(w, 1)), float64(max(h, 1))
	fw, fh = max(fw, fh/ratio), max(fh, fw/ratio)
	round := math.Round
	if a := fw * fh; a < float64(least) {
		f := math.Sqrt(float64(least) / a)
		fw, fh, round = fw*f, fh*f, math.Ceil
	} else if a > float64(most) {
		f := math.Sqrt(float64(most) / a)
		fw, fh, round = fw*f, fh*f, math.Floor
	}
	return int(round(fw/16)) * 16, int(round(fh/16)) * 16
}

func size(w, h int, by string) string { return strconv.Itoa(w) + by + strconv.Itoa(h) }

var (
	pixels = regexp.MustCompile(`^(\d{2,5})[x*](\d{2,5})$`)
	ratio  = regexp.MustCompile(`^(\d+(?:\.\d+)?):(\d+(?:\.\d+)?)$`)
	named  = map[string][2]float64{"square": {512, 512}, "square_hd": {1024, 1024}, "portrait_4_3": {768, 1024},
		"portrait_16_9": {576, 1024}, "landscape_4_3": {1024, 768}, "landscape_16_9": {1024, 576}}
)

// fit picks the size closest to the wanted one: first by shape, then by area.
// Models on NanoGPT call sizes "1024x768", "1024*768", "4:3" or "landscape_4_3".
// Without any of these the result is empty.
func fit(w, h int, sizes []string) (best string) {
	want, area := math.Log(float64(max(w, 1))/float64(max(h, 1))), math.Log(float64(max(w, 1))*float64(max(h, 1)))
	type choice struct {
		name       string
		shape, big float64
	}
	var list []choice
	least := math.Inf(1)
	for _, s := range sizes {
		var a, b float64
		big := 0.0
		if m := pixels.FindStringSubmatch(s); m != nil {
			a, _ = strconv.ParseFloat(m[1], 64)
			b, _ = strconv.ParseFloat(m[2], 64)
			big = math.Abs(math.Log(a*b) - area)
		} else if m := ratio.FindStringSubmatch(s); m != nil {
			a, _ = strconv.ParseFloat(m[1], 64)
			b, _ = strconv.ParseFloat(m[2], 64)
		} else if n, ok := named[s]; ok {
			a, b = n[0], n[1]
			big = math.Abs(math.Log(a*b) - area)
		}
		if a <= 0 || b <= 0 {
			continue
		}
		c := choice{s, math.Abs(math.Log(a/b) - want), big}
		least = min(least, c.shape)
		list = append(list, c)
	}
	off := math.Inf(1)
	for _, c := range list {
		if c.shape <= least+0.03 && c.big < off { // 1365x768 is as good as 1360x768
			best, off = c.name, c.big
		}
	}
	return best
}

// shorten cuts a prompt after a word, if the model takes no more than that.
func shorten(prompt string, most int) string {
	r := []rune(prompt)
	if most <= 0 || len(r) <= most {
		return prompt
	}
	cut := string(r[:most])
	if i := strings.LastIndexAny(cut, " \n"); i > len(cut)/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:\n")
}

// nearest picks the shape, such as "3:2", closest to a size.
func nearest(w, h int, shapes ...string) string {
	best, off := shapes[0], math.Inf(1)
	for _, s := range shapes {
		a, b, _ := strings.Cut(s, ":")
		sw, _ := strconv.ParseFloat(a, 64)
		sh, _ := strconv.ParseFloat(b, 64)
		d := math.Abs(math.Log(float64(w) / float64(h) * sh / sw))
		if d < off {
			best, off = s, d
		}
	}
	return best
}
