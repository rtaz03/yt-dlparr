package files_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

func TestSweep(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "data")
	video := filepath.Join(base, "video")
	audio := filepath.Join(base, "audio")
	outside := filepath.Join(base, "outside")

	writeFile(t, filepath.Join(data, "staging", "job-1", "a.mp3"), "a")
	writeFile(t, filepath.Join(data, "staging", "job-2", "b.mp3"), "b")
	writeFile(t, filepath.Join(data, "staging", "stray"), "s")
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
	for _, p := range append(append([]string{}, gone...), kept...) {
		writeFile(t, p, "x")
	}
	tmpDir := filepath.Join(video, ".d.yt-dlparr-tmp")
	writeFile(t, filepath.Join(tmpDir, "inner.mp4"), "x")
	kept = append(kept, filepath.Join(tmpDir, "inner.mp4"))
	symlink(t, outside, filepath.Join(audio, "link"))

	owned := map[string]bool{"job-2": true}
	require.NoError(t, files.Sweep(data, owned, video, audio, filepath.Join(base, "absent"), ""))

	for _, p := range []string{filepath.Join(data, "staging", "job-1"), filepath.Join(data, "staging", "stray")} {
		assert.False(t, exists(t, p), "%s", p)
	}
	assert.True(t, exists(t, filepath.Join(data, "staging", "job-2", "b.mp3")), "sweep deleted an owned staging folder")
	assert.True(t, exists(t, filepath.Join(data, "cookies", "job-1.txt")), "the cookies jar sweeps its own folder")
	assert.True(t, exists(t, filepath.Join(data, "keep.json")), "sweep deleted an unrelated data file")
	for _, p := range gone {
		assert.False(t, exists(t, p), "%s", p)
	}
	for _, p := range kept {
		assert.True(t, exists(t, p), "%s", p)
	}
}

func TestSweepEmptyDataDir(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	require.NoError(t, os.MkdirAll(data, 0o750))
	require.NoError(t, files.Sweep(data, nil))
}
