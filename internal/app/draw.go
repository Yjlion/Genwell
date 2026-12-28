package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/models"
)

// Where pictures belong, besides Images.
const (
	inCharacters = "characters"
	inRoleplay   = "chat" // its name at first
	inAssistant  = "assistant"
	inComics     = "comics"
)

// reference is a picture that shows what somebody looks like.
type reference struct{ name, image string }

const maxRefs = 3

// Player is someone in a picture. With a Character, their avatar is shown to
// models that can use one.
type Player struct {
	Name      string `json:"name"`
	Look      string `json:"look"`
	Character string `json:"character"`
}

// DrawRequest asks for pictures that belong to a character, chat or comic.
type DrawRequest struct {
	App   string `json:"app"`
	Owner string `json:"owner"`
	Batch string `json:"batch"`
	// Apart makes each picture stand by itself instead of being a version.
	Apart    bool     `json:"apart"`
	Title    string   `json:"title"`
	Cast     []Player `json:"cast"`
	Scene    string   `json:"scene"`
	Style    string   `json:"style"`
	Shot     string   `json:"shot"`
	Prompt   string   `json:"prompt"` // the person's own, instead of one made from the above
	Negative string   `json:"negative"`
	Shape    string   `json:"shape"`
	Count    int      `json:"count"`
	moment   bool
	before   string // the chat the scene was asked for in
	asked    bool
	urgent   bool
}

// Draw queues them.
func (a *App) Draw(r DrawRequest) error {
	_, conn, err := a.online()
	if err != nil {
		return err
	}
	if !conn.Caps.Image {
		return errors.New("no image model is loaded in koboldcpp")
	}
	if (r.App != inCharacters && r.App != inRoleplay && r.App != inAssistant && r.App != inComics) || r.Owner == "" || r.Batch == "" {
		return errUnplaced
	}
	d := ai.Depiction{Scene: trim(r.Scene), Style: trim(r.Style), Shot: trim(r.Shot), Moment: r.moment, Asked: r.asked, Before: r.before}
	var refs []reference
	for _, p := range r.Cast {
		d.Cast = append(d.Cast, ai.Person{Name: p.Name, Look: trim(p.Look)})
		if pic := a.avatar(p.Character); pic != "" && r.App != inCharacters && len(refs) < maxRefs {
			refs = append(refs, reference{p.Name, pic})
		}
	}
	r.Prompt = trim(r.Prompt)
	if r.Prompt == "" && d.Plain(models.Profile{}) == "" {
		return errors.New("describe the picture first")
	}
	if r.Shape == "" {
		r.Shape = "square"
	}
	size := models.Resolve(conn.Profile, conn.Override, conn.Caps, r.Shape)
	request := d.Scene
	if d.Moment || request == "" { // a whole conversation is nothing to hold a picture to
		request = ""
		for _, c := range d.Cast {
			request = trim(request + " " + c.Look)
		}
	}
	if request == "" {
		request = r.Prompt
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	index := 0
	if r.Apart {
		for _, im := range a.Lib.List() {
			if im.Batch == r.Batch {
				index = max(index, im.Index+1)
			}
		}
		for _, j := range a.jobs {
			if j.Batch == r.Batch {
				index = max(index, j.Index+1)
			}
		}
	}
	for i := range max(1, min(r.Count, 12)) {
		at := index
		if r.Apart {
			at += i
		}
		j := &job{jobView: jobView{Kind: "image", Batch: r.Batch, Index: at, Title: short(r.Title), Prompt: r.Prompt, Width: size.Width, Height: size.Height},
			prio: prioImage, shape: r.Shape, refs: refs,
			image: library.Image{App: r.App, Owner: r.Owner, Batch: r.Batch, Index: at, Mode: "single", Title: short(r.Title),
				Request: request, Prompt: r.Prompt, Negative: trim(r.Negative), Seed: newSeed()}}
		if r.urgent {
			j.prio = prioPerson
		}
		if r.Prompt == "" {
			j.brief = &d
		} else if j.image.Negative == "" {
			j.image.Negative = conn.Negative
		}
		a.enqueue(j)
	}
	return nil
}

var errUnplaced = errors.New("this picture does not belong anywhere")

// depict writes the prompt of a job that only has a description so far.
func (a *App) depict(ctx context.Context, j *job, im *library.Image, t ai.Chatter, conn Conn) error {
	pr := ai.Prompt{Prompt: j.brief.Plain(conn.Profile)}
	if conn.Caps.Text {
		a.progress(j, backend.Progress{Note: "Writing the prompt"})
		var err error
		if pr, err = ai.Depict(ctx, t, conn.Profile, *j.brief); err != nil {
			return err
		}
	} else if j.brief.Moment {
		return conn.needs("this needs a text model in koboldcpp")
	}
	im.Prompt, im.Negative = pr.Prompt, ai.MergeNegative(im.Negative+","+pr.Negative, conn.Profile)
	return nil
}

// refer attaches avatars, if the image model can look at pictures.
func (a *App) refer(req *backend.ImageRequest, refs []reference, conn Conn) {
	if !conn.Profile.Edits {
		return
	}
	if conn.Caps.Kind == "horde" { // it takes a single one
		refs = refs[:1]
	} else if n := conn.Caps.Refs; n > 0 && len(refs) > n {
		refs = refs[:n]
	}
	var names []string
	for _, r := range refs {
		if b, err := a.Lib.Bytes(r.image); err == nil {
			req.Refs = append(req.Refs, b)
			names = append(names, fmt.Sprintf("picture %d shows %s", len(names)+1, r.name))
		}
	}
	if len(names) > 0 {
		req.Prompt = "Draw a new scene with the same people as in the reference: " + strings.Join(names, ", ") +
			". Keep their faces, hair and clothing, but not the pose, framing or background. " + req.Prompt
	}
}

// deleteOwned removes everything drawn for a character, chat or comic.
func (a *App) deleteOwned(app, owner, batch string) error {
	mine := func(im library.Image) bool {
		return im.App == app && im.Owner == owner && (batch == "" || im.Batch == batch)
	}
	a.mu.Lock()
	a.cancelLocked(func(j *job) bool {
		return j.App == app && j.Owner == owner && (batch == "" || j.Batch == batch)
	})
	a.mu.Unlock()
	var ids []string
	for _, im := range a.Lib.List() {
		if mine(im) {
			ids = append(ids, im.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return a.Delete(ids)
}
