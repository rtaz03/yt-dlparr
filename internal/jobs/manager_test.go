package jobs_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const (
	testURL       = "https://fixtures.invalid/audio"
	audioTemplate = "%(title)s [%(id)s].%(ext)s"
	videoTemplate = "video/%(title)s.%(ext)s"
	stagedName    = "Title [x].mp3"
	denoPath      = "/opt/deno/bin/deno"
	waitFor       = 5 * time.Second
	tick          = 5 * time.Millisecond
)

func audioOptions() ytdlp.Options { return ytdlp.Options{AudioOnly: true} }

type runnerFunc func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result

func (f runnerFunc) Run(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
	return f(ctx, argv, on)
}

func stagingDir(argv []string) string {
	for _, a := range argv {
		if v, ok := strings.CutPrefix(a, "--paths="); ok {
			return v
		}
	}
	return ""
}

func stage(argv []string) (string, error) {
	p := filepath.Join(stagingDir(argv), stagedName)
	return p, os.WriteFile(p, []byte("fake mp3"), 0o600)
}

func floatPtr(f float64) *float64 { return new(f) }

var downloadEvents = []ytdlp.Event{
	ytdlp.ProgressEvent{Status: "downloading", Downloaded: floatPtr(10), Total: floatPtr(100), Format: "251"},
	ytdlp.ProgressEvent{Status: "downloading", Downloaded: floatPtr(50), Total: floatPtr(100), Format: "251"},
	ytdlp.ProgressEvent{Status: "finished", Downloaded: floatPtr(100), Total: floatPtr(100), Format: "251"},
}

func succeed() runnerFunc {
	return func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		for _, e := range downloadEvents {
			on(e)
		}
		on(ytdlp.PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"})
		on(ytdlp.PostprocessEvent{Status: "finished", Postprocessor: "ExtractAudio"})
		p, err := stage(argv)
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		on(ytdlp.FileEvent{Path: p})
		return ytdlp.Result{ExitCode: 101, Files: []string{p}}
	}
}

func returning(res ytdlp.Result) runnerFunc {
	return func(_ context.Context, _ []string, on func(ytdlp.Event)) ytdlp.Result {
		on(downloadEvents[0])
		return res
	}
}

type putLog struct {
	*jobstore.Memory
	mu   sync.Mutex
	puts map[string][]string
}

func (p *putLog) Put(ctx context.Context, r jobs.Record) error {
	entry := string(r.State)
	if r.Phase != nil {
		entry += "/" + string(*r.Phase)
	}
	p.mu.Lock()
	p.puts[r.ID] = append(p.puts[r.ID], entry)
	p.mu.Unlock()
	return p.Memory.Put(ctx, r)
}

func (p *putLog) of(id string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.puts[id])
}

type fakeStager struct {
	root    string
	err     error
	mu      sync.Mutex
	removed []string
	strays  []string

	strayLimits []string
}

func (s *fakeStager) Create(id string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	dir := filepath.Join(s.root, id)
	return dir, os.MkdirAll(dir, 0o750)
}

func (s *fakeStager) Remove(id string) error {
	s.mu.Lock()
	s.removed = append(s.removed, id)
	s.mu.Unlock()
	return os.RemoveAll(filepath.Join(s.root, id))
}

func (s *fakeStager) RemoveStray(path string, maxFolders int, exts []string) error {
	s.mu.Lock()
	s.strays = append(s.strays, path)
	s.strayLimits = append(s.strayLimits, fmt.Sprintf("%d %v", maxFolders, exts))
	s.mu.Unlock()
	return os.Remove(path)
}

func (s *fakeStager) strayPaths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.strays)
}

func (s *fakeStager) removedIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.removed)
}

type fakePublisher struct {
	err        error
	sidecarErr error
	calls      atomic.Int32
	sidecars   atomic.Int32
}

func (p *fakePublisher) PublishSidecar(_ context.Context, staged, _, saveDir, mainSaved string) (string, error) {
	p.sidecars.Add(1)
	if p.sidecarErr != nil {
		return "", p.sidecarErr
	}
	rel := strings.TrimSuffix(mainSaved, filepath.Ext(mainSaved)) + filepath.Ext(staged)
	dest := filepath.Join(saveDir, rel)
	if _, err := os.Lstat(dest); err == nil {
		return "", files.ErrSidecarExists
	}
	return rel, os.Rename(staged, dest)
}

func (p *fakePublisher) Publish(_ context.Context, staged, _, saveDir string, _ func(int64, int64)) (string, error) {
	p.calls.Add(1)
	if p.err != nil {
		return "", p.err
	}
	rel := filepath.Base(staged)
	return rel, os.Rename(staged, filepath.Join(saveDir, rel))
}

func sequentialIDs() func() string {
	var n atomic.Int64
	return func() string { return fmt.Sprintf("job-%d", n.Add(1)) }
}

type clock struct {
	mu   sync.Mutex
	now  time.Time
	step time.Duration
}

func newClock() *clock {
	return &clock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC), step: time.Second}
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(c.step)
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (c *clock) Freeze() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.step = 0
}

type fakeTimer struct {
	d       time.Duration
	fn      func()
	stopped atomic.Bool
}

