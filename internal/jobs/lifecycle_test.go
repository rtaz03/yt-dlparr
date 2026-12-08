package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const (
	cookieSentinel = "SENTINEL-COOKIE-a1b2c3"
	validCookies   = "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tSID\t" + cookieSentinel + "\n"
	invalidCookies = ".example.com\tTRUE\t/\tTRUE\t0\t" + cookieSentinel + "\n"
)

func (h *harness) subscribe(t *testing.T) <-chan jobs.Event {
	t.Helper()
	ch, stop := h.m.Subscribe(jobs.Anyone)
	t.Cleanup(stop)
	return ch
}

func nextEvent(t *testing.T, ch <-chan jobs.Event) jobs.Event {
	t.Helper()
	select {
	case ev, ok := <-ch:
		require.True(t, ok, "the event channel closed")
		return ev
	case <-time.After(waitFor):
		require.FailNow(t, "no event")
		return jobs.Event{}
	}
}

func nextJobEvent(t *testing.T, ch <-chan jobs.Event, id string) jobs.Job {
	t.Helper()
	for {
		ev := nextEvent(t, ch)
		if ev.Kind == jobs.EventJob && ev.Job.ID == id {
			return *ev.Job
		}
	}
}

type blocker struct {
	started chan string
	calls   atomic.Int32
}

func newBlocker() *blocker { return &blocker{started: make(chan string, 16)} }

func (b *blocker) runner() runnerFunc {
	return func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		b.calls.Add(1)
		on(downloadEvents[0])
		b.started <- filepath.Base(stagingDir(argv))
		<-ctx.Done()
		return ytdlp.Result{ExitCode: -1, Err: ctx.Err()}
	}
}

func (b *blocker) wait(t *testing.T) {
	t.Helper()
	select {
	case <-b.started:
	case <-time.After(waitFor):
		require.FailNow(t, "no run started")
	}
}

func cookiesOptions() ytdlp.Options {
	o := audioOptions()
	o.UseCookies = true
	return o
}

func cookiePath(h *harness, id string) string {
	return filepath.Join(h.dataDir, "cookies", id+".txt")
}

func TestCancelQueuedJob(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	ctx := t.Context()
	first := h.create(t, audioOptions()).ID
	b.wait(t)
	queued := h.create(t, audioOptions()).ID
	events := h.subscribe(t)

	j, err := h.m.Cancel(ctx, jobs.Anyone, queued)
	require.NoError(t, err)

	assert.Equal(t, jobs.StateCancelled, j.State)
	require.NotNil(t, j.FinishedAt)
	require.NotNil(t, j.ExpiresAt)
	assert.Equal(t, j.FinishedAt.Add(24*time.Hour), *j.ExpiresAt)
	assert.Empty(t, j.Error)
	assert.Empty(t, j.ErrorCode)
	ev := nextJobEvent(t, events, queued)
	assert.Equal(t, jobs.StateCancelled, ev.State)

	_, err = h.m.Cancel(ctx, jobs.Anyone, queued)
	require.ErrorIs(t, err, jobs.ErrConflict)

	_, err = h.m.Cancel(ctx, jobs.Anyone, first)
	require.NoError(t, err)
	h.waitTerminal(t, first)
	assert.Equal(t, int32(1), b.calls.Load(), "a cancelled queued job never runs")
	assert.Equal(t, []string{"queued", "cancelled"}, h.flushedPuts(t, queued))
}

func TestCancelRunningJobIsARequest(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner())
	ctx := t.Context()
	created, err := h.m.Create(ctx, jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)
	id := created.ID
	b.wait(t)
	events := h.subscribe(t)

	j, err := h.m.Cancel(ctx, jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateRunning, j.State, "the job stays running until the process exits")

	ev := nextEvent(t, events)
	require.Equal(t, jobs.EventJob, ev.Kind, "one job event, at the final state")
	assert.Equal(t, jobs.StateCancelled, ev.Job.State)

	j = h.waitTerminal(t, id)
	assert.Equal(t, jobs.StateCancelled, j.State)
	assert.Empty(t, j.Error)
	assert.Nil(t, j.Phase)
	assert.Nil(t, j.Progress)
	assert.NoDirExists(t, filepath.Join(h.stagingDir, id))
	assert.NoFileExists(t, cookiePath(h, id))
	assert.Equal(t, []string{"queued", "running/downloading", "cancelled"}, h.flushedPuts(t, id))
}

