package files_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

func TestSizesListsRegularFilesInsideTheFolder(t *testing.T) {
	base := t.TempDir()
	staging := filepath.Join(base, "staging", "job-1")
	outside := filepath.Join(base, "outside")
	writeFile(t, filepath.Join(staging, "a.f299.mp4"), "0123456789")
	writeFile(t, filepath.Join(staging, "Artist", "a.temp.mp4"), "01234")
	writeFile(t, filepath.Join(outside, "secret.bin"), "0123456789012345678901234567890")
	symlink(t, filepath.Join(outside, "secret.bin"), filepath.Join(staging, "link.mp4"))
	symlink(t, outside, filepath.Join(staging, "linked-dir"))

	got, err := files.Sizes(staging)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{
		"a.f299.mp4":                          10,
		filepath.Join("Artist", "a.temp.mp4"): 5,
	}, got, "symlinks, and anything they point to, are never counted")
}

func TestSizesOfAMissingFolder(t *testing.T) {
	_, err := files.Sizes(filepath.Join(t.TempDir(), "gone"))
	require.ErrorIs(t, err, os.ErrNotExist)
}
