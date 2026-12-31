package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/models"
)

// Lower numbers go first. Pictures come before automatic checks, so results
// appear quickly; anything a person clicks comes before the backlog.
const (
	prioPerson = iota
	prioFix
	prioImage
	prioAutoCheck
)

const maxAutoFixes = 2

// jobView is the part of a job the window sees.
type jobView struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`          // image, check, fix
	App      string            `json:"app,omitempty"` // as in library.Image
	Owner    string            `json:"owner,omitempty"`
	Batch    string            `json:"batch"`
	Index    int               `json:"index"`
	Title    string            `json:"title"`
	Prompt   string            `json:"prompt"`
	Status   string            `json:"status"` // queued, running, failed, paused (from last time)
	Error    string            `json:"error,omitempty"`
	ImageID  string            `json:"imageId,omitempty"` // picture being checked or fixed
	Width    int               `json:"width"`
	Height   int               `json:"height"`
	Progress *backend.Progress `json:"progress,omitempty"`
}

// doneView is a job that is over: done, failed or stopped.
type doneView struct {
	jobView
	Picture string    `json:"picture,omitempty"` // what it made or looked at
	Ended   time.Time `json:"ended"`
}

// maxDone is how many finished jobs are remembered, until Genwell quits.
const maxDone = 200

type job struct {
	jobView
	saved    string // the picture it finished with
	prio     int
	seq      int64
	tries    int
	cancel   context.CancelFunc
	image    library.Image // what will be stored
	shape    string        // "" = keep image.Settings' size
	useRef   bool          // sequence: refer to the first picture
	proposal *fix.Proposal
	brief    *ai.Depiction // write the prompt from this first
	refs     []reference   // what the people in it look like
	words    string        // "edit with words", when the prompt must be rewritten first
	mask     *image.Gray   // painted area
	// drawnMask is mask as a PNG, once it has been needed.
	drawnMask []byte
	paid      bool // a paid service works on it
	denoise   float64
	auto      bool
	times     int // enlarge with the upscaler; 0 = with the image model
}

// enqueue must be called with a.mu held.
func (a *App) enqueue(js ...*job) {
	for _, j := range js {
		a.seq++
		j.seq, j.ID, j.Status = a.seq, library.NewID(), "queued"
		if j.Kind != "check" {
			j.App, j.Owner = j.image.App, j.image.Owner
		}
		a.jobs = append(a.jobs, j)
		a.emit("job", j.jobView)
	}
	a.queueChanged()
	a.poke()
}

// Pictures and checks each have a lane, and wait for each other only if the
// same computer or service does both.
const (
	laneDraw = iota
	laneCheck
	lanes
)

func (j *job) lane() int {
	if j.Kind == "check" {
		return laneCheck
	}
	return laneDraw
}

func (a *App) poke() {
	for _, w := range a.wake {
		select {
		case w <- struct{}{}:
		default:
		}
	}
}

// cancelLocked must be called with a.mu held.
func (a *App) cancelLocked(match func(*job) bool) {
	kept := a.jobs[:0]
	var over []doneView
	for _, j := range a.jobs {
		if match(j) {
			if j.cancel != nil {
				j.cancel()
			}
			a.emit("job-gone", j.ID)
			switch {
			case j.Status == "failed": // already remembered
			case j.saved != "":
				over = append(over, j.over("done"))
			default:
				over = append(over, j.over("stopped"))
			}
		} else {
			kept = append(kept, j)
		}
	}
	a.jobs = kept
	a.queueChanged()
	a.remember(over...)
}

func (j *job) over(status string) doneView {
	v := doneView{jobView: j.jobView, Picture: j.saved, Ended: time.Now()}
	v.Status, v.Progress = status, nil
	if v.Picture == "" {
		v.Picture = j.ImageID
	}
	return v
}

// remember must be called with a.mu held. The window hears of all of them at
// once, because it would be dropped if it fell too many events behind.
func (a *App) remember(over ...doneView) {
	if len(over) == 0 {
		return
	}
	a.done = append(a.done, over...)
	a.done = slices.Clone(a.done[max(0, len(a.done)-maxDone):])
	a.emit("jobs-done", over)
}

// Cancel stops one job, a whole batch, or everything if both are empty. In
// that case failed jobs stay, so that they can still be tried again, and so do
// those from last time, which have a button of their own.
func (a *App) Cancel(id, batch string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancelLocked(func(j *job) bool {
		return (id == "" && batch == "" && j.Status != "failed" && j.Status != "paused") || (id != "" && j.ID == id) || (batch != "" && j.Batch == batch)
	})
}

// Retry puts a failed job back in the queue.
func (a *App) Retry(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, j := range a.jobs {
		if j.ID == id && j.Status == "failed" {
			j.Status, j.Error, j.tries = "queued", "", 0
			a.done = slices.DeleteFunc(a.done, func(d doneView) bool { return d.ID == id })
			a.queueChanged()
			a.emit("job", j.jobView)
		}
	}
	a.poke()
}

// run is a job being worked on, with the connection as it was at the start.
type run struct {
	*job
	ctx   context.Context
	b     backend.Backend
	t     ai.Chatter
	conn  Conn
	gates gates
	lease lease
}

// writing goes through the gate for prompts and checks, drawing through the
// one for pictures.
func (r *run) writing() error { return r.lease.on(r.ctx, r.gates.write) }
func (r *run) drawing() error { return r.lease.on(r.ctx, r.gates.draw) }

func (a *App) next(lane int) *run {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn.Status != "online" {
		return nil
	}
	g := a.gates()
	shared := g.draw == g.write
	if shared && a.working != [lanes]bool{} {
		return nil
	}
	var first *job
	for _, j := range a.jobs {
		if j.Status == "queued" && !a.overLimit(j) && (shared || j.lane() == lane) &&
			(first == nil || j.prio < first.prio || (j.prio == first.prio && j.seq < first.seq)) {
			first = j
		}
	}
	// With a single gate, only the most urgent job of all may go ahead.
	if first == nil || first.lane() != lane {
		return nil
	}
	j := first
	ctx, cancel := context.WithCancel(a.ctx)
	a.working[lane] = true
	j.cancel, j.Status, j.Progress = cancel, "running", nil
	j.tries++
	if j.paid = a.charges(j); j.paid {
		a.saveQueue() // now, so that a crash cannot make it be paid for twice
	}
	a.emit("job", j.jobView)
	return &run{job: j, ctx: ctx, b: a.b, t: a.think(), conn: a.conn, gates: g, lease: lease{prio: j.prio}}
}

func (a *App) work(lane int) {
	defer a.wg.Done()
	for {
		r := a.next(lane)
		if r == nil {
			select {
			case <-a.ctx.Done():
				return
			case <-a.wake[lane]:
			}
			continue
		}
		var err error
		if lane == laneCheck {
			err = a.runCheck(r)
		} else {
			err = a.runImage(r)
		}
		r.lease.off()
		a.finish(r.job, r.ctx, r.b, err)
		a.mu.Lock()
		a.working[lane] = false
		a.mu.Unlock()
		a.poke()
	}
}

func (a *App) finish(j *job, ctx context.Context, b backend.Backend, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.queueChanged()
	cancelled := ctx.Err() != nil
	j.cancel()
	j.cancel, j.Progress = nil, nil
	switch {
	case cancelled: // already removed from the list
		return
	case err == nil:
		a.cancelLocked(func(o *job) bool { return o == j })
		return
	case errors.Is(err, backend.ErrOffline) && a.b == b:
		if a.conn.Status == "online" {
			a.conn.Status = "offline"
			a.emit("conn", a.conn)
		}
		if j.tries < 2 {
			j.Status = "queued" // picks up again when the server is back
			a.emit("job", j.jobView)
			return
		}
		if a.conn.Service != "" {
			err = unreachable(a.conn.server())
		} else {
			err = errors.New("koboldcpp stopped answering twice while working on this. If its window closed, it probably ran out of memory")
		}
	case errors.Is(err, backend.ErrPassword) && a.b == b:
		a.conn.Status, a.conn.Error = "password", err.Error()
		a.emit("conn", a.conn)
	}
	j.Status, j.Error = "failed", err.Error()
	a.remember(j.over("failed"))
	if j.Kind == "check" {
		// A failed check is a note on the picture, not a job to deal with.
		a.cancelLocked(func(o *job) bool { return o == j })
		if im, ok := a.Lib.SetCheck(j.ImageID, &library.Check{Status: "failed", Error: err.Error(), Issues: []ai.Issue{}}); ok {
			a.emit("image", im)
		}
		return
	}
	a.emit("job", j.jobView)
}

func (a *App) progress(j *job, p backend.Progress) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if j.Status == "running" {
		j.Progress = &p
		a.emit("job", j.jobView)
	}
}

const maxSeed = 1<<31 - 1

func newSeed() int64 { return rand.Int64N(maxSeed) + 1 }

func (a *App) runImage(r *run) error {
	ctx, j, b, t, conn := r.ctx, r.job, r.b, r.t, r.conn
	if !conn.Caps.Image {
		return errors.New("no image model is loaded in koboldcpp")
	}
	im := j.image
	s := models.Resolve(conn.Profile, conn.Override, conn.Caps, j.shape)
	if j.shape == "" {
		s.Width, s.Height = im.Settings.Width, im.Settings.Height
		if j.larger() {
			s.Width, s.Height = enlarged(s.Width), enlarged(s.Height)
		} else if im.Mode == imported || im.Enlarged { // it can have any size, but models cannot draw any size
			s.Width, s.Height = conn.Profile.FitArea(float64(s.Width)/float64(s.Height), models.Side(conn.Profile, conn.Override))
		}
	}
	im.Model = conn.Caps.ImageModel
	var parent []byte
	if im.Parent != "" {
		var err error
		if parent, err = a.Lib.Bytes(im.Parent); err != nil {
			return errors.New("the picture to fix no longer exists")
		}
	}

	if j.words != "" { // rewrite the prompt first
		if err := r.writing(); err != nil {
			return err
		}
		if im.Prompt == "" {
			if conn.Caps.Vision {
				a.progress(j, backend.Progress{Note: "Looking at the picture"})
				var err error
				if im.Prompt, err = describe(ctx, t, conn, parent); err != nil {
					return err
				}
			}
			im.Negative = conn.Negative
		}
		a.progress(j, backend.Progress{Note: "Rewriting the prompt"})
		if im.Prompt == "" { // nothing to rewrite
			im.Prompt = ai.Finish(j.words, conn.Profile)
		} else if conn.Caps.Text {
			pr, err := ai.Revise(ctx, t, conn.Profile, im.Request, im.Prompt, im.Negative, nil, j.words)
			if err != nil && !errors.Is(err, ai.ErrUnreadable) {
				return err
			}
			if err == nil {
				im.Prompt, im.Negative = pr.Prompt, pr.Negative
			} else {
				im.Prompt += ", " + j.words
			}
		} else {
			im.Prompt += ", " + j.words
		}
	}

	if j.brief != nil {
		if err := r.writing(); err != nil {
			return err
		}
		if err := a.depict(ctx, j, &im, t, conn); err != nil {
			return err
		}
	}

	req := backend.ImageRequest{Model: im.Model, Prompt: im.Prompt, Negative: im.Negative,
		Width: s.Width, Height: s.Height, Steps: s.Steps, CFG: s.CFG, Guidance: s.Guidance,
		Sampler: s.Sampler, Scheduler: s.Scheduler, Seed: im.Seed}
	if !models.UsesNegative(s.CFG) {
		req.Negative = ""
	}

	if p := j.proposal; p != nil && conn.Profile.WordsOnly && (p.Kind == fix.Area || p.Kind == fix.Redraw || p.Kind == fix.Extend) {
		return conn.wordsOnly()
	}

	patched := func(prepare func([]byte, *image.Gray, models.Profile, int) (*fix.Patch, error), picture []byte, mask *image.Gray) (patch *fix.Patch, err error) {
		if patch, err = prepare(picture, mask, conn.Profile, models.Side(conn.Profile, conn.Override)); err != nil {
			return nil, err
		}
		req.Init, req.Denoise, req.Width, req.Height = patch.Init, j.denoise, patch.Width, patch.Height
		if b.SupportsMask() {
			req.Mask = patch.Mask
		}
		return patch, nil
	}
	var patch *fix.Patch
	switch p := j.proposal; {
	case p == nil && len(j.refs) > 0:
		a.refer(&req, j.refs, conn)
	case p == nil:
		if j.useRef && conn.Profile.Edits {
			if first, ok := a.Lib.FirstOf(im.Batch, 0); ok {
				if ref, err := a.Lib.Bytes(first.ID); err == nil {
					req.Refs = [][]byte{ref}
					req.Prompt = "Keep the same characters and art style as the reference image, in a new scene. " + req.Prompt
				}
			}
		}
	case p.Kind == fix.Edit:
		if !conn.Profile.Edits {
			return fmt.Errorf("the loaded model (%s) cannot edit pictures. Check the picture again for a different fix", conn.Profile.Name)
		}
		req.Refs, req.Prompt = [][]byte{parent}, ai.SameLoras(p.Instruction, im.Prompt)
	case p.Kind == fix.Upscale:
		if j.times > 0 {
			break
		}
		if im.Prompt == "" { // the person's own picture
			im.Negative = conn.Negative
			if conn.Caps.Vision {
				if err := r.writing(); err != nil {
					return err
				}
				a.progress(j, backend.Progress{Note: "Looking at the picture"})
				var err error
				if im.Prompt, err = describe(ctx, t, conn, parent); err != nil {
					return err
				}
			}
			req.Prompt, req.Negative = im.Prompt, im.Negative
			if req.Prompt == "" {
				req.Prompt = "a sharp, detailed picture"
			}
		}
		var err error
		if req.Init, err = fix.Fit(parent, s.Width, s.Height); err != nil {
			return err
		}
		req.Denoise = j.denoise
	case p.Kind == fix.Redraw:
		var err error
		if req.Init, err = fix.Fit(parent, s.Width, s.Height); err != nil {
			return err
		}
		req.Denoise = j.denoise
	case p.Kind == fix.Area:
		mask := j.mask
		if mask == nil {
			mask = fix.MaskFromBox(*p.Box, s.Width, s.Height)
		}
		var err error
		if patch, err = patched(fix.Prepare, parent, mask); err != nil {
			return err
		}
		req.Prompt = ai.SameLoras(ai.Finish(p.AreaPrompt, conn.Profile), im.Prompt)
	case p.Kind == fix.Extend:
		what := strings.TrimSuffix(p.AreaPrompt, ".")
		if im.Prompt == "" { // the person's own picture
			im.Negative = conn.Negative
			if conn.Caps.Vision {
				if err := r.writing(); err != nil {
					return err
				}
				a.progress(j, backend.Progress{Note: "Looking at the picture"})
				var err error
				if im.Prompt, err = describe(ctx, t, conn, parent); err != nil {
					return err
				}
			}
			req.Negative = im.Negative
			if !models.UsesNegative(s.CFG) {
				req.Negative = ""
			}
		}
		wide, mask, err := fix.Widen(parent, *p.Sides)
		if err != nil {
			return err
		}
		if patch, err = patched(fix.PrepareSides, wide, mask); err != nil {
			return err
		}
		switch {
		case conn.Service != "": // told what to do instead of shown where
			req.Prompt = "The outer part of this picture is only a blur. Paint it, so that the scene goes on there as if the picture had always been larger. Keep everything else exactly the same."
			if what != "" {
				req.Prompt += " The new part shows: " + what + "."
			}
		case what != "":
			req.Prompt = ai.SameLoras(ai.Finish(strings.Trim(what+", "+im.Prompt, ", "), conn.Profile), im.Prompt)
		case im.Prompt != "":
			req.Prompt = im.Prompt
		default:
			req.Prompt = ai.Finish("the same scene goes on", conn.Profile)
		}
	}

	if conn.Service != "" { // they shrink large pictures anyway, or refuse them
		for i, ref := range req.Refs {
			small, err := fix.Limit(ref, 2048)
			if err != nil {
				return err
			}
			req.Refs[i] = small
		}
	}

	if err := r.drawing(); err != nil {
		return err
	}
	var raw []byte
	var err error
	if j.times > 0 {
		up, ok := b.(interface {
			Upscale(context.Context, []byte, int) ([]byte, error)
		})
		if !ok || !conn.Caps.Upscaler {
			return errors.New("no upscaler is loaded in koboldcpp")
		}
		a.progress(j, backend.Progress{Note: "Making it larger"})
		raw, err = up.Upscale(ctx, parent, j.times)
	} else {
		raw, err = b.Generate(ctx, req, func(p backend.Progress) { a.progress(j, p) })
	}
	if err != nil {
		return err
	}
	done, err := fix.ToPNG(raw)
	if err == nil && patch != nil {
		done, err = patch.Blend(done)
	}
	if err != nil {
		return err
	}
	if patch != nil { // the picture keeps its size
		s.Width, s.Height = im.Settings.Width, im.Settings.Height
	} else { // the server may round or limit the size
		if got, err := fix.Decode(done); err == nil {
			s.Width, s.Height = got.Rect.Dx(), got.Rect.Dy()
		}
	}
	im.Settings = s
	// An area is redrawn at the picture's own size. All else is drawn anew.
	im.Enlarged = j.proposal != nil && (j.proposal.Kind == fix.Upscale || (patch != nil && im.Enlarged))

	// Hold the lock so a cancel cannot slip in between saving and announcing.
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	saved, err := a.Lib.Add(im, done)
	if err != nil {
		return fmt.Errorf("the picture could not be saved: %w", err)
	}
	j.saved = saved.ID
	a.emit("image", saved)
	// A fix is looked at again, unless that would cost money unasked.
	auto := a.prefs.AutoCheck && (im.App == "" || im.App == inComics)
	if conn.Caps.Vision && (auto || (j.Kind == "fix" && a.checker() == "")) && im.FixKind != fix.Upscale {
		a.enqueue(checkJob(saved, true))
	}
	return nil
}

func checkJob(im library.Image, auto bool) *job {
	prio := prioPerson
	if auto {
		prio = prioAutoCheck
	}
	return &job{jobView: jobView{Kind: "check", App: im.App, Owner: im.Owner, Batch: im.Batch, Index: im.Index, Title: "Checking " + im.Title, ImageID: im.ID}, prio: prio, auto: auto}
}

func (a *App) runCheck(r *run) error {
	ctx, j, t, conn := r.ctx, r.job, r.t, r.conn
	if !conn.Caps.Vision {
		return conn.needs("no vision model is loaded, so this picture cannot be checked")
	}
	im, ok := a.Lib.Get(j.ImageID)
	if !ok {
		return nil
	}
	raw, err := a.Lib.Bytes(im.ID)
	if err != nil {
		return err
	}
	small, err := fix.Small(raw, 1024)
	if err != nil {
		return err
	}
	request, prompt := asked(im)
	if err := r.writing(); err != nil {
		return err
	}
	rev, err := ai.Check(ctx, t, small, request, prompt)
	if err != nil {
		return err
	}
	c := &library.Check{Status: "done", Summary: rev.Summary, Issues: rev.Issues}
	if c.Issues == nil {
		c.Issues = []ai.Issue{}
	}
	if len(c.Issues) > 0 {
		p := a.propose(ctx, t, conn, im, small, c.Issues)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.Proposal = &p
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	im, ok = a.Lib.SetCheck(im.ID, c)
	if !ok {
		return nil
	}
	j.saved = im.ID
	a.emit("image", im)
	if a.prefs.AutoFix && j.auto && c.Proposal != nil && !c.Proposal.Empty() && im.Depth < maxAutoFixes && worthFixing(c.Issues) {
		f := a.fixJob(im, *c.Proposal)
		f.image.Depth = im.Depth + 1
		a.enqueue(f)
	}
	return nil
}

// withChanges adds what the person asked for later to what they asked first.
func withChanges(request string, changes []string) string {
	for _, c := range changes {
		request += "\n" + ai.Changed + c
	}
	return trim(request)
}

// asked is everything a picture should be held to: the person's wishes, and the
// prompt unless it still describes the picture before it was changed.
func asked(im library.Image) (request, prompt string) {
	request, prompt = im.Request, im.Prompt
	if im.Mode == "variations" || im.Mode == "sequence" {
		// One picture of a set should only be held to its own part.
		request = im.Title + ": " + im.Prompt
	}
	if len(im.Changes) > 0 {
		prompt = ""
	}
	out := withChanges(request, im.Changes)
	if im.FixNote != "" && im.FixKind != "" && im.FixKind != fix.Upscale && !strings.HasSuffix(out, im.FixNote) {
		out += "\nLatest change that was requested: " + im.FixNote
	}
	return out, prompt
}

func worthFixing(issues []ai.Issue) bool {
	for _, is := range issues {
		if is.Severity == "major" && is.Confidence == "high" {
			return true
		}
	}
	return false
}

// propose chooses a fix and, if that means a new prompt, writes it.
func (a *App) propose(ctx context.Context, t ai.Chatter, conn Conn, im library.Image, small []byte, issues []ai.Issue) fix.Proposal {
	p := fix.Choose(issues, conn.Profile)
	if p.Kind != fix.Reprompt {
		return p
	}
	if im.Mode == imported {
		// A new picture from a prompt would have nothing to do with this one.
		p.Kind, p.Why = fix.Redraw, "Goes over the whole picture with a clearer prompt. Small details will shift."
		if im.Prompt == "" {
			im.Prompt, _ = describe(ctx, t, conn, small)
			im.Negative = conn.Negative
		}
		if conn.Profile.WordsOnly { // the only thing it can do
			p.Kind, p.Why = fix.Reprompt, conn.Caps.ImageModel+" cannot be given a picture. This draws a new one from a description of yours."
		}
		if im.Prompt == "" { // left for the person to fill in
			return p
		}
	}
	var problems []string
	for _, is := range issues {
		problems = append(problems, is.Problem)
	}
	pr, err := ai.Revise(ctx, t, conn.Profile, withChanges(im.Request, im.Changes), im.Prompt, im.Negative, problems, "")
	if err != nil || (pr.Prompt == im.Prompt && pr.Negative == im.Negative) {
		p.Prompt, p.Negative, p.NewSeed = im.Prompt, im.Negative, true
		p.Why = "Tries the same prompt again with a different seed."
		return p
	}
	p.Prompt, p.Negative, p.Change = pr.Prompt, pr.Negative, pr.Notes
	return p
}

func describe(ctx context.Context, t ai.Chatter, conn Conn, picture []byte) (string, error) {
	small, err := fix.Small(picture, 1024)
	if err != nil {
		return "", err
	}
	text, err := ai.Describe(ctx, t, conn.Profile, small)
	if errors.Is(err, ai.ErrUnreadable) { // the person's own words have to do
		return "", nil
	}
	return ai.Finish(text, conn.Profile), err
}

// imported marks pictures the person brought in, and everything made from them.
const imported = "import"

// Import adds the person's own picture. The window sends a PNG, whatever the
// file was.
func (a *App) Import(name string, picture []byte) (string, error) {
	im, err := a.bring(library.Image{Batch: library.NewID(), Title: name}, picture)
	return im.ID, err
}

// bring adds a picture that was not drawn here. im says where it belongs.
func (a *App) bring(im library.Image, picture []byte) (library.Image, error) {
	conf, err := png.DecodeConfig(bytes.NewReader(picture))
	if err != nil {
		return im, errors.New("that picture could not be read")
	}
	if min(conf.Width, conf.Height) < 64 || max(conf.Width, conf.Height) > 4096 {
		return im, errors.New("pictures must be between 64 and 4096 pixels on each side")
	}
	if _, err := fix.Decode(picture); err != nil { // cut off half way?
		return im, err
	}
	if im.Title = short(im.Title); im.Title == "" {
		im.Title = "My picture"
	}
	im.Mode, im.Settings = imported, models.Settings{Width: conf.Width, Height: conf.Height}
	a.mu.Lock()
	defer a.mu.Unlock()
	if im, err = a.Lib.Add(im, picture); err != nil {
		return im, fmt.Errorf("the picture could not be saved: %w", err)
	}
	a.emit("image", im)
	return im, nil
}

// child starts a new picture made from an existing one.
func child(im library.Image, kind, note string) library.Image {
	return library.Image{App: im.App, Owner: im.Owner, Batch: im.Batch, Index: im.Index, Mode: im.Mode, Title: im.Title, Request: im.Request,
		Prompt: im.Prompt, Negative: im.Negative, Seed: newSeed(), Settings: im.Settings, Enlarged: im.Enlarged, Parent: im.ID, FixKind: kind, FixNote: note,
		Changes: slices.Clone(im.Changes), Collections: slices.Clone(im.Collections)}
}

func (a *App) fixJob(im library.Image, p fix.Proposal) *job {
	note := p.Change
	switch p.Kind {
	case fix.Edit:
		note = p.Instruction
	case fix.Area:
		note = "Redrew one area: " + p.AreaPrompt
	case fix.Extend:
		note = "Extended"
		if p.AreaPrompt != "" {
			note += ": " + p.AreaPrompt
		}
	}
	next := child(im, p.Kind, note)
	if p.Kind == fix.Redraw {
		next.Prompt, next.Negative = p.Prompt, p.Negative
	}
	if p.Kind == fix.Reprompt {
		next.Prompt, next.Negative = p.Prompt, p.Negative
		// Drawn from scratch, so earlier changes are part of the request now.
		next.Request, next.Changes = withChanges(im.Request, im.Changes), nil
		if !p.NewSeed {
			next.Seed = im.Seed
		}
	}
	return &job{jobView: jobView{Kind: "fix", Batch: im.Batch, Index: im.Index, Title: im.Title, Prompt: next.Prompt, ImageID: im.ID,
		Width: im.Settings.Width, Height: im.Settings.Height}, prio: prioFix, image: next, proposal: &p, denoise: 0.6}
}

// larger reports whether the image model is to redraw the picture larger.
func (j *job) larger() bool {
	return j.proposal != nil && j.proposal.Kind == fix.Upscale && j.times == 0
}

// enlarged is one and a half times a side, in the steps models can draw.
func enlarged(side int) int { return (side*3/2 + 32) / 64 * 64 }

// Limits for the longest side. Image models run out of memory far earlier.
const (
	maxUpscaled = 4096
	maxRedrawn  = 2048
)

// Upscale makes a larger version, with koboldcpp's upscaler if times is 2 or
// 4, or by letting the image model go over it if times is 0.
func (a *App) Upscale(id string, times int) error {
	im, conn, err := a.picture(id)
	if err != nil {
		return err
	}
	long := max(im.Settings.Width, im.Settings.Height)
	note := "Redrawn 1.5 times larger"
	switch {
	case conn.Caps.Kind == "horde" || conn.Service != "":
		return errors.New(conn.server() + " cannot make pictures larger")
	case times == 0 && enlarged(long) > maxRedrawn:
		return fmt.Errorf("this picture is too large for the image model to redraw. Load an upscaler in koboldcpp to go past %d pixels", maxRedrawn)
	case times == 0 && conn.Profile.MaxSide > 0 && enlarged(long) > conn.Profile.MaxSide:
		return fmt.Errorf("%s draws larger pictures badly. Load an upscaler in koboldcpp to make this one larger", conn.Profile.Name)
	case times == 0:
	case times != 2 && times != 4:
		return errors.New("choose 2 or 4 times")
	case !conn.Caps.Upscaler:
		return errors.New("no upscaler is loaded in koboldcpp")
	case long*times > maxUpscaled:
		return fmt.Errorf("the result would be larger than %d pixels", maxUpscaled)
	default:
		note = fmt.Sprintf("Made %d times larger", times)
	}
	j := a.fixJob(im, fix.Proposal{Kind: fix.Upscale})
	j.image.FixNote, j.times, j.denoise, j.prio = note, times, 0.3, prioPerson
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enqueue(j)
	return nil
}

// ExtendRequest says how much to add on each side, in percent of the picture,
// and perhaps what should be there.
type ExtendRequest struct {
	Left   int    `json:"left"`
	Top    int    `json:"top"`
	Right  int    `json:"right"`
	Bottom int    `json:"bottom"`
	Words  string `json:"words"`
}

// Extend makes a version with more around the picture.
func (a *App) Extend(id string, r ExtendRequest) error {
	im, conn, err := a.picture(id)
	if err != nil {
		return err
	}
	if conn.Profile.WordsOnly {
		return conn.wordsOnly()
	}
	if min(r.Left, r.Top, r.Right, r.Bottom) < 0 || max(r.Left, r.Top, r.Right, r.Bottom) > 50 {
		return errors.New("a side can grow by half of the picture at most")
	}
	w, h := im.Settings.Width, im.Settings.Height
	s := fix.Sides{Left: r.Left * w / 100, Top: r.Top * h / 100, Right: r.Right * w / 100, Bottom: r.Bottom * h / 100}
	if s == (fix.Sides{}) {
		return errors.New("choose a side to extend first")
	}
	w, h = w+s.Left+s.Right, h+s.Top+s.Bottom
	if max(w, h) > maxUpscaled {
		return fmt.Errorf("the result would be larger than %d pixels", maxUpscaled)
	}
	j := a.fixJob(im, fix.Proposal{Kind: fix.Extend, Sides: &s, AreaPrompt: trim(r.Words)})
	// Nearly from scratch, because there is only a blur to begin with.
	j.denoise, j.prio = 0.92, prioPerson
	j.Width, j.Height = w, h
	j.image.Settings.Width, j.image.Settings.Height = w, h
	j.image.Extended, j.image.Enlarged = &s, true
	if j.proposal.AreaPrompt != "" {
		j.image.Changes = append(j.image.Changes, j.proposal.AreaPrompt)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enqueue(j)
	return nil
}

// Item is one picture of a request.
type Item struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
}

type GenerateRequest struct {
	Mode     string `json:"mode"`
	Request  string `json:"request"`
	Negative string `json:"negative"`
	Shape    string `json:"shape"`
	Count    int    `json:"count"`
	Items    []Item `json:"items"`
	Seed     int64  `json:"seed"` // 0 = a new one for every picture
}

// Generate queues pictures and returns the batch ID.
func (a *App) Generate(r GenerateRequest) (string, error) {
	_, conn, err := a.online()
	if err != nil {
		return "", err
	}
	if !conn.Caps.Image {
		return "", errors.New("no image model is loaded in koboldcpp")
	}
	var items []Item
	for _, it := range r.Items {
		if trim(it.Prompt) != "" {
			items = append(items, it)
		}
	}
	if len(items) == 0 {
		return "", errors.New("write a prompt first")
	}
	if r.Mode != "variations" && r.Mode != "sequence" {
		r.Mode = "single"
		first := items[0]
		for len(items) < min(r.Count, 24) {
			items = append(items, first)
		}
	}
	if len(items) > 48 {
		return "", errors.New("that is more than 48 pictures at once")
	}
	if r.Shape == "" {
		r.Shape = "square"
	}
	if trim(r.Request) == "" {
		r.Request = items[0].Prompt
	}
	if r.Seed < 0 || r.Seed > maxSeed {
		return "", fmt.Errorf("the seed must be a whole number up to %d", maxSeed)
	}
	batch, seed := library.NewID(), r.Seed
	if seed == 0 {
		seed = newSeed()
	}
	size := models.Resolve(conn.Profile, conn.Override, conn.Caps, r.Shape)
	var js []*job
	for i, it := range items {
		if r.Mode != "sequence" { // a shared seed keeps a sequence's look steadier
			if r.Seed == 0 {
				seed = newSeed()
			} else if i > 0 {
				seed = seed%maxSeed + 1
			}
		}
		title := trim(it.Title)
		if title == "" {
			title = short(r.Request)
		}
		js = append(js, &job{
			jobView: jobView{Kind: "image", Batch: batch, Index: i, Title: title, Prompt: it.Prompt, Width: size.Width, Height: size.Height},
			prio:    prioImage, shape: r.Shape, useRef: r.Mode == "sequence" && i > 0,
			image: library.Image{Batch: batch, Index: i, Mode: r.Mode, Title: title, Request: r.Request, Prompt: trim(it.Prompt), Negative: trim(r.Negative), Seed: seed},
		})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enqueue(js...)
	return batch, nil
}

func short(s string) string {
	r := []rune(trim(s))
	if len(r) > 60 {
		return trim(string(r[:59])) + "…"
	}
	return string(r)
}

func (a *App) picture(id string) (library.Image, Conn, error) {
	im, ok := a.Lib.Get(id)
	if !ok {
		return im, Conn{}, errors.New("that picture no longer exists")
	}
	_, conn, err := a.online()
	return im, conn, err
}

// More queues further pictures like an existing one.
func (a *App) More(id string, count int) error {
	im, _, err := a.picture(id)
	if err != nil {
		return err
	}
	if im.Prompt == "" {
		return errors.New("this picture was not made from a prompt")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	batch := library.NewID()
	for i := 0; i < max(1, min(count, 12)); i++ {
		next := library.Image{Batch: batch, Index: i, Mode: "single", Title: im.Title, Request: im.Request, Prompt: im.Prompt, Negative: im.Negative, Seed: newSeed(), Settings: im.Settings, Enlarged: im.Enlarged}
		if im.Mode != "single" {
			next.Request = im.Title + ": " + im.Prompt
		}
		if im.App != "" { // further versions, because it has a place of its own
			next.App, next.Owner, next.Batch, next.Index, next.Request = im.App, im.Owner, im.Batch, im.Index, im.Request
		}
		a.enqueue(&job{jobView: jobView{Kind: "image", Batch: next.Batch, Index: next.Index, Title: im.Title, Prompt: im.Prompt, Width: im.Settings.Width, Height: im.Settings.Height}, prio: prioImage, image: next})
	}
	return nil
}

// CheckNow inspects a picture ahead of the queue.
func (a *App) CheckNow(id string) error {
	im, conn, err := a.picture(id)
	if err != nil {
		return err
	}
	if !conn.Caps.Vision {
		return conn.needs("checking needs a vision model in koboldcpp")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancelLocked(func(j *job) bool { return j.Kind == "check" && j.ImageID == id })
	a.enqueue(checkJob(im, false))
	return nil
}

// Fix applies a proposal, as edited by the person.
func (a *App) Fix(id string, p fix.Proposal) error {
	im, _, err := a.picture(id)
	if err != nil {
		return err
	}
	switch {
	case p.Empty():
		return errors.New("the fix is empty")
	case p.Kind != fix.Edit && p.Kind != fix.Area && p.Kind != fix.Reprompt && p.Kind != fix.Redraw:
		return errors.New("unknown kind of fix")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enqueue(a.fixJob(im, p))
	return nil
}

// EditRequest is a change described by the person.
type EditRequest struct {
	Words string `json:"words"`
	Mask  []byte `json:"mask"` // PNG, white = redo
	Alot  bool   `json:"aLot"` // change the area thoroughly
}

// Edit changes a picture as described, all of it or a painted area.
func (a *App) Edit(id string, r EditRequest) error {
	return a.edit(id, r, nil)
}

// edit is Edit, but place can decide where the result goes.
func (a *App) edit(id string, r EditRequest, place func(*library.Image)) error {
	im, conn, err := a.picture(id)
	if err != nil {
		return err
	}
	r.Words = trim(r.Words)
	if r.Words == "" {
		return errors.New("describe the change first")
	}
	var j *job
	switch {
	case conn.Profile.WordsOnly && (len(r.Mask) > 0 || im.Mode == imported):
		return conn.wordsOnly()
	case len(r.Mask) > 0:
		mask, err := fix.DecodeMask(r.Mask, im.Settings.Width, im.Settings.Height)
		if err != nil {
			return err
		}
		j = a.fixJob(im, fix.Proposal{Kind: fix.Area, AreaPrompt: r.Words, Box: &ai.Box{Right: 100, Bottom: 100}})
		j.mask, j.denoise = mask, 0.55
		j.image.Changes = append(j.image.Changes, r.Words)
		if r.Alot {
			j.denoise = 0.85
		}
	case conn.Profile.Edits:
		j = a.fixJob(im, fix.Proposal{Kind: fix.Edit, Instruction: r.Words})
		j.image.Changes = append(j.image.Changes, r.Words)
	case im.Mode == imported:
		j = a.fixJob(im, fix.Proposal{Kind: fix.Redraw, Prompt: im.Prompt, Negative: im.Negative})
		j.words, j.image.FixNote = r.Words, r.Words
		j.image.Changes = append(j.image.Changes, r.Words)
	default:
		j = a.fixJob(im, fix.Proposal{Kind: fix.Reprompt, Prompt: im.Prompt, Negative: im.Negative})
		j.words = strings.Join(append(slices.Clone(im.Changes), r.Words), ", ")
		j.image.FixNote = r.Words
		j.image.Request = withChanges(j.image.Request, []string{r.Words})
	}
	j.prio = prioPerson
	if place != nil {
		place(&j.image)
		j.Batch, j.Index = j.image.Batch, j.image.Index
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enqueue(j)
	return nil
}

// chat runs an interactive request ahead of everything still waiting.
func (a *App) chat(ctx context.Context, f func(context.Context, ai.Chatter, models.Profile) error) error {
	_, conn, err := a.online()
	if err != nil {
		return err
	}
	if !conn.Caps.Text {
		return conn.needs("this needs a text model in koboldcpp")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	a.mu.Lock()
	t, g := a.think(), a.gates().write
	a.mu.Unlock()
	l := lease{prio: prioPerson}
	defer l.off()
	if err := l.on(ctx, g); err != nil {
		return err
	}
	return f(ctx, t, conn.Profile)
}

func (a *App) Improve(ctx context.Context, idea string) (out ai.Prompt, err error) {
	if trim(idea) == "" {
		return out, errors.New("write an idea first")
	}
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, p models.Profile) (err error) {
		out, err = ai.Improve(ctx, t, p, idea)
		return
	})
	return
}

func (a *App) Plan(ctx context.Context, mode, idea, vary string, count int) (out ai.Plan, err error) {
	if trim(idea) == "" {
		return out, errors.New("write an idea first")
	}
	err = a.chat(ctx, func(ctx context.Context, t ai.Chatter, p models.Profile) (err error) {
		out, err = ai.MakePlan(ctx, t, p, mode, idea, vary, max(2, min(count, 24)))
		return
	})
	return
}