type fakeTimers struct {
	armed chan *fakeTimer
}

func newFakeTimers() *fakeTimers { return &fakeTimers{armed: make(chan *fakeTimer, 16)} }

func (f *fakeTimers) AfterFunc(d time.Duration, fn func()) func() bool {
	t := &fakeTimer{d: d, fn: fn}
	f.armed <- t
	return func() bool { return !t.stopped.Swap(true) }
}

func (f *fakeTimers) next(t *testing.T) *fakeTimer {
	t.Helper()
	select {
	case tm := <-f.armed:
		return tm
	case <-time.After(waitFor):
		require.FailNow(t, "no timer was armed")
		return nil
	}
}

type harness struct {
	m          *jobs.Manager
	store      *putLog
	stager     *fakeStager
	pub        *fakePublisher
	logs       *testutil.SyncBuffer
	clock      *clock
	timers     *fakeTimers
	ticks      chan time.Time
	tickD      atomic.Int64
	dataDir    string
	stagingDir string
	audioDir   string
}

func newHarness(t *testing.T, r jobs.Runner, tweaks ...func(*jobs.Deps)) *harness {
	t.Helper()
	base := t.TempDir()
	h := &harness{
		store:      &putLog{Memory: jobstore.NewMemory(), puts: map[string][]string{}},
		pub:        &fakePublisher{},
		logs:       &testutil.SyncBuffer{},
		clock:      newClock(),
		timers:     newFakeTimers(),
		ticks:      make(chan time.Time),
		dataDir:    filepath.Join(base, "data"),
		stagingDir: filepath.Join(base, "media", ".staging"),
		audioDir:   filepath.Join(base, "audio"),
	}
	h.stager = &fakeStager{root: h.stagingDir}
	require.NoError(t, os.MkdirAll(h.audioDir, 0o750))
	d := jobs.Deps{
		Runner:           r,
		Stager:           h.stager,
		Publisher:        h.pub,
		Store:            h.store,
		DataDir:          h.dataDir,
		StagingDir:       h.stagingDir,
		AudioDir:         h.audioDir,
		VideoTemplate:    videoTemplate,
		AudioTemplate:    audioTemplate,
		DenoPath:         denoPath,
		MaxConcurrent:    2,
		Cookies:          cookies.Jar{Dir: filepath.Join(h.dataDir, "cookies")},
		StagingTTL:       24 * time.Hour,
		ExpiryInterval:   time.Minute,
		CrashAttempts:    3,
		ProgressThrottle: 500 * time.Millisecond,
		AfterFunc:        h.timers.AfterFunc,
		Tick: func(d time.Duration) (<-chan time.Time, func()) {
			h.tickD.Store(int64(d))
			return h.ticks, func() {}
		},
		Now:    h.clock.Now,
		NewID:  sequentialIDs(),
		Logger: slog.New(slog.NewTextHandler(h.logs, nil)),
	}
	for _, tw := range tweaks {
		tw(&d)
	}
	m, err := jobs.New(t.Context(), d)
	require.NoError(t, err)
	h.m = m
	t.Cleanup(func() { _ = h.m.Shutdown(context.WithoutCancel(t.Context())) })
	return h
}

func (h *harness) create(t *testing.T, o ytdlp.Options) jobs.Job {
	t.Helper()
	j, err := h.m.Create(t.Context(), jobs.Anyone, testURL, o, "")
	require.NoError(t, err)
	return j
}

func (h *harness) wait(t *testing.T, id string, ok func(jobs.Job) bool) jobs.Job {
	t.Helper()
	var j jobs.Job
	require.Eventually(t, func() bool {
		var err error
		j, err = h.m.Get(t.Context(), jobs.Anyone, id)
		return err == nil && ok(j)
	}, waitFor, tick)
	return j
}

func (h *harness) flushedPuts(t *testing.T, id string) []string {
	t.Helper()
	require.NoError(t, h.m.Shutdown(t.Context()))
	return h.store.of(id)
}

func (h *harness) waitTerminal(t *testing.T, id string) jobs.Job {
	t.Helper()
	return h.wait(t, id, func(j jobs.Job) bool { return j.State.Terminal() })
}

func assertStorageErrorHidesPaths(t *testing.T, h *harness, j jobs.Job, detail string) {
	t.Helper()
	assert.Equal(t, "Couldn't save the file. Check the server log for details.", j.Error)
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeStorageFailed}, j.ErrorMessage)
	assert.NotContains(t, j.Error, "/")
	assert.NotContains(t, j.Error, string(filepath.Separator))
	for _, dir := range []string{h.dataDir, h.audioDir, h.stagingDir} {
		assert.NotContains(t, j.Error, dir)
	}
	assert.Contains(t, h.logs.String(), detail)
	assert.Contains(t, h.logs.String(), h.stagingDir)
}

func inState(s jobs.State) func(jobs.Job) bool {
	return func(j jobs.Job) bool { return j.State == s }
}

