package integration_test

import (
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/httpapi"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

const (
	audioTemplate = "Music/%(title)s [%(id)s].%(ext)s"
	audioJob      = `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}}`
)

var fakeDir string

type runFunc func() int

func (f runFunc) Run() int { return f() }

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(runFunc(func() int { return ytdlptest.Main(context.Background(), m, &fakeDir) }))
}

type env struct {
	url      string
	dataDir  string
	audioDir string
	videoDir string
	logs     *testutil.SyncBuffer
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
	userHeader  string
}

const userHeader = "Remote-User"

func withUsers(o *serverOptions) { o.userHeader = userHeader }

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
		logs:     &testutil.SyncBuffer{},
	}
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for _, d := range []string{e.dataDir, e.audioDir, e.videoDir} {
		require.NoError(t, os.MkdirAll(d, 0o750))
	}
	staging := filepath.Join(e.dataDir, "staging")
	require.NoError(t, os.MkdirAll(staging, 0o750))
	m, err := jobs.New(t.Context(), jobs.Deps{
		Runner:         ytdlp.Runner{Binary: filepath.Join(fakeDir, "yt-dlp"), KillGrace: time.Second},
		Stager:         files.Staging{Root: staging},
		StagingDir:     staging,
		Publisher:      files.Publisher{DataDir: e.dataDir},
		Store:          jobstore.NewMemory(),
		Cookies:        cookies.Jar{Dir: filepath.Join(e.dataDir, "cookies")},
		FreeSpace:      files.FreeSpace,
		MaxQueued:      50,
		JobTimeout:     time.Hour,
		StagingTTL:     24 * time.Hour,
		Logger:         logger,
		DataDir:        e.dataDir,
		VideoDir:       e.videoDir,
		AudioDir:       e.audioDir,
		VideoTemplate:  "%(title)s [%(id)s].%(ext)s",
		AudioTemplate:  audioTemplate,
		DenoPath:       filepath.Join(fakeDir, "deno"),
		MaxConcurrent:  2,
		ExpiryInterval: time.Minute,
		CrashAttempts:  3,
		Now:            ticks(),
		NewID:          uuids(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Shutdown(context.WithoutCancel(t.Context())) })

	var proxies *httpapi.TrustedProxies
	if o.userHeader != "" {
		proxies = httpapi.NewTrustedProxies([]string{"127.0.0.1"}, nil, 0, logger)
	}
	srv := httptest.NewUnstartedServer(httpapi.New(httpapi.Deps{
		UserHeader:     o.userHeader,
		TrustedProxies: proxies,
		Jobs:           m,
		AllowedHosts:   []string{"127.0.0.1"},
		Info:           httpapi.Info{Version: "test", VideoDir: e.videoDir, AudioDir: e.audioDir},
		StagingDir:     staging,
		FileRoots:      []string{e.videoDir, e.audioDir},
		DataDir:        e.dataDir,
		Ready:          httpapi.ReadyChecks{{Name: "startup", Check: func(context.Context) error { return nil }}},
		Logger:         logger,
		Now:            o.now,
		Ping:           15 * time.Second,
		RetryAfter:     5 * time.Second,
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
		Role      string  `json:"role"`
	} `json:"files"`
	Meta map[string]any `json:"meta"`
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
