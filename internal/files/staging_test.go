package files_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

func TestStagingCreateRemove(t *testing.T) {
	root := filepath.Join(t.TempDir(), "staging")
	s := files.Staging{Root: root}

	dir, err := s.Create("job-1")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, "job-1"), dir)
	assertMode(t, root, 0o755)
	assertMode(t, dir, 0o755)

	_, err = s.Create("job-1")
	require.Error(t, err)

	writeFile(t, filepath.Join(dir, "sub", "a.mp3"), "a")
	require.NoError(t, s.Remove("job-1"))
	assert.False(t, exists(t, dir), "Remove left the staging folder")
	assert.NoError(t, s.Remove("job-1"), "Remove of a missing job")
}

func TestStagingRejectsBadJobIDs(t *testing.T) {
	s := files.Staging{Root: filepath.Join(t.TempDir(), "staging")}
	for _, id := range []string{"", ".", "..", "a/b", "../x", `a\b`, "a b", "-x", ".hidden"} {
		_, err := s.Create(id)
		require.Error(t, err, "%q", id)
		assert.Error(t, s.Remove(id), "%q", id)
	}
}

func TestStagingSymlinkedJobFolder(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "staging")
	outside := filepath.Join(base, "outside")
	writeFile(t, filepath.Join(outside, "keep"), "k")
	symlink(t, outside, filepath.Join(root, "job-1"))
	s := files.Staging{Root: root}

	_, err := s.Create("job-1")
	require.Error(t, err)
	require.NoError(t, s.Remove("job-1"))
	assert.True(t, exists(t, filepath.Join(outside, "keep")), "Remove followed the symlink and deleted its target's contents")
	assert.False(t, exists(t, filepath.Join(root, "job-1")), "Remove left the symlink")
}