type gatedPublisher struct {
	fakePublisher
	entered chan struct{}
	release chan struct{}
}

func (p *gatedPublisher) Publish(ctx context.Context, staged, dir, saveDir string, progress func(int64, int64)) (string, error) {
	p.entered <- struct{}{}
	<-p.release
	return p.fakePublisher.Publish(ctx, staged, dir, saveDir, progress)
}

type copyingPublisher struct {
	entered chan struct{}
}

func (p *copyingPublisher) Publish(ctx context.Context, _, _, _ string, _ func(int64, int64)) (string, error) {
	close(p.entered)
	<-ctx.Done()
	return "", fmt.Errorf("publish: %w", ctx.Err())
}

func (p *copyingPublisher) PublishSidecar(context.Context, string, string, string, string) (string, error) {
	return "", errors.New("copyingPublisher publishes no sidecar")
}

func TestShutdownStopsACopyAndFailsTheJob(t *testing.T) {
	pub := &copyingPublisher{entered: make(chan struct{})}
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Publisher = pub })
	id := h.create(t, audioOptions()).ID
	<-pub.entered

	require.NoError(t, h.m.Shutdown(t.Context()), "the copy stops instead of outliving the shutdown")
	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateFailed, j.State, "a requeue would download again, so the job fails as a crash while saving would")
	assert.Equal(t, jobs.ErrorCodeInterrupted, j.ErrorCode)
	assert.Equal(t, "Shutdown interrupted saving the file. Retry the download.", j.Error)
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeSaveShutdown}, j.ErrorMessage)
	assert.Equal(t, []string{"queued", "running/downloading", "running/postprocessing", "running/saving", "failed"}, h.store.of(id))
	assert.FileExists(t, filepath.Join(h.stagingDir, id, stagedName), "the staged file stays until the job expires")
}

func TestCancelWhileSavingWaitsForThePublish(t *testing.T) {
	pub := &gatedPublisher{entered: make(chan struct{}, 1), release: make(chan struct{})}
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Publisher = pub })
	id := h.create(t, audioOptions()).ID
	<-pub.entered

	j, err := h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	require.NotNil(t, j.Phase)
	assert.Equal(t, jobs.PhaseSaving, *j.Phase)

	close(pub.release)
	j = h.waitTerminal(t, id)
	assert.Equal(t, jobs.StateCompleted, j.State, "a published file is never half-cancelled")
	assert.FileExists(t, filepath.Join(h.audioDir, stagedName))
}

func TestCancelAndDeleteConflicts(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	ctx := t.Context()
	running := h.create(t, audioOptions()).ID
	b.wait(t)
	queued := h.create(t, audioOptions()).ID

	require.ErrorIs(t, h.m.Delete(ctx, jobs.Anyone, running), jobs.ErrConflict)
	require.ErrorIs(t, h.m.Delete(ctx, jobs.Anyone, queued), jobs.ErrConflict)
	_, err := h.m.Cancel(ctx, jobs.Anyone, "unknown")
	require.ErrorIs(t, err, jobs.ErrNotFound)
	require.ErrorIs(t, h.m.Delete(ctx, jobs.Anyone, "unknown"), jobs.ErrNotFound)
}

func TestCancelAfterCompletionStands(t *testing.T) {
	h := newHarness(t, succeed())
	id := h.create(t, audioOptions()).ID
	h.waitTerminal(t, id)

	_, err := h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.ErrorIs(t, err, jobs.ErrConflict)
	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateCompleted, j.State)
}

