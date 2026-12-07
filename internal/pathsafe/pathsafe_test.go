package pathsafe_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

func TestJoin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"uuid", "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3b", filepath.Join(root, "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3b")},
		{"file name with an extension", "job.txt", filepath.Join(root, "job.txt")},
		{"leading dot", ".hidden", filepath.Join(root, ".hidden")},
		{"dots inside", "a..b", filepath.Join(root, "a..b")},
		{"empty", "", ""},
		{"dot", ".", ""},
		{"dot dot", "..", ""},
		{"dot dot slash", "../escape", ""},
		{"dot dot backslash", `..\escape`, ""},
		{"slash inside", "a/b", ""},
		{"trailing slash", "a/", ""},
		{"backslash inside", `a\b`, ""},
		{"absolute", "/etc/passwd", ""},
		{"NUL", "a\x00b", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pathsafe.Join(root, tt.in)
			if tt.want == "" {
				require.ErrorIs(t, err, pathsafe.ErrUnsafeName)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestJoinUnderARelativeRoot(t *testing.T) {
	got, err := pathsafe.Join(filepath.Join("data", "cookies"), "job.txt")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("data", "cookies", "job.txt"), got)
}

func TestWithin(t *testing.T) {
	root := filepath.Join(string(filepath.Separator)+"srv", "root")
	tests := []struct {
		name string
		path string
		ok   bool
	}{
		{"file inside", filepath.Join(root, "sub", "a.mp3"), true},
		{"root itself", root, true},
		{"name starting with dot dot", filepath.Join(root, "..a"), true},
		{"dot dot", filepath.Join(root, "..", "outside", "secret"), false},
		{"dot dot unjoined", root + "/sub/../../outside/secret", false},
		{"parent", filepath.Dir(root), false},
		{"sibling sharing a prefix", root + "-other", false},
		{"absolute elsewhere", "/etc/passwd", false},
		{"relative under an absolute root", filepath.Join("sub", "a.mp3"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.ok, pathsafe.Within(root, tt.path))
		})
	}
}
