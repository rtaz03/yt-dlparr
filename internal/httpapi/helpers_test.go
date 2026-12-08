package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func sequentialRequestIDs() func() string {
	var mu sync.Mutex
	n := 0
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		n++
		return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
	}
}

var testNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

const (
	jobID  = "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3b"
	fileID = "0b7d4a8e-1c2f-4e6a-9d3b-5f8e7c6a1b2d"
)

type createCall struct {
	url       string
	o         ytdlp.Options
	cookies   string
	requestID string
}

type fakeJobs struct {
	mu           sync.Mutex
	creates      []createCall
	createErr    error
	jobs         map[string]jobs.Job
	paths        map[string]string
	pathErr      error
	cancels      []string
	cancelErr    error
	deletes      []string
	deleteErr    error
	events       chan jobs.Event
	subscribes   int
	unsubscribes int
	viewers      []jobs.Viewer
}

func (f *fakeJobs) seen(v jobs.Viewer) {
	f.viewers = append(f.viewers, v)
}

func (f *fakeJobs) viewerCalls() []jobs.Viewer {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.viewers)
}

func newFakeJobs() *fakeJobs {
	return &fakeJobs{jobs: map[string]jobs.Job{}, paths: map[string]string{}, events: make(chan jobs.Event, 64)}
}

func (f *fakeJobs) Create(ctx context.Context, v jobs.Viewer, url string, o ytdlp.Options, cookies string) (jobs.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(v)
	f.creates = append(f.creates, createCall{url: url, o: o, cookies: cookies, requestID: logattr.RequestIDFrom(ctx)})
	if f.createErr != nil {
		return jobs.Job{}, f.createErr
	}
	j := sampleJob()
	j.URL = url
	j.Options = o
	j.Kind = o.Kind()
	return j, nil
}

func (f *fakeJobs) List(_ context.Context, v jobs.Viewer) []jobs.Job {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(v)
	out := make([]jobs.Job, 0, len(f.jobs))
	for _, j := range f.jobs {
		out = append(out, j)
	}
	return out
}

func (f *fakeJobs) Get(_ context.Context, v jobs.Viewer, id string) (jobs.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(v)
	j, ok := f.jobs[id]
	if !ok {
		return jobs.Job{}, jobs.ErrNotFound
	}
	return j, nil
}

func (f *fakeJobs) FilePath(_ context.Context, v jobs.Viewer, jID, fID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(v)
	if f.pathErr != nil {
		return "", f.pathErr
	}
	p, ok := f.paths[jID+"/"+fID]
	if !ok {
		return "", jobs.ErrNotFound
	}
	return p, nil
}

func (f *fakeJobs) Cancel(_ context.Context, v jobs.Viewer, id string) (jobs.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(v)
	f.cancels = append(f.cancels, id)
	if f.cancelErr != nil {
		return jobs.Job{}, f.cancelErr
	}
	j, ok := f.jobs[id]
	if !ok {
		return jobs.Job{}, jobs.ErrNotFound
	}
	j.State = jobs.StateCancelled
	return j, nil
}

func (f *fakeJobs) Delete(_ context.Context, v jobs.Viewer, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(v)
	f.deletes = append(f.deletes, id)
	if f.deleteErr != nil {
		return f.deleteErr
	}
	if _, ok := f.jobs[id]; !ok {
		return jobs.ErrNotFound
	}
	delete(f.jobs, id)
	return nil
}

func (f *fakeJobs) Subscribe(v jobs.Viewer) (<-chan jobs.Event, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(v)
	f.subscribes++
	return f.events, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.unsubscribes++
	}
}

func (f *fakeJobs) subscriptions() (subscribed, unsubscribed int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.subscribes, f.unsubscribes
}

func (f *fakeJobs) createCalls() []createCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.creates)
}

func sampleJob() jobs.Job {
	created := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	o := ytdlp.Options{AudioOnly: true}
	o.ApplyDefaults(ytdlp.Env{AudioDir: true})
	return jobs.Job{
		ID:        jobID,
		URL:       "https://fixtures.invalid/audio",
		Kind:      ytdlp.KindAudio,
		Options:   o,
		State:     jobs.StateQueued,
		CreatedAt: created,
		Files:     []jobs.File{},
	}
}

