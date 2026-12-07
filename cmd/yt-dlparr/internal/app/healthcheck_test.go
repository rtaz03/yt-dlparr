package app

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeDoer struct {
	status int
	err    func(*http.Request) error
	reqs   []*http.Request
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	f.reqs = append(f.reqs, req)
	if f.err != nil {
		return nil, f.err(req)
	}
	return &http.Response{StatusCode: f.status, Body: io.NopCloser(strings.NewReader("{}"))}, nil
}

func runHealth(t *testing.T, envs map[string]string, client *fakeDoer) runResult {
	t.Helper()
	return runHealthArgs(t, []string{"--healthcheck"}, envs, client)
}

func runHealthArgs(t *testing.T, args []string, envs map[string]string, client *fakeDoer) runResult {
	t.Helper()
	var stdout, logs bytes.Buffer
	code := Run(t.Context(), Env{
		Args:   args,
		Getenv: func(k string) string { return envs[k] },
		Stdout: &stdout,
		Log:    slog.New(slog.NewTextHandler(&logs, nil)),
		LookPath: func(string) (string, error) {
			require.Fail(t, "the healthcheck must not run the startup checks")
			return "", nil
		},
		HTTP:    client,
		Version: "dev",
	})
	return runResult{code: code, stdout: stdout.String(), logs: logs.String()}
}

func TestHealthcheckHealthy(t *testing.T) {
	client := &fakeDoer{status: http.StatusOK}
	r := runHealth(t, nil, client)
	assert.Equal(t, 0, r.code, r.logs)
	require.Len(t, client.reqs, 1)
	assert.Equal(t, http.MethodGet, client.reqs[0].Method)
	assert.Equal(t, "http://127.0.0.1:8080/readyz", client.reqs[0].URL.String())
}

func TestHealthcheckHonoursThePortBeforeConfigValidation(t *testing.T) {
	client := &fakeDoer{status: http.StatusOK}
	r := runHealth(t, map[string]string{"YTDLPARR_PORT": "9090", "YTDLPARR_MAX_CONCURRENT": "many"}, client)
	assert.Equal(t, 0, r.code, r.logs)
	require.Len(t, client.reqs, 1)
	assert.Equal(t, "http://127.0.0.1:9090/readyz", client.reqs[0].URL.String())
}

func TestHealthcheckUnhealthy(t *testing.T) {
	r := runHealth(t, nil, &fakeDoer{status: http.StatusServiceUnavailable})
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.logs, "level=ERROR")
	assert.Contains(t, r.logs, "503")
}

func TestHealthcheckRefused(t *testing.T) {
	r := runHealth(t, nil, &fakeDoer{err: func(*http.Request) error { return syscall.ECONNREFUSED }})
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.logs, "connection refused")
}

func TestHealthcheckBadPort(t *testing.T) {
	client := &fakeDoer{status: http.StatusOK}
	r := runHealth(t, map[string]string{"YTDLPARR_PORT": "nope"}, client)
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.logs, "YTDLPARR_PORT")
	assert.Empty(t, client.reqs)
}

func TestHealthcheckTimesOut(t *testing.T) {
	client := &fakeDoer{err: func(req *http.Request) error {
		<-req.Context().Done()
		return req.Context().Err()
	}}
	err := healthcheck(t.Context(), client, "8080", 10*time.Millisecond)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestHealthcheckWaitsThreeSeconds(t *testing.T) {
	var deadline time.Time
	var hasDeadline bool
	client := &fakeDoer{err: func(req *http.Request) error {
		deadline, hasDeadline = req.Context().Deadline()
		return syscall.ECONNREFUSED
	}}
	start := time.Now()
	runHealth(t, nil, client)
	require.True(t, hasDeadline)
	assert.WithinDuration(t, start.Add(3*time.Second), deadline, 500*time.Millisecond)
}

func TestHealthcheckPortFlagWinsOverTheEnvironment(t *testing.T) {
	for _, args := range [][]string{
		{"--healthcheck", "--port", "9091"},
		{"--healthcheck", "--port=9091"},
		{"--healthcheck", "-port", "9091"},
		{"--healthcheck", "-port=9091"},
		{"--port=9091", "--healthcheck"},
		{"--healthcheck", "--data-dir", "/data", "--port", "9091"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			client := &fakeDoer{status: http.StatusOK}
			r := runHealthArgs(t, args, map[string]string{"YTDLPARR_PORT": "9090"}, client)
			assert.Equal(t, 0, r.code, r.logs)
			require.Len(t, client.reqs, 1)
			assert.Equal(t, "http://127.0.0.1:9091/readyz", client.reqs[0].URL.String())
		})
	}
}

func TestHealthcheckRejectsAPortThatIsNotPlainDigits(t *testing.T) {
	for _, port := range []string{"+80", "-80", " 80", "80 ", "0x50", "8_080", "0", "65536", "99999999999999999999", ""} {
		t.Run(port, func(t *testing.T) {
			client := &fakeDoer{status: http.StatusOK}
			r := runHealthArgs(t, []string{"--healthcheck", "--port=" + port}, nil, client)
			assert.Equal(t, 1, r.code)
			assert.Contains(t, r.logs, "port")
			assert.Empty(t, client.reqs)
		})
	}
}

func TestHealthcheckRejectsAPortFlagWithoutAValue(t *testing.T) {
	client := &fakeDoer{status: http.StatusOK}
	r := runHealthArgs(t, []string{"--healthcheck", "--port"}, nil, client)
	assert.Equal(t, 1, r.code)
	assert.Empty(t, client.reqs)
}

func TestHealthcheckDefaultsToARealClient(t *testing.T) {
	var logs bytes.Buffer
	code := Run(t.Context(), Env{
		Args:   []string{"--healthcheck"},
		Getenv: func(k string) string { return map[string]string{"YTDLPARR_PORT": "1"}[k] },
		Log:    slog.New(slog.NewTextHandler(&logs, nil)),
	})
	assert.Equal(t, 1, code)
	assert.Contains(t, logs.String(), "unhealthy")
}
