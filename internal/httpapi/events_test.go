package httpapi

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type pipeResponse struct {
	header  http.Header
	status  int
	started chan struct{}
	body    *io.PipeWriter

	mu             sync.Mutex
	writeDeadlines []time.Time
	readDeadlines  []time.Time
	deadlineErr    error
}

func (p *pipeResponse) SetWriteDeadline(t time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.deadlineErr != nil {
		return p.deadlineErr
	}
	p.writeDeadlines = append(p.writeDeadlines, t)
	return nil
}

func (p *pipeResponse) SetReadDeadline(t time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.readDeadlines = append(p.readDeadlines, t)
	return nil
}

func (p *pipeResponse) deadlines() (write, read []time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.writeDeadlines), slices.Clone(p.readDeadlines)
}

func (p *pipeResponse) failDeadlines(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deadlineErr = err
}

func (p *pipeResponse) Header() http.Header { return p.header }

func (p *pipeResponse) WriteHeader(status int) {
	p.status = status
	close(p.started)
}

func (p *pipeResponse) Write(b []byte) (int, error) { return p.body.Write(b) }

func (p *pipeResponse) Flush() {}

type stream struct {
	status int
	header http.Header
	r      *bufio.Reader
	cancel context.CancelFunc
	resp   *pipeResponse
}

func openStream(t *testing.T, h *harness) *stream {
	t.Helper()
	return openPipe(t, h, "/api/events")
}

func openPipe(t *testing.T, h *harness, path string) *stream {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	pr, pw := io.Pipe()
	resp := &pipeResponse{header: http.Header{}, started: make(chan struct{}), body: pw}
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.handler.ServeHTTP(resp, req)
		_ = pw.Close()
	}()
	t.Cleanup(func() {
		cancel()
		_ = pr.Close()
		<-done
	})
	select {
	case <-resp.started:
	case <-done:
		require.FailNow(t, "the handler returned without writing a header")
	}
	return &stream{status: resp.status, header: resp.header, r: bufio.NewReader(pr), cancel: cancel, resp: resp}
}

func (s *stream) frame(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for {
		line, err := s.r.ReadString('\n')
		require.NoError(t, err, "partial frame %q", b.String())
		b.WriteString(line)
		if line == "\n" {
			return b.String()
		}
	}
}

func TestStreamEventsHeaders(t *testing.T) {
	h := newHarness(t)
	s := openStream(t, h)
	require.Equal(t, http.StatusOK, s.status)
	assert.Equal(t, "text/event-stream", s.header.Get("Content-Type"))
	assert.Equal(t, "no-cache", s.header.Get("Cache-Control"))
	assert.Equal(t, "no", s.header.Get("X-Accel-Buffering"))
	assert.Equal(t, "nosniff", s.header.Get("X-Content-Type-Options"))
}

func TestStreamEventsFraming(t *testing.T) {
	h := newHarness(t)
	s := openStream(t, h)

	j := sampleJob()
	h.jobs.events <- jobs.Event{Kind: jobs.EventJob, Job: &j}
	f := s.frame(t)
	require.True(t, strings.HasPrefix(f, "event: job\ndata: {"), f)
	data := strings.TrimSuffix(strings.TrimPrefix(f, "event: job\ndata: "), "\n\n")
	assert.NotContains(t, data, "\n")
	assert.JSONEq(t, `{
		"id": "`+jobID+`", "url": "https://fixtures.invalid/audio", "kind": "audio",
		"options": {
			"audioOnly": true, "videoQuality": "best", "videoContainer": "mp4", "audioFormat": "mp3",
			"embedThumbnail": true, "embedMetadata": true, "embedChapters": true,
			"subtitles": false, "subtitleLangs": "en", "sponsorblockMode": "off",
			"sponsorblockCategories": ["sponsor", "selfpromo"], "useCookies": false,
			"saveToServer": true, "downloadToBrowser": true
		},
		"state": "queued", "phase": null, "progress": null, "error": null, "errorCode": null, "errorMessage": null,
		"createdAt": "2026-12-06T10:00:00Z", "startedAt": null, "finishedAt": null, "expiresAt": null,
		"files": []
	}`, data)

	p := ytdlp.Progress{
		JobID: jobID, Phase: "downloading", Percent: new(42.1), DownloadedBytes: new(int64(1048576)), Pass: 1,
		Step: ytdlp.StepDownloadAudio, StepPercent: new(42.1),
	}
	h.jobs.events <- jobs.Event{Kind: jobs.EventProgress, Progress: &p}
	f = s.frame(t)
	require.True(t, strings.HasPrefix(f, "event: progress\ndata: "), f)
	assert.JSONEq(t, `{
		"jobId": "`+jobID+`", "phase": "downloading", "percent": 42.1, "downloadedBytes": 1048576,
		"totalBytes": null, "speed": null, "eta": null, "pass": 1, "retry": null,
		"step": "download-audio", "stepPercent": 42.1, "doneSteps": [], "doneBytes": 0
	}`, strings.TrimSuffix(strings.TrimPrefix(f, "event: progress\ndata: "), "\n\n"))

	h.jobs.events <- jobs.Event{Kind: jobs.EventRemoved, RemovedID: jobID}
	assert.Equal(t, "event: job-removed\ndata: {\"id\":\""+jobID+"\"}\n\n", s.frame(t))
}

