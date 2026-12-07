package files_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

const (
	jobA = "00000000-0000-4000-8000-00000000000a"
	jobB = "00000000-0000-4000-8000-00000000000b"
	jobC = "00000000-0000-4000-8000-00000000000c"
)

func TestSweep(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "data")
	video := filepath.Join(base, "video")
	audio := filepath.Join(base, "audio")
	outside := filepath.Join(base, "outside")

	staging := filepath.Join(data, "staging")
	writeFile(t, filepath.Join(staging, jobA, "a.mp3"), "a")
	writeFile(t, filepath.Join(staging, jobB, "b.mp3"), "b")
	writeFile(t, filepath.Join(staging, jobC), "s")
	writeFile(t, filepath.Join(data, "cookies", "job-1.txt"), "c")
	writeFile(t, filepath.Join(data, "keep.json"), "k")

	gone := []string{
		filepath.Join(video, ".Title.mp4.123.yt-dlparr-tmp"),
		filepath.Join(video, "Artist", "Album", ".Song.mp3.yt-dlparr-tmp"),
		filepath.Join(audio, ".x.yt-dlparr-tmp"),
	}
	kept := []string{
		filepath.Join(video, "Title.mp4"),
		filepath.Join(video, ".hidden"),
		filepath.Join(video, "x.yt-dlparr-tmp"),
		filepath.Join(video, ".x.yt-dlparr-tmp.mp4"),
		filepath.Join(video, ".yt-dlparr-tmp"),
		filepath.Join(audio, "Song.mp3"),
		filepath.Join(outside, ".y.yt-dlparr-tmp"),
	}
	for _, p := range slices.Concat(gone, kept) {
		writeFile(t, p, "x")
	}
	tmpDir := filepath.Join(video, ".d.yt-dlparr-tmp")
	writeFile(t, filepath.Join(tmpDir, "inner.mp4"), "x")
	kept = append(kept, filepath.Join(tmpDir, "inner.mp4"))
	symlink(t, outside, filepath.Join(audio, "link"))

	owned := map[string]bool{jobB: true}
	removed, err := files.Sweep(staging, owned, video, audio, filepath.Join(base, "absent"), "")
	require.NoError(t, err)
	assert.Equal(t, 5, removed, "two staging entries and three temp files")

	for _, p := range []string{filepath.Join(staging, jobA), filepath.Join(staging, jobC)} {
		assert.False(t, exists(t, p), "%s", p)
	}
	assert.True(t, exists(t, filepath.Join(staging, jobB, "b.mp3")), "sweep deleted an owned staging folder")
	assert.True(t, exists(t, filepath.Join(data, "cookies", "job-1.txt")), "the cookies jar sweeps its own folder")
	assert.True(t, exists(t, filepath.Join(data, "keep.json")), "sweep deleted an unrelated data file")
	for _, p := range gone {
		assert.False(t, exists(t, p), "%s", p)
	}
	for _, p := range kept {
		assert.True(t, exists(t, p), "%s", p)
	}
}

func TestSweepMissingStagingFolder(t *testing.T) {
	removed, err := files.Sweep(filepath.Join(t.TempDir(), "staging"), nil)
	require.NoError(t, err)
	assert.Zero(t, removed)
}

func TestSweepLeavesWhatIsNotAJobFolderInACustomStagingRoot(t *testing.T) {
	staging := filepath.Join(t.TempDir(), ".yt-dlparr-staging")
	kept := []string{
		filepath.Join(staging, "Movies", "film.mkv"),
		filepath.Join(staging, "notes.txt"),
		filepath.Join(staging, strings.ReplaceAll(jobA, "-", ""), "x"),
		filepath.Join(staging, jobA+".bak", "x"),
	}
	for _, p := range kept {
		writeFile(t, p, "x")
	}
	writeFile(t, filepath.Join(staging, jobA, "a.mp3"), "a")

	removed, err := files.Sweep(staging, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, removed)

	assert.False(t, exists(t, filepath.Join(staging, jobA)))
	for _, p := range kept {
		assert.True(t, exists(t, p), "%s", p)
	}
}
