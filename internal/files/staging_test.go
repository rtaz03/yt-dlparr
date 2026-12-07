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
	for _, id := range []string{"", ".", "..", "a/b", "../x", `a\b`, "/etc"} {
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

const otherJob = "0b6e2c1a-4f3d-4c5b-9a8e-7d6f5e4c3b2a"

var mp3 = []string{".mp3"}

func TestStagingRemoveStray(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "staging")
	s := files.Staging{Root: root}
	writeFile(t, filepath.Join(root, ".ignore"), "keep")

	direct := filepath.Join(root, "Title [x].mp3")
	writeFile(t, direct, "stray")
	require.NoError(t, s.RemoveStray(direct, 0, mp3))
	assert.False(t, exists(t, direct))

	nested := filepath.Join(root, "Channel", "Album", "Title [x].MP3")
	writeFile(t, nested, "stray")
	require.NoError(t, s.RemoveStray(filepath.Join(root, "Channel", "_", "..", "Album", "Title [x].MP3"), 2, mp3))
	assert.False(t, exists(t, filepath.Join(root, "Channel")), "RemoveStray left the stray's empty folders")
	assert.True(t, exists(t, root))
	assert.True(t, exists(t, filepath.Join(root, ".ignore")))

	sibling := filepath.Join(root, "Channel", "Other.mp3")
	writeFile(t, sibling, "keep")
	writeFile(t, filepath.Join(root, "Channel", "Title [x].mp3"), "stray")
	require.NoError(t, s.RemoveStray(filepath.Join(root, "Channel", "Title [x].mp3"), 1, mp3))
	assert.True(t, exists(t, sibling), "RemoveStray removed a folder that still holds other files")
}

func TestStagingRemoveStrayRefuses(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "staging")
	outside := filepath.Join(base, "outside")
	s := files.Staging{Root: root}
	writeFile(t, filepath.Join(root, otherJob, "Title [x].mp3"), "another job's file")
	writeFile(t, filepath.Join(outside, "Title [x].mp3"), "outside")
	writeFile(t, filepath.Join(root, "Channel", "Album", "Title [x].mp3"), "deeper than the template")
	writeFile(t, filepath.Join(root, "notes.txt"), "not this job's kind of file")
	symlink(t, outside, filepath.Join(root, "link"))

	for name, path := range map[string]string{
		"another job's folder":               filepath.Join(root, otherJob, "Title [x].mp3"),
		"a job's folder itself":              filepath.Join(root, otherJob),
		"outside the root":                   filepath.Join(outside, "Title [x].mp3"),
		"the root's parent":                  filepath.Join(root, "..", "outside", "Title [x].mp3"),
		"through a symlink":                  filepath.Join(root, "link", "Title [x].mp3"),
		"the root":                           root,
		"a relative path":                    "Title [x].mp3",
		"deeper than the template's folders": filepath.Join(root, "Channel", "Album", "Title [x].mp3"),
		"another extension":                  filepath.Join(root, "notes.txt"),
	} {
		require.Error(t, s.RemoveStray(path, 1, mp3), name)
	}
	assert.True(t, exists(t, filepath.Join(root, "Channel", "Album", "Title [x].mp3")))
	assert.True(t, exists(t, filepath.Join(root, "notes.txt")))
	assert.True(t, exists(t, filepath.Join(root, otherJob, "Title [x].mp3")))
	assert.True(t, exists(t, filepath.Join(outside, "Title [x].mp3")))
	assert.True(t, exists(t, root))
}
