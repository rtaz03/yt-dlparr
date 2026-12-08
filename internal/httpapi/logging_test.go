package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

const firstRequestID = "00000000-0000-4000-8000-000000000001"

func accessLines(c *testutil.LogCapture) []testutil.LogRecord {
	return c.Find("request")
}

func TestRequestIDRoundTripsIntoTheHeaderProblemAndLog(t *testing.T) {
	h := newHarness(t)
	w := h.get("/api/jobs/" + jobID)

	assert.Equal(t, firstRequestID, w.Header().Get("X-Request-ID"))
	var p struct {
		RequestID string `json:"requestId"`
	}
	requireProblem(t, w, http.StatusNotFound)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &p))
	assert.Equal(t, firstRequestID, p.RequestID)

	lines := accessLines(h.logs)
	require.Len(t, lines, 1)
	assert.Equal(t, firstRequestID, lines[0].Attrs[logattr.RequestID])
}

func TestEveryProblemCarriesTheRequestID(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.AllowedHosts = []string{"nas.local"} })
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/jobs", nil)
	r.Host = "evil.example"
	w := h.do(r)
	requireProblem(t, w, http.StatusForbidden)
	assert.Contains(t, w.Body.String(), `"requestId":"`+firstRequestID+`"`)

	h = newHarness(t)
	w = h.postJob(`{"url": 5}`)
	requireProblem(t, w, http.StatusBadRequest)
	assert.Contains(t, w.Body.String(), `"requestId":"`+firstRequestID+`"`)
}

func TestJobsReceiveTheCreatingRequestID(t *testing.T) {
	h := newHarness(t)
	w := h.postJob(`{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	calls := h.jobs.createCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, w.Header().Get("X-Request-ID"), calls[0].requestID)
}

func TestAccessLogUsesRoutePatternsAndLevels(t *testing.T) {
	h := newHarness(t)
	h.get("/api/jobs")
	h.get("/api/jobs/" + jobID)
	h.postJob(`{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}}`)
	h.get("/assets/app.js")
	h.get("/readyz")

	lines := accessLines(h.logs)
	require.Len(t, lines, 5)
	type line struct {
		route, status string
		level         slog.Level
	}
	var got []line
	for _, l := range lines {
		got = append(got, line{l.Attrs[logattr.Route], l.Attrs[logattr.Status], l.Level})
		assert.NotEmpty(t, l.Attrs[logattr.DurationMS])
		assert.NotEmpty(t, l.Attrs[logattr.Bytes])
		assert.NotEmpty(t, l.Attrs[logattr.Method])
		assert.NotContains(t, l.String(), jobID, "routes are patterns, never raw paths")
	}
	assert.Equal(t, []line{
		{"GET /api/jobs", "200", slog.LevelDebug},
		{"GET /api/jobs/{jobId}", "404", slog.LevelInfo},
		{"POST /api/jobs", "201", slog.LevelInfo},
		{"/", "200", slog.LevelDebug},
		{"GET /readyz", "200", slog.LevelDebug},
	}, got)
}

func TestAccessLogCountsResponseBytes(t *testing.T) {
	h := newHarness(t)
	w := h.get("/assets/app.js")
	assert.Equal(t, "14", accessLines(h.logs)[0].Attrs[logattr.Bytes])
	assert.Equal(t, 14, w.Body.Len())
}

func TestRefusalsAreLoggedWithTheirReason(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.AllowedHosts = []string{"nas.local"} })
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/jobs", nil)
	r.Host = "evil.example"
	h.do(r)

	refused := h.logs.Find("request refused")
	require.Len(t, refused, 1)
	assert.Equal(t, slog.LevelWarn, refused[0].Level)
	assert.Equal(t, "host", refused[0].Attrs[logattr.Reason])
	assert.Equal(t, "evil.example", refused[0].Attrs[logattr.Host])

	h = newHarness(t)
	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs/"+jobID+"/cancel", nil)
	r.Header.Set("Origin", "https://evil.example")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	h.do(r)
	refused = h.logs.Find("request refused")
	require.Len(t, refused, 1)
	assert.Equal(t, "cross-origin", refused[0].Attrs[logattr.Reason])
}

func TestRefusedHostIsLoggedAtMost255Bytes(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.AllowedHosts = []string{"nas.local"} })
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/jobs", nil)
	r.Host = strings.Repeat("a", 254) + "é" + strings.Repeat("b", 1000)
	h.do(r)

	refused := h.logs.Find("request refused")
	require.Len(t, refused, 1)
	assert.Equal(t, strings.Repeat("a", 254), refused[0].Attrs[logattr.Host])
}

type panickingJobs struct{ *fakeJobs }

func (panickingJobs) List(context.Context, jobs.Viewer) []jobs.Job { panic("boom") }

func TestPanicsAreRecoveredAndLoggedWithAStack(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Jobs = panickingJobs{newFakeJobs()} })
	w := h.get("/api/jobs")

	requireProblem(t, w, http.StatusInternalServerError)
	p := h.logs.Find("handler panicked")
	require.Len(t, p, 1)
	assert.Equal(t, slog.LevelError, p[0].Level)
	assert.Equal(t, "boom", p[0].Attrs[logattr.Err])
	assert.Contains(t, p[0].Attrs[logattr.Stack], "panic")
	assert.Equal(t, "500", accessLines(h.logs)[0].Attrs[logattr.Status])
}

func TestEventStreamsLogOpenAndCloseAtDebug(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(t.Context())
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/events", nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.do(r)
	}()
	require.Eventually(t, func() bool { return len(h.logs.Find("event stream opened")) == 1 }, time.Second, time.Millisecond)
	cancel()
	<-done

	opened := h.logs.Find("event stream opened")[0]
	assert.Equal(t, slog.LevelDebug, opened.Level)
	assert.Equal(t, "1", opened.Attrs[logattr.Streams])
	closed := h.logs.Find("event stream closed")
	require.Len(t, closed, 1)
	assert.Equal(t, "0", closed[0].Attrs[logattr.Streams])
	assert.True(t, strings.HasPrefix(accessLines(h.logs)[0].Attrs[logattr.Route], "GET /api/events"))
}

func TestAccessLogIsInfoFromStatus400AndDebugBelow(t *testing.T) {
	for _, tc := range []struct {
		status int
		level  slog.Level
	}{
		{http.StatusNotModified, slog.LevelDebug},
		{399, slog.LevelDebug},
		{http.StatusBadRequest, slog.LevelInfo},
	} {
		logs := &testutil.LogCapture{}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/jobs", nil)
		logAccess(slog.New(logs), r, "GET /api/jobs", &recorder{status: tc.status}, time.Millisecond)

		lines := accessLines(logs)
		require.Len(t, lines, 1)
		assert.Equal(t, tc.level, lines[0].Level, tc.status)
	}
}
