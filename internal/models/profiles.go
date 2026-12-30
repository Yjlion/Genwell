// Package models knows which settings suit which kind of image model.
package models

import (
	"fmt"
	"math"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
)

// Style is how a model likes to be spoken to.
type Style string

const (
	Phrases   Style = "phrases"   // comma-separated descriptive phrases
	Booru     Style = "booru"     // anime-board tags
	Sentences Style = "sentences" // plain descriptive English
)

// Profile holds the best-known settings for one model family.
type Profile struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Examples string   `json:"examples"`
	Style    Style    `json:"style"`
	Side     int      `json:"side"` // a square picture's natural size
	Steps    int      `json:"steps"`
	CFG      float64  `json:"cfg"`
	Guidance float64  `json:"guidance"` // distilled guidance; 0 = not used
	Samplers []string `json:"-"`        // best first
	Sched    []string `json:"-"`
	Quality  string   `json:"-"` // tags that belong at the start of every prompt
	Negative string   `json:"-"` // sensible default negative prompt
	Edits    bool     `json:"edits"`
	// WordsOnly: it cannot be given a picture at all, not even to redraw it.
	WordsOnly bool `json:"wordsOnly"`
	Fast      bool `json:"fast"` // a turbo/lightning/distilled version
	// FastSteps is used for sped-up versions of this family; 0 = none exist.
	FastSteps int `json:"-"`
	// OneStep: distilled to a single step at CFG 1, whatever is asked for.
	OneStep bool `json:"oneStep"`
	// MaxSide is the longest side that still looks right; 0 = no known limit.
	MaxSide int `json:"maxSide"`
}

// UsesNegative: at CFG 1 the model never looks at the negative prompt.
func UsesNegative(cfg float64) bool { return cfg > 1.01 }

const photoNeg = "low quality, blurry, distorted, deformed, bad anatomy, extra limbs, extra fingers, watermark, text, signature"
const animeNeg = "worst quality, low quality, bad anatomy, bad hands, extra digits, missing fingers, jpeg artifacts, signature, watermark, text"