func TestCreateReturnsQueuedJob(t *testing.T) {
	block := make(chan struct{})
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		<-block
		return ytdlp.Result{ExitCode: 1}
	}))
	defer close(block)

	j := h.create(t, audioOptions())

	assert.Equal(t, jobs.Job{
		ID:        "job-1",
		URL:       testURL,
		Kind:      ytdlp.KindAudio,
		Options:   j.Options,
		State:     jobs.StateQueued,
		CreatedAt: j.CreatedAt,
		Files:     []jobs.File{},
	}, j, "the ID comes from Deps.NewID")
	assert.False(t, j.CreatedAt.IsZero())
	require.NotNil(t, j.Options.SaveToServer, "defaults are applied")
	assert.True(t, *j.Options.SaveToServer)
	assert.Equal(t, "mp3", j.Options.AudioFormat)
}

func TestCompletedAudioJob(t *testing.T) {
	var argv []string
	inner := succeed()
	h := newHarness(t, runnerFunc(func(ctx context.Context, a []string, on func(ytdlp.Event)) ytdlp.Result {
		argv = a
		return inner(ctx, a, on)
	}))

	id := h.create(t, audioOptions()).ID
	j := h.waitTerminal(t, id)

	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	assert.Nil(t, j.Phase)
	assert.Nil(t, j.Progress)
	assert.Empty(t, j.Error)
	assert.Empty(t, j.ErrorCode)
	require.NotNil(t, j.StartedAt)
	require.NotNil(t, j.FinishedAt)
	assert.True(t, j.FinishedAt.After(*j.StartedAt))
	require.Len(t, j.Files, 1)
	f := j.Files[0]
	assert.NotEmpty(t, f.ID)
	assert.Equal(t, stagedName, f.Name)
	assert.Equal(t, int64(len("fake mp3")), f.Size)
	require.NotNil(t, f.SavedPath)
	assert.Equal(t, stagedName, *f.SavedPath)
	assert.FileExists(t, filepath.Join(h.audioDir, stagedName))

	stagingDir := filepath.Join(h.stagingDir, id)
	assert.Equal(t, ytdlp.BuildArgv(ytdlp.ArgvConfig{
		StagingDir: stagingDir,
		CacheDir:   filepath.Join(h.dataDir, "cache", "yt-dlp"),
		DenoPath:   denoPath,
		Template:   audioTemplate,
	}, j.Options, testURL), argv)

	assert.Equal(t, []string{
		"queued", "running/downloading", "running/postprocessing", "running/saving", "completed",
	}, h.flushedPuts(t, id), "one Put per state or phase change, none for progress")
	stored, err := h.store.Get(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, j.Record, stored)
	assert.Equal(t, []string{id}, h.stager.removedIDs(), "staging is removed after publishing")

	path, err := h.m.FilePath(t.Context(), jobs.Anyone, id, f.ID)
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(filepath.Join(h.audioDir, stagedName))
	require.NoError(t, err)
	assert.Equal(t, want, path)
}

func TestRestrictFilenamesAndVideoTemplate(t *testing.T) {
	var argv []string
	h := newHarness(t, runnerFunc(func(_ context.Context, a []string, _ func(ytdlp.Event)) ytdlp.Result {
		argv = a
		return ytdlp.Result{ExitCode: 1}
	}), func(d *jobs.Deps) { d.RestrictFilenames = true })

	h.waitTerminal(t, h.create(t, audioOptions()).ID)

	assert.Contains(t, argv, "--restrict-filenames")
	assert.Contains(t, argv, "--output="+audioTemplate)
}

func TestProgressIsLiveButNotStored(t *testing.T) {
	step := make(chan struct{})
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(downloadEvents[0])
		on(downloadEvents[1])
		<-step
		on(ytdlp.PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"})
		<-step
		p, err := stage(argv)
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		return ytdlp.Result{ExitCode: 0, Files: []string{p}}
	}))

	id := h.create(t, audioOptions()).ID
	j := h.wait(t, id, func(j jobs.Job) bool {
		return j.Progress != nil && j.Progress.Percent != nil && *j.Progress.Percent == 50
	})
	require.NotNil(t, j.Phase)
	assert.Equal(t, jobs.PhaseDownloading, *j.Phase)
	assert.Equal(t, id, j.Progress.JobID)
	assert.Equal(t, "downloading", j.Progress.Phase)
	require.NotNil(t, j.Progress.TotalBytes)
	assert.Equal(t, int64(100), *j.Progress.TotalBytes)
	assert.Equal(t, []string{"queued", "running/downloading"}, h.store.of(id))

	step <- struct{}{}
	j = h.wait(t, id, func(j jobs.Job) bool { return j.Phase != nil && *j.Phase == jobs.PhasePostprocessing })
	require.NotNil(t, j.Progress)
	assert.Equal(t, "postprocessing", j.Progress.Phase)

	step <- struct{}{}
	j = h.waitTerminal(t, id)
	assert.Equal(t, jobs.StateCompleted, j.State)
	assert.Nil(t, j.Progress)
}

const errOutsideText = "The file landed outside its download folder and was deleted. Check the server's filename templates."

func writeAbove(argv []string) (string, error) {
	p := filepath.Join(filepath.Dir(stagingDir(argv)), stagedName)
	return p, os.WriteFile(p, []byte("stray"), 0o600)
}

