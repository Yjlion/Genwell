// Package ai holds the conversations with the text and vision model.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/models"
)

type Chatter interface {
	Chat(ctx context.Context, req backend.ChatRequest) (string, error)
}

// Streamer can also answer piece by piece.
type Streamer interface {
	Chatter
	Stream(ctx context.Context, req backend.ChatRequest, piece func(string)) (string, error)
}

// ErrUnreadable means the model did not produce a usable answer, twice.
var ErrUnreadable = errors.New("the text model's answer made no sense, so your prompt was left as it is")

// ask sends a request and decodes the JSON reply into out, trying twice.
func ask(ctx context.Context, c Chatter, r backend.ChatRequest, out any, valid func() error) error {
	user := r.User
	for try := 0; try < 2; try++ {
		text, err := c.Chat(ctx, r)
		if err != nil {
			var final backend.FinalError
			if ctx.Err() != nil || errors.Is(err, backend.ErrOffline) || errors.Is(err, backend.ErrPassword) || errors.As(err, &final) {
				return err
			}
			if try == 1 {
				return err
			}
			continue
		}
		if err = decode(text, out); err == nil {
			err = valid()
		}
		if err == nil {
			return nil
		}
		r.User = user + "\n\nReply with one complete JSON object only. No other text."
	}
	return ErrUnreadable
}

var thinkRe = regexp.MustCompile(`(?s)<think(?:ing)?>.*?</think(?:ing)?>`)

// decode finds the JSON object in a reply that may have chatter around it.
func decode(text string, out any) error {
	text = thinkRe.ReplaceAllString(text, "")
	for i := strings.IndexByte(text, '{'); i >= 0; {
		if err := json.NewDecoder(strings.NewReader(text[i:])).Decode(out); err == nil {
			return nil
		}
		j := strings.IndexByte(text[i+1:], '{')
		if j < 0 {
			break
		}
		i += 1 + j
	}
	return errors.New("no JSON in reply")
}

// artRe finds a request for something other than a photo.
var artRe = regexp.MustCompile(`(?i)\b(anime|manga|cartoons?|comics?|draw(n|ing)|paint(ed|ing)|watercolou?r|illustrat(ed|ion)|sketch(ed)?|engraving|poster|logo|pixel|render(ed)?|3d|clay|origami|style|art|artwork)\b`)

// sdxsRules suit a tiny model that draws in one step: small subjects lose their
// faces, long prompts are half ignored, and an art style takes over everything.
// Small text models use whatever style a rule mentions, so only the rule that
// applies is given.
func sdxsRules(request string) string {
	kind := `Start with the word "photo", unless another kind of picture is asked for or shown.`
	if artRe.MatchString(request) {
		kind = `Start with exactly the art style that is asked for, and add no other.`
	}
	return `Write the prompt as short comma-separated phrases, 12 to 25 words in total. ` + kind + ` Then the view, the main subject with one or two details, the setting, and the lighting.
The main subject must be large and fill most of the picture. Use a close-up or portrait view for one person, animal or object. For two or more subjects, or if the action or the whole body matters, use a full view with the entire subject in the frame. Never use a wide or distant view unless it is asked for.
Use plain, concrete words for things that can be seen. No mood words, and no praise such as "majestic", "stunning" or "hyperdetailed".`
}

// styleRules says how to write for a model. request is what the person wants.
func styleRules(p models.Profile, request string) string {
	if p.ID == "sdxs" {
		return sdxsRules(request)
	}
	switch p.Style {
	case models.Booru:
		return `Write the prompt as comma-separated Danbooru-style tags in lower case. Start with the subject count (such as "1girl, solo" or "no humans"), then character details, clothing, pose, expression, setting, lighting and framing. 15 to 35 tags. No sentences. Do not add quality or score tags.`
	case models.Sentences:
		return `Write the prompt as natural, specific English sentences, 40 to 110 words. Describe the main subject first, then what it is doing, the setting, the lighting, the camera view, and the art style or medium. Do not write keyword lists or words like "masterpiece" or "8k".`
	default:
		return `Write the prompt as concise comma-separated descriptive phrases, 25 to 55 words in total. Put the main subject first, then details, setting, lighting, framing, and style or medium.`
	}
}

