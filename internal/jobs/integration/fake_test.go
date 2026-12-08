package integration_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

const audioTemplate = "%(title)s [%(id)s].%(ext)s"

var fakeDir string

type runFunc func() int

func (f runFunc) Run() int { return f() }

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(runFunc(func() int { return ytdlptest.Main(context.Background(), m, &fakeDir) }))
}

func sequentialIDs() func() string {
	var n atomic.Int64
	return func() string { return fmt.Sprintf("job-%d", n.Add(1)) }
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Second)
	return c.now
}

func TestIntegrationWithFakeYtDlp(t *testing.T) {
	bin := fakeDir
	base := t.TempDir()
	dataDir := filepath.Join(base, "data")
	audioDir := filepath.Join(base, "audio")
	require.NoError(t, os.MkdirAll(audioDir, 0o750))
	store := jobstore.NewMemory()
	m, err := jobs.New(t.Context(), jobs.Deps{
		Runner:         ytdlp.Runner{Binary: filepath.Join(bin, "yt-dlp"), KillGrace: time.Second},
		Stager:         files.Staging{Root: filepath.Join(dataDir, "staging")},
		StagingDir:     filepath.Join(dataDir, "staging"),
		Publisher:      files.Publisher{},
		Store:          store,
		DataDir:        dataDir,
		AudioDir:       audioDir,
		VideoTemplate:  audioTemplate,
		AudioTemplate:  "Music/%(title)s [%(id)s].%(ext)s",
		DenoPath:       filepath.Join(bin, "deno"),
		MaxConcurrent:  2,
		ExpiryInterval: time.Minute,
		CrashAttempts:  3,
		Now:            (&clock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}).Now,
		NewID:          sequentialIDs(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Shutdown(context.WithoutCancel(t.Context())) })
	ctx := t.Context()

	wait := func(t *testing.T, id string) jobs.Job {
		t.Helper()
		var j jobs.Job
		require.Eventually(t, func() bool {
			var err error
			j, err = m.Get(ctx, jobs.Anyone, id)
			return err == nil && j.State.Terminal()
		}, 30*time.Second, 20*time.Millisecond)
		return j
	}

	t.Run("audio", func(t *testing.T) {
		created, err := m.Create(ctx, jobs.Anyone, "https://fixtures.invalid/audio", ytdlp.Options{AudioOnly: true}, "")
		require.NoError(t, err)
		j := wait(t, created.ID)

		require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
		const name = "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3"
		require.Len(t, j.Files, 1)
		assert.Equal(t, name, j.Files[0].Name)
		require.NotNil(t, j.Files[0].SavedPath)
		assert.Equal(t, "Music/"+name, *j.Files[0].SavedPath)
		assert.NoDirExists(t, filepath.Join(dataDir, "staging", j.ID))

		path, err := m.FilePath(ctx, jobs.Anyone, j.ID, j.Files[0].ID)
		require.NoError(t, err)
		info, err := os.Stat(filepath.Join(audioDir, "Music", name))
		require.NoError(t, err)
		assert.Equal(t, info.Size(), j.Files[0].Size)
		got, err := os.Stat(path)
		require.NoError(t, err)
		assert.True(t, os.SameFile(info, got))

		assert.EventuallyWithT(t, func(c *assert.CollectT) {
			stored, err := store.Get(ctx, j.ID)
			require.NoError(c, err)
			assert.Equal(c, j.Record, stored)
		}, 5*time.Second, 20*time.Millisecond, "the store gets the final record")
	})

	t.Run("failure", func(t *testing.T) {
		created, err := m.Create(ctx, jobs.Anyone, "https://fixtures.invalid/failure", ytdlp.Options{AudioOnly: true}, "")
		require.NoError(t, err)
		j := wait(t, created.ID)

		assert.Equal(t, jobs.StateFailed, j.State)
		assert.Equal(t, "ERROR: [youtube] yTdLpArR000: This video is unavailable", j.Error)
		assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
		assert.Empty(t, j.Files)
		assert.NoDirExists(t, filepath.Join(dataDir, "staging", j.ID))
	})

	t.Run("staging path hidden in error", func(t *testing.T) {
		created, err := m.Create(ctx, jobs.Anyone, "https://fixtures.invalid/destination-failure", ytdlp.Options{AudioOnly: true}, "")
		require.NoError(t, err)
		j := wait(t, created.ID)

		assert.Equal(t, jobs.StateFailed, j.State)
		assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
		assert.Equal(t, "fake: the connection dropped while writing <staging>/Title [yTdLpArR001].webm.part", j.Error)
		assert.NotContains(t, j.Error, "[download] Destination:", "yt-dlp's chatter stays out of the error text")
		assert.NotContains(t, j.Error, base)
		if resolved, err := filepath.EvalSymlinks(base); assert.NoError(t, err) {
			assert.NotContains(t, j.Error, resolved)
		}
	})
	staging := filepath.Join(dataDir, "staging")
	keep := map[string]string{
		filepath.Join(staging, ".ignore"): "a media server's file",
		filepath.Join(dataDir, "keep"):    "beside the staging folder",
	}
	for p, content := range keep {
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	const outsideText = "The file landed outside its download folder and was deleted. Check the server's filename templates."

	t.Run("file escaping a template folder", func(t *testing.T) {
		created, err := m.Create(ctx, jobs.Anyone, "https://fixtures.invalid/escape", ytdlp.Options{AudioOnly: true}, "")
		require.NoError(t, err)
		j := wait(t, created.ID)

		assert.Equal(t, jobs.StateFailed, j.State)
		assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
		assert.Equal(t, outsideText, j.Error)
		assert.NoDirExists(t, filepath.Join(staging, j.ID))
		assert.NoFileExists(t, filepath.Join(audioDir, "Escaped [escape].mp3"))
	})

	t.Run("file escaping the job folder", func(t *testing.T) {
		created, err := m.Create(ctx, jobs.Anyone, "https://fixtures.invalid/escape", ytdlp.Options{}, "")
		require.NoError(t, err)
		j := wait(t, created.ID)

		assert.Equal(t, jobs.StateFailed, j.State)
		assert.Equal(t, outsideText, j.Error)
		assert.NoFileExists(t, filepath.Join(staging, "Escaped [escape].mp4"))
		assert.NoDirExists(t, filepath.Join(staging, j.ID))
	})

	for p, content := range keep {
		b, err := os.ReadFile(p) //nolint:gosec // test temp folder.
		require.NoError(t, err)
		assert.Equal(t, content, string(b))
	}
}

func TestVideoNFOsFollowTheFilesSuffix(t *testing.T) {
	base := t.TempDir()
	dataDir := filepath.Join(base, "data")
	videoDir := filepath.Join(base, "video")
	require.NoError(t, os.MkdirAll(videoDir, 0o750))
	m, err := jobs.New(t.Context(), jobs.Deps{
		Runner:         ytdlp.Runner{Binary: filepath.Join(fakeDir, "yt-dlp"), KillGrace: time.Second},
		Stager:         files.Staging{Root: filepath.Join(dataDir, "staging")},
		StagingDir:     filepath.Join(dataDir, "staging"),
		Publisher:      files.Publisher{},
		Store:          jobstore.NewMemory(),
		DataDir:        dataDir,
		VideoDir:       videoDir,
		VideoTemplate:  audioTemplate,
		AudioTemplate:  audioTemplate,
		DenoPath:       filepath.Join(fakeDir, "deno"),
		MaxConcurrent:  1,
		ExpiryInterval: time.Minute,
		CrashAttempts:  3,
		Now:            (&clock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}).Now,
		NewID:          sequentialIDs(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Shutdown(context.WithoutCancel(t.Context())) })
	ctx := t.Context()
	const stem = "Short Test Video 7 At 15 Seconds [almHxrDJeuE]"
	run := func(t *testing.T, o ytdlp.Options) jobs.Job {
		t.Helper()
		created, err := m.Create(ctx, jobs.Anyone, "https://fixtures.invalid/video", o, "")
		require.NoError(t, err)
		var j jobs.Job
		require.Eventually(t, func() bool {
			j, err = m.Get(ctx, jobs.Anyone, created.ID)
			return err == nil && j.State.Terminal()
		}, 30*time.Second, 20*time.Millisecond)
		require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
		return j
	}
	savedNames := func(j jobs.Job) []string {
		var out []string
		for _, f := range j.Files {
			require.NotNil(t, f.SavedPath)
			out = append(out, string(f.Role)+" "+*f.SavedPath)
		}
		return out
	}

	first := run(t, ytdlp.Options{})
	assert.Equal(t, []string{"main " + stem + ".mp4", "nfo " + stem + ".nfo"}, savedNames(first))
	second := run(t, ytdlp.Options{})
	assert.Equal(t, []string{"main " + stem + " (2).mp4", "nfo " + stem + " (2).nfo"}, savedNames(second))

	nfo, err := os.ReadFile(filepath.Join(videoDir, stem+" (2).nfo")) //nolint:gosec // the path is under t.TempDir
	require.NoError(t, err)
	assert.Equal(t, `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>Short Test Video 7 At 15 Seconds</title>
  <plot>Test description.</plot>
  <premiered>2021-08-31</premiered>
  <studio>Test Uploader</studio>
  <uniqueid type="youtube" default="true">almHxrDJeuE</uniqueid>
</movie>
`, string(nfo))

	theirs := filepath.Join(videoDir, stem+" (3).nfo")
	require.NoError(t, os.WriteFile(theirs, []byte("the user's own"), 0o600))
	third := run(t, ytdlp.Options{})
	assert.Equal(t, []string{"main " + stem + " (3).mp4"}, savedNames(third))
	got, err := os.ReadFile(theirs) //nolint:gosec // the path is under t.TempDir
	require.NoError(t, err)
	assert.Equal(t, "the user's own", string(got))

	browser := run(t, ytdlp.Options{SaveToServer: new(false), DownloadToBrowser: new(true)})
	require.Len(t, browser.Files, 2)
	assert.Equal(t, jobs.FileRoleNFO, browser.Files[1].Role)
	assert.Equal(t, stem+".nfo", browser.Files[1].StagedPath)
	p, err := m.FilePath(ctx, jobs.Anyone, browser.ID, browser.Files[1].ID)
	require.NoError(t, err)
	staged, err := os.ReadFile(p) //nolint:gosec // the path comes from the manager under test
	require.NoError(t, err)
	assert.Equal(t, nfo, staged)

	noMeta := run(t, ytdlp.Options{EmbedMetadata: new(false)})
	assert.Equal(t, []string{"main " + stem + " (4).mp4"}, savedNames(noMeta))
}
