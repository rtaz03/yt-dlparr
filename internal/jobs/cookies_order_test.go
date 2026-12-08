package jobs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type gatedJar struct {
	jobs.CookieJar
	dir     string
	entered chan string
	proceed chan struct{}
}

func (g *gatedJar) Remove(id string) error {
	if _, err := os.Stat(filepath.Join(g.dir, id+".txt")); err == nil {
		g.entered <- id
		<-g.proceed
	}
	return g.CookieJar.Remove(id)
}

func gateCookies(g **gatedJar) func(*jobs.Deps) {
	return func(d *jobs.Deps) {
		*g = &gatedJar{
			CookieJar: d.Cookies,
			dir:       filepath.Join(d.DataDir, "cookies"),
			entered:   make(chan string, 16),
			proceed:   make(chan struct{}),
		}
		d.Cookies = *g
	}
}

func (g *gatedJar) await(t *testing.T) string {
	t.Helper()
	select {
	case id := <-g.entered:
		return id
	case <-time.After(waitFor):
		require.FailNow(t, "the cookies file was never removed")
		return ""
	}
}

func assertNotEndedYet(t *testing.T, h *harness, events <-chan jobs.Event, id string) {
	t.Helper()
	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.False(t, j.State.Terminal(), "Get shows %s before the cookies file is gone", j.State)
	for _, put := range h.store.of(id) {
		assert.False(t, jobs.State(put).Terminal(), "the store holds %s before the cookies file is gone", put)
	}
	for {
		select {
		case ev := <-events:
			if ev.Kind == jobs.EventJob && ev.Job.ID == id {
				assert.False(t, ev.Job.State.Terminal(), "an event shows %s before the cookies file is gone", ev.Job.State)
			}
		default:
			return
		}
	}
}

func createWithCookies(t *testing.T, h *harness) string {
	t.Helper()
	j, err := h.m.Create(t.Context(), jobs.Anyone, testURL, cookiesOptions(), validCookies)
	require.NoError(t, err)
	return j.ID
}

func failRun() runnerFunc {
	return func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: nope"}
	}
}

type unsafeGatedPath struct{ *gatedJar }

func (unsafeGatedPath) Path(string) (string, error) {
	return "", errors.New("unsafe job ID")
}

func lastTimer(t *testing.T, h *harness) func() {
	t.Helper()
	fn := h.timers.next(t).fn
	for {
		select {
		case tm := <-h.timers.armed:
			fn = tm.fn
		default:
			return fn
		}
	}
}

func TestCookiesAreGoneBeforeTheJobEnds(t *testing.T) {
	cases := []struct {
		name  string
		end   jobs.State
		setup func(t *testing.T) (*harness, *gatedJar, string)
	}{
		{"cookie path fails", jobs.StateFailed, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			h := newHarness(t, succeed(), gateCookies(&g), func(d *jobs.Deps) { d.Cookies = unsafeGatedPath{g} })
			return h, g, ""
		}},
		{"staging fails", jobs.StateFailed, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			h := newHarness(t, succeed(), gateCookies(&g))
			h.stager.err = errors.New("no space left on device")
			return h, g, ""
		}},
		{"run fails", jobs.StateFailed, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			return newHarness(t, failRun(), gateCookies(&g)), g, ""
		}},
		{"run succeeds", jobs.StateCompleted, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			return newHarness(t, succeed(), gateCookies(&g)), g, ""
		}},
		{"cancelled while queued", jobs.StateCancelled, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			b := newBlocker()
			h := newHarness(t, b.runner(), gateCookies(&g), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
			h.create(t, audioOptions())
			b.wait(t)
			id := createWithCookies(t, h)
			go func() {
				_, err := h.m.Cancel(context.WithoutCancel(t.Context()), jobs.Anyone, id)
				assert.NoError(t, err)
			}()
			return h, g, id
		}},
		{"cancelled while running", jobs.StateCancelled, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			b := newBlocker()
			h := newHarness(t, b.runner(), gateCookies(&g))
			id := createWithCookies(t, h)
			b.wait(t)
			_, err := h.m.Cancel(t.Context(), jobs.Anyone, id)
			require.NoError(t, err)
			return h, g, id
		}},
		{"timed out", jobs.StateFailed, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			b := newBlocker()
			h := newHarness(t, b.runner(), gateCookies(&g), func(d *jobs.Deps) { d.JobTimeout = time.Hour })
			id := createWithCookies(t, h)
			b.wait(t)
			h.timers.next(t).fn()
			return h, g, id
		}},
		{"stalled", jobs.StateFailed, func(t *testing.T) (*harness, *gatedJar, string) {
			t.Helper()
			var g *gatedJar
			b := newBlocker()
			h := newHarness(t, b.runner(), gateCookies(&g), func(d *jobs.Deps) { d.StallTimeout = time.Minute })
			id := createWithCookies(t, h)
			b.wait(t)
			lastTimer(t, h)()
			return h, g, id
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, g, id := c.setup(t)
			events := h.subscribe(t)
			if id == "" {
				id = createWithCookies(t, h)
			}

			assert.Equal(t, id, g.await(t))
			assertNotEndedYet(t, h, events, id)
			close(g.proceed)

			j := h.waitTerminal(t, id)
			assert.Equal(t, c.end, j.State)
			assert.NoFileExists(t, cookiePath(h, id))
		})
	}
}

