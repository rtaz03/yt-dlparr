package web

import (
	"errors"
	"io/fs"
	"testing"
)

func TestFSContainsGitkeep(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(FS(), ".gitkeep"); err != nil {
		t.Fatalf("stat .gitkeep: %v", err)
	}
}

func TestFSServesIndexAfterBuild(t *testing.T) {
	t.Parallel()

	f, err := FS().Open("index.html")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("web/dist/index.html not built; run the web build first")
	}
	if err != nil {
		t.Fatalf("open index.html: %v", err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		t.Fatalf("stat index.html: %v", err)
	}
	if info.Size() == 0 {
		t.Error("index.html is empty")
	}
}
