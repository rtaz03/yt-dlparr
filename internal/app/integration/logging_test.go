package integration_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

func TestStartupAndShutdownAreLogged(t *testing.T) {
	in := start(t, newFolders(t), nil)
	in.shutdown(t)

	starting := in.logs.Find("starting")
	require.Len(t, starting, 1, in.logs.String())
	a := starting[0].Attrs
	assert.Equal(t, "app", a[logattr.Component])
	assert.Equal(t, "test", a[logattr.Version])
	assert.Equal(t, runtime.Version(), a[logattr.GoVersion])
	for _, k := range []string{logattr.Commit, logattr.YtDlpVersion, logattr.FfmpegVersion, logattr.DenoVersion} {
		assert.Contains(t, a, k)
	}
	assert.Equal(t, "1.0", a[logattr.YtDlpVersion])
	assert.Equal(t, "8080", a["config.port"])
	assert.Equal(t, "text", a["config.log_format"])

	assert.Len(t, in.logs.Find("listening"), 1)
	assert.Equal(t, "0", in.logs.Find("startup sweep")[0].Attrs[logattr.Removed])

	var steps []string
	for _, r := range in.logs.Find("shutdown step") {
		steps = append(steps, r.Attrs[logattr.Step])
		assert.Contains(t, r.Attrs, logattr.DurationMS)
	}
	assert.Equal(t, []string{"readiness", "jobs", "http", "store"}, steps)
	stopped := in.logs.Find("stopped")
	require.Len(t, stopped, 1)
	assert.Equal(t, "0", stopped[0].Attrs[logattr.ExitCode])
	assert.Empty(t, in.logs.Find("shutdown step cut short"))
}

func TestPlantedSecretsNeverReachTheLog(t *testing.T) {
	const (
		cookieSecret = "SENTINEL-cookie-value-2b7c"
		proxySecret  = "SENTINEL-proxy-pw-0d4e"
		urlPlant     = "SENTINEL-url-token-93fa"
		jwtHead      = "SENTINEL-jwt-head-5a1c"
		jwtBody      = "SENTINEL-jwt-body-7e2f"
		plusPlant    = "SENTINEL-after-plus-4c8d"
		spacePlant   = "SENTINEL-after-space-61b0"
		fragPlant    = "SENTINEL-fragment-9d3a"
		headerPlant  = "SENTINEL-user-header-3f1e"
	)
	f := newFolders(t)
	in := start(t, f, map[string]string{
		"YTDLPARR_LOG_LEVEL":       "debug",
		"YTDLPARR_PROXY":           "http://user:" + proxySecret + "@proxy.invalid:3128",
		"YTDLPARR_TRUSTED_PROXIES": "127.0.0.1",
	})
	for _, refused := range []string{headerPlant + ",other", headerPlant + "\u202e", headerPlant + strings.Repeat("x", 256)} {
		in.header = map[string]string{"Remote-User": refused}
		r, err := in.get(t, "/api/jobs")
		require.NoError(t, err)
		require.Equal(t, http.StatusForbidden, r.status)
	}
	in.header = map[string]string{"Remote-User": "alice", "Remote-User-Shadow": headerPlant}
	cookies := "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tname\t" + cookieSecret + "\n"
	body, err := json.Marshal(map[string]any{
		"url":     "https://fixtures.invalid/cookies-warning?token=" + urlPlant,
		"options": map[string]any{"audioOnly": true, "saveToServer": false, "useCookies": true},
		"cookies": cookies,
	})
	require.NoError(t, err)
	r, err := in.do(t, http.MethodPost, "/api/jobs", string(body))
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var j job
	require.NoError(t, json.Unmarshal(r.body, &j))
	in.waitState(t, j.ID, "failed")

	echo := "https://fixtures.invalid/echo-url?token=" + jwtHead + "." + jwtBody + ".sig&q=a+" + plusPlant + "%20" + spacePlant + "#" + fragPlant
	body, err = json.Marshal(map[string]any{"url": echo, "options": map[string]any{"audioOnly": true, "saveToServer": false}})
	require.NoError(t, err)
	r, err = in.do(t, http.MethodPost, "/api/jobs", string(body))
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var e job
	require.NoError(t, json.Unmarshal(r.body, &e))
	in.waitState(t, e.ID, "failed")
	in.shutdown(t)

	logs := in.logs.String()
	require.NotEmpty(t, in.logs.Find("yt-dlp argv"), "debug lines were captured")
	require.NotEmpty(t, in.logs.Find("yt-dlp output"))
	require.NotEmpty(t, in.logs.FindWith("yt-dlp output", logattr.JobID, e.ID), "the echo-url scenario printed its lines")
	require.Len(t, in.logs.FindWith("request refused", logattr.Reason, "user"), 3, "the planted header values were refused")
	for _, secret := range []string{cookieSecret, proxySecret, urlPlant, jwtHead, jwtBody, plusPlant, spacePlant, fragPlant, headerPlant, filepath.Join(f.data, "cookies")} {
		assert.NotContains(t, logs, secret)
	}
	argv := in.logs.FindWith("yt-dlp argv", logattr.JobID, j.ID)
	require.Len(t, argv, 1)
	command := argv[0].Attrs[logattr.Command]
	assert.Contains(t, command, " '--cookies=<cookies>' ")
	assert.Contains(t, command, " --downloader=native ")
	assert.True(t, strings.HasSuffix(command, " -- 'https://fixtures.invalid/cookies-warning?<redacted>'"), command)
	assert.NotContains(t, command, "proxy.invalid")
	created := in.logs.FindWith("job created", logattr.JobID, j.ID)
	require.Len(t, created, 1)
	assert.Equal(t, "fixtures.invalid", created[0].Attrs[logattr.URLHost])
	assert.Equal(t, "https://fixtures.invalid/cookies-warning?<redacted>", created[0].Attrs[logattr.URL])
}