func TestStreamEventsHeartbeat(t *testing.T) {
	h := newHarness(t)
	s := openStream(t, h)
	h.ticker.ticks <- time.Time{}
	assert.Equal(t, ": ping\n\n", s.frame(t))
	intervals, _ := h.ticker.state()
	assert.Equal(t, []time.Duration{15 * time.Second}, intervals)
}

func TestStreamEventsTimingsComeFromDeps(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Ping = 7 * time.Second })
	s := openStream(t, h)
	h.ticker.ticks <- time.Time{}
	s.frame(t)
	intervals, _ := h.ticker.state()
	assert.Equal(t, []time.Duration{7 * time.Second}, intervals)
	write, _ := s.resp.deadlines()
	assert.Equal(t, testNow.Add(14*time.Second), write[len(write)-1], "a frame may take two pings")
}

func TestRetryAfterComesFromDeps(t *testing.T) {
	h := newHarness(t, func(d *Deps) {
		d.RetryAfter = 7 * time.Second
		d.Ready = ReadyChecks{{Name: "startup", Check: func(context.Context) error { return errors.New("starting") }}}
	})
	assert.Equal(t, "7", h.postJob(`{"url":"https://example.com/v"}`).Header().Get("Retry-After"))
	assert.Equal(t, "7", h.get("/readyz").Header().Get("Retry-After"))
}

func TestStreamEventsUnsubscribesWhenTheClientLeaves(t *testing.T) {
	h := newHarness(t)
	s := openStream(t, h)
	sub, unsub := h.jobs.subscriptions()
	require.Equal(t, 1, sub)
	assert.Zero(t, unsub)

	s.cancel()
	require.Eventually(t, func() bool {
		_, unsub := h.jobs.subscriptions()
		_, stops := h.ticker.state()
		return unsub == 1 && stops == 1
	}, 5*time.Second, 10*time.Millisecond)
}

func TestStreamEventsEndsWhenTheSubscriptionCloses(t *testing.T) {
	h := newHarness(t)
	s := openStream(t, h)
	close(h.jobs.events)
	_, err := s.r.ReadString('\n')
	require.Error(t, err)
	require.Eventually(t, func() bool {
		_, unsub := h.jobs.subscriptions()
		return unsub == 1
	}, 5*time.Second, 10*time.Millisecond)
}

func TestReadyzReportsTheJobStoreCheck(t *testing.T) {
	failing := func(d *Deps) {
		d.Ready = append(d.Ready, ReadyCheck{Name: "job-store", Check: func(context.Context) error {
			return errStoreWriteFailed
		}})
	}
	h := newHarness(t, failing)
	w := h.get("/readyz/job-store")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "[-]job-store failed: the last write failed\n", w.Body.String())
}

type testError string

func (e testError) Error() string { return string(e) }

const errStoreWriteFailed testError = "the last write failed"

func TestStreamEventsSetsAWriteDeadlineBeforeEveryFrame(t *testing.T) {
	h := newHarness(t)
	s := openStream(t, h)
	j := sampleJob()
	h.jobs.events <- jobs.Event{Kind: jobs.EventJob, Job: &j}
	s.frame(t)
	h.ticker.ticks <- time.Time{}
	s.frame(t)

	write, read := s.resp.deadlines()
	want := testNow.Add(30 * time.Second)
	assert.Equal(t, []time.Time{{}, want, want, want}, write, "the policy clears it, then the header flush, the event and the ping each set it")
	assert.Equal(t, []time.Time{{}}, read, "the read deadline is cleared")
}

func TestStreamEventsEndsWhenTheWriteDeadlineFails(t *testing.T) {
	h := newHarness(t)
	s := openStream(t, h)
	s.resp.failDeadlines(http.ErrNotSupported)

	j := sampleJob()
	h.jobs.events <- jobs.Event{Kind: jobs.EventJob, Job: &j}
	_, err := s.r.ReadString('\n')
	require.Error(t, err)
	require.Eventually(t, func() bool {
		_, unsub := h.jobs.subscriptions()
		return unsub == 1
	}, 5*time.Second, 10*time.Millisecond)
	assert.Contains(t, h.logs.String(), "event stream ended")
}

func TestStreamEventsCapsOpenStreams(t *testing.T) {
	h := newHarness(t)
	streams := make([]*stream, 64)
	for i := range streams {
		streams[i] = openStream(t, h)
		require.Equal(t, http.StatusOK, streams[i].status)
	}

	w := h.get("/api/events")
	p := requireProblem(t, w, http.StatusServiceUnavailable)
	assert.Equal(t, "Too many event streams are open. Close another tab and try again.", p.Detail)
	assert.Equal(t, "5", w.Header().Get("Retry-After"))
	sub, _ := h.jobs.subscriptions()
	assert.Equal(t, 64, sub, "a refused stream never subscribes")

	streams[0].cancel()
	require.Eventually(t, func() bool {
		_, unsub := h.jobs.subscriptions()
		return unsub == 1
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, http.StatusOK, openStream(t, h).status)
}
