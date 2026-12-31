package trash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var files = []string{"images/2026-01-01/a.png", "images/2026-01-01/a.json", "chats/c.json", "files/c/1"}

// folder is a data folder with all of the files in it.
func folder(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f))
		if os.MkdirAll(filepath.Dir(p), 0o755) != nil || os.WriteFile(p, []byte(f), 0o600) != nil {
			t.Fatal("no files")
		}
	}
	return root
}

func open(t *testing.T, root string) *Trash {
	t.Helper()
	tr, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// there counts the files that are in their place, and whole.
func there(t *testing.T, root string) (n int) {
	t.Helper()
	for _, f := range files {
		if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f))); err == nil {
			if string(b) != f {
				t.Errorf("%s holds %q", f, b)
			}
			n++
		}
	}
	return
}

func TestThereAndBack(t *testing.T) {
	root := folder(t)
	tr := open(t, root)
	i, err := tr.Put(Item{Kind: "chat", Title: "Mira", Files: append([]string{"images/not/there.png"}, files...)})
	if err != nil || there(t, root) != 0 || i.Size == 0 {
		t.Fatal(i, err)
	}
	tr = open(t, root) // after a restart
	if l := tr.List(); len(l) != 1 || l[0].Title != "Mira" {
		t.Fatal(l)
	}
	if b, err := tr.File(i.ID, files[0]); err != nil || string(b) != files[0] {
		t.Error(string(b), err)
	}
	if _, err := tr.File(i.ID, "../item.json"); err == nil {
		t.Error("read something else")
	}
	if _, err := tr.Restore(i.ID); err != nil || there(t, root) != len(files) || len(tr.List()) != 0 {
		t.Error(err, there(t, root))
	}
	if left, _ := os.ReadDir(filepath.Join(root, "trash")); len(left) != 0 {
		t.Error("left behind:", left)
	}
	if _, err := tr.Restore(i.ID); err == nil {
		t.Error("restored twice")
	}
}

// Stopping at any moment must lose nothing, and leave nothing half done.
func TestInterrupted(t *testing.T) {
	for _, state := range []string{moving, restoring} {
		for done := 0; done <= len(files); done++ {
			root := folder(t)
			tr := open(t, root)
			i := Item{ID: "x", Kind: "chat", Files: files, State: moving, Deleted: time.Now()}
			if os.MkdirAll(filepath.Join(tr.dir(), "x"), 0o700) != nil {
				t.Fatal()
			}
			some := i
			if state == restoring {
				if err := tr.move(i, true); err != nil {
					t.Fatal(err)
				}
				i.State = restoring
			}
			if err := tr.save(i); err != nil {
				t.Fatal(err)
			}
			some.Files = files[:done]
			if err := tr.move(some, state == moving); err != nil {
				t.Fatal(err)
			}
			tr = open(t, root)
			n, listed := there(t, root), len(tr.List())
			if state == moving && (n != 0 || listed != 1) || state == restoring && (n != len(files) || listed != 0) {
				t.Errorf("%s after %d: %d in place, %d listed", state, done, n, listed)
			}
			if state == moving {
				if _, err := tr.Restore("x"); err != nil || there(t, root) != len(files) {
					t.Error(err)
				}
			}
		}
	}
}

func TestNeverReplaces(t *testing.T) {
	root := folder(t)
	tr := open(t, root)
	i, err := tr.Put(Item{Files: files[:2]})
	if err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(root, filepath.FromSlash(files[1]))
	if err := os.WriteFile(again, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Restore(i.ID); err == nil || len(tr.List()) != 1 {
		t.Error("restored over a file")
	}
	if b, _ := os.ReadFile(again); string(b) != "newer" {
		t.Error("the file was replaced")
	}
}

func TestAllOrNothing(t *testing.T) {
	root := folder(t)
	tr := open(t, root)
	// A file cannot be moved below another file.
	i := Item{Files: []string{files[0], "chats/c.json", "chats/c.json/x"}}
	if err := os.MkdirAll(filepath.Join(root, "odd"), 0o755); err != nil {
		t.Fatal(err)
	}
	i.Files = append(i.Files[:2], "odd", "odd/../odd")
	if _, err := tr.Put(i); err == nil {
		t.Error("an odd path was accepted")
	}
	if there(t, root) != len(files) || len(tr.List()) != 0 {
		t.Error("something is missing")
	}
	for _, bad := range []string{"../x", "/etc/passwd", ""} {
		if _, err := tr.Put(Item{Files: []string{bad}}); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestForGood(t *testing.T) {
	root := folder(t)
	tr := open(t, root)
	i, _ := tr.Put(Item{Files: files})
	if ids := tr.Old(time.Now().Add(Keep - time.Hour)); len(ids) != 0 {
		t.Error("too early")
	}
	ids := tr.Old(time.Now().Add(Keep + time.Hour))
	if len(ids) != 1 || tr.Remove(ids...) != nil || len(tr.List()) != 0 {
		t.Error(ids, tr.List())
	}
	if _, err := os.Stat(filepath.Join(tr.dir(), i.ID)); !os.IsNotExist(err) {
		t.Error("the files are still there")
	}
	// A folder that was only half deleted goes at the next start.
	half := filepath.Join(tr.dir(), "y"+leaving)
	if err := os.MkdirAll(half, 0o700); err != nil {
		t.Fatal(err)
	}
	open(t, root)
	if _, err := os.Stat(half); !os.IsNotExist(err) {
		t.Error("half a folder stayed")
	}
	// A changed note cannot reach outside.
	bad := filepath.Join(tr.dir(), "z")
	_ = os.MkdirAll(bad, 0o700)
	_ = os.WriteFile(filepath.Join(bad, "item.json"), []byte(strings.ReplaceAll(`{"id":"z","files":["../../x"]}`, "\n", "")), 0o600)
	if l := open(t, root).List(); len(l) != 0 {
		t.Error(l)
	}
}
