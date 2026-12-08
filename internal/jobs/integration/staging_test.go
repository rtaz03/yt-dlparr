package integration_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type linkCall struct {
	from   string
	staged os.FileInfo
	err    error
}

type linkRecorder struct {
	mu      sync.Mutex
	calls   []linkCall
	staging string
	split   bool
}

func (r *linkRecorder) link(oldname, newname string) error {
	info, _ := os.Stat(oldname)
	var err error = &os.LinkError{Op: "link", Old: oldname, New: newname, Err: syscall.EXDEV}
	if !r.split || !r.fromStaging(oldname) {
		err = os.Link(oldname, newname)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, linkCall{from: oldname, staged: info, err: err})
	return err
}

func (r *linkRecorder) rootLink(root *os.Root, oldname, newname string) error {
	from := filepath.Join(root.Name(), oldname)
	info, _ := os.Stat(from)
	err := root.Link(oldname, newname)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, linkCall{from: from, staged: info, err: err})
	return err
}

func (r *linkRecorder) fromStaging(p string) bool {
	return strings.HasPrefix(p, r.staging+string(filepath.Separator))
}

func (r *linkRecorder) recorded() []linkCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]linkCall(nil), r.calls...)
}

func publishThroughStaging(t *testing.T, split bool) (*lifecycle, jobs.Job, []linkCall, *linkRecorder) {
	t.Helper()
	rec := &linkRecorder{split: split}
	l := newLifecycle(t, func(d *jobs.Deps) {
		staging, err := filepath.Abs(d.StagingDir)
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(staging, 0o750))
		rec.staging, err = filepath.EvalSymlinks(staging)
		require.NoError(t, err)
		d.Publisher = files.Publisher{Link: rec.link, RootLink: rec.rootLink}
	})
	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/audio", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)
	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	require.Len(t, j.Files, 1)
	require.NotNil(t, j.Files[0].SavedPath)
	assert.NoDirExists(t, filepath.Join(l.stagingDir, j.ID))
	return l, j, rec.recorded(), rec
}

func TestStagingOnTheSaveFoldersMountPublishesByLink(t *testing.T) {
	l, j, calls, rec := publishThroughStaging(t, false)

	require.Len(t, calls, 2, "a link from staging to a temporary name in the save folder, then one inside it; no copy")
	require.NoError(t, calls[0].err)
	require.NoError(t, calls[1].err)
	assert.True(t, rec.fromStaging(calls[0].from), "linked straight from %s", calls[0].from)
	assert.False(t, rec.fromStaging(calls[1].from))
	saved, err := os.Stat(filepath.Join(l.audioDir, filepath.FromSlash(*j.Files[0].SavedPath)))
	require.NoError(t, err)
	require.NotNil(t, calls[0].staged)
	assert.True(t, os.SameFile(calls[0].staged, saved), "the saved file is the staged file, linked")
}

func TestStagingOnAnotherMountCopies(t *testing.T) {
	l, j, calls, rec := publishThroughStaging(t, true)

	require.Len(t, calls, 2)
	assert.True(t, rec.fromStaging(calls[0].from))
	require.ErrorIs(t, calls[0].err, syscall.EXDEV)
	require.NoError(t, calls[1].err)
	audio, err := filepath.EvalSymlinks(l.audioDir)
	require.NoError(t, err)
	assert.Equal(t, audio, filepath.Dir(calls[1].from), "the second link is the copy, from the save folder")
	saved, err := os.Stat(filepath.Join(l.audioDir, filepath.FromSlash(*j.Files[0].SavedPath)))
	require.NoError(t, err)
	assert.False(t, os.SameFile(calls[0].staged, saved), "a copy, not the staged file")
}
