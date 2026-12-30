// Package backup reads and writes archives of what a person made.
package backup

import (
	"archive/zip"
	"compress/flate"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yjlion/genwell/internal/library"
)

// About is the first file of an archive. It holds the settings worth keeping,
// and never a password or a key.
const About = "genwell.json"

const (
	mostFiles = 500_000
	mostOne   = 200 << 20
	// JSON shrinks to about a tenth. Anything that grows far more than that
	// is not a backup, but meant to fill the disk.
	mostGrowth = 100
	spare      = 64 << 20
)

// ErrNot means that a file is no backup.
var ErrNot = errors.New("this is not a backup made by Genwell, or it is damaged")

// known are the paths an archive may have. The first part is the folder.
var known = []*regexp.Regexp{
	regexp.MustCompile(`^images/\d{4}-\d\d-\d\d/[a-z0-9-]{1,100}\.(png|json)$`),
	regexp.MustCompile(`^(characters|chats|comics)/[a-f0-9]{12}\.json$`),
	regexp.MustCompile(`^files/[a-f0-9]{12}/[a-f0-9]{12}(\.txt)?$`),
}

// Known reports whether a path is one that a backup can have.
func Known(name string) bool {
	for _, re := range known {
		if re.MatchString(name) {
			return true
		}
	}
	return false
}

// Write makes an archive of the given files, which are relative to dir and use
// /. Files that have been deleted meanwhile are left out.
func Write(w io.Writer, dir string, about any, files []string) error {
	z := zip.NewWriter(w)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	b, err := json.MarshalIndent(about, "", " ")
	if err != nil {
		return err
	}
	f, err := z.Create(About)
	if err == nil {
		_, err = f.Write(b)
	}
	if err != nil {
		return err
	}
	for _, name := range files {
		if err := add(z, dir, name); err != nil {
			return err
		}
	}
	return z.Close()
}

func add(z *zip.Writer, dir, name string) error {
	in, err := os.Open(filepath.Join(dir, filepath.FromSlash(name)))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer in.Close()
	how := zip.Deflate
	if path.Ext(name) == ".png" {
		how = zip.Store // it is small already
	}
	h := &zip.FileHeader{Name: name, Method: how}
	if info, err := in.Stat(); err == nil {
		h.Modified = info.ModTime()
	}
	out, err := z.CreateHeader(h)
	if err == nil {
		_, err = io.Copy(out, in)
	}
	return err
}

// Archive is an open backup.
type Archive struct {
	z     *zip.ReadCloser
	files map[string]*zip.File
	Names []string // of all but About, in the order they were written
}

// Open checks an archive before anything is taken from it.
func Open(file string) (*Archive, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, ErrNot
	}
	a := &Archive{z: z, files: map[string]*zip.File{}}
	var small, large uint64
	for _, f := range z.File {
		small, large = small+f.CompressedSize64, large+f.UncompressedSize64
		ok := (f.Name == About || Known(f.Name)) && f.Mode().IsRegular() && a.files[f.Name] == nil && f.UncompressedSize64 <= mostOne
		if !ok || len(z.File) > mostFiles || large > small*mostGrowth+spare {
			_ = z.Close()
			return nil, ErrNot
		}
		a.files[f.Name] = f
		if f.Name != About {
			a.Names = append(a.Names, f.Name)
		}
	}
	if a.files[About] == nil {
		_ = z.Close()
		return nil, ErrNot
	}
	return a, nil
}

func (a *Archive) Close() error { return a.z.Close() }

func (a *Archive) Has(name string) bool { return a.files[name] != nil }

// Read returns one file.
func (a *Archive) Read(name string) ([]byte, error) {
	f := a.files[name]
	if f == nil {
		return nil, ErrNot
	}
	r, err := f.Open()
	if err != nil {
		return nil, ErrNot
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1)) // whatever its size is said to be
	if err != nil || uint64(len(b)) != f.UncompressedSize64 {
		return nil, ErrNot
	}
	return b, nil
}

// Extract writes one file into dir, unless there is something already.
func (a *Archive) Extract(name, dir string) error {
	if !Known(name) {
		return ErrNot
	}
	to := filepath.Join(dir, filepath.FromSlash(name))
	if _, err := os.Lstat(to); err == nil {
		return os.ErrExist
	}
	b, err := a.Read(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if strings.HasPrefix(name, "images/") {
		mode = 0o644
	}
	return library.WriteFile(to, b, mode)
}
