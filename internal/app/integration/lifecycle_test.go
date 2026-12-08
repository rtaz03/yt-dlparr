package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/rtaz03/yt-dlparr/internal/app"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

var fakeDir string

type runFunc func() int

func (f runFunc) Run() int { return f() }

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(runFunc(func() int { return ytdlptest.Main(context.Background(), m, &fakeDir) }))
}

type folders struct {
	data, audio, video string
}

func newFolders(t *testing.T) folders {
	t.Helper()
	base := t.TempDir()
	f := folders{data: filepath.Join(base, "data"), audio: filepath.Join(base, "audio"), video: filepath.Join(base, "video")}
	for _, d := range []string{f.data, f.audio, f.video} {
		require.NoError(t, os.MkdirAll(d, 0o750))
	}
	return f
}

type instance struct {
	url    string
	logs   *testutil.LogCapture
	stop   context.CancelFunc
	done   chan struct{}
	code   int
	header map[string]string
}

func start(t *testing.T, f folders, settings map[string]string, opts ...func(*app.Env)) *instance {
	t.Helper()
	envs := map[string]string{
		"YTDLPARR_DATA_DIR":       f.data,
		"YTDLPARR_AUDIO_DIR":      f.audio,
		"YTDLPARR_VIDEO_DIR":      f.video,
		"YTDLPARR_MIN_FREE_SPACE": "0",
		"YTDLPARR_ALLOWED_HOSTS":  "127.0.0.1",
	}
	maps.Copy(envs, settings)
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, stop := context.WithCancel(t.Context())
	in := &instance{url: "http://" + ln.Addr().String(), logs: &testutil.LogCapture{}, stop: stop, done: make(chan struct{})}
	var level slog.LevelVar
	in.logs.Level = &level
	env := app.Env{
		Getenv:   func(k string) string { return envs[k] },
		Stdout:   io.Discard,
		Log:      slog.New(in.logs),
		LogLevel: &level,
		LookPath: func(name string) (string, error) { return filepath.Join(fakeDir, name), nil },
		ToolVersion: func(context.Context, string, ...string) (string, error) {
			return "1.0", nil
		},
		Listen:  func(context.Context, string) (net.Listener, error) { return ln, nil },
		Version: "test",
	}
	for _, o := range opts {
		o(&env)
	}
	go func() {
		defer close(in.done)
		in.code = app.Run(ctx, env)
	}()
	t.Cleanup(func() {
		stop()
		select {
		case <-in.done:
		case <-time.After(15 * time.Second):
		}
	})
	require.Eventually(t, func() bool {
		r, err := in.get(t, "/readyz")
		return err == nil && r.status == http.StatusOK
	}, 10*time.Second, 20*time.Millisecond, in.logs.String())
	return in
}

func (in *instance) shutdown(t *testing.T) {
	t.Helper()
	in.stop()
	select {
	case <-in.done:
		require.Equal(t, 0, in.code, in.logs.String())
	case <-time.After(15 * time.Second):
		require.FailNow(t, "run did not return after shutdown", in.logs.String())
	}
}

type reply struct {
	status int
	body   []byte
}

func (in *instance) do(t *testing.T, method, path, body string) (reply, error) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, in.url+path, r)
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range in.header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	return reply{status: resp.StatusCode, body: b}, err
}

func (in *instance) get(t *testing.T, path string) (reply, error) {
	t.Helper()
	return in.do(t, http.MethodGet, path, "")
}

type job struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Error    string `json:"error"`
	Attempts int    `json:"attempts"`
	Owner    string `json:"owner"`
	Files    []struct {
		ID string `json:"id"`
	} `json:"files"`
}

func (in *instance) create(t *testing.T, url string, saveToServer bool) job {
	t.Helper()
	r, err := in.do(t, http.MethodPost, "/api/jobs",
		fmt.Sprintf(`{"url": %q, "options": {"audioOnly": true, "saveToServer": %t}}`, url, saveToServer))
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var j job
	require.NoError(t, json.Unmarshal(r.body, &j))
	return j
}

func (in *instance) job(t *testing.T, id string) job {
	t.Helper()
	r, err := in.get(t, "/api/jobs/"+id)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	var j job
	require.NoError(t, json.Unmarshal(r.body, &j))
	return j
}

func (in *instance) waitState(t *testing.T, id, state string) job {
	t.Helper()
	var j job
	require.Eventually(t, func() bool {
		j = in.job(t, id)
		return j.State == state
	}, 30*time.Second, 20*time.Millisecond, "job %s never reached %s", id, state)
	return j
}

func storedJobs(t *testing.T, f folders) map[string]job {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.data, "jobs.jsonl"))
	require.NoError(t, err)
	out := map[string]job{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		var j job
		require.NoError(t, json.Unmarshal(sc.Bytes(), &j))
		out[j.ID] = j
	}
	require.NoError(t, sc.Err())
	return out
}

func TestDebugLevelLogsYtDlpOutput(t *testing.T) {
	in := start(t, newFolders(t), map[string]string{"YTDLPARR_LOG_LEVEL": "debug"})
	j := in.create(t, "https://fixtures.invalid/failure", true)
	in.waitState(t, j.ID, "failed")
	outputs := in.logs.Find("yt-dlp output")
	require.NotEmpty(t, outputs)
	for _, r := range outputs {
		assert.Equal(t, slog.LevelDebug, r.Level)
		assert.Equal(t, j.ID, r.Attrs["job_id"], "each output line names its job")
	}
	assert.Contains(t, in.logs.String(), "This video is unavailable")
	in.shutdown(t)
}

