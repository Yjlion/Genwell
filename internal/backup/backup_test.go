package backup

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func made(t *testing.T, files map[string]string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(text))
	}
	_ = z.Close()
	f := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(f, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestHostileArchives(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no description":    {"chats/0123456789ab.json": "{}"},
		"climbs out":        {About: "{}", "images/2026-01-01/../../../x.png": "x"},
		"climbs in Windows": {About: "{}", `images\..\..\x.png`: "x"},
		"absolute":          {About: "{}", "/etc/passwd": "x"},
		"settings":          {About: "{}", "settings.json": "{}"},
		"key":               {About: "{}", "access.key": "x"},
		"program":           {About: "{}", "images/2026-01-01/x.exe": "x"},
		"odd ID":            {About: "{}", "chats/..json": "x"},
		"bomb":              {About: "{}", "chats/0123456789ab.json": strings.Repeat("0", 100<<20)},
	} {
		if a, err := Open(made(t, files)); err == nil {
			a.Close()
			t.Error("opened:", name)
		}
	}
	f := filepath.Join(t.TempDir(), "y")
	_ = os.WriteFile(f, []byte("not a zip"), 0o600)
	if _, err := Open(f); err != ErrNot {
		t.Error(err)
	}
}

func TestExtractReplacesNothing(t *testing.T) {
	a, err := Open(made(t, map[string]string{About: "{}", "chats/0123456789ab.json": "new"}))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	dir := t.TempDir()
	if err := a.Extract("chats/0123456789ab.json", dir); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "chats", "0123456789ab.json")
	_ = os.WriteFile(f, []byte("mine"), 0o600)
	if err := a.Extract("chats/0123456789ab.json", dir); err != os.ErrExist {
		t.Error(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "mine" {
		t.Error("replaced")
	}
}
