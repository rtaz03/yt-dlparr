package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/config"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type runResult struct {
	code   int
	stdout string
	logs   string
}

func runWith(t *testing.T, args []string, envs map[string]string, lookPath func(string) (string, error)) runResult {
	t.Helper()
	var stdout, logs bytes.Buffer
	if lookPath == nil {
		lookPath = func(name string) (string, error) { return "", errors.New(name + " not here") }
	}
	code := Run(t.Context(), Env{
		Args:     args,
		Getenv:   func(k string) string { return envs[k] },
		Stdout:   &stdout,
		Log:      slog.New(slog.NewTextHandler(&logs, nil)),
		LookPath: lookPath,
		ToolVersion: func(context.Context, string, ...string) (string, error) {
			return "1.0", nil
		},
		Version: "dev",
	})
	return runResult{code: code, stdout: stdout.String(), logs: logs.String()}
}

func TestVersion(t *testing.T) {
	r := runWith(t, []string{"--version"}, nil, nil)
	assert.Equal(t, 0, r.code)
	assert.Equal(t, "yt-dlparr dev\n", r.stdout)
}

func TestHelp(t *testing.T) {
	r := runWith(t, []string{"--help"}, nil, nil)
	assert.Equal(t, 0, r.code)
	assert.Contains(t, r.stdout, "-video-dir")
	assert.Contains(t, r.stdout, "YTDLPARR_VIDEO_DIR")
}

func TestBadConfigLogsEverySettingError(t *testing.T) {
	r := runWith(t, nil, map[string]string{
		"YTDLPARR_PORT":           "0",
		"YTDLPARR_MAX_CONCURRENT": "many",
		"YTDLPARR_AUDIO_TEMPLATE": "/abs/%(title)s.%(ext)s",
		"YTDLPARR_ALLOWED_HOSTS":  "*",
	}, nil)
	assert.Equal(t, 2, r.code)
	assert.Empty(t, r.stdout)
	lines := strings.Split(strings.TrimSpace(r.logs), "\n")
	require.Len(t, lines, 3, r.logs)
	for i, setting := range []string{"YTDLPARR_PORT", "YTDLPARR_AUDIO_TEMPLATE", "YTDLPARR_MAX_CONCURRENT"} {
		assert.Contains(t, lines[i], "level=ERROR")
		assert.Contains(t, lines[i], `msg="invalid setting"`)
		assert.Contains(t, lines[i], setting)
	}
}

func TestMissingAllowedHostsStopsStartup(t *testing.T) {
	r := runWith(t, nil, nil, nil)
	assert.Equal(t, 2, r.code)
	lines := strings.Split(strings.TrimSpace(r.logs), "\n")
	require.Len(t, lines, 1, r.logs)
	assert.Contains(t, lines[0], `msg="invalid setting"`)
	assert.Contains(t, lines[0], "Set YTDLPARR_ALLOWED_HOSTS")
	assert.Contains(t, lines[0], "or to * to accept any host.")
}

func TestLogLevelSetsTheLevelVar(t *testing.T) {
	for in, want := range map[string]slog.Level{"": slog.LevelInfo, "debug": slog.LevelDebug, "error": slog.LevelError} {
		var level slog.LevelVar
		level.Set(slog.LevelWarn)
		Run(t.Context(), Env{
			Args: []string{"--data-dir=" + filepath.Join(t.TempDir(), "missing")},
			Getenv: func(k string) string {
				return map[string]string{"YTDLPARR_ALLOWED_HOSTS": "*", "YTDLPARR_LOG_LEVEL": in}[k]
			},
			Stdout:   io.Discard,
			Log:      slog.New(slog.DiscardHandler),
			LogLevel: &level,
			LookPath: func(name string) (string, error) { return "", errors.New(name + " not here") },
		})
		assert.Equal(t, want, level.Level(), "%q", in)
	}
}

func TestUnknownFlag(t *testing.T) {
	r := runWith(t, []string{"--bogus"}, nil, nil)
	assert.Equal(t, 2, r.code)
	assert.Contains(t, r.logs, "bogus")
}