func TestDeleteRemovesStagingButNeverSavedFiles(t *testing.T) {
	t.Run("staged", func(t *testing.T) {
		h := newHarness(t, succeed(), func(d *jobs.Deps) { d.AudioDir = "" })
		id := h.create(t, audioOptions()).ID
		j := h.waitTerminal(t, id)
		require.Equal(t, jobs.StateCompleted, j.State)
		require.FileExists(t, filepath.Join(h.stagingDir, id, stagedName))
		events := h.subscribe(t)

		require.NoError(t, h.m.Delete(t.Context(), jobs.Anyone, id))

		ev := nextEvent(t, events)
		assert.Equal(t, jobs.Event{Kind: jobs.EventRemoved, RemovedID: id}, ev)
		_, err := h.m.Get(t.Context(), jobs.Anyone, id)
		require.ErrorIs(t, err, jobs.ErrNotFound)
		_, err = h.m.FilePath(t.Context(), jobs.Anyone, id, j.Files[0].ID)
		require.ErrorIs(t, err, jobs.ErrNotFound)
		require.ErrorIs(t, h.m.Delete(t.Context(), jobs.Anyone, id), jobs.ErrNotFound)
		h.flushedPuts(t, id)
		assert.NoDirExists(t, filepath.Join(h.stagingDir, id))
		_, err = h.store.Get(t.Context(), id)
		assert.ErrorIs(t, err, jobs.ErrNotFound)
	})
	t.Run("saved", func(t *testing.T) {
		h := newHarness(t, succeed())
		id := h.create(t, audioOptions()).ID
		require.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)

		require.NoError(t, h.m.Delete(t.Context(), jobs.Anyone, id))

		assert.FileExists(t, filepath.Join(h.audioDir, stagedName))
	})
}

func TestTimeoutFailsTheJob(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.JobTimeout = 6 * time.Hour })
	id := h.create(t, audioOptions()).ID
	b.wait(t)

	tm := h.timers.next(t)
	assert.Equal(t, 6*time.Hour, tm.d)
	tm.fn()

	j := h.waitTerminal(t, id)
	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeTimeout, j.ErrorCode)
	assert.Equal(t, "The download timed out.", j.Error)
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeTimedOut}, j.ErrorMessage)
	assert.NoDirExists(t, filepath.Join(h.stagingDir, id))
}

func exitsOnItsOwn(started chan<- struct{}, exit <-chan struct{}) runnerFunc {
	return func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		started <- struct{}{}
		<-exit
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: the site said no."}
	}
}

func TestTimerFiringAfterTheProcessExitedKeepsTheRealFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tweak func(*jobs.Deps)
	}{
		{"timeout", func(d *jobs.Deps) { d.JobTimeout = time.Hour }},
		{"stall", func(d *jobs.Deps) { d.StallTimeout = time.Hour }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started, exit := make(chan struct{}, 1), make(chan struct{})
			h := newHarness(t, exitsOnItsOwn(started, exit), tc.tweak)
			id := h.create(t, audioOptions()).ID
			tm := h.timers.next(t)
			select {
			case <-started:
			case <-time.After(waitFor):
				require.FailNow(t, "no run started")
			}
			tm.fn()
			close(exit)

			j := h.waitTerminal(t, id)
			assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode)
			assert.Equal(t, "ERROR: the site said no.", j.Error)
			assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeYtdlpError}, j.ErrorMessage)
		})
	}
}

func TestTimeoutIsStoppedWhenTheRunEnds(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.JobTimeout = time.Hour })
	id := h.create(t, audioOptions()).ID
	tm := h.timers.next(t)
	require.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)
	assert.True(t, tm.stopped.Load())
}

