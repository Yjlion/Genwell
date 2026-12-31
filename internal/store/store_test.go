package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type thing struct{ Name string }

func open(t *testing.T, dir string) *Store[thing] {
	t.Helper()
	s, err := Open[thing](dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestKeepsThings(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "folder")
	s := open(t, dir)
	if err := s.Put("a", thing{"Zoë"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("a", thing{"Mira"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("b", thing{"Otto"}); err != nil {
		t.Fatal(err)
	}
	s = open(t, dir)
	if v, ok := s.Get("a"); !ok || v.Name != "Mira" || len(s.List()) != 2 {
		t.Error(v, ok, s.List())
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) > 0 {
		t.Error("temporary files stayed behind:", left)
	}
	s.Forget("a")
	if _, ok := s.Get("a"); ok {
		t.Error("it was not forgotten")
	}
	if v, ok := s.Load("a"); !ok || v.Name != "Mira" {
		t.Error("it did not come back:", v)
	}
	if _, ok := s.Load("a"); ok {
		t.Error("it came back twice")
	}
	if _, ok := s.Load("nothing"); ok {
		t.Error("something came from nothing")
	}
}

func TestLeavesDamagedFilesAlone(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"Name": "cut o`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	if len(s.List()) != 0 {
		t.Error(s.List())
	}
	if b, err := os.ReadFile(bad); err != nil || len(b) == 0 {
		t.Error("the file was touched:", err)
	}
}

func TestFailedSaveKeepsTheOldOne(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "things")
	s := open(t, dir)
	if err := s.Put("a", thing{"old"}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil { // nothing can be written there now
		t.Fatal(err)
	}
	if s.Put("a", thing{"new"}) == nil {
		t.Fatal("it was saved to nowhere")
	}
	if v, _ := s.Get("a"); v.Name != "old" {
		t.Error("memory and disk differ:", v)
	}
}

func TestManyAtOnce(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range 10 {
				if err := s.Put("same", thing{fmt.Sprint(i, n)}); err != nil {
					t.Error(err)
				}
				s.List()
			}
		}()
	}
	wg.Wait()
	now, _ := s.Get("same")
	if v, _ := open(t, dir).Get("same"); v != now {
		t.Error("memory and disk differ:", v, now)
	}
}
