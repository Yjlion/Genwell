// Package horde talks to AI Horde, a network of volunteer-run PCs.
package horde

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/kobold"
)

// AnonymousKey works without an account, at the back of the queue.
const AnonymousKey = "0000000000"

type Client struct {
	Base    string // https://aihorde.net
	ChatURL string // OpenAI-style gateway
	Key     string
	Model   string // image model to use; empty = the most available one
	Text    string // text model to use; empty = any
	Poll    time.Duration
	http    *http.Client

	mu          sync.Mutex
	textModel   string
	visionModel string
}

func New(key, model string) *Client {
	if strings.TrimSpace(key) == "" {
		key = AnonymousKey
	}
	return &Client{Base: "https://aihorde.net", ChatURL: "https://oai.aihorde.net/v1", Key: key, Model: model,
		Poll: 3 * time.Second, http: &http.Client{Timeout: 10 * time.Minute}}
}

// Volunteers do not reliably support masks, so Genwell blends areas itself.
func (c *Client) SupportsMask() bool { return false }

func (c *Client) do(ctx context.Context, method, url string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, url, body)
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("apikey", c.Key)
		req.Header.Set("Authorization", "Bearer "+c.Key)
		req.Header.Set("Client-Agent", "genwell:1:anonymous")
		res, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return backend.ErrOffline
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
		res.Body.Close()
		if err != nil {
			return backend.ErrOffline
		}
		if res.StatusCode == 429 && try < 5 && in == nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.Poll * 2):
				continue
			}
		}
		if res.StatusCode == 401 {
			return errors.New("AI Horde did not accept that key")
		}
		if res.StatusCode >= 400 {
			var e struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(data, &e)
			if e.Message == "" {
				e.Message = fmt.Sprintf("error %d", res.StatusCode)
			}
			return errors.New("AI Horde said: " + e.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(data, out)
	}
}

func (c *Client) Probe(ctx context.Context) (backend.Caps, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var ms []struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	if err := c.do(ctx, "GET", c.Base+"/api/v2/status/models?type=image", nil, &ms); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = backend.ErrOffline
		}
		return backend.Caps{}, err
	}
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].Count > ms[j].Count })
	caps := backend.Caps{Kind: "horde", Image: len(ms) > 0,
		Samplers: []backend.Sampler{
			{Name: "k_euler", Aliases: []string{"euler"}},
			{Name: "k_euler_a", Aliases: []string{"euler_a"}},
			{Name: "k_dpmpp_2m", Aliases: []string{"dpm++2m"}},
		}, Schedulers: []string{"karras"}}
	chosen := false
	for _, m := range ms {
		caps.Models = append(caps.Models, m.Name)
		chosen = chosen || m.Name == c.Model
	}
	switch {
	case chosen:
		caps.ImageModel = c.Model
	case len(ms) > 0:
		caps.ImageModel = ms[0].Name
	}

	var ws []struct {
		Online      bool     `json:"online"`
		Maintenance bool     `json:"maintenance_mode"`
		Models      []string `json:"models"`
		Chat        *struct {
			Features []string `json:"features"`
		} `json:"chat"`
	}
	text, vision := "", ""
	if c.do(ctx, "GET", c.Base+"/api/v2/workers?type=text", nil, &ws) == nil {
		for _, w := range ws {
			if !w.Online || w.Maintenance || len(w.Models) == 0 || w.Chat == nil {
				continue
			}
			if text == "" {
				text = w.Models[0]
			}
			for _, m := range w.Models {
				if !slices.Contains(caps.TextModels, m) {
					caps.TextModels = append(caps.TextModels, m)
				}
				if m == c.Text {
					text = m
				}
			}
			for _, f := range w.Chat.Features {
				if f == "vision" && vision == "" {
					vision = w.Models[0]
				}
			}
		}
	}
	slices.Sort(caps.TextModels)
	caps.Text, caps.TextModel = text != "", text
	caps.Vision = vision != ""
	caps.MarkAdult()
	c.mu.Lock()
	c.textModel, c.visionModel = text, vision
	c.mu.Unlock()
	return caps, nil
}

var samplerNames = map[string]string{"euler": "k_euler", "euler_a": "k_euler_a", "dpm++2m": "k_dpmpp_2m"}

