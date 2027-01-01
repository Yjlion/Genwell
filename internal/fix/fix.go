// Package fix decides how to repair a picture and does the image surgery.
package fix

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // AI Horde sends WebP

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/models"
)

// Kinds of fix.
const (
	Edit     = "edit"     // tell an editing model what to change
	Area     = "area"     // redo one part of the picture
	Reprompt = "reprompt" // better prompt, same seed
	Redraw   = "redraw"   // go over the whole picture, for ones not made from a prompt
)

// Proposal is a fix, ready to be shown and applied.
type Proposal struct {
	Kind        string  `json:"kind"`
	Why         string  `json:"why"`
	Instruction string  `json:"instruction,omitempty"` // edit
	Box         *ai.Box `json:"box,omitempty"`         // area
	AreaPrompt  string  `json:"areaPrompt,omitempty"`
	Prompt      string  `json:"prompt,omitempty"` // reprompt
	Negative    string  `json:"negative,omitempty"`
	Change      string  `json:"change,omitempty"` // what the rewrite changed
	NewSeed     bool    `json:"newSeed,omitempty"`
	Sides       *Sides  `json:"sides,omitempty"` // extend
}

// Extend adds room around a picture. It is never proposed by a check.
const Extend = "extend"

// Sides is how much is added, in pixels.
type Sides struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
}

// Upscale only makes a picture larger. It is never proposed by a check.
const Upscale = "upscale"

// Empty reports whether there is nothing to do yet.
func (p Proposal) Empty() bool {
	switch p.Kind {
	case Edit:
		return strings.TrimSpace(p.Instruction) == ""
	case Area:
		return p.Box == nil || !p.Box.Valid() || strings.TrimSpace(p.AreaPrompt) == ""
	case Reprompt, Redraw:
		return strings.TrimSpace(p.Prompt) == ""
	}
	return false
}

const maxLocal = 0.3 // larger areas are better served by a new picture

// Choose picks the kind of fix. For Reprompt the caller still has to fill in
// the new prompt.
func Choose(issues []ai.Issue, p models.Profile) Proposal {
	var edits, areas []string
	union := ai.Box{Left: 100, Top: 100}
	local := true
	for _, is := range issues {
		edits = append(edits, sentence(first(is.EditText, "Fix this: "+is.Problem)))
		areas = append(areas, strings.TrimRight(first(is.Redo, is.EditText, is.Problem), ". "))
		// A missing subject or bad framing cannot be patched in one corner.
		local = local && is.Local && is.Kind != "missing" && is.Kind != "composition"
		union.Left, union.Top = min(union.Left, is.Box.Left), min(union.Top, is.Box.Top)
		union.Right, union.Bottom = max(union.Right, is.Box.Right), max(union.Bottom, is.Box.Bottom)
	}
	if p.Edits {
		return Proposal{Kind: Edit, Instruction: strings.Join(edits, " ") + " Keep everything else exactly the same.",
			Why: p.Name + " can edit pictures, so only the problem changes."}
	}
	if !p.WordsOnly && local && len(issues) > 0 && union.Valid() && union.Share() <= maxLocal {
		return Proposal{Kind: Area, Box: &union, AreaPrompt: strings.Join(areas, ", "),
			Why: "The problem is in one spot, so only that area is redrawn."}
	}
	why := "Tries again with a clearer prompt and the same seed, so the picture stays similar."
	if models.UsesNegative(p.CFG) {
		why = "Tries again with a clearer prompt and negative prompt, and the same seed, so the picture stays similar."
	}
	return Proposal{Kind: Reprompt, Why: why}
}

func first(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func sentence(s string) string {
	if strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// Decode reads PNG, JPEG or WebP.
func Decode(b []byte) (*image.NRGBA, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("the picture could not be read")
	}
	out := image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out, nil
}

// PNG encodes an image.
func PNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img)
	return b.Bytes(), err
}

// ToPNG converts any supported format to PNG, leaving PNGs untouched.
func ToPNG(b []byte) ([]byte, error) {
	if bytes.HasPrefix(b, []byte("\x89PNG")) {
		return b, nil
	}
	img, err := Decode(b)
	if err != nil {
		return nil, err
	}
	return PNG(img)
}

// Small makes a JPEG no larger than side pixels, for the vision model and thumbnails.
func Small(b []byte, side int) ([]byte, error) {
	img, err := Decode(b)
	if err != nil {
		return nil, err
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if m := max(w, h); m > side {
		img = resize(img, img.Rect, max(1, w*side/m), max(1, h*side/m))
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 90})
	return out.Bytes(), err
}

// Limit shrinks a picture whose longest side is over side pixels.
func Limit(b []byte, side int) ([]byte, error) {
	conf, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("the picture could not be read")
	}
	m := max(conf.Width, conf.Height)
	if m <= side {
		return b, nil
	}
	return Fit(b, max(1, conf.Width*side/m), max(1, conf.Height*side/m))
}