func TestExpiryRemovesFinishedJobs(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.AudioDir = ""; d.StagingTTL = time.Hour })
	old := h.create(t, audioOptions()).ID
	j := h.waitTerminal(t, old)
	require.NotNil(t, j.ExpiresAt)
	assert.Equal(t, j.FinishedAt.Add(time.Hour), *j.ExpiresAt)
	assert.Equal(t, time.Minute, time.Duration(h.tickD.Load()), "expiry runs every minute")

	h.clock.Advance(30 * time.Minute)
	young := h.create(t, audioOptions()).ID
	h.waitTerminal(t, young)
	h.clock.Advance(40 * time.Minute)
	events := h.subscribe(t)

	h.ticks <- time.Time{}

	assert.Equal(t, jobs.Event{Kind: jobs.EventRemoved, RemovedID: old}, nextEvent(t, events))
	_, err := h.m.Get(t.Context(), jobs.Anyone, old)
	require.ErrorIs(t, err, jobs.ErrNotFound)
	_, err = h.m.Get(t.Context(), jobs.Anyone, young)
	require.NoError(t, err)
	h.flushedPuts(t, old)
	assert.NoDirExists(t, filepath.Join(h.stagingDir, old))
	assert.DirExists(t, filepath.Join(h.stagingDir, young))
	_, err = h.store.Get(t.Context(), old)
	assert.ErrorIs(t, err, jobs.ErrNotFound)
}

func TestQueueFull(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1; d.MaxQueued = 1 })
	ctx := t.Context()
	h.create(t, audioOptions())
	b.wait(t)
	queued := h.create(t, audioOptions()).ID

	_, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.ErrorIs(t, err, jobs.ErrQueueFull)
	assert.Len(t, h.m.List(ctx, jobs.Anyone), 2)

	_, err = h.m.Cancel(ctx, jobs.Anyone, queued)
	require.NoError(t, err)
	_, err = h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.NoError(t, err, "only queued jobs count")
}

func TestLowDisk(t *testing.T) {
	free := map[string]uint64{}
	var mu sync.Mutex
	h := newHarness(t, newBlocker().runner(), func(d *jobs.Deps) {
		d.MinFreeSpace = 100
		d.FreeSpace = func(p string) (uint64, error) {
			mu.Lock()
			defer mu.Unlock()
			v, ok := free[p]
			if !ok {
				return 0, errors.New("statfs failed")
			}
			return v, nil
		}
	})
	ctx := t.Context()
	set := func(data, audio uint64) {
		mu.Lock()
		defer mu.Unlock()
		free[h.dataDir] = data
		free[h.stagingDir] = data
		free[h.audioDir] = audio
	}
	notSaved := audioOptions()
	notSaved.SaveToServer = new(false)

	set(99, 1000)
	_, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.ErrorIs(t, err, jobs.ErrLowDisk, "data folder")

	set(1000, 99)
	_, err = h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.ErrorIs(t, err, jobs.ErrLowDisk, "save folder")
	_, err = h.m.Create(ctx, jobs.Anyone, testURL, notSaved, "")
	require.NoError(t, err, "the save folder only counts when saving")

	set(100, 100)
	_, err = h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.NoError(t, err)

	mu.Lock()
	free[h.stagingDir] = 99
	mu.Unlock()
	_, err = h.m.Create(ctx, jobs.Anyone, testURL, notSaved, "")
	require.ErrorIs(t, err, jobs.ErrLowDisk, "staging folder")

	mu.Lock()
	free[h.stagingDir] = 100
	delete(free, h.dataDir)
	mu.Unlock()
	_, err = h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.Error(t, err)
	require.NotErrorIs(t, err, jobs.ErrLowDisk)
	assert.Len(t, h.m.List(ctx, jobs.Anyone), 2)
}

func TestCookiesAreWrittenForTheRunAndRemoved(t *testing.T) {
	var argv []string
	var during []byte
	var mode os.FileMode
	inner := succeed()
	h := newHarness(t, nil, func(d *jobs.Deps) {
		cookiesDir := filepath.Join(d.DataDir, "cookies")
		d.Runner = runnerFunc(func(ctx context.Context, a []string, on func(ytdlp.Event)) ytdlp.Result {
			argv = a
			p := filepath.Join(cookiesDir, filepath.Base(stagingDir(a))+".txt")
			during, _ = os.ReadFile(filepath.Clean(p))
			if info, err := os.Stat(p); err == nil {
				mode = info.Mode().Perm()
			}
			return inner(ctx, a, on)
		})
	})
	events := h.subscribe(t)

	created, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)
	j := h.waitTerminal(t, created.ID)

	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	assert.True(t, j.Options.UseCookies)
	assert.Equal(t, validCookies, string(during))
	assert.Equal(t, os.FileMode(0o600), mode)
	assert.Contains(t, argv, "--cookies="+cookiePath(h, j.ID))
	assert.NoFileExists(t, cookiePath(h, j.ID), "removed when the run ends")
	assertNoSentinel(t, h, events, created, j)
}