func (c *Client) Generate(ctx context.Context, r backend.ImageRequest, progress func(backend.Progress)) ([]byte, error) {
	prompt := r.Prompt
	if r.Negative != "" {
		prompt += " ### " + r.Negative
	}
	sampler := samplerNames[r.Sampler]
	if sampler == "" {
		sampler = "k_euler"
	}
	params := map[string]any{"width": r.Width, "height": r.Height, "steps": r.Steps, "cfg_scale": r.CFG,
		"seed": strconv.FormatInt(r.Seed, 10), "sampler_name": sampler, "karras": r.Scheduler == "karras", "n": 1}
	if r.ClipSkip > 0 {
		params["clip_skip"] = r.ClipSkip
	}
	body := map[string]any{"prompt": prompt, "params": params, "models": []string{r.Model},
		"nsfw": false, "censor_nsfw": true, "trusted_workers": false, "replacement_filter": true, "r2": false}
	switch {
	case len(r.Refs) > 0:
		body["source_image"] = base64.StdEncoding.EncodeToString(r.Refs[0])
		body["source_processing"] = "img2img"
		params["denoising_strength"] = 1.0
	case len(r.Init) > 0:
		body["source_image"] = base64.StdEncoding.EncodeToString(r.Init)
		body["source_processing"] = "img2img"
		params["denoising_strength"] = r.Denoise
	}
	var sub struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	}
	if err := c.do(ctx, "POST", c.Base+"/api/v2/generate/async", body, &sub); err != nil {
		return nil, err
	}
	if sub.ID == "" {
		return nil, errors.New("AI Horde did not accept the picture. " + sub.Message)
	}
	status := c.Base + "/api/v2/generate/status/" + sub.ID
	defer func() {
		if ctx.Err() != nil { // free the volunteer's PC
			stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = c.do(stop, "DELETE", status, nil, nil)
		}
	}()
	start, lost := time.Now(), 0
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.Poll):
		}
		var ck struct {
			Done     bool  `json:"done"`
			Faulted  bool  `json:"faulted"`
			Possible *bool `json:"is_possible"`
			Queue    int   `json:"queue_position"`
			Wait     int   `json:"wait_time"`
		}
		if err := c.do(ctx, "GET", c.Base+"/api/v2/generate/check/"+sub.ID, nil, &ck); err != nil {
			if lost++; lost > 5 || ctx.Err() != nil {
				return nil, err
			}
			continue
		}
		lost = 0
		if ck.Faulted {
			return nil, errors.New("the volunteer's PC could not finish this picture")
		}
		if ck.Possible != nil && !*ck.Possible {
			return nil, errors.New("no volunteer can make this picture right now. Try another model")
		}
		if ck.Done {
			break
		}
		if progress != nil {
			p := backend.Progress{Note: "Being made by a volunteer", ETA: float64(ck.Wait)}
			if ck.Queue > 0 {
				p.Note = fmt.Sprintf("Number %d in the queue", ck.Queue)
			}
			if spent := time.Since(start).Seconds(); ck.Wait > 0 {
				p.Fraction = spent / (spent + float64(ck.Wait))
			}
			progress(p)
		}
	}
	var out struct {
		Generations []struct {
			Img      string `json:"img"`
			Censored bool   `json:"censored"`
		} `json:"generations"`
	}
	if err := c.do(ctx, "GET", status, nil, &out); err != nil {
		return nil, err
	}
	if len(out.Generations) == 0 {
		return nil, errors.New("AI Horde returned no picture")
	}
	if out.Generations[0].Censored {
		return nil, errors.New("AI Horde's safety filter removed this picture")
	}
	img, err := base64.StdEncoding.DecodeString(out.Generations[0].Img)
	if err != nil {
		return nil, errors.New("AI Horde sent a picture Genwell could not read")
	}
	return img, nil
}

func (c *Client) Chat(ctx context.Context, r backend.ChatRequest) (string, error) {
	c.mu.Lock()
	model := c.textModel
	looks := len(r.Images) > 0
	for _, t := range r.Turns {
		looks = looks || len(t.Images) > 0
	}
	if looks {
		model = c.visionModel
	}
	c.mu.Unlock()
	if model == "" {
		return "", errors.New("no volunteer is offering a suitable text model right now")
	}
	// Volunteers' servers vary, so ask for JSON in words as well.
	if len(r.Schema) > 0 {
		r.System += "\nReply with one JSON object only, matching this JSON schema:\n" + string(r.Schema)
	}
	body := kobold.ChatBody(r)
	body["model"] = model
	var out kobold.ChatReply
	if err := c.do(ctx, "POST", c.ChatURL+"/chat/completions", body, &out); err != nil {
		return "", err
	}
	return out.Text()
}

// Stream passes on the whole reply at once: volunteers send it in one piece.
func (c *Client) Stream(ctx context.Context, r backend.ChatRequest, piece func(string)) (string, error) {
	text, err := c.Chat(ctx, r)
	if err == nil {
		piece(text)
	}
	return text, err
}
