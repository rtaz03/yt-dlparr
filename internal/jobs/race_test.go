package jobs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const raceRounds = 20

func assertStoreMatches(t *testing.T, h *harness, deleted []string) {
	t.Helper()
	ctx := t.Context()
	for _, j := range h.m.List(ctx, jobs.Anyone) {
		rec, err := h.store.Get(ctx, j.ID)
		require.NoError(t, err, "job %s is not in the store", j.ID)
		assert.Equal(t, j.State, rec.State, "job %s", j.ID)
		assert.Equal(t, j.Phase, rec.Phase, "job %s", j.ID)
		assert.Len(t, rec.Files, len(j.Files), "job %s", j.ID)
	}
	for _, id := range deleted {
		_, err := h.store.Get(ctx, id)
		require.ErrorIs(t, err, jobs.ErrNotFound, "deleted job %s is still stored", id)
	}
}

func assertNoCookies(t *testing.T, h *harness) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(h.dataDir, "cookies"))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	require.NoError(t, err)
	assert.Empty(t, entries, "cookie files outlive the shutdown")
}

func TestShutdownRacesCreateCancelAndDelete(t *testing.T) {
	for range raceRounds {
		h := newHarness(t, succeed(), func(d *jobs.Deps) { d.MaxConcurrent = 2; d.MaxQueued = 1000 })
		ctx := t.Context()
		start := make(chan struct{})
		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			deleted []string
		)
		for w := range 6 {
			wg.Go(func() {
				<-start
				for i := 0; ; i++ {
					o, text := audioOptions(), ""
					if (w+i)%3 == 0 {
						o, text = cookiesOptions(), validCookies
					}
					j, err := h.m.Create(ctx, jobs.Anyone, testURL, o, text)
					if errors.Is(err, jobs.ErrShuttingDown) {
						return
					}
					if err != nil {
						assert.Failf(t, "create failed", "%v", err)
						return
					}
					if i%2 == 0 {
						if _, err := h.m.Cancel(ctx, jobs.Anyone, j.ID); err != nil && !errors.Is(err, jobs.ErrConflict) {
							assert.Failf(t, "cancel failed", "%v", err)
						}
					}
					if err := h.m.Delete(ctx, jobs.Anyone, j.ID); err == nil {
						mu.Lock()
						deleted = append(deleted, j.ID)
						mu.Unlock()
					} else if !errors.Is(err, jobs.ErrConflict) {
						assert.Failf(t, "delete failed", "%v", err)
					}
				}
			})
		}
		wg.Go(func() {
			<-start
			if err := h.m.Shutdown(ctx); err != nil {
				assert.Failf(t, "shutdown failed", "%v", err)
			}
		})
		close(start)
		wg.Wait()

		for _, j := range h.m.List(ctx, jobs.Anyone) {
			assert.NotEqual(t, jobs.StateRunning, j.State, "job %s still runs after shutdown", j.ID)
		}
		assertStoreMatches(t, h, deleted)
		assertNoCookies(t, h)
	}
}

func TestCancelRacesSettleAndTimeout(t *testing.T) {
	for range raceRounds {
		release := make(chan struct{})
		inner := succeed()
		h := newHarness(t, runnerFunc(func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
			<-release
			return inner(ctx, argv, on)
		}), func(d *jobs.Deps) { d.JobTimeout = time.Hour })
		ctx := t.Context()
		id := h.create(t, audioOptions()).ID
		tm := h.timers.next(t)

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			<-start
			close(release)
		})
		wg.Go(func() {
			<-start
			if _, err := h.m.Cancel(ctx, jobs.Anyone, id); err != nil && !errors.Is(err, jobs.ErrConflict) {
				assert.Failf(t, "cancel failed", "%v", err)
			}
		})
		wg.Go(func() {
			<-start
			tm.fn()
		})
		close(start)
		wg.Wait()

		j := h.waitTerminal(t, id)
		published := h.pub.calls.Load()
		switch j.State {
		case jobs.StateCompleted:
			require.Len(t, j.Files, 1)
			assert.Equal(t, int32(1), published)
			assert.FileExists(t, filepath.Join(h.audioDir, stagedName))
		case jobs.StateCancelled:
			assert.Empty(t, j.Files)
			assert.Zero(t, published, "a cancelled job never publishes")
			assert.NoDirExists(t, filepath.Join(h.stagingDir, id))
		case jobs.StateFailed:
			assert.Equal(t, jobs.ErrorCodeTimeout, j.ErrorCode)
			assert.Zero(t, published)
		case jobs.StateQueued, jobs.StateRunning:
			require.Failf(t, "not terminal", "job %s is %s", id, j.State)
		}
		require.NoError(t, h.m.Shutdown(ctx))
		assertStoreMatches(t, h, nil)
	}
}

func TestDeleteRacesExpiry(t *testing.T) {
	for range raceRounds {
		h := newHarness(t, succeed(), func(d *jobs.Deps) { d.StagingTTL = time.Hour })
		ctx := t.Context()
		events := h.subscribe(t)
		id := h.create(t, browserOnlyOptions()).ID
		h.waitTerminal(t, id)
		h.clock.Advance(2 * time.Hour)

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			<-start
			h.ticks <- time.Time{}
		})
		wg.Go(func() {
			<-start
			if err := h.m.Delete(ctx, jobs.Anyone, id); err != nil && !errors.Is(err, jobs.ErrNotFound) {
				assert.Failf(t, "delete failed", "%v", err)
			}
		})
		close(start)
		wg.Wait()

		require.NoError(t, h.m.Shutdown(ctx))
		removed := 0
		for ev := range events {
			if ev.Kind == jobs.EventRemoved && ev.RemovedID == id {
				removed++
			}
		}
		assert.Equal(t, 1, removed, "the job is removed once")
		_, err := h.m.Get(ctx, jobs.Anyone, id)
		require.ErrorIs(t, err, jobs.ErrNotFound)
		_, err = h.store.Get(ctx, id)
		require.ErrorIs(t, err, jobs.ErrNotFound)
		assert.NoDirExists(t, filepath.Join(h.stagingDir, id))
	}
}

