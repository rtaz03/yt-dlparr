package jobs_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const stallTimeout = 10 * time.Minute

type timerLog struct {
	mu     sync.Mutex
	timers []*fakeTimer
}

func (l *timerLog) AfterFunc(d time.Duration, fn func()) func() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	tm := &fakeTimer{d: d, fn: fn}
	l.timers = append(l.timers, tm)
	return func() bool { return !tm.stopped.Swap(true) }
}

func (l *timerLog) stalls() []*fakeTimer {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []*fakeTimer
	for _, tm := range l.timers {
		if tm.d == stallTimeout {
			out = append(out, tm)
		}
	}
	return out
}

func (l *timerLog) armed() []*fakeTimer {
	var out []*fakeTimer
	for _, tm := range l.stalls() {
		if !tm.stopped.Load() {
			out = append(out, tm)
		}
	}
	return out
}

type scriptedRun struct {
	steps chan ytdlp.Event
	acks  chan struct{}
}

func newScriptedRun() *scriptedRun {
	return &scriptedRun{steps: make(chan ytdlp.Event), acks: make(chan struct{})}
}

func (s *scriptedRun) runner() runnerFunc {
	return func(ctx context.Context, _ []string, on func(ytdlp.Event)) ytdlp.Result {
		for {
			select {
			case <-ctx.Done():
				return ytdlp.Result{ExitCode: -1, Err: ctx.Err()}
			case ev := <-s.steps:
				on(ev)
				s.acks <- struct{}{}
			}
		}
	}
}

func (s *scriptedRun) emit(t *testing.T, ev ytdlp.Event) {
	t.Helper()
	select {
	case s.steps <- ev:
	case <-time.After(waitFor):
		require.FailNow(t, "the run took no event")
	}
	select {
	case <-s.acks:
	case <-time.After(waitFor):
		require.FailNow(t, "the run did not handle the event")
	}
}

func stallHarness(t *testing.T, r jobs.Runner) (*harness, *timerLog) {
	t.Helper()
	log := &timerLog{}
	h := newHarness(t, r, func(d *jobs.Deps) {
		d.StallTimeout = stallTimeout
		d.AfterFunc = log.AfterFunc
	})
	return h, log
}

func waitArmed(t *testing.T, log *timerLog) []*fakeTimer {
	t.Helper()
	require.Eventually(t, func() bool { return len(log.stalls()) > 0 }, waitFor, tick)
	return log.stalls()
}

func TestStallFailsTheJob(t *testing.T) {
	run := newScriptedRun()
	h, log := stallHarness(t, run.runner())
	id := h.create(t, audioOptions()).ID
	run.emit(t, downloadEvents[0])

	armed := log.armed()
	require.Len(t, armed, 1)
	armed[0].fn()

	j := h.waitTerminal(t, id)
	assert.Equal(t, jobs.StateFailed, j.State)
	assert.Equal(t, jobs.ErrorCodeStalled, j.ErrorCode)
	assert.Equal(t, "The download stopped making progress.", j.Error)
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeStalled}, j.ErrorMessage)
	assert.NoDirExists(t, filepath.Join(h.stagingDir, id))
}

func TestStallStartsWithTheRun(t *testing.T) {
	run := newScriptedRun()
	h, log := stallHarness(t, run.runner())
	id := h.create(t, audioOptions()).ID

	timers := waitArmed(t, log)
	timers[0].fn()

	j := h.waitTerminal(t, id)
	assert.Equal(t, jobs.ErrorCodeStalled, j.ErrorCode, "a run that never prints a line stalls too")
}

func TestStallResetsOnEveryLine(t *testing.T) {
	run := newScriptedRun()
	h, log := stallHarness(t, run.runner())
	id := h.create(t, audioOptions()).ID
	waitArmed(t, log)

	run.emit(t, ytdlp.OutputEvent{})
	run.emit(t, ytdlp.RetryEvent{Attempt: 1, Max: 3})
	run.emit(t, downloadEvents[1])
	timers := log.stalls()
	require.Len(t, timers, 4, "the run's start and each line, retries included, arm the timer")
	assert.True(t, timers[0].stopped.Load())
	assert.True(t, timers[1].stopped.Load())
	assert.True(t, timers[2].stopped.Load())
	assert.False(t, timers[3].stopped.Load())

	timers[0].fn()
	timers[1].fn()
	timers[2].fn()
	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateRunning, j.State, "a timer replaced by a later line does nothing when it fires")

	_, err = h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateCancelled, h.waitTerminal(t, id).State)
	assert.True(t, timers[3].stopped.Load(), "the run's end stops the timer")
}

func TestStallPausesDuringPostprocessing(t *testing.T) {
	run := newScriptedRun()
	h, log := stallHarness(t, run.runner())
	id := h.create(t, audioOptions()).ID
	waitArmed(t, log)

	run.emit(t, ytdlp.PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"})
	assert.Empty(t, log.armed(), "FFmpeg runs silently; the job timeout bounds it")
	run.emit(t, ytdlp.OutputEvent{})
	run.emit(t, ytdlp.PostprocessEvent{Status: "processing", Postprocessor: "ExtractAudio"})
	assert.Empty(t, log.armed(), "lines during post-processing keep the timer paused")
	for _, tm := range log.stalls() {
		tm.fn()
	}
	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateRunning, j.State)

	run.emit(t, ytdlp.PostprocessEvent{Status: "finished", Postprocessor: "ExtractAudio"})
	armed := log.armed()
	require.Len(t, armed, 1, "the timer starts again after post-processing")
	armed[0].fn()
	assert.Equal(t, jobs.ErrorCodeStalled, h.waitTerminal(t, id).ErrorCode)
}

func TestStallOffWhenZero(t *testing.T) {
	log := &timerLog{}
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.AfterFunc = log.AfterFunc })
	id := h.create(t, audioOptions()).ID
	require.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)
	assert.Empty(t, log.timers)
}

func TestStallFiringTwiceFailsOnce(t *testing.T) {
	run := newScriptedRun()
	h, log := stallHarness(t, run.runner())
	id := h.create(t, audioOptions()).ID
	waitArmed(t, log)
	stall := log.armed()[0]
	stall.fn()
	stall.fn()
	assert.Equal(t, jobs.ErrorCodeStalled, h.waitTerminal(t, id).ErrorCode)
	assert.Equal(t, []string{"queued", "running/downloading", "failed"}, h.flushedPuts(t, id))
}