func TestFailedStartupChecksLogEveryProblem(t *testing.T) {
	data := t.TempDir()
	lookPath := func(name string) (string, error) {
		if name == "ffmpeg" || name == "deno" {
			return "", errors.New("not found")
		}
		return filepath.Join("/opt", name), nil
	}
	r := runWith(t, nil, map[string]string{
		"YTDLPARR_DATA_DIR": data, "YTDLPARR_AUDIO_DIR": filepath.Join(data, "missing"), "YTDLPARR_ALLOWED_HOSTS": "*",
	}, lookPath)
	assert.Equal(t, 1, r.code)
	lines := strings.Split(strings.TrimSpace(r.logs), "\n")
	require.Len(t, lines, 3, r.logs)
	assert.Contains(t, lines[0], "YTDLPARR_AUDIO_DIR")
	assert.Contains(t, lines[1], "ffmpeg not found on PATH")
	assert.Contains(t, lines[2], "deno not found on PATH")
	for _, l := range lines {
		assert.Contains(t, l, `msg="startup check failed"`)
	}
}

func TestChildEnvKeepsOnlyTheMinimalVariables(t *testing.T) {
	got := childEnv(func(k string) string {
		return map[string]string{
			"PATH": "/bin", "HOME": "/data/home", "LANG": "C.UTF-8", "TMPDIR": "/tmp",
			"YTDLPARR_PORT": "8080", "AWS_SECRET_ACCESS_KEY": "x",
		}[k]
	})
	assert.Equal(t, []string{"PATH=/bin", "HOME=/data/home", "LANG=C.UTF-8", "TMPDIR=/tmp"}, got)
}

func TestHTTPServerTimeouts(t *testing.T) {
	timings := config.DefaultTimings()
	timings.ReadTimeout = 31 * time.Second
	srv := newHTTPServer(t.Context(), http.NotFoundHandler(), slog.New(slog.DiscardHandler), timings)
	assert.Equal(t, 10*time.Second, srv.ReadHeaderTimeout)
	assert.Equal(t, 31*time.Second, srv.ReadTimeout)
	assert.Equal(t, 60*time.Second, srv.WriteTimeout)
	assert.Equal(t, 120*time.Second, srv.IdleTimeout)
	assert.Equal(t, 64<<10, srv.MaxHeaderBytes)
	assert.NotNil(t, srv.Handler)
	assert.NotNil(t, srv.ErrorLog)
	require.NotNil(t, srv.BaseContext)
	assert.NotNil(t, srv.BaseContext(nil))
}

func TestCommitPrefersTheLinkerValue(t *testing.T) {
	assert.Equal(t, "abc123", commitOf("abc123"))
	assert.Equal(t, vcsRevision(), commitOf(""))
}

func TestNetworkComesFromConfig(t *testing.T) {
	cfg, err := config.Load(nil, func(k string) string {
		return map[string]string{
			"YTDLPARR_ALLOWED_HOSTS": "*",
			"YTDLPARR_PROXY":         "socks5://user:pw@proxy.lan:1080",
			"YTDLPARR_LIMIT_RATE":    "5M",
		}[k]
	})
	require.NoError(t, err)
	assert.Equal(t, ytdlp.Network{
		SocketTimeout: 20 * time.Second, Retries: 10, ExtractorRetries: 3, FileAccessRetries: 3,
		RetrySleepStart: time.Second, RetrySleepMax: 30 * time.Second, ConcurrentFragments: 1,
		LimitRate: "5M", Proxied: true, SOCKS: true,
	}, network(cfg), "the defaults match internal/ytdlp/integration/argv_recorder_test.go and scripts/record-fixtures.sh")

	r := runner("/bin/yt-dlp", []string{"PATH=/bin"}, cfg, nil)
	assert.Equal(t, "socks5://user:pw@proxy.lan:1080", r.Proxy, "the proxy reaches the runner, which passes it in the environment")
	assert.Equal(t, []string{"PATH=/bin"}, r.Env)
	assert.Equal(t, cfg.Timings.KillGrace, r.KillGrace)
}

