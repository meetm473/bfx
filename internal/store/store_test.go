package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T, maxUploadBytes int64) *Store {
	t.Helper()
	return NewStore(t.TempDir(), maxUploadBytes)
}

func TestSaveUniqueNames(t *testing.T) {
	s := newTestStore(t, 1024)

	for _, want := range []string{"photo.jpg", "photo (1).jpg", "photo (2).jpg"} {
		up, err := s.Save("photo.jpg", strings.NewReader("data"))
		if err != nil {
			t.Fatalf("Save err = %v", err)
		}
		if up.Name != want {
			t.Errorf("Save name = %q, want %q", up.Name, want)
		}
		if up.Size != 4 {
			t.Errorf("Save size = %d, want 4", up.Size)
		}
	}
}

func TestSaveUsesBaseName(t *testing.T) {
	s := newTestStore(t, 1024)
	up, err := s.Save("../../photo.jpg", strings.NewReader("data"))
	if err != nil {
		t.Fatalf("Save err = %v", err)
	}
	if up.Name != "photo.jpg" {
		t.Errorf("Save name = %q, want photo.jpg", up.Name)
	}
	if _, err := os.Stat(filepath.Join(s.Root, "photo.jpg")); err != nil {
		t.Errorf("file not in root: %v", err)
	}
}

func TestSaveInvalidNames(t *testing.T) {
	s := newTestStore(t, 1024)
	for _, name := range []string{"", ".", ".."} {
		if _, err := s.Save(name, strings.NewReader("data")); !errors.Is(err, ErrInvalidName) {
			t.Errorf("Save(%q) err = %v, want ErrInvalidName", name, err)
		}
	}
}

func TestSaveTooLargeCleansUp(t *testing.T) {
	s := newTestStore(t, 4)
	if _, err := s.Save("big.bin", strings.NewReader("12345")); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Save err = %v, want ErrTooLarge", err)
	}
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		t.Fatalf("ReadDir err = %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("root has %d entries after failed upload, want 0", len(entries))
	}
}

func TestListFiles(t *testing.T) {
	s := newTestStore(t, 1024)
	if err := os.WriteFile(filepath.Join(s.Root, "b.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.Root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(s.Root, "sub", "inner.txt"),
		[]byte("x"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Root, ".upload-123"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Root, "state.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := s.ListFiles()
	if err != nil {
		t.Fatalf("ListFiles err = %v", err)
	}
	if len(files) != 2 || files[0].Name != "a.txt" || files[0].Size != 1 ||
		files[1].Name != "b.txt" || files[1].Size != 2 {
		t.Errorf("ListFiles = %+v, want [{a.txt 1} {b.txt 2}]", files)
	}
}

func TestListFilesEmptyRoot(t *testing.T) {
	s := newTestStore(t, 1024)
	files, err := s.ListFiles()
	if err != nil {
		t.Fatalf("ListFiles err = %v", err)
	}
	if len(files) != 0 {
		t.Errorf("ListFiles = %+v, want empty", files)
	}
}