func TestCookiesFileExistsBeforeCreateReturns(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	h.create(t, audioOptions())
	b.wait(t)

	j, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)
	info, err := os.Stat(cookiePath(h, j.ID))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dir, err := os.Stat(filepath.Join(h.dataDir, "cookies"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())

	_, err = h.m.Cancel(t.Context(), jobs.Anyone, j.ID)
	require.NoError(t, err)
	assert.NoFileExists(t, cookiePath(h, j.ID), "removed when a queued job is cancelled")
}

func TestCookiesRemovedWhenTheJobEndsWithoutRunning(t *testing.T) {
	h := newHarness(t, succeed())
	h.stager.err = errors.New("no space left on device")

	j, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateFailed, h.waitTerminal(t, j.ID).State)
	assert.NoFileExists(t, cookiePath(h, j.ID))
}

func TestCookiesRemovedOnShutdown(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	h.create(t, audioOptions())
	b.wait(t)
	j, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)

	require.NoError(t, h.m.Shutdown(t.Context()))
	assert.NoFileExists(t, cookiePath(h, j.ID))
}

func TestCookiesValidation(t *testing.T) {
	h := newHarness(t, succeed())
	ctx := t.Context()

	_, err := h.m.Create(ctx, jobs.Anyone, testURL, cookiesOptions(), invalidCookies)
	var verr *jobs.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeCookiesBadLine, Params: ytdlp.Params{"line": ytdlp.Number(1)}}, verr.Fields["cookies"])
	assert.Equal(t, "Line 1 isn't a cookies.txt entry. Export the file again in Netscape format.", verr.Fields["cookies"].Detail())
	assert.NotContains(t, err.Error(), cookieSentinel)
	fields, err := json.Marshal(verr.Fields)
	require.NoError(t, err)
	assert.NotContains(t, string(fields), cookieSentinel)

	_, err = h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), validCookies)
	require.ErrorAs(t, err, &verr)
	assert.Contains(t, verr.Fields, "useCookies")

	_, err = h.m.Create(ctx, jobs.Anyone, testURL, cookiesOptions(), "")
	require.ErrorAs(t, err, &verr)
	assert.Contains(t, verr.Fields, "useCookies")

	assert.Empty(t, h.m.List(ctx, jobs.Anyone))
	assert.NoDirExists(t, filepath.Join(h.dataDir, "cookies"))
	assert.NotContains(t, h.logs.String(), cookieSentinel)
}

func assertNoSentinel(t *testing.T, h *harness, events <-chan jobs.Event, js ...jobs.Job) {
	t.Helper()
	for _, j := range js {
		b, err := json.Marshal(j.Record)
		require.NoError(t, err)
		assert.NotContains(t, string(b), cookieSentinel)
	}
	require.NoError(t, h.m.Shutdown(t.Context()))
	for ev := range events {
		var v any = ev.RemovedID
		switch ev.Kind {
		case jobs.EventJob:
			v = ev.Job.Record
		case jobs.EventProgress:
			v = ev.Progress
		case jobs.EventRemoved:
		}
		b, err := json.Marshal(v)
		require.NoError(t, err)
		assert.NotContains(t, string(b), cookieSentinel)
	}
	recs, err := h.store.List(t.Context())
	require.NoError(t, err)
	b, err := json.Marshal(recs)
	require.NoError(t, err)
	assert.NotContains(t, string(b), cookieSentinel)
	assert.NotContains(t, h.logs.String(), cookieSentinel)
}

