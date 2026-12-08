package jobs_test

import (
	"context"
	"maps"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const sizeSample = 1500 * time.Millisecond

func videoEvent(status string, done float64) ytdlp.ProgressEvent {
	return ytdlp.ProgressEvent{Status: status, Downloaded: floatPtr(done), Total: floatPtr(400), Format: "299", VCodec: "avc1", ACodec: "none"}
}

func audioEvent(status string, done float64) ytdlp.ProgressEvent {
	return ytdlp.ProgressEvent{Status: status, Downloaded: floatPtr(done), Total: floatPtr(100), Format: "140", VCodec: "none", ACodec: "mp4a"}
}

func pp(status, name string) ytdlp.PostprocessEvent {
	return ytdlp.PostprocessEvent{Status: status, Postprocessor: name}
}

func collectProgress(t *testing.T, h *harness) func() []ytdlp.Progress {
	t.Helper()
	events, unsubscribe := h.m.Subscribe(jobs.Anyone)
	var (
		mu  sync.Mutex
		got []ytdlp.Progress
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range events {
			if ev.Kind == jobs.EventProgress {
				mu.Lock()
				got = append(got, *ev.Progress)
				mu.Unlock()
			}
		}
	}()
	return func() []ytdlp.Progress {
		unsubscribe()
		<-done
		mu.Lock()
		defer mu.Unlock()
		return got
	}
}

func steps(ps []ytdlp.Progress) []ytdlp.Step {
	var out []ytdlp.Step
	for _, p := range ps {
		if len(out) == 0 || out[len(out)-1] != p.Step {
			out = append(out, p.Step)
		}
	}
	return out
}

func TestStepsThroughAVideoJob(t *testing.T) {
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		for _, ev := range []ytdlp.Event{
			pp("started", "MetadataParser"), pp("finished", "MetadataParser"),
			videoEvent("downloading", 100), videoEvent("finished", 400),
			audioEvent("downloading", 50), audioEvent("finished", 100),
			pp("started", "Merger"), pp("finished", "Merger"),
			pp("started", "FixupM3u8"), pp("finished", "FixupM3u8"),
			pp("started", "Metadata"), pp("finished", "Metadata"),
			pp("started", "MoveFiles"), pp("finished", "MoveFiles"),
		} {
			on(ev)
		}
		p, err := stage(argv)
		if err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		return ytdlp.Result{ExitCode: 101, Files: []string{p}}
	}), func(d *jobs.Deps) { d.VideoDir = t.TempDir(); d.VideoTemplate = audioTemplate })
	h.clock.Freeze()
	collected := collectProgress(t, h)
	j := h.create(t, ytdlp.Options{})
	fin := h.waitTerminal(t, j.ID)
	require.Equal(t, jobs.StateCompleted, fin.State, fin.Error)
	got := collected()

	assert.Equal(t, []ytdlp.Step{
		ytdlp.StepDownloadVideo, ytdlp.StepDownloadAudio, ytdlp.StepMerge, ytdlp.StepOther,
		ytdlp.StepEmbedMetadata, ytdlp.StepSave,
	}, steps(got), "every step change is published, even inside the throttle")
	last := got[len(got)-1]
	assert.Equal(t, []ytdlp.Step{
		ytdlp.StepDownloadVideo, ytdlp.StepDownloadAudio, ytdlp.StepMerge, ytdlp.StepEmbedMetadata,
	}, last.DoneSteps)
	assert.Equal(t, int64(500), last.DoneBytes)
	assert.Equal(t, "saving", last.Phase)
	assert.Equal(t, []string{
		"queued", "running/downloading", "running/postprocessing", "running/saving", "completed",
	}, h.flushedPuts(t, j.ID), "a post-processor before the download leaves the phase alone")
}

type sizeScript struct {
	mu    sync.Mutex
	dirs  []string
	sizes map[string]int64
}

func (s *sizeScript) set(sizes map[string]int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sizes = maps.Clone(sizes)
}

func (s *sizeScript) read(dir string) (map[string]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirs = append(s.dirs, dir)
	return maps.Clone(s.sizes), nil
}

type sampleTicker struct {
	ticks   chan time.Time
	stopped chan struct{}
	started chan struct{}
}

func newSampleTicker() *sampleTicker {
	return &sampleTicker{ticks: make(chan time.Time), stopped: make(chan struct{}, 8), started: make(chan struct{}, 8)}
}

func (s *sampleTicker) tick(t *testing.T) {
	t.Helper()
	select {
	case s.ticks <- time.Time{}:
	case <-time.After(waitFor):
		require.FailNow(t, "nothing sampled the staging folder")
	}
}

func waitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(waitFor):
		require.FailNow(t, what)
	}
}

func estimateHarness(t *testing.T, r jobs.Runner, sizes *sizeScript, st *sampleTicker) *harness {
	t.Helper()
	return newHarness(t, r, func(d *jobs.Deps) {
		d.SizeSample = sizeSample
		d.StagingSizes = sizes.read
		expiry := d.Tick
		d.Tick = func(dur time.Duration) (<-chan time.Time, func()) {
			if dur != sizeSample {
				return expiry(dur)
			}
			st.started <- struct{}{}
			return st.ticks, func() { st.stopped <- struct{}{} }
		}
	})
}