func negRules(p models.Profile) string {
	if !models.UsesNegative(p.CFG) {
		return `This image model ignores negative prompts. Leave "negative" empty, and describe only what should be visible: never write "no", "without" or "avoid" in the prompt.`
	}
	return `In "negative", list 5 to 15 comma-separated things to keep out: common flaws, plus anything the person said they do not want. Never put wanted things there.`
}

const keep = `Keep everything the person asked for: subjects, numbers, colours, names, style and mood. Words in quotation marks are text to be shown in the picture; keep them exactly, in quotation marks. Add helpful visual detail, but do not add extra people or change the idea. Write in English.`

func schema(s string) json.RawMessage { return json.RawMessage(s) }

// Prompt is a prompt pair ready for the image model.
type Prompt struct {
	Prompt   string `json:"prompt"`
	Negative string `json:"negative"`
	Notes    string `json:"notes"`
}

var loraRe = regexp.MustCompile(`<lora:[^>]+>`)

// splitLoras keeps <lora:...> tags away from the text model.
func splitLoras(s string) (string, string) {
	return strings.TrimSpace(loraRe.ReplaceAllString(s, "")), strings.Join(loraRe.FindAllString(s, -1), " ")
}

func withLoras(prompt, loras string) string {
	if loras == "" {
		return prompt
	}
	return prompt + " " + loras
}

// SameLoras gives a prompt the LoRAs of another, unless it names its own.
func SameLoras(prompt, other string) string {
	if loraRe.MatchString(prompt) {
		return prompt
	}
	_, loras := splitLoras(other)
	return withLoras(prompt, loras)
}

// Finish adds the quality tags a family expects, without repeating any.
func Finish(prompt string, p models.Profile) string {
	prompt = strings.TrimSpace(strings.Trim(strings.TrimSpace(prompt), ","))
	if p.Quality == "" {
		return prompt
	}
	lower := strings.ToLower(prompt)
	var add []string
	for _, q := range strings.Split(p.Quality, ", ") {
		if !strings.Contains(lower, q) {
			add = append(add, q)
		}
	}
	if len(add) == 0 {
		return prompt
	}
	return strings.Join(add, ", ") + ", " + prompt
}

// MergeNegative adds the profile's defaults that are not already listed.
func MergeNegative(neg string, p models.Profile) string {
	if !models.UsesNegative(p.CFG) {
		return ""
	}
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(neg+","+p.Negative, ",") {
		part = strings.TrimSpace(part)
		if k := strings.ToLower(part); part != "" && !seen[k] {
			seen[k] = true
			out = append(out, part)
		}
	}
	return strings.Join(out, ", ")
}

// Improve rewrites an idea the way this image model likes it. Small text models
// tend to drop details, so if any are missing it asks once more, naming them.
func Improve(ctx context.Context, c Chatter, p models.Profile, idea string) (Prompt, error) {
	text, loras := splitLoras(idea)
	rewrite := func(more string) (Prompt, error) {
		var out Prompt
		err := ask(ctx, c, backend.ChatRequest{
			System: "You write prompts for the image generation model " + p.Name + ". " + styleRules(p, text) + " " + keep + " " + negRules(p) +
				` In "notes", say in one short sentence what you added.`,
			User:      "Rewrite this idea as a prompt:\n\n" + text + more,
			Schema:    schema(`{"type":"object","properties":{"prompt":{"type":"string"},"negative":{"type":"string"},"notes":{"type":"string"}},"required":["prompt","negative","notes"]}`),
			MaxTokens: 900, Temperature: 0.6,
		}, &out, func() error {
			if len(strings.TrimSpace(out.Prompt)) < 3 {
				return errors.New("empty prompt")
			}
			return nil
		})
		return out, err
	}
	out, err := rewrite("")
	if err != nil {
		return Prompt{}, err
	}
	if lost, comparable := missing(text, out.Prompt, p); len(lost) > 0 {
		again, err := rewrite("\n\nYour last prompt was:\n" + out.Prompt + "\n\nIt left out: " + strings.Join(lost, ", ") +
			". Write it again and include everything from the idea, with these details where they belong.")
		if ctx.Err() != nil {
			return Prompt{}, ctx.Err()
		}
		if err == nil { // otherwise the first answer is still usable
			if still, ok := missing(text, again.Prompt, p); (ok || !comparable) && len(still) < len(lost) {
				out, lost = again, still
			}
		}
		if len(lost) > 0 {
			out.Notes = strings.TrimSpace(out.Notes + " Possibly left out: " + strings.Join(lost, ", ") + ".")
		}
	}
	out.Prompt = withLoras(Finish(out.Prompt, p), loras)
	out.Negative = MergeNegative(out.Negative, p)
	return out, nil
}