func TestEventsFollowTheJob(t *testing.T) {
	h := newHarness(t, succeed())
	events := h.subscribe(t)
	id := h.create(t, audioOptions()).ID

	var got []string
	for {
		ev := nextEvent(t, events)
		switch ev.Kind {
		case jobs.EventJob:
			s := string(ev.Job.State)
			if ev.Job.Phase != nil {
				s += "/" + string(*ev.Job.Phase)
			}
			got = append(got, s)
		case jobs.EventProgress:
			assert.Equal(t, id, ev.Progress.JobID)
			got = append(got, "progress")
		case jobs.EventRemoved:
			require.FailNow(t, "unexpected removal")
		}
		if ev.Kind == jobs.EventJob && ev.Job.State.Terminal() {
			break
		}
	}
	assert.Equal(t, []string{
		"queued", "running/downloading", "progress", "progress", "progress",
		"running/postprocessing", "progress", "progress", "running/saving", "progress", "completed",
	}, got, "progress goes on through post-processing and saving")
}

func TestProgressEventsAreThrottled(t *testing.T) {
	var c *clock
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		for i := range 5 {
			on(ytdlp.ProgressEvent{Status: "downloading", Downloaded: floatPtr(float64(i)), Total: floatPtr(100), Format: "251"})
		}
		c.Advance(500 * time.Millisecond)
		on(ytdlp.ProgressEvent{Status: "downloading", Downloaded: floatPtr(50), Total: floatPtr(100), Format: "251"})
		on(ytdlp.ProgressEvent{Status: "downloading", Downloaded: floatPtr(60), Total: floatPtr(100), Format: "251"})
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}))
	c = h.clock
	c.Freeze()
	events := h.subscribe(t)
	id := h.create(t, audioOptions()).ID

	var downloaded []int64
	for {
		ev := nextEvent(t, events)
		if ev.Kind == jobs.EventProgress {
			downloaded = append(downloaded, *ev.Progress.DownloadedBytes)
		}
		if ev.Kind == jobs.EventJob && ev.Job.ID == id && ev.Job.State.Terminal() {
			break
		}
	}
	assert.Equal(t, []int64{0, 50}, downloaded, "at most 2 progress events per second per job")
}

func TestRetryChangesBypassTheThrottle(t *testing.T) {
	h := newHarness(t, runnerFunc(func(_ context.Context, _ []string, on func(ytdlp.Event)) ytdlp.Result {
		on(ytdlp.ProgressEvent{Status: "downloading", Downloaded: floatPtr(1), Total: floatPtr(100), Format: "251"})
		on(ytdlp.RetryEvent{Attempt: 1, Max: 3})
		on(ytdlp.RetryEvent{Attempt: 2, Max: 3})
		on(ytdlp.RetryEvent{Attempt: 2, Max: 3})
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}))
	h.clock.Freeze()
	events := h.subscribe(t)
	id := h.create(t, audioOptions()).ID

	var attempts []int
	for {
		ev := nextEvent(t, events)
		if ev.Kind == jobs.EventProgress {
			n := 0
			if ev.Progress.Retry != nil {
				n = ev.Progress.Retry.Attempt
			}
			attempts = append(attempts, n)
		}
		if ev.Kind == jobs.EventJob && ev.Job.ID == id && ev.Job.State.Terminal() {
			break
		}
	}
	assert.Equal(t, []int{0, 1, 2}, attempts, "each new retry is sent at once; a repeat is throttled")
}

func TestSlowSubscriberIsDisconnected(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1; d.MaxQueued = 100 })
	slow, _ := h.m.Subscribe(jobs.Anyone)
	fast := h.subscribe(t)

	for range 65 {
		id := h.create(t, audioOptions()).ID
		nextJobEvent(t, fast, id)
	}

	n := 0
	for range slow {
		n++
	}
	assert.Equal(t, 64, n, "the channel closes once it falls 64 events behind")
}

