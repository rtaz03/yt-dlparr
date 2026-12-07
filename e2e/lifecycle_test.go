package e2e_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReady(t *testing.T) {
	p := start(t, baseEnv(t))
	p.waitReady()

	code, body := p.get("/livez")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "ok", body)

	code, body = p.get("/readyz?verbose")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "[+]startup ok\n[+]shutdown ok\n[+]folders ok\n[+]job-store ok\nreadyz check passed\n", body)

	code, body = p.get("/api/info")
	require.Equal(t, http.StatusOK, code)
	var info struct {
		Tools map[string]string `json:"tools"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &info))
	assert.Equal(t, map[string]string{"ytDlp": "2026.12.06", "ffmpeg": "9.1-fake", "deno": "2.9.8"}, info.Tools)

	p.signal(syscall.SIGTERM)
	exit, ok := p.waitExit(exitLimit)
	require.True(t, ok, "still running %s after SIGTERM", exitLimit)
	assert.Equal(t, 0, exit)
}

const startupFailLimit = 5 * time.Second

func TestStartupNeedsAllowedHosts(t *testing.T) {
	env := baseEnv(t)
	delete(env, "YTDLPARR_ALLOWED_HOSTS")
	p := start(t, env)
	exit, ok := p.waitExit(startupFailLimit)
	require.True(t, ok, "still running %s without YTDLPARR_ALLOWED_HOSTS", startupFailLimit)
	assert.Equal(t, 2, exit)
	assert.Contains(t, p.stderr.String(), "Set YTDLPARR_ALLOWED_HOSTS")
}

func TestSIGTERMTurnsReadyzOffAndExitsInTime(t *testing.T) {
	p := start(t, baseEnv(t))
	p.waitReady()

	id := p.create("https://fixtures.invalid/hang")
	require.Eventually(t, func() bool {
		_, body := p.get("/api/jobs/" + id)
		return strings.Contains(body, `"progress":{`)
	}, 10*time.Second, 20*time.Millisecond)

	limit := time.NewTimer(exitLimit)
	defer limit.Stop()
	p.signal(syscall.SIGTERM)
	require.Eventually(t, func() bool {
		code, body := p.get("/readyz")
		return code == http.StatusServiceUnavailable && strings.Contains(body, "[-]shutdown failed: shutting down")
	}, 5*time.Second, 10*time.Millisecond)

	exit, ok := p.waitExitBy(limit.C)
	require.True(t, ok, "still running %s after SIGTERM", exitLimit)
	assert.Equal(t, 0, exit)
	assert.Contains(t, p.stderr.String(), `msg="shutting down"`)
}

func TestRestartAfterSIGTERMFinishesTheRequeuedJob(t *testing.T) {
	env := baseEnv(t)
	first := start(t, env)
	first.waitReady()
	id := first.create("https://fixtures.invalid/slow")
	first.waitJob(id, func(j job) bool { return j.State == "running" })

	first.signal(syscall.SIGTERM)
	exit, ok := first.waitExit(exitLimit)
	require.True(t, ok, "still running %s after SIGTERM", exitLimit)
	require.Equal(t, 0, exit)

	second := start(t, env)
	second.waitReady()
	done := second.waitJob(id, func(j job) bool { return j.State != "queued" && j.State != "running" })
	require.Equal(t, "completed", done.State, done.Error)
	require.Len(t, done.Files, 1)
	assert.FileExists(t, filepath.Join(env["YTDLPARR_AUDIO_DIR"], done.Files[0].SavedPath))
	code, _ := second.get("/api/jobs/" + id + "/files/" + done.Files[0].ID)
	assert.Equal(t, http.StatusOK, code)
}
