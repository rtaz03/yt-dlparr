package files_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

func TestContained(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	writeFile(t, filepath.Join(root, "sub", "a.mp3"), "a")
	writeFile(t, filepath.Join(outside, "secret"), "s")
	symlink(t, filepath.Join(outside, "secret"), filepath.Join(root, "file-out"))
	symlink(t, outside, filepath.Join(root, "dir-out"))
	symlink(t, filepath.Join(root, "sub"), filepath.Join(root, "dir-in"))
	symlink(t, filepath.Join(outside, "nowhere"), filepath.Join(root, "dangling-out"))

	tests := []struct {
		name string
		path string
		ok   bool
	}{
		{"file inside", filepath.Join(root, "sub", "a.mp3"), true},
		{"relative inside", filepath.Join("sub", "a.mp3"), true},
		{"root itself", root, true},
		{"missing file inside", filepath.Join(root, "new", "deeper", "b.mp3"), true},
		{"symlink staying inside", filepath.Join(root, "dir-in", "a.mp3"), true},
		{"dot dot", filepath.Join(root, "..", "outside", "secret"), false},
		{"dot dot unjoined", root + "/sub/../../outside/secret", false},
		{"relative dot dot", filepath.Join("..", "outside", "secret"), false},
		{"absolute elsewhere", "/etc/passwd", false},
		{"file symlink out", filepath.Join(root, "file-out"), false},
		{"dir symlink out", filepath.Join(root, "dir-out", "secret"), false},
		{"missing under dir symlink out", filepath.Join(root, "dir-out", "new.mp3"), false},
		{"dangling symlink out", filepath.Join(root, "dangling-out"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := files.Contained(root, tt.path)
			if tt.ok {
				require.NoError(t, err)
				assert.True(t, filepath.IsAbs(got), "%q", got)
				return
			}
			require.ErrorIs(t, err, files.ErrNotContained)
		})
	}
}

func TestContainedThroughSymlinkedRoot(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	writeFile(t, filepath.Join(realDir, "a.mp3"), "a")
	link := filepath.Join(base, "link")
	symlink(t, realDir, link)

	for _, p := range []string{filepath.Join(realDir, "a.mp3"), filepath.Join(link, "a.mp3")} {
		got, err := files.Contained(link, p)
		require.NoError(t, err, "%q", p)
		want, _ := filepath.EvalSymlinks(filepath.Join(realDir, "a.mp3"))
		assert.Equal(t, want, got, "%q", p)
	}
}

func TestContainedMissingRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	_, err := files.Contained(root, filepath.Join(root, "a"))
	require.Error(t, err)
	_, err = os.Stat(root)
	require.ErrorIs(t, err, os.ErrNotExist)
}
