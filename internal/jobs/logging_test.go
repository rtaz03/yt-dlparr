package jobs_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func capturing(c *testutil.LogCapture) func(*jobs.Deps) {
	return func(d *jobs.Deps) { d.Logger = slog.New(c) }
}

func one(t *testing.T, c *testutil.LogCapture, msg string) testutil.LogRecord {
	t.Helper()
	recs := c.Find(msg)
	require.Len(t, recs, 1, "%q in\n%s", msg, c.String())
	return recs[0]
}

func eventually(t *testing.T, c *testutil.LogCapture, msg string) testutil.LogRecord {
	t.Helper()
	require.Eventually(t, func() bool { return len(c.Find(msg)) > 0 }, waitFor, tick, msg)
	return one(t, c, msg)
}

func TestJobLifecycleLogsOneRecordPerEvent(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c))
	ctx := logattr.WithRequestID(t.Context(), "req-1")
	j, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
	require.NoError(t, err)
	require.Equal(t, jobs.StateCompleted, h.waitTerminal(t, j.ID).State)

	created := one(t, c, "job created")
	assert.Equal(t, slog.LevelInfo, created.Level)
	assert.Equal(t, j.ID, created.Attrs[logattr.JobID])
	assert.Equal(t, "req-1", created.Attrs[logattr.RequestID])
	assert.Equal(t, "audio", created.Attrs[logattr.Kind])
	assert.Equal(t, "fixtures.invalid", created.Attrs[logattr.URLHost])
	assert.Equal(t, "false", created.Attrs[logattr.UseCookies])

	started := one(t, c, "job started")
	assert.Equal(t, slog.LevelInfo, started.Level)
	assert.Equal(t, "1", started.Attrs[logattr.Attempt])
	assert.Equal(t, "req-1", started.Attrs[logattr.RequestID], "a job's lines carry the request that created it")

	assert.Len(t, c.FindWith("job phase", logattr.Phase, "postprocessing"), 1)
	assert.Len(t, c.FindWith("job phase", logattr.Phase, "saving"), 1)
	steps := c.FindWith("job step", logattr.Step, "extract-audio")
	require.Len(t, steps, 1)
	assert.Equal(t, slog.LevelDebug, steps[0].Level)

	done := one(t, c, "job completed")
	assert.Equal(t, slog.LevelInfo, done.Level)
	assert.Equal(t, j.ID, done.Attrs[logattr.JobID])
	assert.Equal(t, "req-1", done.Attrs[logattr.RequestID])
	assert.Equal(t, "8", done.Attrs[logattr.Bytes])
	assert.Equal(t, "1", done.Attrs[logattr.Files])
	assert.Equal(t, "link", done.Attrs[logattr.Publish])
	assert.NotEmpty(t, done.Attrs[logattr.DurationMS])
	assert.NotEqual(t, "0", done.Attrs[logattr.DurationMS])
}

type progressPublisher struct{ fakePublisher }

func (p *progressPublisher) Publish(ctx context.Context, staged, dir, saveDir string, progress func(int64, int64)) (string, error) {
	progress(4, 8)
	return p.fakePublisher.Publish(ctx, staged, dir, saveDir, progress)
}

func TestCompletedJobLogsACopiedPublish(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c), func(d *jobs.Deps) { d.Publisher = &progressPublisher{} })
	id := h.create(t, audioOptions()).ID
	require.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)
	assert.Equal(t, "copy", one(t, c, "job completed").Attrs[logattr.Publish])
}

func TestUnsavedJobLogsNoPublish(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c), func(d *jobs.Deps) { d.AudioDir = "" })
	id := h.create(t, audioOptions()).ID
	require.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)
	assert.Equal(t, "none", one(t, c, "job completed").Attrs[logattr.Publish])
}

