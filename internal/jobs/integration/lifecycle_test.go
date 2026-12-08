package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const cookieSentinel = "SENTINEL-COOKIE-d4e5f6"

type lifecycle struct {
	m          *jobs.Manager
	dataDir    string
	stagingDir string
	audioDir   string
	timers     chan func()
}

func newLifecycle(t *testing.T, tweak func(*jobs.Deps)) *lifecycle {
	t.Helper()
	bin := fakeDir
	base := t.TempDir()
	l := &lifecycle{
		dataDir:    filepath.Join(base, "data"),
		stagingDir: filepath.Join(base, "media", ".yt-dlparr-staging"),
		audioDir:   filepath.Join(base, "media", "audio"),
		timers:     make(chan func(), 4),
	}
	require.NoError(t, os.MkdirAll(l.audioDir, 0o750))
	d := jobs.Deps{
		Runner:         ytdlp.Runner{Binary: filepath.Join(bin, "yt-dlp"), KillGrace: time.Second},
		Stager:         files.Staging{Root: l.stagingDir},
		Publisher:      files.Publisher{},
		Store:          jobstore.NewMemory(),
		Cookies:        cookies.Jar{Dir: filepath.Join(l.dataDir, "cookies")},
		DataDir:        l.dataDir,
		StagingDir:     l.stagingDir,
		AudioDir:       l.audioDir,
		VideoTemplate:  audioTemplate,
		AudioTemplate:  audioTemplate,
		DenoPath:       filepath.Join(bin, "deno"),
		MaxConcurrent:  2,
		StagingTTL:     24 * time.Hour,
		ExpiryInterval: time.Minute,
		CrashAttempts:  3,
		AfterFunc: func(_ time.Duration, fn func()) func() bool {
			l.timers <- fn
			return func() bool { return true }
		},
		Tick:  func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} },
		Now:   (&clock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}).Now,
		NewID: sequentialIDs(),
	}
	if tweak != nil {
		tweak(&d)
	}
	m, err := jobs.New(t.Context(), d)
	require.NoError(t, err)
	l.m = m
	t.Cleanup(func() { _ = m.Shutdown(context.WithoutCancel(t.Context())) })
	return l
}

func (l *lifecycle) wait(t *testing.T, id string, ok func(jobs.Job) bool) jobs.Job {
	t.Helper()
	var j jobs.Job
	require.Eventually(t, func() bool {
		var err error
		j, err = l.m.Get(t.Context(), jobs.Anyone, id)
		return err == nil && ok(j)
	}, 30*time.Second, 20*time.Millisecond)
	return j
}

func terminal(j jobs.Job) bool { return j.State.Terminal() }

func downloading(j jobs.Job) bool { return j.Progress != nil }

func TestCancelSlowDownload(t *testing.T) {
	l := newLifecycle(t, nil)
	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/slow", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	l.wait(t, created.ID, downloading)

	_, err = l.m.Cancel(t.Context(), jobs.Anyone, created.ID)
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateCancelled, j.State)
	assert.Empty(t, j.Files)
	assert.NoDirExists(t, filepath.Join(l.stagingDir, j.ID))
}

func TestTimeoutSlowDownload(t *testing.T) {
	l := newLifecycle(t, func(d *jobs.Deps) { d.JobTimeout = time.Hour })
	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/slow", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	l.wait(t, created.ID, downloading)

	(<-l.timers)()
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeTimeout, j.ErrorCode)
	assert.Equal(t, "The download timed out.", j.Error)
	assert.NoDirExists(t, filepath.Join(l.stagingDir, j.ID))
}

type stallTimers struct {
	mu  sync.Mutex
	fns []func()
}

func (s *stallTimers) afterFunc(_ time.Duration, fn func()) func() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fns = append(s.fns, fn)
	return func() bool { return true }
}

func (s *stallTimers) fireAll() {
	s.mu.Lock()
	fns := slices.Clone(s.fns)
	s.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func withStallTimers(s *stallTimers) func(*jobs.Deps) {
	return func(d *jobs.Deps) {
		d.AfterFunc = s.afterFunc
		d.StallTimeout = time.Hour
	}
}

func TestStallKillsASilentDownload(t *testing.T) {
	timers := &stallTimers{}
	l := newLifecycle(t, withStallTimers(timers))
	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/hang", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	l.wait(t, created.ID, downloading)
	timers.fireAll()
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeStalled, j.ErrorCode)
	assert.Equal(t, "The download stopped making progress.", j.Error)
	assert.NoDirExists(t, filepath.Join(l.stagingDir, j.ID))
}

