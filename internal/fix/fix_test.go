package fix

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/models"
)

func solid(w, h int, c color.Color) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	b, _ := PNG(m)
	return b
}

func TestChoose(t *testing.T) {
	hand := ai.Issue{Problem: "six fingers", Kind: "anatomy", Local: true, Box: ai.Box{Left: 10, Top: 60, Right: 25, Bottom: 80}, EditText: "Give the hand five fingers", Redo: "a hand with five fingers"}
	hat := ai.Issue{Problem: "no hat", Kind: "missing", Local: true, Box: ai.Box{Left: 40, Top: 5, Right: 60, Bottom: 20}}
	far := hand
	far.Box = ai.Box{Left: 80, Top: 5, Right: 95, Bottom: 20}
	for _, c := range []struct {
		name   string
		issues []ai.Issue
		family string
		want   string
	}{
		{"editing model", []ai.Issue{hand}, "kontext", Edit},
		{"small flaw", []ai.Issue{hand}, "sdxl", Area},
		{"missing thing", []ai.Issue{hat}, "sdxl", Reprompt},
		{"flaws far apart", []ai.Issue{hand, far}, "sdxl", Reprompt},
		{"no issues", nil, "flux-dev", Reprompt},
	} {
		if got := Choose(c.issues, models.Get(c.family, false, 0)); got.Kind != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestPatchChangesOnlyTheArea(t *testing.T) {
	for _, size := range [][2]int{{1024, 1024}, {832, 1216}, {512, 768}} {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			for _, box := range []ai.Box{{Left: 40, Top: 40, Right: 55, Bottom: 50}, {Left: 0, Top: 0, Right: 6, Bottom: 6}, {Left: 90, Top: 10, Right: 100, Bottom: 100}} {
				w, h := size[0], size[1]
				p, err := Prepare(solid(w, h, color.NRGBA{200, 0, 0, 255}), MaskFromBox(box, w, h), models.Get("sdxl", false, 0), 1024)
				if err != nil {
					t.Fatal(err)
				}
				if p.Width%64 != 0 || p.Height%64 != 0 || !p.crop.In(image.Rect(0, 0, w, h)) {
					t.Fatalf("bad patch %dx%d crop %v", p.Width, p.Height, p.crop)
				}
				init, _ := Decode(p.Init)
				mask, _ := Decode(p.Mask)
				if init.Rect.Dx() != p.Width || mask.Rect != init.Rect {
					t.Fatal("init, mask and size must agree")
				}
				res, err := p.Blend(solid(p.Width, p.Height, color.NRGBA{0, 0, 200, 255}))
				if err != nil {
					t.Fatal(err)
				}
				out, _ := Decode(res)
				cx, cy := (box.Left+box.Right)*w/200, (box.Top+box.Bottom)*h/200
				if c := out.NRGBAAt(cx, cy); c.B < 190 {
					t.Errorf("%v %v: centre not replaced: %v", size, box, c)
				}
				for _, pt := range []image.Point{{0, h - 1}, {w / 4, h * 3 / 4}} {
					if c := out.NRGBAAt(pt.X, pt.Y); c != (color.NRGBA{200, 0, 0, 255}) {
						t.Errorf("%v %v: pixel %v changed to %v", size, box, pt, c)
					}
				}
			}
		})
	}
	if _, err := Prepare(solid(64, 64, color.White), image.NewGray(image.Rect(0, 0, 64, 64)), models.Get("sd15", false, 0), 512); err == nil {
		t.Error("an empty mask should be refused")
	}
}

func TestSmall(t *testing.T) {
	b, err := Small(solid(1216, 832, color.White), 608)
	if err != nil {
		t.Fatal(err)
	}
	c, f, _ := image.DecodeConfig(bytes.NewReader(b))
	if f != "jpeg" || c.Width != 608 || c.Height != 416 {
		t.Errorf("%s %dx%d", f, c.Width, c.Height)
	}
}

func TestExtend(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 600, 400)) // every pixel is different from its neighbours
	for i := range src.Pix {
		src.Pix[i] = uint8(i*7 + i/2400*13)
		if i%4 == 3 {
			src.Pix[i] = 255
		}
	}
	b, err := PNG(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []Sides{{Left: 150}, {Right: 300, Top: 40}, {Left: 60, Top: 60, Right: 60, Bottom: 60}, {Bottom: 4}} {
		wide, mask, err := Widen(b, s)
		if err != nil {
			t.Fatal(err)
		}
		p, err := PrepareSides(wide, mask, models.Get("sdxl", false, 0), 1024)
		if err != nil {
			t.Fatal(err)
		}
		res, err := p.Blend(solid(p.Width, p.Height, color.NRGBA{0, 0, 200, 255}))
		if err != nil {
			t.Fatal(err)
		}
		out, _ := Decode(res)
		if out.Rect.Dx() != 600+s.Left+s.Right || out.Rect.Dy() != 400+s.Top+s.Bottom {
			t.Fatalf("%v: %v", s, out.Rect)
		}
		// Everything new is drawn, and the picture stays as it was except
		// near a side that grew.
		const near = 60
		for y := range out.Rect.Dy() {
			for x := range out.Rect.Dx() {
				ox, oy := x-s.Left, y-s.Top
				c := out.NRGBAAt(x, y)
				if ox < 0 || oy < 0 || ox >= 600 || oy >= 400 {
					if c != (color.NRGBA{0, 0, 200, 255}) {
						t.Fatalf("%v: %d,%d is still blurred: %v", s, x, y, c)
					}
					continue
				}
				if (s.Left > 0 && ox < near) || (s.Top > 0 && oy < near) || (s.Right > 0 && ox >= 600-near) || (s.Bottom > 0 && oy >= 400-near) {
					continue
				}
				if c != src.NRGBAAt(ox, oy) {
					t.Fatalf("%v: %d,%d changed", s, ox, oy)
				}
			}
		}
	}
}
