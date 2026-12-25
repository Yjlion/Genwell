package library

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/yjlion/genwell/internal/fix"
)

func open(t *testing.T) *Library {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "images"))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func add(t *testing.T, l *Library) Image {
	t.Helper()
	png, _ := fix.PNG(image.NewNRGBA(image.Rect(0, 0, 900, 600)))
	im, err := l.Add(Image{Title: "a fox"}, png)
	if err != nil {
		t.Fatal(err)
	}
	return im
}

func TestThumb(t *testing.T) {
	l := open(t)
	im := add(t, l)
	b, err := l.Thumb(im.ID)
	if err != nil {
		t.Fatal(err)
	}
	if img, err := fix.Decode(b); err != nil || img.Rect.Dx() != 640 {
		t.Fatalf("%v %v", img.Rect, err)
	}
	// The second time it comes from the kept file.
	if err := os.WriteFile(l.thumbPath(im.ID), []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := l.Thumb(im.ID); string(b) != "kept" {
		t.Error("the thumbnail was made again")
	}
	if err := l.Delete(im.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.thumbPath(im.ID)); !os.IsNotExist(err) {
		t.Error("the thumbnail outlived its picture")
	}
	if _, err := l.Thumb("../images/x"); err == nil {
		t.Error("unknown pictures have no thumbnail")
	}
}

func TestThumbWithoutCache(t *testing.T) {
	l := open(t)
	im := add(t, l)
	if err := os.WriteFile(l.thumbs, nil, 0o644); err != nil { // a file where the folder should be
		t.Fatal(err)
	}
	if b, err := l.Thumb(im.ID); err != nil || len(b) == 0 {
		t.Error(err)
	}
}
