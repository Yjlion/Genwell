package ai

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/yjlion/genwell/internal/backend"
)

// Outline is the plan of a comic, before its panels are written.
type Outline struct {
	Title string   `json:"title"`
	Cast  []Person `json:"cast"`
	Pages []string `json:"pages"` // what happens on each
}

var errScript = errors.New("the text model's answer made no sense. Try again, or use a larger model")

func castList(cast []Person) string {
	out := ""
	for _, p := range cast {
		out += "- " + p.Name + ": " + p.Look + "\n"
	}
	return out
}

// MakeOutline plans a comic of so many pages. cast are the characters the
// person chose; the outline may add others.
func MakeOutline(ctx context.Context, c Chatter, idea string, pages int, cast []Person) (Outline, error) {
	user := "The idea:\n" + idea
	if len(cast) > 0 {
		user += "\n\nCharacters that must appear, with these exact names:\n" + castList(cast)
	}
	var out Outline
	err := ask(ctx, c, backend.ChatRequest{
		System: fmt.Sprintf(`You write comics. Plan a story of exactly %d pages with a clear beginning, middle and end.
"title": a short title.
"cast": every character who appears on more than one page. "look" is only what can be seen, in English: age, build, hair, face, and clothing with colours, 20 to 40 words. Copy the given characters unchanged.
"pages": exactly %d entries. Each says in 2 to 4 sentences what happens on that page. Every page ends with a reason to turn it.
Write "title" and "pages" in the language of the idea.`, pages, pages),
		User:      user,
		Schema:    schema(fmt.Sprintf(`{"type":"object","properties":{"title":{"type":"string"},"cast":{"type":"array","maxItems":8,"items":{"type":"object","properties":{"name":{"type":"string"},"look":{"type":"string"}},"required":["name","look"]}},"pages":{"type":"array","minItems":%d,"maxItems":%d,"items":{"type":"string"}}},"required":["title","cast","pages"]}`, pages, pages)),
		MaxTokens: 900 + 150*pages, Temperature: 0.8,
	}, &out, func() error {
		out.Pages = slices.DeleteFunc(out.Pages, func(s string) bool { return strings.TrimSpace(s) == "" })
		if len(out.Pages) > pages {
			out.Pages = out.Pages[:pages]
		}
		if len(out.Pages) < (pages+1)/2 {
			return errors.New("too few pages")
		}
		return nil
	})
	if errors.Is(err, ErrUnreadable) {
		err = errScript
	}
	// The person's own characters stay as they are, whatever came back.
	merged := slices.Clone(cast)
	for _, p := range out.Cast {
		p.Name, p.Look = strings.TrimSpace(p.Name), strings.TrimSpace(p.Look)
		if p.Name != "" && !slices.ContainsFunc(merged, func(q Person) bool { return strings.EqualFold(p.Name, q.Name) }) {
			merged = append(merged, p)
		}
	}
	out.Cast = merged
	return out, err
}

// Words is something written in a panel.
type Words struct {
	Kind string `json:"kind"` // speech, thought, shout or caption
	Who  string `json:"who"`
	Text string `json:"text"`
}

// Panel is one picture of a page.
type Panel struct {
	Shot  string   `json:"shot"`
	Scene string   `json:"scene"`
	Cast  []string `json:"cast"`
	Words []Words  `json:"words"`
}

// WritePage turns page n (from 0) of an outline into panels. before are the
// scenes of the page that came just before. With captions, nobody speaks: the
// story is told beside the pictures, as in a magazine.
func WritePage(ctx context.Context, c Chatter, o Outline, n, panels int, before string, rtl, captions bool) ([]Panel, error) {
	if n < 0 || n >= len(o.Pages) {
		return nil, errors.New("there is no such page")
	}
	var user strings.Builder
	fmt.Fprintf(&user, "Title: %s\n\nCharacters:\n%s\nThe whole story:\n", o.Title, castList(o.Cast))
	for i, p := range o.Pages {
		fmt.Fprintf(&user, "Page %d: %s\n", i+1, p)
	}
	if before != "" {
		user.WriteString("\nThe page before showed:\n" + before + "\n")
	}
	fmt.Fprintf(&user, "\nWrite page %d.", n+1)
	if rtl && captions {
		user.WriteString(" It is read from right to left.")
	} else if rtl {
		user.WriteString(" The comic is read from right to left, so in each scene, place whoever speaks first on the right.")
	}
	words := `at most 3. "kind" is speech, thought, shout or caption. "who" is the speaker, or empty for a caption. "text" is at most 18 words, in the language of the story. Many panels need no words at all.`
	most, kinds := 3, `"speech","thought","shout","caption"`
	if captions {
		words = `at most 2 captions, as in a magazine. "kind" is always caption and "who" is always empty. "text" is at most 25 words, in the language of the story. It is narration that tells what the picture cannot show: time, place, what led here, what someone feels. Never write dialogue or quotes, and do not describe the picture. Some panels need no words at all.`
		most, kinds = 2, `"caption"`
	}
	var out struct {
		Panels []Panel `json:"panels"`
	}
	err := ask(ctx, c, backend.ChatRequest{
		System: fmt.Sprintf(`You write comic scripts. Write one page of exactly %d panels.
"shot": the view, such as "wide shot", "medium shot", "close-up", "from above". Vary it.
"scene": what the picture shows, in English: who does what, expressions, place, light and weather, 15 to 40 words. Each panel is drawn on its own, so always name the place. Use the characters' names, but do not describe their looks. No writing in the picture.
"cast": the names of the characters who can be seen.
"words": what is written in the panel, %s`, panels, words),
		User: user.String(),
		Schema: schema(fmt.Sprintf(`{"type":"object","properties":{"panels":{"type":"array","minItems":%d,"maxItems":%d,"items":{"type":"object","properties":{"shot":{"type":"string"},"scene":{"type":"string"},"cast":{"type":"array","items":{"type":"string"}},`+
			`"words":{"type":"array","maxItems":%d,"items":{"type":"object","properties":{"kind":{"type":"string","enum":[%s]},"who":{"type":"string"},"text":{"type":"string"}},"required":["kind","who","text"]}}},"required":["shot","scene","cast","words"]}}},"required":["panels"]}`, panels, panels, most, kinds)),
		MaxTokens: 500 + 260*panels, Temperature: 0.8,
	}, &out, func() error {
		out.Panels = slices.DeleteFunc(out.Panels, func(p Panel) bool { return strings.TrimSpace(p.Scene) == "" })
		if len(out.Panels) > panels {
			out.Panels = out.Panels[:panels]
		}
		if len(out.Panels) == 0 {
			return errors.New("no panels")
		}
		for i := range out.Panels {
			p := &out.Panels[i]
			p.Words = slices.DeleteFunc(p.Words, func(w Words) bool { return strings.TrimSpace(w.Text) == "" })
			if captions { // whatever the model made of it
				for j := range p.Words {
					p.Words[j].Kind, p.Words[j].Who = "caption", ""
				}
			}
			if p.Words == nil {
				p.Words = []Words{}
			}
			if p.Cast == nil {
				p.Cast = []string{}
			}
		}
		return nil
	})
	if errors.Is(err, ErrUnreadable) {
		err = errScript
	}
	return out.Panels, err
}