func TestInfoLevelLeavesOutYtDlpOutput(t *testing.T) {
	in := start(t, newFolders(t), nil)
	j := in.create(t, "https://fixtures.invalid/failure", true)
	in.waitState(t, j.ID, "failed")
	assert.NotContains(t, in.logs.String(), "yt-dlp output")
	in.shutdown(t)
}

func TestRestartRecoversAQueuedJob(t *testing.T) {
	f := newFolders(t)
	first := start(t, f, map[string]string{"YTDLPARR_MAX_CONCURRENT": "1"})
	running := first.create(t, "https://fixtures.invalid/slow", true)
	first.waitState(t, running.ID, "running")
	queued := first.create(t, "https://fixtures.invalid/audio", true)
	assert.Equal(t, "queued", first.job(t, queued.ID).State)
	first.shutdown(t)

	stored := storedJobs(t, f)
	assert.Equal(t, "queued", stored[queued.ID].State)

	second := start(t, f, nil)
	done := second.waitState(t, queued.ID, "completed")
	require.Len(t, done.Files, 1)
	second.shutdown(t)
}

func TestShutdownRequeuesARunningJobThatFinishesAfterRestart(t *testing.T) {
	f := newFolders(t)
	first := start(t, f, nil)
	created := first.create(t, "https://fixtures.invalid/slow", false)
	first.waitState(t, created.ID, "running")
	first.shutdown(t)

	stored := storedJobs(t, f)
	require.Contains(t, stored, created.ID)
	assert.Equal(t, "queued", stored[created.ID].State)
	assert.Equal(t, 0, stored[created.ID].Attempts, "a clean shutdown keeps the attempts")
	assert.NoDirExists(t, filepath.Join(f.data, "staging", created.ID))

	second := start(t, f, nil)
	done := second.waitState(t, created.ID, "completed")
	require.Len(t, done.Files, 1)
	r, err := second.get(t, "/api/jobs/"+created.ID+"/files/"+done.Files[0].ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, r.status)
	second.shutdown(t)
}

func TestRestartKeepsFinishedFilesAndSweepsTheRest(t *testing.T) {
	f := newFolders(t)
	first := start(t, f, nil)
	created := first.create(t, "https://fixtures.invalid/audio", false)
	done := first.waitState(t, created.ID, "completed")
	require.Len(t, done.Files, 1)
	first.shutdown(t)

	orphan := filepath.Join(f.data, "staging", "00000000-0000-4000-8000-000000000999")
	require.NoError(t, os.MkdirAll(orphan, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(orphan, "left.mp3"), []byte("x"), 0o600))
	cookie := filepath.Join(f.data, "cookies", created.ID+".txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(cookie), 0o700))
	require.NoError(t, os.WriteFile(cookie, []byte("c"), 0o600))
	stray := filepath.Join(f.audio, ".x.mp3.1.yt-dlparr-tmp")
	require.NoError(t, os.WriteFile(stray, []byte("x"), 0o600))

	second := start(t, f, nil)
	assert.NoDirExists(t, orphan)
	assert.NoDirExists(t, filepath.Join(f.data, "cookies"))
	assert.NoFileExists(t, stray)
	r, err := second.get(t, "/api/jobs/"+created.ID+"/files/"+done.Files[0].ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, r.status, "a finished job keeps its staged file across a restart")
	second.shutdown(t)
}

func TestCorruptJobStoreLinesAreLoggedByNumberOnly(t *testing.T) {
	f := newFolders(t)
	const sentinel = "SENTINEL-CORRUPT-LINE"
	require.NoError(t, os.WriteFile(filepath.Join(f.data, "jobs.jsonl"), []byte("{\"id\": \""+sentinel+"\n"), 0o600))

	in := start(t, f, nil)
	in.shutdown(t)
	logs := in.logs.String()
	assert.Contains(t, logs, "job store lines skipped")
	assert.Contains(t, logs, "lines=[1]")
	assert.NotContains(t, logs, sentinel)
}

func TestReadyzReportsTheJobStore(t *testing.T) {
	in := start(t, newFolders(t), nil)
	r, err := in.get(t, "/readyz?verbose")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, r.status)
	assert.Contains(t, string(r.body), "[+]job-store ok")
	r, err = in.get(t, "/readyz/job-store")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, r.status)
	in.shutdown(t)
}

func TestInfoLimitsComeFromConfig(t *testing.T) {
	in := start(t, newFolders(t), map[string]string{
		"YTDLPARR_MAX_QUEUED":   "7",
		"YTDLPARR_MAX_FILESIZE": "50M",
	})
	r, err := in.get(t, "/api/info")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	var info struct {
		Limits struct {
			MaxQueued   int     `json:"maxQueued"`
			MaxFilesize *string `json:"maxFilesize"`
		} `json:"limits"`
	}
	require.NoError(t, json.Unmarshal(r.body, &info))
	assert.Equal(t, 7, info.Limits.MaxQueued)
	require.NotNil(t, info.Limits.MaxFilesize)
	assert.Equal(t, "50M", *info.Limits.MaxFilesize)
	in.shutdown(t)
}
