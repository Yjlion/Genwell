package app

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	utf "golang.org/x/text/encoding/unicode"

	"github.com/yjlion/genwell/internal/library"
)

// Attachment is something the person added to a message.
type Attachment struct {
	ID   string `json:"id"` // of the picture in the library, or of the file
	Name string `json:"name"`
	Kind string `json:"kind"` // picture, sound or file
	Size int    `json:"size"`
	// Said is what a sound says, once it was written down.
	Said  string `json:"said,omitempty"`
	Heard bool   `json:"heard,omitempty"` // it was, even if nothing is said
}

// Upload is an attachment on its way in. The window sends pictures as PNG and
// sounds as WAV, whatever the file was.
type Upload struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Data []byte `json:"data"`
	Text string `json:"text"` // what a PDF says, which the window can read
}

const (
	maxFiles    = 10
	maxFile     = 20 << 20
	maxAll      = 45 << 20
	maxUnpacked = 60 << 20
)

func (a *App) filesDir(chat string) string { return filepath.Join(a.DataDir, "files", chat) }

// attach stores uploads for a message that does not exist yet.
func (a *App) attach(chat, message string, ups []Upload) (list []Attachment, err error) {
	if len(ups) > maxFiles {
		return nil, fmt.Errorf("a message can have at most %d files", maxFiles)
	}
	all := 0
	for _, u := range ups {
		all += len(u.Data)
		if len(u.Data) > maxFile || all > maxAll {
			return nil, errors.New("these files are too large. One can have 20 MB, and all together 45 MB")
		}
	}
	defer func() {
		if err != nil {
			_ = a.discard(inAssistant, chat, Message{ID: message, Files: list})
			list = nil
		}
	}()
	for i, u := range ups {
		f := Attachment{ID: library.NewID(), Name: fileName(u.Name), Kind: u.Kind, Size: len(u.Data)}
		switch u.Kind {
		case "picture":
			im, err := a.bring(library.Image{App: inAssistant, Owner: chat, Batch: message, Index: i, Title: f.Name}, u.Data)
			if err != nil {
				return list, fmt.Errorf("%s: %w", f.Name, err)
			}
			f.ID = im.ID
		case "sound":
			if !isWAV(u.Data) {
				return list, fmt.Errorf("%s could not be read", f.Name)
			}
			if err := a.writeFile(chat, f.ID, u.Data); err != nil {
				return list, err
			}
		case "file":
			text, err := textOf(u)
			if err != nil {
				return list, fmt.Errorf("%s %w", f.Name, err)
			}
			list = append(list, f) // so that half of it is removed, too
			if err := a.writeFile(chat, f.ID, u.Data); err != nil {
				return list, err
			}
			if err := a.writeFile(chat, f.ID+".txt", []byte(text)); err != nil {
				return list, err
			}
			continue
		default:
			return list, errors.New("unknown kind of file")
		}
		list = append(list, f)
	}
	return list, nil
}

func (a *App) writeFile(chat, name string, data []byte) error {
	dir := a.filesDir(chat)
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		err = library.WriteFile(filepath.Join(dir, name), data, 0o600)
	}
	if err != nil {
		return fmt.Errorf("the file could not be saved: %w", err)
	}
	return nil
}

// discard removes everything that belongs to messages which are gone.
func (a *App) discard(app, chat string, gone ...Message) (err error) {
	for _, m := range gone {
		pictures := m.Picture
		for _, f := range m.Files {
			if f.Kind == "picture" {
				pictures = true
				continue
			}
			for _, name := range []string{f.ID, f.ID + ".txt"} {
				if e := os.Remove(filepath.Join(a.filesDir(chat), name)); e != nil && !errors.Is(e, os.ErrNotExist) {
					err = e
				}
			}
		}
		if pictures {
			if e := a.deleteOwned(app, chat, m.ID); e != nil {
				err = e
			}
		}
	}
	return
}

// File returns an attachment that is not a picture.
func (a *App) File(chat, id string) (data []byte, name string, err error) {
	c, err := a.Chat(chat)
	if err != nil {
		return nil, "", err
	}
	for _, m := range c.Messages {
		for _, f := range m.Files { // which also keeps made-up IDs away from the disk
			if f.ID == id && f.Kind != "picture" {
				data, err = os.ReadFile(filepath.Join(a.filesDir(chat), f.ID))
				name = f.Name
				if f.Kind == "sound" {
					name = strings.TrimSuffix(name, filepath.Ext(name)) + ".wav"
				}
				return
			}
		}
	}
	return nil, "", errors.New("that file no longer exists")
}