// PlanItem is one planned picture.
type PlanItem struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
}

// Plan is a set of variations or an ordered sequence.
type Plan struct {
	Shared   string     `json:"shared"`
	Negative string     `json:"negative"`
	Items    []PlanItem `json:"items"`
}

// MakePlan turns one idea into count prompts. mode is "variations" or "sequence".
func MakePlan(ctx context.Context, c Chatter, p models.Profile, mode, idea, vary string, count int) (Plan, error) {
	text, loras := splitLoras(idea)
	var task string
	if mode == "sequence" {
		look := "each recurring character's exact appearance (age, build, hair, face, clothing with colours) and the art style"
		if p.ID == "sdxs" {
			look = "the main character's age, hair and clothing with colours"
		}
		task = fmt.Sprintf(`Plan a sequence of exactly %d pictures that tell the idea in order, like a storyboard.
"shared": describe what stays the same in every picture: %s. Do not mention actions or places here.
"items": exactly %d scenes in order. Each "title" is 2 to 5 words. Each "prompt" describes only that scene: action, setting, framing, lighting. Each scene must move the story on. Do not refer to other scenes.`, count, look, count)
	} else {
		aspects := "whatever makes the set most interesting while keeping the subject"
		if strings.TrimSpace(vary) != "" {
			aspects = vary
		}
		task = fmt.Sprintf(`Plan exactly %d clearly different variations of the idea. Vary: %s.
"shared": describe what stays the same in every picture. Leave out anything that varies.
"items": exactly %d variations. Each "title" is 2 to 5 words naming what is different. Each "prompt" describes only what is specific to that variation, in concrete visual terms.`, count, aspects, count)
	}
	rules := styleRules(p, text)
	if p.ID == "sdxs" { // two long halves would be more than it can follow
		rules += ` In a set, "shared" is only the main subject with two or three details such as hair, colours or clothing, at most 10 words, and nothing about the kind of picture, view, action or place. Each "prompt" is 8 to 16 words: the kind of picture, the view, then the action and any object that matters.`
		if mode != "sequence" && artRe.MatchString(vary) {
			rules += ` Here the art style is what varies: start each "prompt" with a different art style, and do not use "photo" more than once.`
		}
	}
	var out Plan
	err := ask(ctx, c, backend.ChatRequest{
		System: "You plan sets of pictures for the image generation model " + p.Name + ". " + task +
			"\n\"shared\" and each \"prompt\" are joined to make the final prompt, so together they must read as one. " + rules + " " + keep + " " + negRules(p),
		User:      "The idea:\n\n" + text,
		Schema:    schema(fmt.Sprintf(`{"type":"object","properties":{"shared":{"type":"string"},"items":{"type":"array","minItems":%d,"maxItems":%d,"items":{"type":"object","properties":{"title":{"type":"string"},"prompt":{"type":"string"}},"required":["title","prompt"]}},"negative":{"type":"string"}},"required":["shared","items","negative"]}`, count, count)),
		MaxTokens: 700 + 220*count, Temperature: 0.8,
	}, &out, func() error {
		var good []PlanItem
		for _, it := range out.Items {
			if strings.TrimSpace(it.Prompt) != "" {
				good = append(good, it)
			}
		}
		if len(good) > count {
			good = good[:count]
		}
		out.Items = good
		if len(good) < (count+1)/2 {
			return errors.New("too few pictures")
		}
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	join := ", "
	if p.Style == models.Sentences {
		join = " "
	}
	shared := strings.TrimRight(strings.TrimSpace(out.Shared), ",")
	for i := range out.Items {
		full := strings.TrimSpace(out.Items[i].Prompt)
		if shared != "" {
			if p.ID == "sdxs" { // what comes first counts most
				full = strings.TrimRight(full, ".,") + join + shared
				if !artRe.MatchString(text+" "+vary+" "+full) && !strings.Contains(strings.ToLower(full), "photo") {
					full = "photo, " + full
				}
			} else {
				full = shared + join + full
			}
		}
		out.Items[i].Prompt = withLoras(Finish(full, p), loras)
		if strings.TrimSpace(out.Items[i].Title) == "" {
			out.Items[i].Title = fmt.Sprintf("Picture %d", i+1)
		}
	}
	out.Negative = MergeNegative(out.Negative, p)
	return out, nil
}

// Box is an area in percent of the picture.
type Box struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
}

// Valid reports whether the box is usable and small enough to count as local.
func (b Box) Valid() bool {
	return b.Left >= 0 && b.Top >= 0 && b.Right <= 100 && b.Bottom <= 100 && b.Right-b.Left >= 2 && b.Bottom-b.Top >= 2
}

// Share is the fraction of the picture covered.
func (b Box) Share() float64 { return float64((b.Right-b.Left)*(b.Bottom-b.Top)) / 10000 }

// Issue is one problem the vision model found.
type Issue struct {
	Problem    string `json:"problem"`
	Kind       string `json:"kind"`
	Severity   string `json:"severity"`   // minor, major
	Confidence string `json:"confidence"` // low, medium, high
	Local      bool   `json:"local"`
	Box        Box    `json:"box"`
	EditText   string `json:"edit"`   // instruction for a model that edits
	Redo       string `json:"redraw"` // what that area should show
}

// Review is the vision model's verdict on a picture.
type Review struct {
	Summary string  `json:"summary"`
	Issues  []Issue `json:"issues"`
}

const reviewSchema = `{"type":"object","properties":{"summary":{"type":"string"},"issues":{"type":"array","maxItems":4,"items":{"type":"object","properties":{` +
	`"problem":{"type":"string"},"kind":{"type":"string","enum":["anatomy","missing","wrong","text","artifact","composition","quality"]},` +
	`"severity":{"type":"string","enum":["minor","major"]},"confidence":{"type":"string","enum":["low","medium","high"]},"local":{"type":"boolean"},` +
	`"box":{"type":"object","properties":{"left":{"type":"integer"},"top":{"type":"integer"},"right":{"type":"integer"},"bottom":{"type":"integer"}},"required":["left","top","right","bottom"]},` +
	`"edit":{"type":"string"},"redraw":{"type":"string"}},"required":["problem","kind","severity","confidence","local","box","edit","redraw"]}}},"required":["summary","issues"]}`

// Describe writes the prompt that would make a picture like this one.
func Describe(ctx context.Context, c Chatter, p models.Profile, image []byte) (string, error) {
	var out struct {
		Description string `json:"description"`
	}
	err := ask(ctx, c, backend.ChatRequest{
		System: "You describe pictures as prompts for the image generation model " + p.Name + ". " + styleRules(p, "") +
			` Describe only what you can see, including the medium, such as photo, drawing or painting. Put the prompt in "description".`,
		User:      "Describe the attached picture.",
		Images:    [][]byte{image},
		Schema:    schema(`{"type":"object","properties":{"description":{"type":"string"}},"required":["description"]}`),
		MaxTokens: 700, Temperature: 0.2,
	}, &out, func() error {
		if len(strings.TrimSpace(out.Description)) < 3 {
			return errors.New("empty description")
		}
		return nil
	})
	return strings.TrimSpace(out.Description), err
}

// Changed goes before each later wish in a request.
const Changed = "Then changed to: "

// Check looks for differences between what was asked for and what came out.
// With no request, as for a person's own photo, it only looks for flaws.
func Check(ctx context.Context, c Chatter, image []byte, request, prompt string) (Review, error) {
	request, _ = splitLoras(request)
	prompt, _ = splitLoras(prompt)
	list, user := `1. Is every subject and object the person asked for there, in the right number and colour, doing the right thing?
`, "What the person asked for:\n"+request+"\n\n"
	if request == "" {
		list, user = "", "This is the person's own picture. Nothing particular was asked for.\n\n"
	}
	if strings.Contains(request, Changed) {
		user += "The picture must show every later change. Where a later change disagrees with an earlier wish, the earlier wish no longer counts: report it if the picture still shows that instead of the change.\n\n"
	}
	if prompt != "" {
		user += "The full prompt that was used:\n" + prompt + "\n\n"
	}
	var out Review
	err := ask(ctx, c, backend.ChatRequest{
		System: `You inspect AI-generated pictures for mistakes. Look closely at the picture before answering and report only what you can actually see.
Work through this list:
` + list + `2. Hands, fingers, arms, legs, feet: right number and natural shape? Faces and eyes: symmetrical and undistorted?
3. Merged, floating or broken objects? Smears, noise or seams?
4. Garbled writing, or a watermark or signature nobody asked for? If text was requested, is it spelled correctly?
5. Is the main subject cut off?
Do not report matters of taste. An unusual style, creature or colour that was asked for is not a mistake. If the picture is fine, return an empty "issues" list.
For each mistake:
"problem": one short plain sentence.
"local": true if it sits in one small part of the picture. "box": where it is, in percent of the picture's width and height, measured from the top left. For the whole picture use 0, 0, 100, 100.
"edit": one instruction to a retoucher, such as "Give the left hand five natural fingers".
"redraw": what that area should show once it is right, such as "a relaxed left hand with five fingers".
"summary": one short sentence about the picture overall.`,
		User:   user + "Inspect the attached picture.",
		Images: [][]byte{image},
		Schema: schema(reviewSchema), MaxTokens: 1200, Temperature: 0.1,
	}, &out, func() error {
		// Without this, a reply cut off half way could pass for "no mistakes".
		if strings.TrimSpace(out.Summary) == "" {
			return errors.New("incomplete review")
		}
		var good []Issue
		for _, is := range out.Issues {
			if strings.TrimSpace(is.Problem) == "" {
				continue
			}
			if !is.Box.Valid() || is.Box.Share() > 0.6 {
				is.Local, is.Box = false, Box{0, 0, 100, 100}
			}
			good = append(good, is)
		}
		out.Issues = good
		return nil
	})
	if errors.Is(err, ErrUnreadable) {
		err = errors.New("the vision model's answer made no sense")
	}
	return out, err
}

// Revise rewrites a prompt so that the next attempt avoids the given problems,
// or follows an instruction from the person.
func Revise(ctx context.Context, c Chatter, p models.Profile, request, prompt, negative string, problems []string, instruction string) (Prompt, error) {
	clean, loras := splitLoras(prompt)
	why := "The last picture had these problems:\n- " + strings.Join(problems, "\n- ")
	if instruction != "" {
		why = "The person wants this change:\n" + instruction
	}
	var out Prompt
	err := ask(ctx, c, backend.ChatRequest{
		System: "You improve prompts for the image generation model " + p.Name + " after looking at the result. Change only what is needed and keep the rest word for word, so the next picture stays similar. " +
			"To fix a missing or wrong element, name it earlier and describe it more concretely. To fix anatomy, describe the correct pose simply or choose an easier one. " +
			styleRules(p, request+" "+prompt+" "+instruction) + " " + keep + " " + negRules(p) + ` In "notes", say in one short sentence what you changed.`,
		User:      "The person asked for:\n" + request + "\n\nCurrent prompt:\n" + clean + "\n\nCurrent negative prompt:\n" + negative + "\n\n" + why,
		Schema:    schema(`{"type":"object","properties":{"prompt":{"type":"string"},"negative":{"type":"string"},"notes":{"type":"string"}},"required":["prompt","negative","notes"]}`),
		MaxTokens: 900, Temperature: 0.4,
	}, &out, func() error {
		if len(strings.TrimSpace(out.Prompt)) < 3 {
			return errors.New("empty prompt")
		}
		return nil
	})
	if err != nil {
		return Prompt{}, err
	}
	out.Prompt = withLoras(Finish(out.Prompt, p), loras)
	out.Negative = MergeNegative(out.Negative, p)
	return out, nil
}