var profiles = []Profile{
	{ID: "sdxl", Name: "SDXL", Examples: "Juggernaut XL, RealVis XL, DreamShaper XL", Style: Phrases, Side: 1024, Steps: 28, CFG: 6,
		Samplers: []string{"dpm++2m", "euler_a", "euler"}, Sched: []string{"karras"}, Negative: photoNeg, FastSteps: 8},
	{ID: "pony", Name: "Pony", Examples: "Pony Diffusion V6 and its mixes", Style: Booru, Side: 1024, Steps: 28, CFG: 6,
		Samplers: []string{"euler_a", "euler"}, Quality: "score_9, score_8_up, score_7_up", Negative: "score_4, score_5, score_6, " + animeNeg, FastSteps: 8},
	{ID: "illustrious", Name: "Illustrious / NoobAI", Examples: "Illustrious XL, NoobAI, WAI", Style: Booru, Side: 1024, Steps: 28, CFG: 5.5,
		Samplers: []string{"euler_a", "euler"}, Quality: "masterpiece, best quality", Negative: animeNeg, FastSteps: 8},
	{ID: "sd15", Name: "Stable Diffusion 1.5", Examples: "SD 1.5, Realistic Vision, Deliberate, Anything", Style: Phrases, Side: 512, Steps: 25, CFG: 7,
		Samplers: []string{"dpm++2m", "euler_a", "euler"}, Sched: []string{"karras"}, Negative: photoNeg, FastSteps: 8},
	{ID: "sdxs", Name: "SDXS", Examples: "SDXS 512, tinySD distilled", Style: Phrases, Side: 512, Steps: 1, CFG: 1,
		Samplers: []string{"euler", "euler_a"}, Sched: []string{"sgm_uniform", "simple"}, Fast: true, OneStep: true, MaxSide: 576},
	{ID: "sd2", Name: "Stable Diffusion 2", Examples: "SD 2.1", Style: Phrases, Side: 768, Steps: 28, CFG: 7,
		Samplers: []string{"dpm++2m", "euler_a", "euler"}, Sched: []string{"karras"}, Negative: photoNeg, FastSteps: 8},
	{ID: "sd3", Name: "Stable Diffusion 3", Examples: "SD 3 Medium, SD 3.5", Style: Sentences, Side: 1024, Steps: 28, CFG: 4.5,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted", FastSteps: 4},
	{ID: "flux-dev", Name: "Flux dev", Examples: "FLUX.1 dev and its mixes", Style: Sentences, Side: 1024, Steps: 20, CFG: 1, Guidance: 3.5,
		Samplers: []string{"euler"}, FastSteps: 8},
	{ID: "flux-schnell", Name: "Flux schnell", Examples: "FLUX.1 schnell", Style: Sentences, Side: 1024, Steps: 4, CFG: 1,
		Samplers: []string{"euler"}, Fast: true},
	{ID: "kontext", Name: "Flux Kontext", Examples: "FLUX.1 Kontext dev", Style: Sentences, Side: 1024, Steps: 20, CFG: 1, Guidance: 2.5,
		Samplers: []string{"euler"}, Edits: true, FastSteps: 8},
	{ID: "flux2-dev", Name: "Flux 2 dev", Examples: "FLUX.2 dev", Style: Sentences, Side: 1024, Steps: 20, CFG: 1, Guidance: 4,
		Samplers: []string{"euler"}, Edits: true, FastSteps: 8},
	{ID: "flux2-klein", Name: "Flux 2 klein", Examples: "FLUX.2 klein 4B, 9B", Style: Sentences, Side: 1024, Steps: 4, CFG: 1,
		Samplers: []string{"euler"}, Edits: true, Fast: true},
	{ID: "flux2-klein-base", Name: "Flux 2 klein base", Examples: "FLUX.2 klein base 4B, 9B", Style: Sentences, Side: 1024, Steps: 28, CFG: 4,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted", Edits: true, FastSteps: 4},
	{ID: "flux3-klein", Name: "Flux 3 klein", Examples: "FLUX.3 Image Klein", Style: Sentences, Side: 1024, Steps: 16, CFG: 1,
		Samplers: []string{"euler"}, Edits: true, Fast: true},
	{ID: "flux3-klein-base", Name: "Flux 3 klein base", Examples: "FLUX.3 Image Klein Base", Style: Sentences, Side: 1024, Steps: 28, CFG: 3.5,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted", Edits: true, FastSteps: 8},
	{ID: "chroma", Name: "Chroma", Examples: "Chroma1 HD, Chroma Radiance", Style: Sentences, Side: 1024, Steps: 26, CFG: 4,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted, deformed, extra limbs, watermark, text", FastSteps: 8},
	{ID: "zimage-turbo", Name: "Z-Image Turbo", Examples: "Z-Image Turbo and its mixes", Style: Sentences, Side: 1024, Steps: 9, CFG: 1,
		Samplers: []string{"euler"}, Fast: true},
	{ID: "zimage", Name: "Z-Image", Examples: "Z-Image (not Turbo)", Style: Sentences, Side: 1024, Steps: 30, CFG: 4,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted, deformed, extra limbs, watermark", FastSteps: 9},
	{ID: "qwen", Name: "Qwen Image", Examples: "Qwen Image, Qwen Image 2512", Style: Sentences, Side: 1024, Steps: 25, CFG: 2.5,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted, deformed, extra limbs", FastSteps: 8},
	{ID: "qwen-edit", Name: "Qwen Image Edit", Examples: "Qwen Image Edit 2509, 2511", Style: Sentences, Side: 1024, Steps: 25, CFG: 2.5,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted", Edits: true, FastSteps: 8},
	// It can edit too, but only with a separate LoRA, which cannot be detected.
	{ID: "moss", Name: "MOSS-Image", Examples: "MOSS-Image SFT, MOSS-Image Base", Style: Sentences, Side: 1024, Steps: 30, CFG: 3,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted", FastSteps: 8},
	{ID: "other", Name: "Something else", Examples: "Any other recent model", Style: Sentences, Side: 1024, Steps: 25, CFG: 4,
		Samplers: []string{"euler"}, Negative: "low quality, blurry, distorted", FastSteps: 8},
}

// Cloud is the profile for a paid service, which chooses its own steps and
// understands plain language. It is not in All, as nobody can load it.
func Cloud(name string) Profile {
	return Profile{ID: "cloud", Name: name, Style: Sentences, Side: 1024, CFG: 1, Edits: true}
}

// All lists every family, for the "what kind of model is this?" question.
func All() []Profile { return profiles }

// Get returns a family's profile, adjusted if this is a sped-up version of it.
func Get(id string, fast bool, stepsHint int) Profile {
	p := profiles[len(profiles)-1]
	for _, q := range profiles {
		if q.ID == id {
			p = q
		}
	}
	if fast && !p.Fast && p.FastSteps > 0 {
		p.Fast, p.Name = true, p.Name+" (fast version)"
		p.Steps, p.CFG = p.FastSteps, 1
		if p.ID == "sdxl" || p.ID == "pony" || p.ID == "illustrious" || p.ID == "sd15" || p.ID == "sd2" {
			p.Samplers = []string{"euler", "euler_a"}
			p.Sched = []string{"sgm_uniform", "simple"}
		}
	}
	if p.Fast && stepsHint > 0 {
		p.Steps = stepsHint
	}
	return p
}

// Override is a person's own preference for a model. Nil means "automatic".
type Override struct {
	Steps     *int     `json:"steps,omitempty"`
	CFG       *float64 `json:"cfg,omitempty"`
	Guidance  *float64 `json:"guidance,omitempty"`
	Sampler   *string  `json:"sampler,omitempty"`
	Scheduler *string  `json:"scheduler,omitempty"`
	Side      *int     `json:"side,omitempty"`
}

// Settings are the numbers actually sent to the server.
type Settings struct {
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Steps     int     `json:"steps"`
	CFG       float64 `json:"cfg"`
	Guidance  float64 `json:"guidance,omitempty"`
	Sampler   string  `json:"sampler,omitempty"`
	Scheduler string  `json:"scheduler,omitempty"`
}

// Resolve combines the profile, the person's overrides and what the server offers.
func Resolve(p Profile, o Override, caps backend.Caps, shape string) Settings {
	s := Settings{Steps: p.Steps, CFG: p.CFG, Guidance: p.Guidance}
	s.Sampler = pickSampler(p.Samplers, caps.Samplers)
	for _, want := range p.Sched {
		if has(caps.Schedulers, want) {
			s.Scheduler = want
			break
		}
	}
	if o.Steps != nil {
		s.Steps = clamp(*o.Steps, 1, 80) // koboldcpp stops at 80
	}
	if o.CFG != nil {
		s.CFG = math.Min(math.Max(*o.CFG, 1), 25)
	}
	if o.Guidance != nil {
		s.Guidance = math.Min(math.Max(*o.Guidance, 0), 100)
	}
	if o.Sampler != nil && pickSampler([]string{*o.Sampler}, caps.Samplers) != "" {
		s.Sampler = *o.Sampler
	}
	if o.Scheduler != nil && has(caps.Schedulers, *o.Scheduler) {
		s.Scheduler = *o.Scheduler
	}
	if p.OneStep {
		s.Steps, s.CFG = 1, 1
	}
	if s.Steps == 1 && (s.Scheduler == "karras" || s.Scheduler == "exponential") {
		s.Scheduler = "" // koboldcpp returns an empty picture for these with one step
	}
	s.Width, s.Height = p.Size(Side(p, o), shape)
	return s
}

// Side is the side of a square picture, within what a server can take.
func Side(p Profile, o Override) int {
	if o.Side != nil {
		return clamp(*o.Side, 256, 2048)
	}
	return p.Side
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

func has(list []string, want string) bool {
	for _, s := range list {
		if strings.EqualFold(s, want) {
			return true
		}
	}
	return false
}

func pickSampler(want []string, offered []backend.Sampler) string {
	for _, w := range want {
		for _, s := range offered {
			if strings.EqualFold(s.Name, w) || has(s.Aliases, w) {
				return w
			}
		}
	}
	return ""
}

// Size gives width and height for a shape, keeping the pixel count near side*side.
func (p Profile) Size(side int, shape string) (int, int) {
	ratio := 1.0
	switch shape {
	case "portrait":
		ratio = 2.0 / 3
	case "landscape":
		ratio = 3.0 / 2
	case "wide":
		ratio = 16.0 / 9
	}
	if side == 1024 { // sizes SDXL and its successors were trained on
		switch shape {
		case "portrait":
			return 832, 1216
		case "landscape":
			return 1216, 832
		case "wide":
			return 1344, 768
		}
	}
	if side == 512 && p.ID == "sdxs" { // any longer and it draws its subject twice
		switch shape {
		case "portrait":
			return 384, 576
		case "landscape":
			return 576, 384
		case "wide":
			return 576, 320
		}
	}
	if side == 512 {
		switch shape {
		case "portrait":
			return 512, 768
		case "landscape":
			return 768, 512
		case "wide": // at 896x512 it sometimes draws its subject twice
			return 768, 448
		}
	}
	return p.FitArea(ratio, side)
}

// FitArea returns multiples of 64 with roughly side*side pixels, or fewer if
// the longest side would be more than the model can draw well.
func (p Profile) FitArea(ratio float64, side int) (int, int) {
	w, h := float64(side)*math.Sqrt(ratio), float64(side)/math.Sqrt(ratio)
	// A side the person chose above the limit is respected.
	if long := max(w, h); p.MaxSide > 0 && side <= p.MaxSide && long > float64(p.MaxSide) {
		w, h = w*float64(p.MaxSide)/long, h*float64(p.MaxSide)/long
	}
	r := func(v float64) int { return max(256, int(math.Round(v/64))*64) }
	return r(w), r(h)
}

// Why explains the chosen settings in a sentence or two.
func (p Profile) Why() string {
	if p.ID == "cloud" {
		return p.Name + " draws the pictures and chooses its own settings. It understands plain sentences, and ignores negative prompts."
	}
	style := map[Style]string{
		Phrases:   "It responds best to short descriptive phrases.",
		Booru:     "It was trained on anime-board tags, so prompts are written as tags.",
		Sentences: "It understands plain sentences, so prompts are written that way.",
	}[p.Style]
	speed := fmt.Sprintf("%s works best with around %d steps.", p.Name, p.Steps)
	if p.OneStep {
		speed = p.Name + " draws in a single step, and only small pictures come out well."
	}
	neg := "It uses a negative prompt."
	if !UsesNegative(p.CFG) {
		neg = "It ignores negative prompts, so Genwell only improves the main one."
	}
	return speed + " " + style + " " + neg
}