func TestTheDebugCommandIsReadyToPaste(t *testing.T) {
	in := start(t, newFolders(t), map[string]string{"YTDLPARR_LOG_LEVEL": "debug"})
	r, err := in.do(t, http.MethodPost, "/api/jobs", `{"url": "https://fixtures.invalid/video?v=1", "options": {"audioOnly": false, "saveToServer": false}}`)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var j job
	require.NoError(t, json.Unmarshal(r.body, &j))
	in.waitState(t, j.ID, "completed")
	in.shutdown(t)

	argv := in.logs.FindWith("yt-dlp argv", logattr.JobID, j.ID)
	require.Len(t, argv, 1)
	command := argv[0].Attrs[logattr.Command]
	assert.True(t, strings.HasPrefix(command, "yt-dlp --ignore-config "), command)
	assert.Contains(t, command, "(?P<channel>_)")
	assert.NotContains(t, command, "<redacted>)")
	assert.NotContains(t, command, "YTDLPARR_")
	assert.True(t, strings.HasSuffix(command, " -- 'https://fixtures.invalid/video?<redacted>'"), command)
}

func TestRequestIDRoundTripsIntoTheProblemAndTheJobsLines(t *testing.T) {
	in := start(t, newFolders(t), nil)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, in.url+"/api/jobs",
		strings.NewReader(`{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "saveToServer": false}}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	var j job
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&j))
	require.NoError(t, resp.Body.Close())
	id := resp.Header.Get("X-Request-ID")
	require.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, id)
	in.waitState(t, j.ID, "completed")

	for _, msg := range []string{"job created", "job started", "job completed"} {
		recs := in.logs.FindWith(msg, logattr.JobID, j.ID)
		require.Len(t, recs, 1, msg)
		assert.Equal(t, id, recs[0].Attrs[logattr.RequestID], msg)
	}
	access := in.logs.FindWith("request", logattr.RequestID, id)
	require.Len(t, access, 1)
	assert.Equal(t, "POST /api/jobs", access[0].Attrs[logattr.Route])
	assert.Equal(t, slog.LevelInfo, access[0].Level)

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, in.url+"/api/jobs/00000000-0000-4000-8000-00000000abcd", nil)
	require.NoError(t, err)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	var p struct {
		RequestID string `json:"requestId"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&p))
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, resp.Header.Get("X-Request-ID"), p.RequestID)
	assert.NotEmpty(t, p.RequestID)
	in.shutdown(t)
}
