package kobold

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/fakekobold"
)

func TestPlain(t *testing.T) {
	for in, want := range map[string]string{
		"a  dog — it’s 中,\nred":         "a  dog — it’s 中,\nred", // nothing to do
		"Café, cafe\u0301, JALAPEÑO":    "Cafe, cafe, JALAPENO",
		"45° light, 1½ m², Straße, 🎨 x": "45 degrees light, 1 1/2 m2, Strasse, x",
		"é <lora:été:0.8>":              "e <lora:été:0.8>",
		"a sign \"CAFÉ\", «OUI»\u00a0!": `a sign "CAFE", "OUI" !`,
	} {
		if got, lost := plain(in); got != want || lost != "" {
			t.Errorf("%q: got %q, lost %q", in, got, lost)
		}
	}
	if got, lost := plain("dog жук"); got != "dog" || lost != "жук" {
		t.Errorf("got %q, lost %q", got, lost)
	}
}

func TestAccentsAreRetried(t *testing.T) {
	fake := fakekobold.New(fakekobold.Options{FailAccents: true})
	ts := httptest.NewServer(fake)
	defer ts.Close()
	gen := func(prompt, negative string) error {
		_, err := New(ts.URL, "").Generate(context.Background(), backend.ImageRequest{Prompt: prompt, Negative: negative, Width: 64, Height: 64, Steps: 1, CFG: 7}, nil)
		return err
	}
	for _, p := range [][2]string{{"a café", ""}, {"a dog", "café"}} {
		if err := gen(p[0], p[1]); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	if err := gen("жук", ""); err == nil || !strings.Contains(err.Error(), "жук") {
		t.Errorf("unreadable letters should be named: %v", err)
	}
	if imgs, _ := fake.Requests(); len(imgs) != 5 {
		t.Errorf("%d requests, want 5", len(imgs))
	}
	fake.SetOptions(func(o *fakekobold.Options) { o.FailAccents = false })
	if err := gen("a café", ""); err != nil {
		t.Error(err)
	}
	if imgs, _ := fake.Requests(); len(imgs) != 6 || imgs[5]["prompt"] != "a café" {
		t.Error("a model that can read accents should get them")
	}
}