func TestEvictionNeverFindsCookiesLeft(t *testing.T) {
	var g *gatedJar
	h := newHarness(t, succeed(), gateCookies(&g), func(d *jobs.Deps) { d.MaxConcurrent = 1; d.MaxJobs = 1 })
	close(g.proceed)
	id := createWithCookies(t, h)
	assert.Equal(t, id, g.await(t))
	h.waitTerminal(t, id)
	events := h.subscribe(t)

	h.create(t, audioOptions())

	assert.Equal(t, jobs.Event{Kind: jobs.EventRemoved, RemovedID: id}, nextEvent(t, events))
	assert.NoFileExists(t, cookiePath(h, id))
	assert.Empty(t, g.entered, "the evicted job's cookies were already gone when it ended")
}

func TestShutdownRemovesCookiesWithoutEndingJobs(t *testing.T) {
	var g *gatedJar
	b := newBlocker()
	h := newHarness(t, b.runner(), gateCookies(&g), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	running := createWithCookies(t, h)
	b.wait(t)
	queued := createWithCookies(t, h)
	events := h.subscribe(t)
	done := make(chan error, 1)
	go func() { done <- h.m.Shutdown(context.WithoutCancel(t.Context())) }()

	for range 2 {
		id := g.await(t)
		assert.Contains(t, []string{running, queued}, id)
		assertNotEndedYet(t, h, events, id)
	}
	close(g.proceed)
	require.NoError(t, <-done)

	for _, id := range []string{running, queued} {
		j, err := h.m.Get(t.Context(), jobs.Anyone, id)
		require.NoError(t, err)
		assert.Equal(t, jobs.StateQueued, j.State, "shutdown leaves %s for recovery", id)
		assert.NoFileExists(t, cookiePath(h, id))
	}
}

func TestCookiesRemovalFailureStillEndsTheJob(t *testing.T) {
	h := newHarness(t, nil, func(d *jobs.Deps) {
		dir := filepath.Join(d.DataDir, "cookies")
		inner := succeed()
		d.Runner = runnerFunc(func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
			p := filepath.Join(dir, filepath.Base(stagingDir(argv))+".txt")
			if err := os.Remove(p); err != nil {
				return ytdlp.Result{ExitCode: -1, Err: err}
			}
			if err := os.MkdirAll(filepath.Join(p, "pinned"), 0o700); err != nil {
				return ytdlp.Result{ExitCode: -1, Err: err}
			}
			return inner(ctx, argv, on)
		})
	})
	id := createWithCookies(t, h)

	j := h.waitTerminal(t, id)
	assert.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	logs := h.logs.String()
	assert.Contains(t, logs, "remove cookies file")
	assert.Contains(t, logs, "<cookies>")
	assert.NotContains(t, logs, filepath.Join(h.dataDir, "cookies"))
}

func TestCancelWhileAQueuedCancelRemovesCookies(t *testing.T) {
	var g *gatedJar
	b := newBlocker()
	h := newHarness(t, b.runner(), gateCookies(&g), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
	h.create(t, audioOptions())
	b.wait(t)
	id := createWithCookies(t, h)
	first := make(chan jobs.Job, 1)
	go func() {
		j, err := h.m.Cancel(context.WithoutCancel(t.Context()), jobs.Anyone, id)
		assert.NoError(t, err)
		first <- j
	}()
	g.await(t)
	release := sync.OnceFunc(func() { close(g.proceed) })
	t.Cleanup(release)

	second := make(chan jobs.Job, 1)
	go func() {
		j, err := h.m.Cancel(context.WithoutCancel(t.Context()), jobs.Anyone, id)
		assert.NoError(t, err, "a second cancel joins the one in flight")
		second <- j
	}()
	select {
	case again := <-second:
		assert.Equal(t, jobs.StateQueued, again.State)
	case <-time.After(waitFor):
		require.FailNow(t, "a second cancel returns without waiting for the first one's cookies removal")
	}
	release()

	assert.Equal(t, jobs.StateCancelled, (<-first).State)
	assert.Equal(t, []string{"queued", "cancelled"}, h.flushedPuts(t, id))
}

type gatedStager struct {
	jobs.Stager
	entered chan string
	proceed chan struct{}
}

func (g *gatedStager) Remove(id string) error {
	g.entered <- id
	<-g.proceed
	return g.Stager.Remove(id)
}

func TestRequeueWithAPendingCancelEndsCancelled(t *testing.T) {
	var g *gatedStager
	b := newBlocker()
	h := newHarness(t, b.runner(), func(d *jobs.Deps) {
		g = &gatedStager{Stager: d.Stager, entered: make(chan string, 16), proceed: make(chan struct{})}
		d.Stager = g
	})
	id := createWithCookies(t, h)
	b.wait(t)
	done := make(chan error, 1)
	go func() { done <- h.m.Shutdown(context.WithoutCancel(t.Context())) }()
	select {
	case got := <-g.entered:
		assert.Equal(t, id, got)
	case <-time.After(waitFor):
		require.FailNow(t, "the worker never reached requeue")
	}

	_, err := h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	close(g.proceed)
	require.NoError(t, <-done)

	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateCancelled, j.State, "a cancel that lands before the requeue is honoured")
	assert.NoFileExists(t, cookiePath(h, id))
}