type fakeTicker struct {
	mu        sync.Mutex
	ticks     chan time.Time
	intervals []time.Duration
	stops     int
}

func (f *fakeTicker) start(d time.Duration) (<-chan time.Time, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.intervals = append(f.intervals, d)
	return f.ticks, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.stops++
	}
}

func (f *fakeTicker) state() (intervals []time.Duration, stops int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.intervals), f.stops
}

type harness struct {
	t       *testing.T
	jobs    *fakeJobs
	ticker  *fakeTicker
	deps    Deps
	logs    *testutil.LogCapture
	handler http.Handler
}

func newHarness(t *testing.T, mutate ...func(*Deps)) *harness {
	t.Helper()
	h := &harness{t: t, jobs: newFakeJobs(), ticker: &fakeTicker{ticks: make(chan time.Time)}, logs: &testutil.LogCapture{}}
	h.deps = Deps{
		Jobs: h.jobs,
		Info: Info{
			Version: "1.2.3", Commit: "abc123", GoVersion: "go1.27.4",
			YtDlp: "2026.12.06", Ffmpeg: "9.1", Deno: "2.9.8",
			AudioDir:  "/media/audio",
			MaxQueued: 50, MaxFilesize: "500M",
			EventsRetry: 3 * time.Second,
		},
		UI: fstest.MapFS{
			"index.html":    {Data: []byte("<!doctype html><title>yt-dlparr</title>")},
			"assets/app.js": {Data: []byte("console.log(1)")},
		},
		AllowedHosts: []string{"*"},
		Ready: ReadyChecks{
			{Name: "startup", Check: func(context.Context) error { return nil }},
		},
		Logger:          slog.New(logattr.ContextHandler{Handler: h.logs}),
		NewID:           sequentialRequestIDs(),
		NewTicker:       h.ticker.start,
		Ping:            15 * time.Second,
		FileWriteWindow: 60 * time.Second,
		RetryAfter:      5 * time.Second,
		Now:             func() time.Time { return testNow },
		NewNonce:        func() string { return testNonce },
	}
	for _, m := range mutate {
		m(&h.deps)
	}
	h.handler = New(h.deps)
	return h
}

func (h *harness) do(r *http.Request) *httptest.ResponseRecorder {
	h.t.Helper()
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	return w
}

func (h *harness) get(path string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(httptest.NewRequestWithContext(h.t.Context(), http.MethodGet, path, nil))
}

func (h *harness) postJob(body string) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequestWithContext(h.t.Context(), http.MethodPost, "/api/jobs", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return h.do(r)
}

type messageBody struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
	Detail string         `json:"detail"`
}

type problemBody struct {
	Type          string                 `json:"type"`
	Title         string                 `json:"title"`
	Status        int                    `json:"status"`
	Code          string                 `json:"code"`
	Params        map[string]any         `json:"params"`
	Detail        string                 `json:"detail"`
	Fields        map[string]string      `json:"fields"`
	FieldMessages map[string]messageBody `json:"fieldMessages"`
}

func requireProblem(t *testing.T, w *httptest.ResponseRecorder, status int) problemBody {
	t.Helper()
	require.Equal(t, status, w.Code, "body: %s", w.Body.String())
	assert.Equal(t, "application/problem+json", w.Header().Get("Content-Type"))
	var p problemBody
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &p), w.Body.String())
	assert.Equal(t, status, p.Status)
	assert.NotEmpty(t, p.Type)
	assert.NotEmpty(t, p.Title)
	assert.NotEmpty(t, p.Detail)
	assert.True(t, api.MessageCode(p.Code).Valid(), "code %q", p.Code)
	assert.NotNil(t, p.Params, "params is always an object")
	assert.Equal(t, p.Detail, ytdlp.UserError{Code: ytdlp.Code(p.Code)}.Detail(), "a problem's detail is its code's template")
	assert.Len(t, p.FieldMessages, len(p.Fields))
	for name, m := range p.FieldMessages {
		assert.True(t, api.MessageCode(m.Code).Valid(), "field %s code %q", name, m.Code)
		assert.Equal(t, p.Fields[name], m.Detail, name)
	}
	return p
}