func TestUnsubscribeClosesTheChannel(t *testing.T) {
	h := newHarness(t, succeed())
	ch, stop := h.m.Subscribe(jobs.Anyone)
	stop()
	stop()
	_, ok := <-ch
	assert.False(t, ok)
}

func TestShutdownClosesSubscribers(t *testing.T) {
	h := newHarness(t, succeed())
	ch, stop := h.m.Subscribe(jobs.Anyone)
	defer stop()
	require.NoError(t, h.m.Shutdown(t.Context()))
	for range ch {
	}
	late, lateStop := h.m.Subscribe(jobs.Anyone)
	defer lateStop()
	_, ok := <-late
	assert.False(t, ok)
}

func TestLifecycleStress(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.MaxConcurrent = 3; d.MaxQueued = 1000 })
	ctx := t.Context()
	events := h.subscribe(t)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for range events {
		}
	}()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 10 {
				j, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
				if err != nil {
					assert.Failf(t, "create failed", "%v", err)
					return
				}
				_, _ = h.m.Cancel(ctx, jobs.Anyone, j.ID)
				_ = h.m.List(ctx, jobs.Anyone)
				_ = h.m.Delete(ctx, jobs.Anyone, j.ID)
				ch, stop := h.m.Subscribe(jobs.Anyone)
				stop()
				for range ch {
				}
			}
		})
	}
	wg.Wait()
	for _, j := range h.m.List(ctx, jobs.Anyone) {
		h.waitTerminal(t, j.ID)
	}
	require.NoError(t, h.m.Shutdown(ctx))
	<-drained
	for _, j := range h.m.List(ctx, jobs.Anyone) {
		assert.True(t, j.State.Terminal(), "job %s is %s", j.ID, j.State)
	}
	entries, err := os.ReadDir(h.stagingDir)
	if err == nil {
		for _, e := range entries {
			_, gerr := h.m.Get(ctx, jobs.Anyone, e.Name())
			require.NoError(t, gerr, "staging %s belongs to a held job", e.Name())
		}
	}
}

func browserOnlyOptions() ytdlp.Options {
	o := audioOptions()
	o.SaveToServer = new(false)
	o.DownloadToBrowser = new(true)
	return o
}

func TestCancelAfterASuccessfulRunWinsWhenNotSaving(t *testing.T) {
	var h *harness
	var ran string
	inner := succeed()
	h = newHarness(t, runnerFunc(func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		ran = filepath.Base(stagingDir(argv))
		return inner(ctx, argv, on)
	}), func(d *jobs.Deps) {
		d.JobTimeout = time.Hour
		d.AfterFunc = func(time.Duration, func()) func() bool {
			return func() bool {
				_, err := h.m.Cancel(t.Context(), jobs.Anyone, ran)
				assert.NoError(t, err)
				return true
			}
		}
	})
	created, err := h.m.Create(t.Context(), jobs.Anyone, testURL, browserOnlyOptions(), "")
	require.NoError(t, err)

	j := h.waitTerminal(t, created.ID)
	assert.Equal(t, jobs.StateCancelled, j.State)
	assert.Empty(t, j.Files)
	assert.NoDirExists(t, filepath.Join(h.stagingDir, created.ID))
}

func TestErrorsHideTheCookiesPath(t *testing.T) {
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, _ func(ytdlp.Event)) ytdlp.Result {
		var p string
		for _, a := range argv {
			if v, ok := strings.CutPrefix(a, "--cookies="); ok {
				p = v
			}
		}
		resolved, err := filepath.EvalSymlinks(filepath.Dir(p))
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		text := "ERROR: can't load " + p + " or " + filepath.Join(resolved, filepath.Base(p))
		return ytdlp.Result{ExitCode: 1, ErrorText: text}
	}))
	created, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)

	j := h.waitTerminal(t, created.ID)
	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, "ERROR: can't load <cookies> or <cookies>", j.Error)
}