func TestFailedJobLogsItsErrorAndExitCode(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, returning(ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: gone"}), capturing(c))
	id := h.create(t, audioOptions()).ID
	require.Equal(t, jobs.StateFailed, h.waitTerminal(t, id).State)

	failed := one(t, c, "job failed")
	assert.Equal(t, slog.LevelWarn, failed.Level)
	assert.Equal(t, id, failed.Attrs[logattr.JobID])
	assert.Equal(t, "ytdlp", failed.Attrs[logattr.ErrorCode])
	assert.Equal(t, "1", failed.Attrs[logattr.ExitCode])
	assert.NotContains(t, c.String(), "ERROR: gone", "yt-dlp's text stays in the job, not the info log")
}

func TestRetriesLogAtDebug(t *testing.T) {
	c := &testutil.LogCapture{}
	run := newScriptedRun()
	h := newHarness(t, run.runner(), capturing(c))
	id := h.create(t, audioOptions()).ID
	run.emit(t, ytdlp.RetryEvent{Attempt: 2, Max: 10})

	r := one(t, c, "job retry")
	assert.Equal(t, slog.LevelDebug, r.Level)
	assert.Equal(t, id, r.Attrs[logattr.JobID])
	assert.Equal(t, "2", r.Attrs[logattr.Attempt])
	assert.Equal(t, "10", r.Attrs[logattr.MaxAttempts])
}

func TestCancelLogsTheRequestAndTheResult(t *testing.T) {
	c := &testutil.LogCapture{}
	b := newBlocker()
	h := newHarness(t, b.runner(), capturing(c))
	id := h.create(t, audioOptions()).ID
	b.wait(t)

	_, err := h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	require.Equal(t, jobs.StateCancelled, h.waitTerminal(t, id).State)

	assert.Equal(t, id, one(t, c, "job cancel requested").Attrs[logattr.JobID])
	assert.Equal(t, slog.LevelInfo, one(t, c, "job cancelled").Level)
}

func TestStallAndTimeoutLogAWarning(t *testing.T) {
	t.Run("stall", func(t *testing.T) {
		c := &testutil.LogCapture{}
		run := newScriptedRun()
		log := &timerLog{}
		h := newHarness(t, run.runner(), capturing(c), func(d *jobs.Deps) {
			d.StallTimeout = stallTimeout
			d.AfterFunc = log.AfterFunc
		})
		id := h.create(t, audioOptions()).ID
		run.emit(t, downloadEvents[0])
		log.armed()[0].fn()
		require.Equal(t, jobs.StateFailed, h.waitTerminal(t, id).State)

		assert.Equal(t, slog.LevelWarn, one(t, c, "job stalled").Level)
		assert.Equal(t, "stalled", one(t, c, "job failed").Attrs[logattr.ErrorCode])
	})
	t.Run("timeout", func(t *testing.T) {
		c := &testutil.LogCapture{}
		b := newBlocker()
		h := newHarness(t, b.runner(), capturing(c), func(d *jobs.Deps) { d.JobTimeout = time.Hour })
		id := h.create(t, audioOptions()).ID
		b.wait(t)
		h.timers.next(t).fn()
		require.Equal(t, jobs.StateFailed, h.waitTerminal(t, id).State)

		assert.Equal(t, slog.LevelWarn, one(t, c, "job timed out").Level)
		assert.Equal(t, "timeout", one(t, c, "job failed").Attrs[logattr.ErrorCode])
	})
}

func TestExpiryAndDeleteLogTheJob(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c), func(d *jobs.Deps) { d.StagingTTL = time.Hour })
	gone := h.create(t, audioOptions()).ID
	kept := h.create(t, audioOptions()).ID
	h.waitTerminal(t, gone)
	h.waitTerminal(t, kept)

	require.NoError(t, h.m.Delete(t.Context(), jobs.Anyone, kept))
	assert.Equal(t, kept, one(t, c, "job deleted").Attrs[logattr.JobID])

	h.clock.Advance(2 * time.Hour)
	h.ticks <- time.Time{}
	assert.Equal(t, gone, eventually(t, c, "job expired").Attrs[logattr.JobID])
}

func TestEvictionLogsTheDroppedJob(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c), func(d *jobs.Deps) { d.MaxJobs = 1 })
	first := h.create(t, audioOptions()).ID
	h.waitTerminal(t, first)
	h.create(t, audioOptions())

	assert.Equal(t, first, one(t, c, "job evicted").Attrs[logattr.JobID])
}

func TestRecoveryLogsEachInterruptedJob(t *testing.T) {
	base := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	mem := jobstore.NewMemory()
	require.NoError(t, mem.Put(t.Context(), seed("crash", base, jobs.StateRunning)))
	require.NoError(t, mem.Put(t.Context(), finished(seed("old", base.Add(-48*time.Hour), jobs.StateCompleted), base.Add(-47*time.Hour), time.Hour)))
	c := &testutil.LogCapture{}
	b := newBlocker()
	newHarness(t, b.runner(), capturing(c), func(d *jobs.Deps) { d.Store = mem })

	rec := one(t, c, "job recovered")
	assert.Equal(t, "crash", rec.Attrs[logattr.JobID])
	assert.Equal(t, "running", rec.Attrs[logattr.State])
	assert.Equal(t, "1", rec.Attrs[logattr.Attempt])
	assert.Equal(t, "old", one(t, c, "job expired").Attrs[logattr.JobID])
}

