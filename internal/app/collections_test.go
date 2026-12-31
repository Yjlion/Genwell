package app

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/fakekobold"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
)

func TestCollections(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	r.generate(GenerateRequest{Mode: "single", Request: "a fox", Count: 1, Items: []Item{{Prompt: "a red fox"}}})
	r.wait("the picture", r.idle)
	im := r.Lib.List()[0]
	id, err := r.NameCollection("", " Foxes ")
	r.must(err)
	if _, err := r.NameCollection("", "foxes"); err == nil {
		t.Error("two with the same name")
	}
	r.must(r.Collect(id, []string{im.ID, "gone"}, true))
	r.must(r.Collect(id, []string{im.ID}, true)) // once is enough
	// A new version is in it too.
	r.must(r.Extend(im.ID, ExtendRequest{Right: 25}))
	r.wait("the extended picture", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	for _, im := range r.Lib.List() {
		if !slices.Equal(im.Collections, []string{id}) {
			t.Errorf("%+v", im.Collections)
		}
	}
	var file bytes.Buffer
	r.must(r.Backup(&file))

	o := r.again()
	if len(o.collections) != 1 || o.collections[0].Name != "Foxes" {
		t.Errorf("%+v", o.collections)
	}
	_, err = o.NameCollection(id, "Red foxes")
	r.must(err)
	r.must(o.DeleteCollection(id))
	if got := o.Lib.List(); len(got) != 2 || len(got[0].Collections)+len(got[1].Collections) != 0 {
		t.Error("the pictures should stay, without it")
	}
	if o.Collect(id, []string{im.ID}, true) == nil || o.DeleteCollection(id) == nil {
		t.Error("it is gone")
	}

	n := start(t, fakekobold.Options{}, nil)
	_, err = n.RestoreBackup(&file)
	r.must(err)
	if len(n.collections) != 1 || n.collections[0].ID != id {
		t.Errorf("%+v", n.collections)
	}
}

func TestExtendPicture(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, func(a *App) { a.prefs.AutoCheck = false }).connect()
	r.generate(GenerateRequest{Mode: "single", Request: "a fox", Shape: "square", Count: 1, Items: []Item{{Prompt: "a red fox"}}})
	r.wait("the picture", r.idle)
	im := r.Lib.List()[0]
	w, h := im.Settings.Width, im.Settings.Height
	for _, bad := range []ExtendRequest{{}, {Left: -1, Right: 5}, {Top: 51}} {
		if r.Extend(im.ID, bad) == nil {
			t.Error("accepted", bad)
		}
	}
	r.must(r.Extend(im.ID, ExtendRequest{Left: 50, Bottom: 10, Words: "a snowy forest."}))
	r.wait("the extended picture", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	i := slices.IndexFunc(r.Lib.List(), func(x library.Image) bool { return x.Parent == im.ID })
	got := r.Lib.List()[i]
	want := fix.Sides{Left: w / 2, Bottom: h / 10}
	if got.Settings.Width != w+want.Left || got.Settings.Height != h+want.Bottom || got.Extended == nil || *got.Extended != want || got.FixKind != fix.Extend {
		t.Fatalf("%+v", got)
	}
	b, err := r.Lib.Bytes(got.ID)
	r.must(err)
	if pic, err := fix.Decode(b); err != nil || pic.Rect.Dx() != got.Settings.Width || pic.Rect.Dy() != got.Settings.Height {
		t.Error("the file has another size", err)
	}
	images, _ := r.fake.Requests()
	last := images[len(images)-1]
	if p := last["prompt"].(string); !strings.HasPrefix(p, "a snowy forest, a red fox") || last["mask"] == nil {
		t.Errorf("%q", p)
	}
	// A version made from it did not grow again.
	r.must(r.Fix(got.ID, fix.Proposal{Kind: fix.Reprompt, Prompt: "a fox"}))
	r.wait("the next", func() bool { return r.idle() && len(r.Lib.List()) == 3 })
	for _, x := range r.Lib.List() {
		if x.Parent == got.ID && x.Extended != nil {
			t.Error("it says it was extended")
		}
	}
}

func TestExtendOwnPictureAndService(t *testing.T) {
	t.Parallel()
	r, fake := startCloud(t, fakekobold.Options{}, nil)
	r.must(r.ConnectCloud(t.Context(), with("openai")))
	_, err := r.Generate(GenerateRequest{Mode: "single", Request: "a fox", Count: 1, Items: []Item{{Prompt: "a red fox"}}})
	r.must(err)
	r.wait("the picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	r.must(r.Extend(r.Lib.List()[0].ID, ExtendRequest{Top: 20}))
	r.wait("the extended picture", func() bool { return r.idle() && len(r.Lib.List()) == 2 })
	_ = fake
	if im := r.Lib.List()[0]; im.Extended == nil {
		if im = r.Lib.List()[1]; im.Extended == nil {
			t.Error("it was not extended")
		}
	}
}

func TestEpisodes(t *testing.T) {
	t.Parallel()
	small := make([][]byte, 201)
	if e := episodes(small); e[99] != 0 || e[100] != 1 || e[200] != 2 {
		t.Error(e)
	}
	big := [][]byte{make([]byte, 12_000_000), make([]byte, 9_000_000), make([]byte, 1)}
	if e := episodes(big); !slices.Equal(e, []int{0, 1, 1}) {
		t.Error(e)
	}
}
