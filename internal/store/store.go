// Package store keeps things as one JSON file each, all of them in memory.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/yjlion/genwell/internal/library"
)

// Store holds things of one kind. What it returns shares slices with what it
// keeps, so change a copy and Put that.
type Store[T any] struct {
	dir string
	mu  sync.RWMutex
	all map[string]T
}

// Open reads a folder. Files it cannot make sense of are left alone.
func Open[T any](dir string) (*Store[T], error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store[T]{dir: dir, all: map[string]T{}}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		var v T
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &v) == nil {
			s.all[strings.TrimSuffix(filepath.Base(f), ".json")] = v
		}
	}
	return s, nil
}

func (s *Store[T]) Get(id string) (T, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.all[id]
	return v, ok
}

// List returns everything, in no particular order.
func (s *Store[T]) List() []T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]T, 0, len(s.all))
	for _, v := range s.all {
		out = append(out, v)
	}
	return out
}

// Put saves v. The id becomes a file name, so it must be one Genwell made.
func (s *Store[T]) Put(id string, v T) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := library.WriteFile(filepath.Join(s.dir, id+".json"), b, 0o600); err != nil {
		return err
	}
	s.all[id] = v
	return nil
}

// Forget takes something out of the store, but leaves its file.
func (s *Store[T]) Forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.all, id)
}

// Load takes in a file that is in the folder already. Something with this ID
// that is known stays as it is.
func (s *Store[T]) Load(id string) (v T, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, known := s.all[id]; known {
		return v, false
	}
	b, err := os.ReadFile(filepath.Join(s.dir, id+".json"))
	if err != nil || json.Unmarshal(b, &v) != nil {
		return v, false
	}
	s.all[id] = v
	return v, true
}