func TestNetworkRefusesLiveStreamsOnlyThroughSOCKS(t *testing.T) {
	for proxy, socks := range map[string]bool{
		"":                         false,
		"http://proxy.lan:3128":    false,
		"socks4a://proxy.lan:1080": true,
		"socks5h://proxy.lan:1080": true,
	} {
		cfg, err := config.Load([]string{"--proxy=" + proxy}, func(k string) string {
			return map[string]string{"YTDLPARR_ALLOWED_HOSTS": "*"}[k]
		})
		require.NoError(t, err)
		n := network(cfg)
		assert.Equal(t, proxy != "", n.Proxied, proxy)
		assert.Equal(t, socks, n.SOCKS, proxy)
	}
}

func TestStartupNeverLogsTheProxy(t *testing.T) {
	const sentinel = "SENTINEL-proxy-pw-51b0"
	for _, proxy := range []string{
		"http://user:" + sentinel + "@proxy.lan:3128",
		"ftp://user:" + sentinel + "@proxy.lan",
	} {
		r := runWith(t, []string{"--log-level=debug"}, map[string]string{
			"YTDLPARR_ALLOWED_HOSTS": "*",
			"YTDLPARR_DATA_DIR":      t.TempDir(),
			"YTDLPARR_PROXY":         proxy,
		}, nil)
		assert.NotZero(t, r.code)
		assert.NotEmpty(t, r.logs)
		assert.NotContains(t, r.logs, sentinel)
	}
}

func runCancelling(t *testing.T, parent context.Context, toolVersion func(context.Context, string, ...string) (string, error), deviceID func(string) (uint64, error)) runResult {
	t.Helper()
	data := t.TempDir()
	envs := map[string]string{"YTDLPARR_DATA_DIR": data, "YTDLPARR_ALLOWED_HOSTS": "*"}
	if deviceID == nil {
		deviceID = func(string) (uint64, error) { return 1, nil }
	}
	var stdout, logs bytes.Buffer
	code := Run(parent, Env{
		Getenv:      func(k string) string { return envs[k] },
		Stdout:      &stdout,
		Log:         slog.New(slog.NewTextHandler(&logs, nil)),
		LookPath:    func(name string) (string, error) { return filepath.Join("/opt", name), nil },
		DeviceID:    deviceID,
		ToolVersion: toolVersion,
		Version:     "dev",
	})
	return runResult{code: code, stdout: stdout.String(), logs: logs.String()}
}

func TestCancelDuringChecksStopsQuietly(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan struct{}, 3)
	go func() {
		select {
		case <-started:
			cancel()
		case <-ctx.Done():
		}
	}()
	r := runCancelling(t, ctx, func(ctx context.Context, _ string, _ ...string) (string, error) {
		started <- struct{}{}
		<-ctx.Done()
		return "", ctx.Err()
	}, nil)
	assert.Equal(t, 0, r.code)
	assert.Equal(t, 1, strings.Count(r.logs, "stopped during startup"), r.logs)
	assert.Contains(t, r.logs, "step=checks")
	assert.NotContains(t, r.logs, "startup check failed")
}

func TestCheckTimeoutWithLiveParentStillFails(t *testing.T) {
	r := runCancelling(t, t.Context(), func(context.Context, string, ...string) (string, error) {
		return "", context.DeadlineExceeded
	}, nil)
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.logs, "startup check failed")
	assert.NotContains(t, r.logs, "stopped during startup")
}

func TestCancelAfterTheChecksStopsAtTheStore(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := runCancelling(t, ctx, func(context.Context, string, ...string) (string, error) { return "1.0", nil },
		func(string) (uint64, error) {
			cancel()
			return 1, nil
		})
	assert.Equal(t, 0, r.code)
	assert.Equal(t, 1, strings.Count(r.logs, "stopped during startup"), r.logs)
	assert.Contains(t, r.logs, "step=store")
	assert.NotContains(t, r.logs, "job store failed")
	assert.Regexp(t, `msg="shutdown step" component=app step=store `, r.logs, "the store is closed")
}