func TestLowFreeSpaceLogsTheSetting(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c), func(d *jobs.Deps) {
		d.MinFreeSpace = 1 << 30
		d.FreeSpace = func(string) (uint64, error) { return 1 << 20, nil }
	})
	_, err := h.m.Create(t.Context(), jobs.Anyone, testURL, audioOptions(), "")
	require.ErrorIs(t, err, jobs.ErrLowDisk)

	low := one(t, c, "free space below minimum")
	assert.Equal(t, slog.LevelWarn, low.Level)
	assert.Equal(t, "YTDLPARR_DATA_DIR", low.Attrs[logattr.Setting])
	assert.Equal(t, "1048576", low.Attrs[logattr.Bytes])
}

func TestQueueDepthLogsAtDebugOnChange(t *testing.T) {
	c := &testutil.LogCapture{}
	b := newBlocker()
	h := newHarness(t, b.runner(), capturing(c), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	h.create(t, audioOptions())
	b.wait(t)
	h.create(t, audioOptions())

	recs := c.Find("queue changed")
	require.NotEmpty(t, recs)
	last := recs[len(recs)-1]
	assert.Equal(t, slog.LevelDebug, last.Level)
	assert.Equal(t, "1", last.Attrs[logattr.Queued])
	assert.Equal(t, "1", last.Attrs[logattr.Running])
	for i := 1; i < len(recs); i++ {
		assert.NotEqual(t, recs[i-1].Attrs, recs[i].Attrs, "logged only on change")
	}
}

type flakyStore struct {
	*jobstore.Memory
	fail atomic.Int32
}

func (s *flakyStore) Put(ctx context.Context, r jobs.Record) error {
	if s.fail.Add(-1) >= 0 {
		return errors.New("disk full")
	}
	return s.Memory.Put(ctx, r)
}

func TestStoreWriteRecoveryIsLoggedOnce(t *testing.T) {
	c := &testutil.LogCapture{}
	store := &flakyStore{Memory: jobstore.NewMemory()}
	store.fail.Store(1)
	h := newHarness(t, succeed(), capturing(c), func(d *jobs.Deps) { d.Store = store })
	id := h.create(t, audioOptions()).ID
	h.waitTerminal(t, id)
	require.NoError(t, h.m.Shutdown(t.Context()))

	assert.Equal(t, slog.LevelError, one(t, c, "job store put failed").Level)
	assert.Equal(t, slog.LevelInfo, one(t, c, "job store writes recovered").Level)
}

func TestJobURLIsLoggedOnlyAsAHostAtInfo(t *testing.T) {
	const planted = "SENTINEL-url-query-5e2d"
	raw := testURL + "?token=" + planted
	for _, level := range []slog.Level{slog.LevelInfo, slog.LevelDebug} {
		c := &testutil.LogCapture{Level: level}
		h := newHarness(t, succeed(), capturing(c))
		j, err := h.m.Create(t.Context(), jobs.Anyone, raw, audioOptions(), "")
		require.NoError(t, err)
		h.waitTerminal(t, j.ID)

		assert.NotContains(t, c.String(), planted)
		created := one(t, c, "job created")
		assert.Equal(t, "fixtures.invalid", created.Attrs[logattr.URLHost])
		if level == slog.LevelDebug {
			assert.Equal(t, testURL+"?<redacted>", created.Attrs[logattr.URL])
		} else {
			assert.NotContains(t, created.Attrs, logattr.URL)
		}
	}
}

func TestCookieTextNeverReachesTheLog(t *testing.T) {
	const sentinel = "SENTINEL-cookie-value-8a3f"
	text := "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tname\t" + sentinel + "\n"
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c))
	j, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), text)
	require.NoError(t, err)
	h.waitTerminal(t, j.ID)

	assert.NotContains(t, c.String(), sentinel)
	assert.NotContains(t, c.String(), filepath.Join(h.dataDir, "cookies"))
	assert.Equal(t, "true", one(t, c, "job created").Attrs[logattr.UseCookies])
	_, statErr := os.Stat(cookiePath(h, j.ID))
	assert.True(t, os.IsNotExist(statErr))
	assert.NotContains(t, c.String(), "cookies.txt")
}