// fileName is only for showing, and for saving a copy.
func fileName(s string) string {
	s = s[strings.LastIndexAny(s, `/\`)+1:]
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`"<>:|?*`, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > 120 {
		s = string(r[:60]) + "…" + string(r[len(r)-59:])
	}
	if s = trim(s); s == "" {
		return "file"
	}
	return s
}

func isWAV(b []byte) bool {
	return len(b) > 44 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE"
}

var errNoText = errors.New("has no text that can be read. If it is a scan, attach pictures of the pages instead")

// textOf is what the model gets to read of a file.
func textOf(u Upload) (string, error) {
	b, text := u.Data, ""
	switch {
	case bytes.HasPrefix(b, []byte("%PDF")):
		text = strings.ToValidUTF8(u.Text, "")
	case strings.HasSuffix(strings.ToLower(u.Name), ".docx"):
		t, err := docxText(b)
		if err != nil {
			return "", err
		}
		text = t
	case bytes.HasPrefix(b, []byte("\xff\xfe")), bytes.HasPrefix(b, []byte("\xfe\xff")):
		t, err := utf.UTF16(utf.LittleEndian, utf.UseBOM).NewDecoder().Bytes(b)
		if err != nil {
			return "", errNoText
		}
		text = string(t)
	case bytes.IndexByte(b, 0) >= 0:
		return "", errors.New("cannot be read. Attach pictures, sound, text, PDF or Word files (.docx)")
	case utf8.Valid(b):
		text = strings.TrimPrefix(string(b), "\xef\xbb\xbf")
	default: // from an older Windows program
		t, _ := charmap.Windows1252.NewDecoder().Bytes(b)
		text = string(t)
	}
	if trim(text) == "" {
		return "", errNoText
	}
	return text, nil
}

// docxText reads what a Word file says, without its looks.
func docxText(b []byte) (string, error) {
	bad := errors.New("could not be read as a Word file")
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", bad
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		return "", bad
	}
	defer f.Close()
	limited := &io.LimitedReader{R: f, N: maxUnpacked}
	d := xml.NewDecoder(limited)
	var out strings.Builder
	writing, cells := false, 0
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if limited.N <= 0 {
			return "", errors.New("is too large")
		}
		if err != nil {
			return "", bad
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback": // the same again, for old programs
				if d.Skip() != nil {
					return "", bad
				}
			case "t":
				writing = true
			case "tab":
				out.WriteByte('\t')
			case "br", "cr":
				out.WriteByte('\n')
			case "tc":
				cells++
			}
		case xml.CharData:
			if writing {
				out.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				writing = false
			case "p":
				if cells > 0 {
					out.WriteByte(' ')
				} else {
					out.WriteByte('\n')
				}
			case "tc":
				cells--
				out.WriteString("| ")
			case "tr":
				out.WriteByte('\n')
			}
		}
	}
	return out.String(), nil
}

// joinWAV puts sounds of the same format one after the other.
func joinWAV(list [][]byte) ([]byte, error) {
	if len(list) == 1 {
		return list[0], nil
	}
	var format, sound []byte
	for _, b := range list {
		if !isWAV(b) {
			return nil, errors.New("koboldcpp sent a sound Genwell could not read")
		}
		var fmtPart, data []byte
		for at := 12; at+8 <= len(b); {
			size := int(binary.LittleEndian.Uint32(b[at+4:]))
			end := at + 8 + size
			if size < 0 || end > len(b) { // some programs leave the size open
				end = len(b)
			}
			switch string(b[at : at+4]) {
			case "fmt ":
				fmtPart = b[at+8 : end]
			case "data":
				data = b[at+8 : end]
			}
			at = end + size%2
		}
		if format == nil {
			format = fmtPart
		}
		if len(fmtPart) == 0 || !bytes.Equal(format, fmtPart) {
			return nil, errors.New("koboldcpp sent a sound Genwell could not read")
		}
		sound = append(sound, data...)
	}
	var out bytes.Buffer
	part := func(name string, b []byte) {
		out.WriteString(name)
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(b)))
		out.Write(b)
		if len(b)%2 == 1 {
			out.WriteByte(0)
		}
	}
	out.WriteString("RIFF\x00\x00\x00\x00WAVE")
	part("fmt ", format)
	part("data", sound)
	b := out.Bytes()
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b, nil
}