func escaping() runnerFunc {
	return func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(downloadEvents[0])
		if err := os.MkdirAll(stagingDir(argv), 0o750); err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		p, err := writeAbove(argv)
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		return ytdlp.Result{ExitCode: 101, Files: []string{p}}
	}
}

func TestFileOutsideTheOutputFolderFailsAndIsRemoved(t *testing.T) {
	h := newHarness(t, escaping())
	j := h.waitTerminal(t, h.create(t, ytdlp.Options{}).ID)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
	assert.Equal(t, errOutsideText, j.Error)
	assert.Empty(t, j.Files)
	assert.Zero(t, h.pub.calls.Load())
	assert.Contains(t, h.stager.removedIDs(), j.ID)
	assert.NoDirExists(t, filepath.Join(h.stagingDir, j.ID))
}

func TestFileOutsideTheJobFolderFailsAndIsRemovedThroughTheStager(t *testing.T) {
	h := newHarness(t, escaping())
	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, errOutsideText, j.Error)
	stray := filepath.Join(h.stagingDir, stagedName)
	assert.Equal(t, []string{stray}, h.stager.strayPaths())
	h.stager.mu.Lock()
	assert.Equal(t, []string{"0 [.mp3]"}, h.stager.strayLimits, "the audio template has no folders")
	h.stager.mu.Unlock()
	assert.NoFileExists(t, stray)
	assert.Zero(t, h.pub.calls.Load())
}

func TestFailedJobs(t *testing.T) {
	cases := []struct {
		name      string
		res       ytdlp.Result
		maxSize   string
		socks     bool
		wantError string
	}{
		{
			name:      "yt-dlp error",
			res:       ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: [youtube] x: This video is unavailable"},
			wantError: "ERROR: [youtube] x: This video is unavailable",
		},
		{
			name: "second file",
			res: ytdlp.Result{
				ExitCode: 101, Files: []string{"/s/a.mp3", "/s/b.mp3"},
				Err: ytdlp.ErrMultipleFiles,
			},
			wantError: "yt-dlp reported more than one file.",
		},
		{
			name:      "exit 0 without a file",
			res:       ytdlp.Result{ExitCode: 0, Err: ytdlp.ErrNoFile},
			wantError: "yt-dlp finished without a file.",
		},
		{
			name:      "exit 101 without a file and a size limit",
			res:       ytdlp.Result{ExitCode: 101, Err: ytdlp.ErrNoFile, ErrorText: "[download] File is larger than max-filesize"},
			maxSize:   "50M",
			wantError: "Nothing was downloaded. The file is probably larger than the server's limit (50M).",
		},
		{
			name:      "live stream skipped through a socks proxy",
			res:       ytdlp.Result{ExitCode: 0, Err: ytdlp.ErrNoFile, LiveSkipped: true},
			maxSize:   "50M",
			socks:     true,
			wantError: "Live streams can't go through a SOCKS proxy.",
		},
		{
			name:      "size limit through a socks proxy",
			res:       ytdlp.Result{ExitCode: 101, Err: ytdlp.ErrNoFile},
			maxSize:   "50M",
			socks:     true,
			wantError: "Nothing was downloaded. The file is probably larger than the server's limit (50M).",
		},
		{
			name:      "no file without the live filter",
			res:       ytdlp.Result{ExitCode: 0, Err: ytdlp.ErrNoFile},
			wantError: "yt-dlp finished without a file.",
		},
		{
			name:      "non-zero exit without error text",
			res:       ytdlp.Result{ExitCode: 2},
			wantError: "yt-dlp exited with code 2.",
		},
		{
			name:      "could not start",
			res:       ytdlp.Result{ExitCode: -1, Err: errors.New("fork/exec: no such file")},
			wantError: "yt-dlp couldn't run.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, returning(tc.res), func(d *jobs.Deps) {
				d.MaxFilesize = tc.maxSize
				d.Network.Proxied, d.Network.SOCKS = tc.socks, tc.socks
			})
			id := h.create(t, audioOptions()).ID
			j := h.waitTerminal(t, id)

			assert.Equal(t, jobs.StateFailed, j.State)
			assert.Equal(t, tc.wantError, j.Error)
			assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
			assert.Nil(t, j.Phase)
			assert.Nil(t, j.Progress)
			assert.NotNil(t, j.FinishedAt)
			assert.Empty(t, j.Files)
			assert.Zero(t, h.pub.calls.Load())
			assert.Equal(t, []string{"queued", "running/downloading", "failed"}, h.flushedPuts(t, id))
			assert.Equal(t, []string{id}, h.stager.removedIDs())
		})
	}
}

func TestMissingReportedFileIsAYtDlpFailure(t *testing.T) {
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, _ func(ytdlp.Event)) ytdlp.Result {
		return ytdlp.Result{ExitCode: 0, Files: []string{filepath.Join(stagingDir(argv), stagedName)}}
	}))

	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, "yt-dlp's file is missing.", j.Error)
	assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
}

