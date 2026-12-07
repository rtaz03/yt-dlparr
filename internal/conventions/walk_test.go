package conventions_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWalkFilesSkipsNestedCheckouts(t *testing.T) {
	root := t.TempDir()
	write := func(rel string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}
	write("keep.go")
	write("pkg/keep.go")
	write(".claude/worktrees/agent/.git")
	write(".claude/worktrees/agent/skip.go")
	write("vendored/.git/HEAD")
	write("vendored/skip.go")

	got := walkFiles(t, root, func(string) bool { return true })

	assert.ElementsMatch(t, []string{"keep.go", "pkg/keep.go"}, got)
}