// Fit resizes a picture to exactly w x h.
func Fit(b []byte, w, h int) ([]byte, error) {
	img, err := Decode(b)
	if err != nil {
		return nil, err
	}
	return PNG(resize(img, img.Rect, w, h))
}

func resize(src image.Image, from image.Rectangle, w, h int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Rect, src, from, draw.Src, nil)
	return dst
}

// Patch is a prepared area redo: a zoomed-in crop to regenerate, and what is
// needed to blend the result back.
type Patch struct {
	Init, Mask    []byte // PNGs at Width x Height
	Width, Height int
	base          *image.NRGBA
	crop          image.Rectangle
	alpha         *image.Gray // soft mask, crop-sized
}

// MaskFromBox paints a box as a full-picture mask.
func MaskFromBox(b ai.Box, w, h int) *image.Gray {
	m := image.NewGray(image.Rect(0, 0, w, h))
	r := image.Rect(b.Left*w/100, b.Top*h/100, b.Right*w/100, b.Bottom*h/100)
	draw.Draw(m, r, image.White, image.Point{}, draw.Src)
	return m
}

// DecodeMask reads a painted mask (white = redo) and fits it to the picture.
func DecodeMask(b []byte, w, h int) (*image.Gray, error) {
	img, err := Decode(b)
	if err != nil {
		return nil, err
	}
	m := image.NewGray(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(m, m.Rect, img, img.Rect, draw.Src, nil)
	return m, nil
}

// Widen puts a picture on a larger canvas, and marks what is new. The new part
// is a blur of what is nearest, so that colours and light go on.
func Widen(picture []byte, s Sides) ([]byte, *image.Gray, error) {
	old, err := Decode(picture)
	if err != nil {
		return nil, nil, err
	}
	const coarse = 16
	w, h := old.Rect.Dx(), old.Rect.Dy()
	W, H := s.Left+w+s.Right, s.Top+h+s.Bottom
	tiny := resize(old, old.Rect, max(1, w/coarse), max(1, h/coarse))
	spread := image.NewNRGBA(image.Rect(0, 0, max(1, W/coarse), max(1, H/coarse)))
	for y := range spread.Rect.Dy() {
		for x := range spread.Rect.Dx() {
			fx := min(max((x*coarse-s.Left)*tiny.Rect.Dx()/w, 0), tiny.Rect.Dx()-1)
			fy := min(max((y*coarse-s.Top)*tiny.Rect.Dy()/h, 0), tiny.Rect.Dy()-1)
			spread.SetNRGBA(x, y, tiny.NRGBAAt(fx, fy))
		}
	}
	out := resize(spread, spread.Rect, W, H)
	at := image.Rect(s.Left, s.Top, s.Left+w, s.Top+h)
	draw.Draw(out, at, old, image.Point{}, draw.Src)

	// A little of the picture is redrawn too, so that no seam shows. Not at
	// sides that stay as they are.
	mask := image.NewGray(out.Rect)
	draw.Draw(mask, mask.Rect, image.White, image.Point{}, draw.Src)
	seam := max(4, min(w, h)/64)
	keep := at
	if s.Left > 0 {
		keep.Min.X += seam
	}
	if s.Top > 0 {
		keep.Min.Y += seam
	}
	if s.Right > 0 {
		keep.Max.X -= seam
	}
	if s.Bottom > 0 {
		keep.Max.Y -= seam
	}
	draw.Draw(mask, keep, image.Black, image.Point{}, draw.Src)
	b, err := PNG(out)
	return b, mask, err
}

// Prepare crops around the masked area and enlarges it to the size the model
// draws best, which is what makes small hands and faces fixable.
func Prepare(picture []byte, mask *image.Gray, model models.Profile, side int) (*Patch, error) {
	return prepare(picture, mask, model, side, 16)
}

// PrepareSides is Prepare for what Widen returns. The new part is large, so a
// seam in proportion to it would take away too much of the picture.
func PrepareSides(picture []byte, mask *image.Gray, model models.Profile, side int) (*Patch, error) {
	return prepare(picture, mask, model, side, 64)
}

// prepare blends over the longest side of the area divided by soft.
func prepare(picture []byte, mask *image.Gray, model models.Profile, side, soft int) (*Patch, error) {
	base, err := Decode(picture)
	if err != nil {
		return nil, err
	}
	full := base.Rect
	area := image.Rectangle{Min: full.Max}
	found := false
	for y := 0; y < mask.Rect.Dy(); y++ {
		for x := 0; x < mask.Rect.Dx(); x++ {
			if mask.Pix[y*mask.Stride+x] > 127 {
				found = true
				area.Min.X, area.Min.Y = min(area.Min.X, x), min(area.Min.Y, y)
				area.Max.X, area.Max.Y = max(area.Max.X, x+1), max(area.Max.Y, y+1)
			}
		}
	}
	if !found {
		return nil, errors.New("mark the area to redo first")
	}
	// Surroundings give the model context to match light and style.
	long := max(area.Dx(), area.Dy())
	pad := max(long/2, max(full.Dx(), full.Dy())/12)
	crop := area.Inset(-pad)
	crop = grow(crop, full)

	w, h := model.FitArea(float64(crop.Dx())/float64(crop.Dy()), side)
	feather := max(4, long/soft)

	alpha := image.NewGray(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	draw.Draw(alpha, alpha.Rect, mask, crop.Min, draw.Src)
	dilate(alpha, feather)
	hard := image.NewGray(image.Rect(0, 0, w, h))
	// The model may redraw a little more than is blended in, so edges match.
	wide := image.NewGray(alpha.Rect)
	copy(wide.Pix, alpha.Pix)
	dilate(wide, feather)
	draw.NearestNeighbor.Scale(hard, hard.Rect, wide, wide.Rect, draw.Src, nil)
	blur(alpha, feather)

	p := &Patch{Width: w, Height: h, base: base, crop: crop, alpha: alpha}
	if p.Init, err = PNG(resize(base, crop, w, h)); err != nil {
		return nil, err
	}
	p.Mask, err = PNG(hard)
	return p, err
}

// grow keeps the crop inside the picture and not too long and thin.
func grow(r, full image.Rectangle) image.Rectangle {
	r = r.Intersect(full)
	want := func(a, b int) int { return max(a, b*2/3) }
	w, h := min(want(r.Dx(), r.Dy()), full.Dx()), min(want(r.Dy(), r.Dx()), full.Dy())
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	x := max(0, min(cx-w/2, full.Dx()-w))
	y := max(0, min(cy-h/2, full.Dy()-h))
	return image.Rect(x, y, x+w, y+h)
}

// Blend puts the redrawn crop back. Pixels outside the area are untouched.
func (p *Patch) Blend(result []byte) ([]byte, error) {
	img, err := Decode(result)
	if err != nil {
		return nil, err
	}
	patch := resize(img, img.Rect, p.crop.Dx(), p.crop.Dy())
	out := image.NewNRGBA(p.base.Rect)
	copy(out.Pix, p.base.Pix)
	for y := 0; y < p.crop.Dy(); y++ {
		for x := 0; x < p.crop.Dx(); x++ {
			a := uint32(p.alpha.GrayAt(x, y).Y)
			if a == 0 {
				continue
			}
			o := out.NRGBAAt(p.crop.Min.X+x, p.crop.Min.Y+y)
			n := patch.NRGBAAt(x, y)
			mix := func(o, n uint8) uint8 { return uint8((uint32(o)*(255-a) + uint32(n)*a + 127) / 255) }
			out.SetNRGBA(p.crop.Min.X+x, p.crop.Min.Y+y, color.NRGBA{mix(o.R, n.R), mix(o.G, n.G), mix(o.B, n.B), 255})
		}
	}
	return PNG(out)
}

// pass applies f over a sliding window along rows, then columns.
func pass(g *image.Gray, f func(line []uint8, out []uint8)) {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	out := make([]uint8, max(w, h))
	for y := 0; y < h; y++ {
		row := g.Pix[y*g.Stride : y*g.Stride+w]
		f(row, out[:w])
		copy(row, out[:w])
	}
	col := make([]uint8, h)
	for x := 0; x < w; x++ {
		for y := range col {
			col[y] = g.Pix[y*g.Stride+x]
		}
		f(col, out[:h])
		for y := range col {
			g.Pix[y*g.Stride+x] = out[y]
		}
	}
}

func dilate(g *image.Gray, r int) {
	pass(g, func(line, out []uint8) {
		last := math.MinInt / 2
		for i := range out {
			out[i] = 0
			if line[i] > 127 {
				last = i
			}
			if i-last <= r {
				out[i] = 255
			}
		}
		last = math.MaxInt / 2
		for i := len(line) - 1; i >= 0; i-- {
			if line[i] > 127 {
				last = i
			}
			if last-i <= r {
				out[i] = 255
			}
		}
	})
}

func blur(g *image.Gray, r int) {
	pass(g, func(line, out []uint8) {
		sum, n := 0, 2*r+1
		at := func(i int) int { return int(line[max(0, min(i, len(line)-1))]) }
		for i := -r; i <= r; i++ {
			sum += at(i)
		}
		for i := range out {
			out[i] = uint8(sum / n)
			sum += at(i+r+1) - at(i-r)
		}
	})
}