func TestStagingFailureFailsJob(t *testing.T) {
	ran := false
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		ran = true
		return ytdlp.Result{}
	}))
	h.stager.err = fmt.Errorf("mkdir %s: no space left on device", filepath.Join(h.stagingDir, "job-1"))

	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeStorage, j.ErrorCode)
	assertStorageErrorHidesPaths(t, h, j, "no space left on device")
	assert.False(t, ran)
}

func TestPublishFailureFailsJobAndKeepsStaging(t *testing.T) {
	h := newHarness(t, succeed())
	h.pub.err = fmt.Errorf("rename %s %s: permission denied",
		filepath.Join(h.stagingDir, "job-1", stagedName), filepath.Join(h.audioDir, stagedName))

	id := h.create(t, audioOptions()).ID
	j := h.waitTerminal(t, id)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeStorage, j.ErrorCode)
	assertStorageErrorHidesPaths(t, h, j, "permission denied")
	assert.Empty(t, j.Files)
	assert.Equal(t, []string{
		"queued", "running/downloading", "running/postprocessing", "running/saving", "failed",
	}, h.flushedPuts(t, id))
	assert.Empty(t, h.stager.removedIDs(), "the staged file stays until the job is removed")
	assert.FileExists(t, filepath.Join(h.stagingDir, id, stagedName))
}

func TestNotSavedToServerStaysInStaging(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.AudioDir = "" })

	id := h.create(t, audioOptions()).ID
	j := h.waitTerminal(t, id)

	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	require.NotNil(t, j.Options.SaveToServer)
	assert.False(t, *j.Options.SaveToServer)
	require.Len(t, j.Files, 1)
	assert.Nil(t, j.Files[0].SavedPath)
	assert.Equal(t, stagedName, j.Files[0].Name)
	assert.Zero(t, h.pub.calls.Load())
	assert.Empty(t, h.stager.removedIDs())
	assert.Equal(t, []string{"queued", "running/downloading", "running/postprocessing", "completed"}, h.flushedPuts(t, id))

	path, err := h.m.FilePath(t.Context(), jobs.Anyone, id, j.Files[0].ID)
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(filepath.Join(h.stagingDir, id, stagedName))
	require.NoError(t, err)
	assert.Equal(t, want, path)
}

func TestExplicitSaveToServerFalse(t *testing.T) {
	h := newHarness(t, succeed())
	no := false
	o := audioOptions()
	o.SaveToServer = &no

	j := h.waitTerminal(t, h.create(t, o).ID)

	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	assert.Nil(t, j.Files[0].SavedPath)
	assert.Zero(t, h.pub.calls.Load())
	assert.NoFileExists(t, filepath.Join(h.audioDir, stagedName))
}

func TestFilePathErrors(t *testing.T) {
	h := newHarness(t, succeed())
	ctx := t.Context()
	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)
	require.Equal(t, jobs.StateCompleted, j.State)

	_, err := h.m.FilePath(ctx, jobs.Anyone, "no-such-job", j.Files[0].ID)
	require.ErrorIs(t, err, jobs.ErrNotFound)
	_, err = h.m.FilePath(ctx, jobs.Anyone, j.ID, "no-such-file")
	require.ErrorIs(t, err, jobs.ErrNotFound)

	require.NoError(t, os.Remove(filepath.Join(h.audioDir, stagedName)))
	_, err = h.m.FilePath(ctx, jobs.Anyone, j.ID, j.Files[0].ID)
	require.ErrorIs(t, err, jobs.ErrMissing)

	require.NoError(t, os.Mkdir(filepath.Join(h.audioDir, stagedName), 0o750))
	_, err = h.m.FilePath(ctx, jobs.Anyone, j.ID, j.Files[0].ID)
	require.ErrorIs(t, err, jobs.ErrMissing, "a folder in the file's place")
}

func TestFilePathRefusesEscape(t *testing.T) {
	h := newHarness(t, succeed())
	ctx := t.Context()
	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)
	require.Equal(t, jobs.StateCompleted, j.State)

	saved := filepath.Join(h.audioDir, stagedName)
	outside := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
	require.NoError(t, os.Remove(saved))
	require.NoError(t, os.Symlink(outside, saved))

	_, err := h.m.FilePath(ctx, jobs.Anyone, j.ID, j.Files[0].ID)
	require.ErrorIs(t, err, jobs.ErrMissing)
}

func TestFilePathRefusesAJobIDThatLeavesStaging(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) {
		d.AudioDir = ""
		d.NewID = func() string { return ".." }
	})
	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)
	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	require.FileExists(t, filepath.Join(filepath.Dir(h.stagingDir), stagedName))

	_, err := h.m.FilePath(t.Context(), jobs.Anyone, j.ID, j.Files[0].ID)
	require.ErrorIs(t, err, jobs.ErrMissing)
}

func TestFilePathWhileRunning(t *testing.T) {
	block := make(chan struct{})
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		<-block
		return ytdlp.Result{ExitCode: 1}
	}))
	defer close(block)
	j := h.create(t, audioOptions())

	_, err := h.m.FilePath(t.Context(), jobs.Anyone, j.ID, "any")
	assert.ErrorIs(t, err, jobs.ErrNotFound)
}