func TestStallWaitsForSilentPostprocessing(t *testing.T) {
	timers := &stallTimers{}
	l := newLifecycle(t, withStallTimers(timers))
	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/slow-pp", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	extracting, _ := ytdlp.PostprocessStep("ExtractAudio")
	l.wait(t, created.ID, func(j jobs.Job) bool { return j.Progress != nil && j.Progress.Step == extracting })
	timers.fireAll()
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
}

func TestCookiesReachYtDlpAndAreRemoved(t *testing.T) {
	l := newLifecycle(t, nil)
	text := "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tSID\t" + cookieSentinel + "\n"

	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/cookies-check", ytdlp.Options{AudioOnly: true, UseCookies: true}, text)
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)

	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	assert.NoFileExists(t, filepath.Join(l.dataDir, "cookies", j.ID+".txt"))
	assert.NotContains(t, j.Error, cookieSentinel)
}

func TestCookieWarningsStayOutOfTheError(t *testing.T) {
	l := newLifecycle(t, nil)
	text := "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tSID\t" + cookieSentinel + "\n"

	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/cookies-warning", ytdlp.Options{AudioOnly: true, UseCookies: true}, text)
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)

	require.Equal(t, jobs.StateFailed, j.State)
	assert.NotContains(t, j.Error, cookieSentinel)
	assert.NotContains(t, j.Error, "skipping cookie file entry")
	assert.NoFileExists(t, filepath.Join(l.dataDir, "cookies", j.ID+".txt"))
}

func TestCookiesCheckFailsWithoutCookies(t *testing.T) {
	l := newLifecycle(t, nil)

	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/cookies-check", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Contains(t, j.Error, "cookies-check needs --cookies")
}

func TestNoFileWithSizeLimit(t *testing.T) {
	l := newLifecycle(t, func(d *jobs.Deps) { d.MaxFilesize = "50M" })

	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/no-file", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
	assert.Equal(t, "Nothing was downloaded. The file is probably larger than the server's limit (50M).", j.Error)
}

func TestLiveStreamThroughASOCKSProxyIsRefused(t *testing.T) {
	l := newLifecycle(t, func(d *jobs.Deps) { d.Network = ytdlp.Network{Proxied: true, SOCKS: true} })

	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/live-skipped", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
	assert.Equal(t, "Live streams can't go through a SOCKS proxy.", j.Error)
}

func TestSizeLimitSkipThroughASOCKSProxyKeepsItsMessage(t *testing.T) {
	l := newLifecycle(t, func(d *jobs.Deps) {
		d.MaxFilesize = "50M"
		d.Network = ytdlp.Network{Proxied: true, SOCKS: true}
	})

	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/no-file", ytdlp.Options{AudioOnly: true}, "")
	require.NoError(t, err)
	j := l.wait(t, created.ID, terminal)

	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, "Nothing was downloaded. The file is probably larger than the server's limit (50M).", j.Error)
}

func TestMergeProgressIsEstimatedFromTheGrowingFile(t *testing.T) {
	const sample = 20 * time.Millisecond
	l := newLifecycle(t, func(d *jobs.Deps) {
		d.SizeSample = sample
		d.Tick = func(dur time.Duration) (<-chan time.Time, func()) {
			if dur != sample {
				return nil, func() {}
			}
			tk := time.NewTicker(dur)
			return tk.C, tk.Stop
		}
	})
	events, unsubscribe := l.m.Subscribe(jobs.Anyone)
	defer unsubscribe()

	created, err := l.m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/slow-merge", ytdlp.Options{}, "")
	require.NoError(t, err)

	var estimates []float64
	var last ytdlp.Progress
	for ev := range events {
		if ev.Kind == jobs.EventProgress && ev.Progress.JobID == created.ID {
			last = *ev.Progress
			if last.Step == ytdlp.StepMerge && last.StepPercent != nil && *last.StepPercent < 100 {
				estimates = append(estimates, *last.StepPercent)
			}
		}
		if ev.Kind == jobs.EventJob && ev.Job.ID == created.ID && ev.Job.State.Terminal() {
			require.Equal(t, jobs.StateCompleted, ev.Job.State, "error: %s", ev.Job.Error)
			break
		}
	}
	require.NotEmpty(t, estimates, "the merge showed an estimate while its output grew")
	for _, p := range estimates {
		assert.Greater(t, p, 0.0)
		assert.LessOrEqual(t, p, 99.0)
	}
	assert.IsNonDecreasing(t, estimates)
	assert.Equal(t, []ytdlp.Step{ytdlp.StepDownloadVideo, ytdlp.StepDownloadAudio, ytdlp.StepMerge}, last.DoneSteps)
}