func TestMergeEstimatesItsProgressFromTheGrowingFile(t *testing.T) {
	run := newScriptedRun()
	sizes := &sizeScript{}
	st := newSampleTicker()
	h := estimateHarness(t, run.runner(), sizes, st)
	h.clock.Freeze()
	id := h.create(t, ytdlp.Options{}).ID

	run.emit(t, videoEvent("finished", 400))
	run.emit(t, audioEvent("finished", 100))
	sizes.set(map[string]int64{"a.f299.mp4": 400, "a.f140.m4a": 100, "a.temp.mp4": 10, "a.JPG": 500})
	run.emit(t, pp("started", "Merger"))
	waitSignal(t, st.started, "the merge started no sampling")

	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, ytdlp.StepMerge, j.Progress.Step)
	assert.Nil(t, j.Progress.StepPercent, "nothing measured yet")

	sizes.set(map[string]int64{"a.f299.mp4": 400, "a.f140.m4a": 100, "a.temp.mp4": 250, "a.JPG": 500, "a.webp.png": 40})
	st.tick(t)
	j = h.wait(t, id, func(j jobs.Job) bool { return j.Progress.StepPercent != nil })
	assert.InDelta(t, 50.0, *j.Progress.StepPercent, 0, "yt-dlp's temp output against the inputs, images aside on both sides, even if FFmpeg created it first")

	sizes.set(map[string]int64{"a.f299.mp4": 400, "a.f140.m4a": 100, "a.temp.mp4": 900})
	st.tick(t)
	j = h.wait(t, id, func(j jobs.Job) bool { return *j.Progress.StepPercent != 50 })
	assert.InDelta(t, 99.0, *j.Progress.StepPercent, 0, "capped until the step finishes")

	run.emit(t, pp("finished", "Merger"))
	waitSignal(t, st.stopped, "the finished merge kept sampling")
	j, err = h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.InDelta(t, 100.0, *j.Progress.StepPercent, 0)
	assert.Contains(t, j.Progress.DoneSteps, ytdlp.StepMerge)

	sizes.mu.Lock()
	dirs := sizes.dirs
	sizes.mu.Unlock()
	require.NotEmpty(t, dirs)
	for _, d := range dirs {
		assert.Equal(t, filepath.Join(h.stagingDir, id), d, "only the job's own staging folder is sampled")
	}

	_, err = h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	h.waitTerminal(t, id)
}

func TestTranscodesHaveNoEstimate(t *testing.T) {
	run := newScriptedRun()
	sizes := &sizeScript{}
	st := newSampleTicker()
	h := estimateHarness(t, run.runner(), sizes, st)
	id := h.create(t, audioOptions()).ID

	run.emit(t, downloadEvents[2])
	run.emit(t, pp("started", "ExtractAudio"))
	j, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, ytdlp.StepExtractAudio, j.Progress.Step)
	assert.Nil(t, j.Progress.StepPercent)
	select {
	case <-st.started:
		assert.Fail(t, "a transcode has nothing to measure against")
	default:
	}

	_, err = h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	h.waitTerminal(t, id)
}

func TestTheRunsEndStopsSampling(t *testing.T) {
	run := newScriptedRun()
	sizes := &sizeScript{}
	st := newSampleTicker()
	h := estimateHarness(t, run.runner(), sizes, st)
	sizes.set(map[string]int64{"a.mp3": 100, "a.webp": 10})
	id := h.create(t, audioOptions()).ID

	run.emit(t, pp("started", "EmbedThumbnail"))
	waitSignal(t, st.started, "embedding started no sampling")
	_, err := h.m.Cancel(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	waitSignal(t, st.stopped, "a cancelled run kept sampling")
	assert.Equal(t, jobs.StateCancelled, h.waitTerminal(t, id).State)
}

type reportingPublisher struct {
	fakePublisher
	halfway chan struct{}
	finish  chan struct{}
}

func (p *reportingPublisher) Publish(ctx context.Context, staged, dir, saveDir string, progress func(int64, int64)) (string, error) {
	progress(0, 1000)
	progress(500, 1000)
	close(p.halfway)
	<-p.finish
	progress(1000, 1000)
	return p.fakePublisher.Publish(ctx, staged, dir, saveDir, progress)
}

func TestSavingReportsTheCopy(t *testing.T) {
	pub := &reportingPublisher{halfway: make(chan struct{}), finish: make(chan struct{})}
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Publisher = pub })
	id := h.create(t, audioOptions()).ID
	<-pub.halfway

	j := h.wait(t, id, func(j jobs.Job) bool {
		return j.Progress != nil && j.Progress.StepPercent != nil && *j.Progress.StepPercent == 50
	})
	assert.Equal(t, ytdlp.StepSave, j.Progress.Step)
	assert.Equal(t, "saving", j.Progress.Phase)
	close(pub.finish)
	assert.Equal(t, jobs.StateCompleted, h.waitTerminal(t, id).State)
}