func TestCreateValidation(t *testing.T) {
	h := newHarness(t, succeed())

	_, err := h.m.Create(t.Context(), jobs.Anyone, "ftp://example.com/x", ytdlp.Options{SubtitleLangs: "!"}, "")

	var verr *jobs.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeURLNotHTTP}, verr.Fields["url"])
	assert.Equal(t, "Enter a full http:// or https:// URL.", verr.Fields["url"].Detail())
	assert.Contains(t, verr.Fields, "subtitleLangs", "option errors are reported with the URL error")
	assert.Empty(t, h.m.List(t.Context(), jobs.Anyone))
	all, err := h.store.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestCreateValidationUsesSaveFolders(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.AudioDir = "" })
	yes := true
	o := audioOptions()
	o.SaveToServer = &yes

	_, err := h.m.Create(t.Context(), jobs.Anyone, testURL, o, "")

	var verr *jobs.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Contains(t, verr.Fields, "saveToServer")
}

func TestCreateTrimsURL(t *testing.T) {
	h := newHarness(t, succeed())
	j, err := h.m.Create(t.Context(), jobs.Anyone, "  "+testURL+"\n", audioOptions(), "")
	require.NoError(t, err)
	assert.Equal(t, testURL, j.URL)
}

func TestMaxConcurrentAndFIFO(t *testing.T) {
	var running, peak atomic.Int32
	release := make(chan struct{})
	entered := make(chan struct{}, 4)
	var mu sync.Mutex
	var order []string
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, _ func(ytdlp.Event)) ytdlp.Result {
		mu.Lock()
		order = append(order, filepath.Base(stagingDir(argv)))
		mu.Unlock()
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		entered <- struct{}{}
		<-release
		running.Add(-1)
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}))

	var ids []string
	for range 4 {
		ids = append(ids, h.create(t, audioOptions()).ID)
	}
	<-entered
	<-entered
	for i, want := range []jobs.State{jobs.StateRunning, jobs.StateRunning, jobs.StateQueued, jobs.StateQueued} {
		j, err := h.m.Get(t.Context(), jobs.Anyone, ids[i])
		require.NoError(t, err)
		assert.Equal(t, want, j.State, "job %d", i)
	}
	assert.Equal(t, int32(2), running.Load())

	close(release)
	done := make([]jobs.Job, len(ids))
	for i, id := range ids {
		done[i] = h.waitTerminal(t, id)
		assert.Equal(t, jobs.StateFailed, done[i].State)
	}
	assert.Equal(t, int32(2), peak.Load())
	mu.Lock()
	defer mu.Unlock()
	assert.ElementsMatch(t, ids[:2], order[:2])
	assert.ElementsMatch(t, ids[2:], order[2:])
	require.NotNil(t, done[2].StartedAt)
	require.NotNil(t, done[3].StartedAt)
	assert.True(t, done[2].StartedAt.Before(*done[3].StartedAt), "queued jobs start in creation order")
}

func TestListBreaksCreatedAtTiesByIDDescending(t *testing.T) {
	block := make(chan struct{})
	ids := []string{"job-b", "job-a", "job-c"}
	var n atomic.Int32
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		<-block
		return ytdlp.Result{ExitCode: 1}
	}), func(d *jobs.Deps) {
		at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
		d.Now = func() time.Time { return at }
		d.NewID = func() string { return ids[n.Add(1)-1] }
		d.MaxConcurrent = 1
	})
	defer close(block)
	for range ids {
		h.create(t, audioOptions())
	}

	var got []string
	for _, j := range h.m.List(t.Context(), jobs.Anyone) {
		got = append(got, j.ID)
	}
	assert.Equal(t, []string{"job-c", "job-b", "job-a"}, got)
	stored, err := h.store.List(t.Context())
	require.NoError(t, err)
	var storedIDs []string
	for _, r := range stored {
		storedIDs = append(storedIDs, r.ID)
	}
	assert.Equal(t, got, storedIDs, "the manager and the store agree")
}

func TestListNewestFirstAndGet(t *testing.T) {
	block := make(chan struct{})
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		<-block
		return ytdlp.Result{ExitCode: 1}
	}))
	defer close(block)
	ctx := t.Context()

	var ids []string
	for range 3 {
		ids = append(ids, h.create(t, audioOptions()).ID)
	}

	var got []string
	for _, j := range h.m.List(ctx, jobs.Anyone) {
		got = append(got, j.ID)
	}
	assert.Equal(t, []string{ids[2], ids[1], ids[0]}, got)

	j, err := h.m.Get(ctx, jobs.Anyone, ids[1])
	require.NoError(t, err)
	assert.Equal(t, ids[1], j.ID)
	_, err = h.m.Get(ctx, jobs.Anyone, "unknown")
	assert.ErrorIs(t, err, jobs.ErrNotFound)
}

func TestReturnedJobsAreCopies(t *testing.T) {
	h := newHarness(t, succeed())
	ctx := t.Context()
	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)

	*j.Files[0].SavedPath = "changed"
	*j.Options.SaveToServer = false
	j.Files[0].Name = "changed"

	again, err := h.m.Get(ctx, jobs.Anyone, j.ID)
	require.NoError(t, err)
	assert.Equal(t, stagedName, *again.Files[0].SavedPath)
	assert.True(t, *again.Options.SaveToServer)
	assert.Equal(t, stagedName, again.Files[0].Name)
}