func TestSubscriberChurnWhileEventsClose(t *testing.T) {
	for range raceRounds {
		h := newHarness(t, succeed(), func(d *jobs.Deps) { d.MaxQueued = 1000 })
		ctx := t.Context()
		var closed atomic.Bool
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				<-start
				for {
					done := closed.Load()
					ch, stop := h.m.Subscribe(jobs.Anyone)
					select {
					case <-ch:
					default:
					}
					stop()
					for range ch {
					}
					if done {
						return
					}
				}
			})
		}
		wg.Go(func() {
			<-start
			for range 10 {
				if _, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), ""); err != nil {
					if !errors.Is(err, jobs.ErrShuttingDown) {
						assert.Failf(t, "create failed", "%v", err)
					}
					return
				}
			}
		})
		wg.Go(func() {
			<-start
			if err := h.m.Shutdown(ctx); err != nil {
				assert.Failf(t, "shutdown failed", "%v", err)
			}
			closed.Store(true)
		})
		close(start)
		wg.Wait()

		late, stop := h.m.Subscribe(jobs.Anyone)
		_, ok := <-late
		assert.False(t, ok, "a subscriber after shutdown gets a closed channel")
		stop()
	}
}

func TestDoubleCancelEndsTheJobOnce(t *testing.T) {
	for _, running := range []bool{false, true} {
		for range raceRounds {
			b := newBlocker()
			h := newHarness(t, b.runner(), func(d *jobs.Deps) { d.MaxConcurrent = 1 })
			ctx := t.Context()
			first := h.create(t, audioOptions()).ID
			b.wait(t)
			id := first
			if !running {
				id = h.create(t, audioOptions()).ID
			}
			events := h.subscribe(t)

			start := make(chan struct{})
			var wg sync.WaitGroup
			for range 2 {
				wg.Go(func() {
					<-start
					if _, err := h.m.Cancel(ctx, jobs.Anyone, id); err != nil && !errors.Is(err, jobs.ErrConflict) {
						assert.Failf(t, "cancel failed", "%v", err)
					}
				})
			}
			close(start)
			wg.Wait()

			assert.Equal(t, jobs.StateCancelled, h.waitTerminal(t, id).State)
			require.NoError(t, h.m.Shutdown(ctx))
			cancelled := 0
			for ev := range events {
				if ev.Kind == jobs.EventJob && ev.Job.ID == id && ev.Job.State == jobs.StateCancelled {
					cancelled++
				}
			}
			assert.Equal(t, 1, cancelled, "one job event at the final state")
			assertStoreMatches(t, h, nil)
		}
	}
}

func TestDeleteWhileSavingIsAConflict(t *testing.T) {
	pub := &gatedPublisher{entered: make(chan struct{}, 1), release: make(chan struct{})}
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Publisher = pub })
	ctx := t.Context()
	id := h.create(t, audioOptions()).ID
	<-pub.entered

	require.ErrorIs(t, h.m.Delete(ctx, jobs.Anyone, id), jobs.ErrConflict)
	close(pub.release)

	assert.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)
	assert.FileExists(t, filepath.Join(h.audioDir, stagedName))
	require.NoError(t, h.m.Delete(ctx, jobs.Anyone, id))
	assert.FileExists(t, filepath.Join(h.audioDir, stagedName), "delete never touches a saved file")
}

var errProbe = errors.New("probe refused")

type writeGatedJar struct {
	jobs.CookieJar
	entered  chan struct{}
	proceed  chan struct{}
	writing  atomic.Int32
	overlaps atomic.Int32
}

func (g *writeGatedJar) Write(id, text string) error {
	g.writing.Add(1)
	defer g.writing.Add(-1)
	g.entered <- struct{}{}
	<-g.proceed
	return g.CookieJar.Write(id, text)
}

func (g *writeGatedJar) Sweep() error {
	if g.writing.Load() > 0 {
		g.overlaps.Add(1)
	}
	return g.CookieJar.Sweep()
}

func TestShutdownWaitsForACreateSavingCookies(t *testing.T) {
	g := &writeGatedJar{entered: make(chan struct{}, 1), proceed: make(chan struct{})}
	h := newHarness(t, succeed(), func(d *jobs.Deps) {
		g.CookieJar = d.Cookies
		d.Cookies = g
		d.FreeSpace = func(string) (uint64, error) {
			if g.writing.Load() > 0 {
				return 0, errProbe
			}
			return 1, nil
		}
	})
	ctx := t.Context()

	created := make(chan error, 1)
	go func() {
		_, err := h.m.Create(ctx, jobs.Anyone, testURL, cookiesOptions(), validCookies)
		created <- err
	}()
	<-g.entered

	shut := make(chan error, 1)
	go func() { shut <- h.m.Shutdown(ctx) }()
	for {
		_, err := h.m.Create(ctx, jobs.Anyone, testURL, audioOptions(), "")
		if errors.Is(err, jobs.ErrShuttingDown) {
			break
		}
		require.ErrorIs(t, err, errProbe)
	}
	close(g.proceed)

	require.ErrorIs(t, <-created, jobs.ErrShuttingDown)
	require.NoError(t, <-shut)
	assert.Zero(t, g.overlaps.Load(), "shutdown swept the cookies folder while a create was writing to it")
	assertNoCookies(t, h)
}
