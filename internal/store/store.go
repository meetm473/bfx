// Package store writes uploaded files directly under a root folder.
package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	ErrTooLarge    = errors.New("upload exceeds max upload size")
	ErrInvalidName = errors.New("invalid file name")
)

type Upload struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Store writes files directly under Root.
type Store struct {
	Root           string
	MaxUploadBytes int64
	mu             sync.Mutex
}

func NewStore(root string, maxUploadBytes int64) *Store {
	return &Store{Root: root, MaxUploadBytes: maxUploadBytes}
}

func (s *Store) EnsureRoot() error {
	return os.MkdirAll(s.Root, 0o755)
}

// ListFiles returns files directly in Root, sorted by name.
// Subfolders, hidden temp files, and legacy state.json are skipped.
func (s *Store) ListFiles() ([]Upload, error) {
	entries, err := os.ReadDir(s.Root)
	if errors.Is(err, os.ErrNotExist) {
		return []Upload{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list folder: %w", err)
	}
	files := make([]Upload, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "state.json" || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("stat file: %w", err)
		}
		files = append(files, Upload{Name: entry.Name(), Size: info.Size()})
	}
	return files, nil
}

// Save writes src to Root under a unique name.
func (s *Store) Save(name string, src io.Reader) (Upload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	base := filepath.Base(name)
	if base == "" || base == "." || base == ".." {
		return Upload{}, ErrInvalidName
	}
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return Upload{}, fmt.Errorf("create root: %w", err)
	}

	tmp, err := os.CreateTemp(s.Root, ".upload-*")
	if err != nil {
		return Upload{}, fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			os.Remove(tmpName)
		}
	}()

	written, err := io.Copy(tmp, io.LimitReader(src, s.MaxUploadBytes+1))
	if err != nil {
		tmp.Close()
		return Upload{}, fmt.Errorf("write temp file: %w", err)
	}
	if written > s.MaxUploadBytes {
		tmp.Close()
		return Upload{}, ErrTooLarge
	}
	if err := tmp.Close(); err != nil {
		return Upload{}, fmt.Errorf("close temp file: %w", err)
	}

	finalName := s.uniqueName(s.Root, base)
	if err := os.Rename(tmpName, filepath.Join(s.Root, finalName)); err != nil {
		return Upload{}, fmt.Errorf("rename temp file: %w", err)
	}
	renamed = true

	return Upload{Name: finalName, Size: written}, nil
}

func (s *Store) uniqueName(dir, name string) string {
	if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate
		}
	}
}