func TestEventJobsAreCopies(t *testing.T) {
	h := newHarness(t, succeed())
	events := h.subscribe(t)
	id := h.create(t, audioOptions()).ID
	h.waitTerminal(t, id)

	for {
		ev := nextEvent(t, events)
		if ev.Kind != jobs.EventJob || ev.Job.State != jobs.StateCompleted {
			continue
		}
		*ev.Job.Files[0].SavedPath = "changed"
		*ev.Job.Options.SaveToServer = false
		break
	}
	again, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, stagedName, *again.Files[0].SavedPath)
	assert.True(t, *again.Options.SaveToServer)
}

func TestConcurrentCreateListGet(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.MaxConcurrent = 3 })
	ctx := t.Context()

	var wg sync.WaitGroup
	idc := make(chan string, 40)
	for range 8 {
		wg.Go(func() {
			for range 5 {
				j, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
				if err != nil {
					assert.Failf(t, "create failed", "%v", err)
					return
				}
				idc <- j.ID
				_ = h.m.List(ctx, jobs.Anyone)
				_, err = h.m.Get(ctx, jobs.Anyone, j.ID)
				assert.NoError(t, err)
			}
		})
	}
	wg.Wait()
	close(idc)
	for id := range idc {
		assert.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)
	}
	assert.Len(t, h.m.List(ctx, jobs.Anyone), 40)
}

func TestShutdownRequeuesRunningJobsBecauseAttemptsCountCrashRecoveriesOnly(t *testing.T) {
	started := make(chan struct{}, 1)
	h := newHarness(t, runnerFunc(func(ctx context.Context, _ []string, on func(ytdlp.Event)) ytdlp.Result {
		on(downloadEvents[0])
		started <- struct{}{}
		<-ctx.Done()
		return ytdlp.Result{ExitCode: -1, Err: ctx.Err()}
	}), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	ctx := t.Context()

	running := h.create(t, audioOptions()).ID
	queued := h.create(t, audioOptions()).ID
	<-started

	require.NoError(t, h.m.Shutdown(ctx))

	j, err := h.m.Get(ctx, jobs.Anyone, running)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateQueued, j.State)
	assert.Zero(t, j.Attempts, "a clean shutdown keeps attempts")
	assert.Nil(t, j.Phase)
	assert.Nil(t, j.Progress)
	assert.Nil(t, j.StartedAt)
	assert.Empty(t, j.Error)
	assert.Equal(t, []string{"queued", "running/downloading", "queued"}, h.store.of(running))
	assert.Equal(t, []string{running}, h.stager.removedIDs())

	q, err := h.m.Get(ctx, jobs.Anyone, queued)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateQueued, q.State, "nothing is dispatched during shutdown")

	_, err = h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.ErrorIs(t, err, jobs.ErrShuttingDown)
	require.NoError(t, h.m.Shutdown(ctx), "a second Shutdown is harmless")
}

func TestShutdownHonoursDeadline(t *testing.T) {
	block := make(chan struct{})
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		<-block
		return ytdlp.Result{ExitCode: -1}
	}))
	defer close(block)
	h.wait(t, h.create(t, audioOptions()).ID, inState(jobs.StateRunning))

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	assert.ErrorIs(t, h.m.Shutdown(ctx), context.DeadlineExceeded)
}

func TestStoreErrorsAreLoggedNotFatal(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Store = failingStore{jobstore.NewMemory()} })
	j := h.waitTerminal(t, h.create(t, audioOptions()).ID)
	assert.Equal(t, jobs.StateCompleted, j.State)
}

type failingStore struct{ jobs.Store }

func (failingStore) Put(context.Context, jobs.Record) error {
	return fmt.Errorf("disk full")
}

func TestLateProgressNeverMovesPostprocessingBack(t *testing.T) {
	paused := make(chan struct{})
	resume := make(chan struct{})
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(downloadEvents[0])
		on(ytdlp.PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"})
		on(downloadEvents[2])
		paused <- struct{}{}
		<-resume
		on(ytdlp.ProgressEvent{Status: "downloading", Downloaded: floatPtr(5), Total: floatPtr(100), Format: "140"})
		on(ytdlp.PostprocessEvent{Status: "started", Postprocessor: "Merger"})
		on(ytdlp.ProgressEvent{Status: "finished", Downloaded: floatPtr(100), Total: floatPtr(100), Format: "140"})
		p, err := stage(argv)
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		return ytdlp.Result{ExitCode: 0, Files: []string{p}}
	}))

	id := h.create(t, audioOptions()).ID
	<-paused
	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	require.NotNil(t, j.Phase)
	assert.Equal(t, jobs.PhasePostprocessing, *j.Phase, "a late progress line of the same pass")
	require.NotNil(t, j.Progress)
	assert.Equal(t, "postprocessing", j.Progress.Phase)
	assert.Equal(t, 1, j.Progress.Pass)
	assert.Equal(t, []string{"queued", "running/downloading", "running/postprocessing"}, h.store.of(id))

	close(resume)
	j = h.waitTerminal(t, id)
	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	assert.Equal(t, []string{
		"queued", "running/downloading", "running/postprocessing",
		"running/downloading", "running/postprocessing", "running/saving", "completed",
	}, h.flushedPuts(t, id), "a new pass returns to downloading once")
}

