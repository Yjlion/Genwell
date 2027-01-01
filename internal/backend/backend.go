// Package backend defines what Genwell needs from an image server, so that
// koboldcpp, AI Horde and paid services can be used interchangeably.
package backend

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

var (
	// ErrOffline means the server could not be reached at all.
	ErrOffline = errors.New("the server is not answering")
	// ErrPassword means the server wants a password, or rejected ours.
	ErrPassword = errors.New("the server needs a password, or the password is wrong")
	// ErrNotKobold means something answered, but it was not koboldcpp.
	ErrNotKobold = errors.New("something answered at this address, but it is not koboldcpp")
)

// FinalError is a failure that must not be tried again by itself, because it
// would only repeat or cost money twice.
type FinalError string

func (e FinalError) Error() string { return string(e) }

// Sampler is a sampler the server offers, with its alternative names.
type Sampler struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

// Caps describes what the connected server can do right now.
type Caps struct {
	Kind       string    `json:"kind"` // "kobold", "horde" or "cloud"
	Version    string    `json:"version"`
	Image      bool      `json:"image"`
	Text       bool      `json:"text"`
	Vision     bool      `json:"vision"`
	Admin      int       `json:"admin"` // models can be switched: 0 = no, 1 = yes, 2 = with the admin password
	ImageModel string    `json:"imageModel"`
	ModelPath  string    `json:"-"`
	TextModel  string    `json:"textModel"`
	TalkModel  string    `json:"talkModel,omitempty"`  // writes chat replies, empty = TextModel (paid services)
	EyeModel   string    `json:"eyeModel,omitempty"`   // looks at pictures, empty = TextModel (paid services)
	Models     []string  `json:"models,omitempty"`     // image models to choose from (AI Horde, paid services)
	TextModels []string  `json:"textModels,omitempty"` // the same for text (paid services)
	Blind      []string  `json:"blind,omitempty"`      // those of TextModels that cannot look at pictures
	Adult      []string  `json:"adult,omitempty"`      // those of Models and TextModels made for, or open to, adult content
	Unsure     bool      `json:"unsure,omitempty"`     // nobody said whether TextModel can look at pictures
	Subscribed bool      `json:"subscribed,omitempty"` // there is a subscription that covers some of TextModels
	Refs       int       `json:"-"`                    // most reference pictures it takes, 0 if unknown
	WordsOnly  bool      `json:"-"`                    // it draws from words, and cannot be given a picture
	Upscaler   bool      `json:"upscaler"`             // it has a model just for enlarging
	Samplers   []Sampler `json:"samplers"`
	Schedulers []string  `json:"schedulers"`
	Loras      []string  `json:"loras,omitempty"` // names for <lora:name:strength>
	Context    int       `json:"context"`         // tokens the text model can take in, 0 if unknown
	Hear       bool      `json:"hear"`            // the text model takes in sound itself
	Transcribe bool      `json:"transcribe"`      // speech to text
	Speak      bool      `json:"speak"`           // text to speech
	Search     bool      `json:"search"`          // the web
}

var adultRe = regexp.MustCompile(`(?i)uncensored|ablit|obliterat|nsfw|hentai|porn|erotic|heretic|derestricted|unfiltered`)

// AdultName reports whether a model's name says that it is uncensored.
func AdultName(model string) bool { return adultRe.MatchString(model) }

// MarkAdult fills in Adult by name, besides what is in it already.
func (c *Caps) MarkAdult() {
	for _, m := range slices.Concat(c.Models, c.TextModels) {
		if AdultName(m) {
			c.Adult = append(c.Adult, m)
		}
	}
	slices.Sort(c.Adult)
	c.Adult = slices.Compact(c.Adult)
}

// ImageRequest is one picture to make. Zero values mean "leave it to the server".
type ImageRequest struct {
	Model     string
	Prompt    string
	Negative  string
	Width     int
	Height    int
	Steps     int
	CFG       float64
	Guidance  float64
	Sampler   string
	Scheduler string
	ClipSkip  int
	Seed      int64
	Init      []byte   // start from this picture...
	Denoise   float64  // ...changing it this much (0-1)
	Mask      []byte   // white = redo, black = keep
	Refs      [][]byte // reference pictures for models that edit
}

// Progress is reported while a picture is being made.
type Progress struct {
	Fraction float64 `json:"fraction"`
	Step     int     `json:"step"`
	Steps    int     `json:"steps"`
	ETA      float64 `json:"eta"` // seconds, 0 if unknown
	Note     string  `json:"note,omitempty"`
	Preview  string  `json:"preview,omitempty"` // data: URL
}

// Turn is one part of a conversation.
type Turn struct {
	Model  bool // said by the model, rather than to it
	Text   string
	Images [][]byte // JPEG or PNG
	Sounds [][]byte // WAV, only for models that can hear
}

// Found is one result of a web search.
type Found struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"text"`
}

// ChatRequest asks the text/vision model for a JSON reply, or for plain words
// if there is no Schema.
type ChatRequest struct {
	System      string
	Turns       []Turn // what was said before User
	User        string
	Stop        []string // end the reply before any of these
	Images      [][]byte // optional, JPEG or PNG
	Sounds      [][]byte // optional, WAV, only for models that can hear
	Schema      json.RawMessage
	MaxTokens   int
	Temperature float64
	Talk        bool // a reply in a chat, for which there may be another model
}

// Pictures reports whether the model has to look at any.
func (r ChatRequest) Pictures() bool {
	return len(r.Images) > 0 || slices.ContainsFunc(r.Turns, func(t Turn) bool { return len(t.Images) > 0 })
}

// Backend is an image server.
type Backend interface {
	Probe(ctx context.Context) (Caps, error)
	// Generate returns encoded image bytes. Cancelling ctx stops the server too.
	Generate(ctx context.Context, req ImageRequest, progress func(Progress)) ([]byte, error)
	Chat(ctx context.Context, req ChatRequest) (string, error)
	// Stream is Chat, but passes on each piece of the reply as it arrives. With
	// an error it returns what had arrived until then.
	Stream(ctx context.Context, req ChatRequest, piece func(string)) (string, error)
	// SupportsMask reports whether Mask is honoured.
	SupportsMask() bool
}

// DataURL turns base64 image data of unknown type into a data: URL.
func DataURL(b64 string) string {
	switch {
	case b64 == "" || strings.HasPrefix(b64, "data:"):
		return b64
	case strings.HasPrefix(b64, "/9j/"):
		return "data:image/jpeg;base64," + b64
	case strings.HasPrefix(b64, "UklGR"):
		return "data:image/webp;base64," + b64
	default:
		return "data:image/png;base64," + b64
	}
}
