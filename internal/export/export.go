// Package export writes finished comic pages as one file.
package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image/color"
	"image/jpeg"
	"strings"
	"unicode/utf16"
)

// CBZ is a comic book archive: numbered JPEG pages in a zip file. rtl says that
// it is read from right to left, like manga.
func CBZ(title string, pages [][]byte, rtl bool) ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for i, p := range pages {
		// Pictures do not get smaller by compressing them again.
		w, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%03d.jpg", i+1), Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(p); err != nil {
			return nil, err
		}
	}
	if rtl { // comic book readers look for this file
		w, err := z.Create("ComicInfo.xml")
		if err != nil {
			return nil, err
		}
		var name bytes.Buffer
		if err := xml.EscapeText(&name, []byte(title)); err != nil {
			return nil, err
		}
		fmt.Fprintf(w, "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<ComicInfo><Title>%s</Title><PageCount>%d</PageCount><Manga>YesAndRightToLeft</Manga></ComicInfo>\n", name.Bytes(), len(pages))
	}
	err := z.Close()
	return out.Bytes(), err
}

// PDF puts one JPEG on each page. width is that of the paper in millimetres;
// the height follows from the picture. rtl is as in CBZ.
func PDF(title string, pages [][]byte, width float64, rtl bool) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New("there are no pages")
	}
	var out bytes.Buffer
	var at []int
	object := func(body string, stream []byte) {
		at = append(at, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s", len(at), body)
		if stream != nil {
			out.WriteString("\nstream\n")
			out.Write(stream)
			out.WriteString("\nendstream")
		}
		out.WriteString("\nendobj\n")
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	var kids []string
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 4+3*i))
	}
	order := ""
	if rtl {
		order = " /ViewerPreferences << /Direction /R2L >>"
	}
	object("<< /Type /Catalog /Pages 2 0 R"+order+" >>", nil)
	object(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), strings.Join(kids, " ")), nil)
	object("<< /Title "+text(title)+" /Producer (Genwell) >>", nil)
	for i, p := range pages {
		conf, err := jpeg.DecodeConfig(bytes.NewReader(p))
		if err != nil || conf.Width == 0 {
			return nil, fmt.Errorf("page %d could not be read", i+1)
		}
		w := width / 25.4 * 72
		h := w * float64(conf.Height) / float64(conf.Width)
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /P %d 0 R >> >> /Contents %d 0 R >>", w, h, 6+3*i, 5+3*i), nil)
		draw := fmt.Sprintf("q %.2f 0 0 %.2f 0 0 cm /P Do Q", w, h)
		object(fmt.Sprintf("<< /Length %d >>", len(draw)), []byte(draw))
		space := "RGB"
		if conf.ColorModel == color.GrayModel {
			space = "Gray"
		}
		object(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /Device%s /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>", conf.Width, conf.Height, space, len(p)), p)
	}
	table := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, a := range at {
		fmt.Fprintf(&out, "%010d 00000 n \n", a)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, table)
	return out.Bytes(), nil
}

// text is a PDF string in UTF-16, so that every script works.
func text(s string) string {
	out := "<FEFF"
	for _, u := range utf16.Encode([]rune(s)) {
		out += fmt.Sprintf("%04X", u)
	}
	return out + ">"
}