func TestTheRunContextCarriesTheRequestID(t *testing.T) {
	seen := make(chan string, 1)
	h := newHarness(t, runnerFunc(func(ctx context.Context, _ []string, _ func(ytdlp.Event)) ytdlp.Result {
		seen <- logattr.RequestIDFrom(ctx)
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}))
	j, err := h.m.Create(logattr.WithRequestID(t.Context(), "req-7"), jobs.Anyone, testURL, audioOptions(), "")
	require.NoError(t, err)
	h.waitTerminal(t, j.ID)
	assert.Equal(t, "req-7", <-seen, "yt-dlp's debug lines carry the request that created the job")
}

func TestJobLinesCarryTheOwnerOnlyWhenSet(t *testing.T) {
	c := &testutil.LogCapture{}
	h := newHarness(t, succeed(), capturing(c), func(d *jobs.Deps) { d.StagingTTL = time.Hour; d.MaxJobs = 3 })
	deleted := h.createAs(t, owner, audioOptions()).ID
	expired := h.createAs(t, owner, audioOptions()).ID
	ownerless := h.createAs(t, jobs.Anyone, audioOptions()).ID
	for _, id := range []string{deleted, expired, ownerless} {
		h.waitTerminal(t, id)
	}
	require.NoError(t, h.m.Delete(t.Context(), owner, deleted))
	h.clock.Advance(2 * time.Hour)
	h.ticks <- time.Time{}
	require.Eventually(t, func() bool { return len(c.Find("job expired")) == 2 }, waitFor, tick)

	evicted := h.createAs(t, owner, audioOptions()).ID
	h.waitTerminal(t, evicted)
	for range 3 {
		h.waitTerminal(t, h.createAs(t, jobs.Anyone, audioOptions()).ID)
	}
	eventually(t, c, "job evicted")

	owned := map[string]bool{deleted: true, expired: true, evicted: true}
	seen := map[string]bool{}
	for _, r := range c.Records() {
		id, ok := r.Attrs[logattr.JobID]
		if !ok || !strings.HasPrefix(r.Message, "job ") {
			continue
		}
		user, hasUser := r.Attrs[logattr.User]
		if owned[id] {
			assert.Equal(t, "owner", user, "%s", r)
			seen[r.Message] = true
		} else {
			assert.False(t, hasUser, "%s", r)
		}
	}
	for _, msg := range []string{"job created", "job started", "job phase", "job completed", "job deleted", "job expired", "job evicted"} {
		assert.True(t, seen[msg], "an owned %q line", msg)
	}
}

var errBroken = errors.New("broken")

func TestFailureLinesCarryTheOwnerOnlyWhenSet(t *testing.T) {
	for _, tt := range []struct {
		msg    string
		runner jobs.Runner
		tweak  func(*jobs.Deps)
	}{
		{"publish", succeed(), func(d *jobs.Deps) { d.Publisher = &fakePublisher{err: errBroken} }},
		{"yt-dlp run failed", returning(ytdlp.Result{ExitCode: -1, Err: errBroken}), func(*jobs.Deps) {}},
	} {
		t.Run(tt.msg, func(t *testing.T) {
			c := &testutil.LogCapture{}
			h := newHarness(t, tt.runner, capturing(c), tt.tweak)
			owned := h.createAs(t, owner, audioOptions()).ID
			ownerless := h.createAs(t, jobs.Anyone, audioOptions()).ID
			h.waitTerminal(t, owned)
			h.waitTerminal(t, ownerless)

			byJob := map[string]testutil.LogRecord{}
			for _, r := range c.Find(tt.msg) {
				byJob[r.Attrs[logattr.JobID]] = r
			}
			require.Len(t, byJob, 2, "%s", c.String())
			assert.Equal(t, "owner", byJob[owned].Attrs[logattr.User])
			assert.NotContains(t, byJob[ownerless].Attrs, logattr.User)
		})
	}
}

func TestTheRunContextCarriesTheOwnerOnlyWhenSet(t *testing.T) {
	seen := make(chan string, 2)
	h := newHarness(t, runnerFunc(func(ctx context.Context, _ []string, _ func(ytdlp.Event)) ytdlp.Result {
		seen <- logattr.UserFrom(ctx)
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}))
	h.waitTerminal(t, h.createAs(t, owner, audioOptions()).ID)
	assert.Equal(t, "owner", <-seen, "yt-dlp's debug lines carry the job's owner")
	h.waitTerminal(t, h.createAs(t, jobs.Anyone, audioOptions()).ID)
	assert.Empty(t, <-seen)
}