type blockingStore struct {
	*jobstore.Memory
	armed   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (s *blockingStore) Put(ctx context.Context, r jobs.Record) error {
	if s.armed.Load() {
		s.entered <- struct{}{}
		<-s.release
	}
	return s.Memory.Put(ctx, r)
}

func TestStoreWritesDoNotHoldTheJobLock(t *testing.T) {
	store := &blockingStore{Memory: jobstore.NewMemory(), entered: make(chan struct{}, 8), release: make(chan struct{})}
	start := make(chan struct{})
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		<-start
		for _, e := range downloadEvents {
			on(e)
		}
		on(ytdlp.PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"})
		p, err := stage(argv)
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		return ytdlp.Result{ExitCode: 0, Files: []string{p}}
	}), func(d *jobs.Deps) { d.Store = store; d.AudioDir = "" })

	id := h.create(t, audioOptions()).ID
	store.armed.Store(true)
	close(start)
	<-store.entered

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = h.m.List(t.Context(), jobs.Anyone)
		j, err := h.m.Get(t.Context(), jobs.Anyone, id)
		assert.NoError(t, err)
		if assert.NotNil(t, j.Phase) {
			assert.Equal(t, jobs.PhasePostprocessing, *j.Phase)
		}
	}()
	select {
	case <-done:
	case <-time.After(waitFor):
		close(store.release)
		require.Fail(t, "List or Get blocked behind a store write")
	}

	shutdown := make(chan error, 1)
	go func() { shutdown <- h.m.Shutdown(context.WithoutCancel(t.Context())) }()
	select {
	case err := <-shutdown:
		require.Failf(t, "Shutdown returned before the pending write", "err: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	store.armed.Store(false)
	close(store.release)
	require.NoError(t, <-shutdown)

	stored, err := store.Get(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateCompleted, stored.State, "Shutdown flushes the final write")
}

func TestStagingPathIsHiddenInYtDlpError(t *testing.T) {
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, _ func(ytdlp.Event)) ytdlp.Result {
		dir := stagingDir(argv)
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		return ytdlp.Result{ExitCode: 1, ErrorText: strings.Join([]string{
			"[download] Destination: " + dir + "/Title [x].webm",
			"ERROR: Postprocessing: could not write " + resolved + "/Title [x].mp3",
		}, "\n")}
	}))

	id := h.create(t, audioOptions()).ID
	j := h.waitTerminal(t, id)

	dir := filepath.Join(h.stagingDir, id)
	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, "[download] Destination: <staging>/Title [x].webm\nERROR: Postprocessing: could not write <staging>/Title [x].mp3", j.Error)
	assert.NotContains(t, j.Error, h.dataDir)
	assert.NotContains(t, j.Error, dir)
}

func TestRetryShowsInProgressUntilTheNextProgressLine(t *testing.T) {
	step := make(chan struct{})
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(ytdlp.RetryEvent{Attempt: 1, Max: 3})
		<-step
		on(downloadEvents[0])
		on(ytdlp.RetryEvent{Attempt: 2, Max: 3})
		<-step
		on(downloadEvents[1])
		<-step
		return ytdlp.Result{ExitCode: 1}
	}))
	events, unsubscribe := h.m.Subscribe(jobs.Anyone)
	defer unsubscribe()

	id := h.create(t, audioOptions()).ID
	j := h.wait(t, id, func(j jobs.Job) bool { return j.Progress != nil && j.Progress.Retry != nil })
	assert.Equal(t, &ytdlp.Retry{Attempt: 1, Max: 3}, j.Progress.Retry, "a retry before any progress line")
	assert.Equal(t, "downloading", j.Progress.Phase)
	assert.Nil(t, j.Progress.Percent)
	assert.Equal(t, 1, j.Progress.Pass)

	step <- struct{}{}
	j = h.wait(t, id, func(j jobs.Job) bool {
		return j.Progress != nil && j.Progress.Retry != nil && j.Progress.Retry.Attempt == 2
	})
	require.NotNil(t, j.Progress.Percent, "a retry keeps the last progress")
	assert.InDelta(t, 10.0, *j.Progress.Percent, 0)

	step <- struct{}{}
	j = h.wait(t, id, func(j jobs.Job) bool {
		return j.Progress != nil && j.Progress.Percent != nil && *j.Progress.Percent == 50
	})
	assert.Nil(t, j.Progress.Retry, "the next progress line clears the retry")
	close(step)
	h.waitTerminal(t, id)

	var retries []ytdlp.Retry
	for ev := range events {
		if ev.Kind == jobs.EventProgress && ev.Progress.Retry != nil {
			retries = append(retries, *ev.Progress.Retry)
		}
		if ev.Kind == jobs.EventJob && ev.Job.State.Terminal() {
			break
		}
	}
	assert.Equal(t, []ytdlp.Retry{{Attempt: 1, Max: 3}, {Attempt: 2, Max: 3}}, retries)
}