func TestShutdownRemovesCookiesEvenWhenARunOutlivesIt(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		started <- struct{}{}
		<-release
		return ytdlp.Result{ExitCode: -1, Err: context.Canceled}
	}))
	t.Cleanup(func() { close(release) })
	created, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)
	<-started
	require.FileExists(t, cookiePath(h, created.ID))

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, h.m.Shutdown(ctx), context.DeadlineExceeded)
	assert.NoFileExists(t, cookiePath(h, created.ID))
	assert.NoDirExists(t, filepath.Join(h.dataDir, "cookies"))
}

type unsafeCookiePath struct{ jobs.CookieJar }

func (unsafeCookiePath) Path(string) (string, error) {
	return "", errors.New("unsafe job ID")
}

func TestCookiePathErrorFailsTheJobWithoutRunning(t *testing.T) {
	var ran atomic.Bool
	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		ran.Store(true)
		return ytdlp.Result{}
	}), func(d *jobs.Deps) { d.Cookies = unsafeCookiePath{d.Cookies} })

	j, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)
	done := h.waitTerminal(t, j.ID)
	assert.Equal(t, jobs.StateFailed, done.State)
	assert.Equal(t, jobs.ErrorCodeStorage, done.ErrorCode)
	assert.False(t, ran.Load(), "yt-dlp never runs without its cookies file")
	assert.NoFileExists(t, cookiePath(h, j.ID))
	assert.NoDirExists(t, filepath.Join(h.stagingDir, j.ID))
}

func TestMaxJobsEvictsTheOldestFinishedJob(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.MaxConcurrent = 1; d.MaxQueued = 1; d.MaxJobs = 3 })
	ctx := t.Context()
	var ids []string
	for range 3 {
		id := h.create(t, audioOptions()).ID
		h.waitTerminal(t, id)
		h.clock.Advance(time.Minute)
		ids = append(ids, id)
	}
	events := h.subscribe(t)

	newest := h.create(t, audioOptions()).ID

	assert.Equal(t, jobs.Event{Kind: jobs.EventRemoved, RemovedID: ids[0]}, nextEvent(t, events))
	_, err := h.m.Get(ctx, jobs.Anyone, ids[0])
	require.ErrorIs(t, err, jobs.ErrNotFound)
	for _, id := range append(ids[1:], newest) {
		_, err := h.m.Get(ctx, jobs.Anyone, id)
		require.NoError(t, err, id)
	}
	assert.Contains(t, h.stager.removedIDs(), ids[0], "the evicted job's staging folder goes with it")
	h.flushedPuts(t, ids[0])
	_, err = h.store.Get(ctx, ids[0])
	assert.ErrorIs(t, err, jobs.ErrNotFound)
}

func TestMaxJobsEvictsTheLowestIDAmongJobsFinishedTogether(t *testing.T) {
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.MaxConcurrent = 1; d.MaxQueued = 1; d.MaxJobs = 3 })
	h.clock.Freeze()
	var ids []string
	for range 3 {
		id := h.create(t, audioOptions()).ID
		h.waitTerminal(t, id)
		ids = append(ids, id)
	}
	events := h.subscribe(t)

	h.create(t, audioOptions())

	assert.Equal(t, jobs.Event{Kind: jobs.EventRemoved, RemovedID: slices.Min(ids)}, nextEvent(t, events))
}

func TestMaxJobsRefusesOnlyWhenEveryJobIsActive(t *testing.T) {
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1; d.MaxQueued = 5; d.MaxJobs = 2 })
	ctx := t.Context()
	h.create(t, audioOptions())
	b.wait(t)
	queued := h.create(t, audioOptions()).ID

	_, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.ErrorIs(t, err, jobs.ErrTooManyJobs)
	assert.Len(t, h.m.List(ctx, jobs.Anyone), 2)

	_, err = h.m.Cancel(ctx, jobs.Anyone, queued)
	require.NoError(t, err)
	_, err = h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.NoError(t, err, "a finished job makes room")
	_, err = h.m.Get(ctx, jobs.Anyone, queued)
	require.ErrorIs(t, err, jobs.ErrNotFound)
	assert.Len(t, h.m.List(ctx, jobs.Anyone), 2)
}
