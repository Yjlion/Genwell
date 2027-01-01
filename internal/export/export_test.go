package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/jpeg"
	"regexp"
	"strconv"
	"testing"
)

func page(t *testing.T, w, h int) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPDF(t *testing.T) {
	pages := [][]byte{page(t, 200, 300), page(t, 200, 100)}
	b, err := PDF("Mira (é) \\ 海", pages, 210, false)
	if err != nil {
		t.Fatal(err)
	}
	// Every entry of the table must point at its object.
	at := regexp.MustCompile(`startxref\n(\d+)\n%%EOF\n$`).FindSubmatch(b)
	if at == nil {
		t.Fatal("no end")
	}
	n, _ := strconv.Atoi(string(at[1]))
	if !bytes.HasPrefix(b[n:], []byte("xref\n0 10\n")) {
		t.Fatalf("table: %.20q", b[n:])
	}
	for i, m := range regexp.MustCompile(`(\d{10}) 00000 n `).FindAllSubmatch(b[n:], -1) {
		o, _ := strconv.Atoi(string(m[1]))
		if !bytes.HasPrefix(b[o:], []byte(fmt.Sprintf("%d 0 obj\n", i+1))) {
			t.Errorf("object %d: %.20q", i+1, b[o:])
		}
	}
	for _, s := range []string{"/Count 2 /Kids [4 0 R 7 0 R]", "/MediaBox [0 0 595.28 892.91]", "/MediaBox [0 0 595.28 297.64]"} {
		if !bytes.Contains(b, []byte(s)) {
			t.Error("no", s)
		}
	}
	if !bytes.Contains(b, pages[1]) {
		t.Error("a page is missing")
	}
	if _, err := PDF("x", [][]byte{[]byte("no")}, 210, false); err == nil {
		t.Error("accepted something that is not a JPEG")
	}
}

func TestCBZ(t *testing.T) {
	pages := [][]byte{page(t, 8, 8), page(t, 16, 8)}
	b, err := CBZ("x", pages, false)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) != 2 || z.File[1].Name != "002.jpg" || z.File[1].UncompressedSize64 != uint64(len(pages[1])) {
		t.Error(err, z)
	}
}

func TestRightToLeft(t *testing.T) {
	pages := [][]byte{page(t, 8, 8)}
	b, err := PDF("x", pages, 210, true)
	if err != nil || !bytes.Contains(b, []byte("/Direction /R2L")) {
		t.Error("the PDF does not say so", err)
	}
	b, err = CBZ("Salt & Iron", pages, true)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) != 2 {
		t.Fatal(err)
	}
	f, err := z.Open("ComicInfo.xml")
	if err != nil {
		t.Fatal(err)
	}
	var info struct{ Title, Manga string }
	if err := xml.NewDecoder(f).Decode(&info); err != nil || info.Title != "Salt & Iron" || info.Manga != "YesAndRightToLeft" {
		t.Error(info, err)
	}
}
