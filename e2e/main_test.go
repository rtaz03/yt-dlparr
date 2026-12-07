package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

const exitLimit = 10 * time.Second

var (
	binary  string
	fakeDir string
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "yt-dlparr-e2e-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := build(dir); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

func build(dir string) error {
	ctx := context.Background()
	_, self, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(self), "..")
	binary = filepath.Join(dir, "yt-dlparr")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/yt-dlparr") //nolint:gosec // fixed arguments and a temporary output path
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %w\n%s", err, out)
	}
	fakeDir = filepath.Join(dir, "fake")
	if err := os.Mkdir(fakeDir, 0o750); err != nil {
		return err
	}
	return ytdlptest.Build(ctx, fakeDir)
}

var client = &http.Client{Timeout: 5 * time.Second}

type process struct {
	t      *testing.T
	cmd    *exec.Cmd
	stderr *testutil.SyncBuffer
	done   chan struct{}
	url    string
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)
	require.NoError(t, ln.Close())
	return addr.Port
}

func baseEnv(t *testing.T) map[string]string {
	t.Helper()
	base := t.TempDir()
	env := map[string]string{
		"PATH":                    fakeDir,
		"HOME":                    filepath.Join(base, "home"),
		"TMPDIR":                  filepath.Join(base, "tmp"),
		"YTDLPARR_PORT":           strconv.Itoa(freePort(t)),
		"YTDLPARR_DATA_DIR":       filepath.Join(base, "data"),
		"YTDLPARR_AUDIO_DIR":      filepath.Join(base, "audio"),
		"YTDLPARR_MIN_FREE_SPACE": "0",
		"YTDLPARR_ALLOWED_HOSTS":  "127.0.0.1",
	}
	for _, k := range []string{"HOME", "TMPDIR", "YTDLPARR_DATA_DIR", "YTDLPARR_AUDIO_DIR"} {
		require.NoError(t, os.MkdirAll(env[k], 0o750))
	}
	return env
}

func start(t *testing.T, env map[string]string) *process {
	t.Helper()
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), binary)
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	p := &process{t: t, cmd: cmd, stderr: &testutil.SyncBuffer{}, done: make(chan struct{}), url: "http://127.0.0.1:" + env["YTDLPARR_PORT"]}
	cmd.Stderr = p.stderr
	require.NoError(t, cmd.Start())
	go func() {
		_ = cmd.Wait()
		close(p.done)
	}()
	t.Cleanup(func() {
		select {
		case <-p.done:
		default:
			_ = cmd.Process.Signal(syscall.SIGTERM)
			if _, ok := p.waitExit(exitLimit); !ok {
				_ = cmd.Process.Kill()
				<-p.done
			}
		}
		if t.Failed() {
			t.Logf("server log:\n%s", p.stderr.String())
		}
	})
	return p
}

func (p *process) waitExit(limit time.Duration) (int, bool) {
	p.t.Helper()
	return p.waitExitBy(time.After(limit))
}

func (p *process) waitExitBy(deadline <-chan time.Time) (int, bool) {
	p.t.Helper()
	select {
	case <-p.done:
		return p.cmd.ProcessState.ExitCode(), true
	case <-deadline:
		return 0, false
	}
}

func (p *process) signal(sig syscall.Signal) {
	p.t.Helper()
	require.NoError(p.t, p.cmd.Process.Signal(sig))
}

func (p *process) get(path string) (int, string) {
	p.t.Helper()
	return p.do(http.MethodGet, path, "")
}

func (p *process) post(path, body string) (int, string) {
	p.t.Helper()
	return p.do(http.MethodPost, path, body)
}

func (p *process) do(method, path, body string) (int, string) {
	p.t.Helper()
	req, err := http.NewRequestWithContext(p.t.Context(), method, p.url+path, strings.NewReader(body))
	require.NoError(p.t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	return resp.StatusCode, b.String()
}

func (p *process) waitReady() {
	p.t.Helper()
	require.Eventually(p.t, func() bool {
		code, _ := p.get("/readyz")
		return code == http.StatusOK
	}, 30*time.Second, 50*time.Millisecond, "never ready; log:\n%s", p.stderr.String())
}

type job struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Error string `json:"error"`
	Files []struct {
		ID        string `json:"id"`
		SavedPath string `json:"savedPath"`
	} `json:"files"`
}

func (p *process) create(url string) string {
	p.t.Helper()
	code, body := p.post("/api/jobs", fmt.Sprintf(`{"url": %q, "options": {"audioOnly": true}}`, url))
	require.Equal(p.t, http.StatusCreated, code, body)
	var j job
	require.NoError(p.t, json.Unmarshal([]byte(body), &j))
	return j.ID
}

func (p *process) waitJob(id string, ok func(job) bool) job {
	p.t.Helper()
	var j job
	require.Eventually(p.t, func() bool {
		code, body := p.get("/api/jobs/" + id)
		if code != http.StatusOK || json.Unmarshal([]byte(body), &j) != nil {
			return false
		}
		return ok(j)
	}, 30*time.Second, 20*time.Millisecond, "job %s; log:\n%s", id, p.stderr.String())
	return j
}
