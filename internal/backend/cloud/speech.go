package cloud

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"slices"
	"strings"
	"time"
)

// NoEars is chosen instead of a model by people who do not want to dictate.
const NoEars = "none"

// Speech is what a service offers for reading aloud and for writing down.
type Speech struct {
	VoiceModel string   // reads aloud, empty = none
	VoiceList  []string // the models to choose from
	EarModel   string   // writes down what is said, empty = none
	EarList    []string
}

// reader is what is known about a model that reads aloud.
type reader struct {
	voices []string // empty if the service does not say
	most   int      // characters it takes at once, 0 if unknown
}

type sounds struct {
	Speech
	readers map[string]reader
	at      time.Time
}

// ProbeSpeech tests the key and reads the lists of speech models.
func (c *Client) ProbeSpeech(ctx context.Context) (Speech, error) {
	if c.key == "" {
		return Speech{}, keyError{c.Service.Name}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if err := c.checkKey(ctx); err != nil {
		return Speech{}, err
	}
	s, err := c.sounds(ctx)
	if err != nil {
		return Speech{}, err
	}
	return s.Speech, nil
}

// sounds reads the lists, or remembers them.
func (c *Client) sounds(ctx context.Context) (*sounds, error) {
	if s := c.speech.Load(); s != nil && time.Since(s.at) < fresh {
		return s, nil
	}
	s := &sounds{readers: map[string]reader{}, at: time.Now()}
	read := c.nanoSounds
	if c.Service.ID == "openrouter" {
		read = c.routerSounds
	}
	if err := read(ctx, s); err != nil {
		return nil, err
	}
	usual := c.Service.voiceModel
	if c.chosen.FreeSpeech {
		usual = c.Service.freeVoice
		for id := range s.readers {
			if !strings.HasSuffix(id, freeMark) {
				delete(s.readers, id)
			}
		}
	}
	for id := range s.readers {
		s.VoiceList = append(s.VoiceList, id)
	}
	chosen := c.chosen.VoiceModel
	if c.chosen.FreeSpeech && !slices.Contains(s.VoiceList, chosen) {
		chosen = "" // never one that costs money instead
	}
	s.VoiceModel, s.VoiceList = pick(s.VoiceList, chosen, usual)
	switch {
	case c.chosen.EarModel == NoEars, c.chosen.EarModel == "" && c.chosen.FreeSpeech:
		slices.Sort(s.EarList) // none of them is free, so only if asked for
	default:
		s.EarModel, s.EarList = pick(s.EarList, c.chosen.EarModel, c.Service.earModel)
	}
	c.speech.Store(s)
	return s, nil
}

func (c *Client) routerSounds(ctx context.Context, s *sounds) error {
	type values struct {
		Values []string `json:"values"`
	}
	var speak struct {
		Data []struct {
			ID  string `json:"id"`
			Out []struct {
				Takes struct {
					Voice   values `json:"voice"`
					Formats values `json:"response_format"`
				} `json:"supported_parameters"`
			} `json:"output_modalities"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.Base+"/v1/audio/speech/models", nil, &speak, nil); err != nil {
		return err
	}
	for _, m := range speak.Data {
		if len(m.Out) > 0 && slices.Contains(m.Out[0].Takes.Formats.Values, "mp3") {
			s.readers[m.ID] = reader{voices: m.Out[0].Takes.Voice.Values}
		}
	}
	var hear struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.Base+"/v1/audio/transcriptions/models", nil, &hear, nil); err != nil {
		return err
	}
	for _, m := range hear.Data {
		s.EarList = append(s.EarList, m.ID)
	}
	return nil
}

func (c *Client) nanoSounds(ctx context.Context, s *sounds) error {
	var list struct {
		Data []struct {
			ID       string `json:"id"`
			Category string `json:"category"`
			Takes    struct {
				Voices []string `json:"voices"`
				Most   int      `json:"max_chars"`
			} `json:"supported_parameters"`
		} `json:"data"`
	}
	if err := c.do(ctx, "GET", c.Base+"/v1/audio-models", nil, &list, nil); err != nil {
		return err
	}
	for _, m := range list.Data {
		switch {
		case m.Category == "audio_tts" && len(m.Takes.Voices) > 0: // the others need a recording or a description of the voice
			s.readers[m.ID] = reader{voices: m.Takes.Voices, most: m.Takes.Most}
		// Copying a voice is something else, and one model answers much later.
		case m.Category == "audio_stt" && !strings.HasSuffix(m.ID, "-voice-clone") && m.ID != "Elevenlabs-STT":
			s.EarList = append(s.EarList, m.ID)
		}
	}
	return nil
}

// Voices lists the names Speak knows, if the service tells.
func (c *Client) Voices(ctx context.Context) ([]string, error) {
	s, err := c.sounds(ctx)
	if err != nil {
		return nil, err
	}
	return s.readers[s.VoiceModel].voices, nil
}

// Room is how much text Speak should get at once.
func (c *Client) Room(ctx context.Context) int {
	if s, err := c.sounds(ctx); err == nil {
		if most := s.readers[s.VoiceModel].most; most > 0 {
			return min(most, 2000)
		}
	}
	return 2000
}

// Speak reads text aloud, and returns an MP3 file. A voice the model does not
// have is replaced by its first.
func (c *Client) Speak(ctx context.Context, text, voice string) ([]byte, error) {
	s, err := c.sounds(ctx)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"model": s.VoiceModel, "input": text, "response_format": "mp3"}
	if known := s.readers[s.VoiceModel].voices; len(known) > 0 {
		if !slices.Contains(known, voice) {
			voice = known[0]
		}
		body["voice"] = voice
	}
	var sound []byte
	err = c.do(ctx, "POST", c.Base+"/v1/audio/speech", body, func(r io.Reader) (err error) {
		sound, err = io.ReadAll(io.LimitReader(r, 128<<20))
		return
	}, nil)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil && len(sound) > 0:
		return nil, final("the connection to %s broke before the sound was complete", c.Service.Name)
	case err != nil:
		return nil, err
	case len(sound) == 0 || json.Valid(sound): // an explanation instead
		return nil, final("%s sent no sound", c.Service.Name)
	}
	return sound, nil
}

// Transcribe writes down what is said in a WAV file.
func (c *Client) Transcribe(ctx context.Context, wav []byte) (string, error) {
	s, err := c.sounds(ctx)
	if err != nil {
		return "", err
	}
	if s.EarModel == "" {
		return "", final("choose a model for dictation under Connection first")
	}
	var body any = map[string]any{"model": s.EarModel,
		"input_audio": map[string]any{"data": base64.StdEncoding.EncodeToString(wav), "format": "wav"}}
	if c.Service.ID != "openrouter" {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		_ = w.WriteField("model", s.EarModel)
		part, err := w.CreateFormFile("file", "speech.wav")
		if err != nil {
			return "", err
		}
		_, _ = part.Write(wav)
		if err = w.Close(); err != nil {
			return "", err
		}
		body = upload{w.FormDataContentType(), b.Bytes()}
	}
	var out struct {
		Text string `json:"text"`
	}
	err = c.do(ctx, "POST", c.Base+"/v1/audio/transcriptions", body, &out, nil)
	return strings.TrimSpace(out.Text), err
}
