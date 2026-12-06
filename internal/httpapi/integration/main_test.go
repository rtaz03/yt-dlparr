package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/httpapi"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

const audioTemplate = "Music/%(title)s [%(id)s].%(ext)s"

var fakeDir string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "yt-dlparr-fake-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := ytdlptest.Build(context.Background(), dir); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fakeDir = dir
	return m.Run()
}

type env struct {
	url      string
	dataDir  string
	audioDir string
	videoDir string
	logs     *syncBuffer
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func uuids() func() string {
	var n atomic.Int64
	return func() string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n.Add(1)) }
}

func ticks() func() time.Time {
	var n atomic.Int64
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	return func() time.Time { return start.Add(time.Duration(n.Add(1)) * time.Second) }
}

type serverOptions struct {
	readTimeout time.Duration
	now         func() time.Time
}

func farFuture() time.Time { return time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC) }

func startServer(t *testing.T, opts ...func(*serverOptions)) env {
	t.Helper()
	o := serverOptions{now: farFuture}
	for _, opt := range opts {
		opt(&o)
	}
	base := t.TempDir()
	e := env{
		dataDir:  filepath.Join(base, "data"),
		audioDir: filepath.Join(base, "audio"),
		videoDir: filepath.Join(base, "video"),
		logs:     &syncBuffer{},
	}
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for _, d := range []string{e.dataDir, e.audioDir, e.videoDir} {
		require.NoError(t, os.MkdirAll(d, 0o750))
	}
	staging := filepath.Join(e.dataDir, "staging")
	m, err := jobs.New(t.Context(), jobs.Deps{
		Runner:        ytdlp.Runner{Binary: filepath.Join(fakeDir, "yt-dlp"), KillGrace: time.Second},
		Stager:        files.Staging{Root: staging},
		Publisher:     files.Publisher{DataDir: e.dataDir},
		Store:         jobstore.NewMemory(),
		Cookies:       cookies.Jar{Dir: filepath.Join(e.dataDir, "cookies")},
		FreeSpace:     files.FreeSpace,
		MaxQueued:     50,
		JobTimeout:    time.Hour,
		StagingTTL:    24 * time.Hour,
		Logger:        logger,
		DataDir:       e.dataDir,
		VideoDir:      e.videoDir,
		AudioDir:      e.audioDir,
		VideoTemplate: "%(title)s [%(id)s].%(ext)s",
		AudioTemplate: audioTemplate,
		DenoPath:      filepath.Join(fakeDir, "deno"),
		MaxConcurrent: 2,
		Now:           ticks(),
		NewID:         uuids(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Shutdown(context.WithoutCancel(t.Context())) })

	srv := httptest.NewUnstartedServer(httpapi.New(httpapi.Deps{
		Jobs:      m,
		Info:      httpapi.Info{Version: "test", VideoDir: e.videoDir, AudioDir: e.audioDir},
		FileRoots: []string{staging, e.videoDir, e.audioDir},
		DataDir:   e.dataDir,
		Ready:     httpapi.ReadyChecks{{Name: "startup", Check: func(context.Context) error { return nil }}},
		Logger:    logger,
		Now:       o.now,
	}))
	srv.Config.ReadTimeout = o.readTimeout
	srv.Start()
	t.Cleanup(srv.Close)
	e.url = srv.URL
	return e
}

type reply struct {
	status int
	header http.Header
	body   []byte
}

func (e env) do(t *testing.T, method, path, body string, header map[string]string) reply {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, e.url+path, r)
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return reply{status: resp.StatusCode, header: resp.Header, body: b}
}

type job struct {
	ID        string  `json:"id"`
	State     string  `json:"state"`
	Error     *string `json:"error"`
	ErrorCode *string `json:"errorCode"`
	Files     []struct {
		ID        string  `json:"id"`
		Name      string  `json:"name"`
		Size      int64   `json:"size"`
		SavedPath *string `json:"savedPath"`
	} `json:"files"`
}

func (e env) create(t *testing.T, body string) job {
	t.Helper()
	r := e.do(t, http.MethodPost, "/api/jobs", body, nil)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var j job
	require.NoError(t, json.Unmarshal(r.body, &j))
	return j
}

func (e env) waitTerminal(t *testing.T, id string) job {
	t.Helper()
	var j job
	require.Eventually(t, func() bool {
		r := e.do(t, http.MethodGet, "/api/jobs/"+id, "", nil)
		if r.status != http.StatusOK || json.Unmarshal(r.body, &j) != nil {
			return false
		}
		return j.State == "completed" || j.State == "failed" || j.State == "cancelled"
	}, 30*time.Second, 20*time.Millisecond)
	return j
}
