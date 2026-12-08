package config

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	logKeyProxy  = "proxy"
	logKeyConfig = "cfg"
)

func TestDefaultTimings(t *testing.T) {
	assert.Equal(t, Timings{
		JobTimeout:          6 * time.Hour,
		StagingTTL:          24 * time.Hour,
		StallTimeout:        10 * time.Minute,
		SocketTimeout:       20 * time.Second,
		Retries:             10,
		ExtractorRetries:    3,
		FileAccessRetries:   3,
		RetrySleepStart:     time.Second,
		RetrySleepMax:       30 * time.Second,
		ConcurrentFragments: 1,
		CrashAttempts:       3,
		KillGrace:           5 * time.Second,
		Shutdown:            9 * time.Second,
		ReadHeaderTimeout:   10 * time.Second,
		ReadTimeout:         30 * time.Second,
		WriteTimeout:        60 * time.Second,
		IdleTimeout:         120 * time.Second,
		Ping:                15 * time.Second,
		RetryAfter:          5 * time.Second,
		EventsRetry:         3 * time.Second,
		ProgressThrottle:    500 * time.Millisecond,
		SizeSample:          time.Second,
		ExpiryInterval:      time.Minute,
		FolderCheck:         30 * time.Second,
		Healthcheck:         3 * time.Second,
		VersionCheck:        30 * time.Second,
		ProxyResolve:        30 * time.Second,
		ProxyLookup:         5 * time.Second,
	}, DefaultTimings())
}

func TestShutdownFitsDockersStopTimeout(t *testing.T) {
	d := DefaultTimings()
	assert.Less(t, d.Shutdown, 10*time.Second)
	assert.Greater(t, d.Shutdown, d.KillGrace)
}

func TestLoadNetworkSettings(t *testing.T) {
	c, err := Load(nil, anyHost(map[string]string{
		"YTDLPARR_SOCKET_TIMEOUT": "30s",
		"YTDLPARR_RETRIES":        "5",
		"YTDLPARR_STALL_TIMEOUT":  "15m",
		"YTDLPARR_PROXY":          "socks5h://user:pw@proxy.lan:1080",
		"YTDLPARR_LIMIT_RATE":     "5M",
	}))
	require.NoError(t, err)
	assert.Equal(t, 30*time.Second, c.Timings.SocketTimeout)
	assert.Equal(t, 5, c.Timings.Retries)
	assert.Equal(t, 15*time.Minute, c.Timings.StallTimeout)
	assert.Equal(t, "socks5h://user:pw@proxy.lan:1080", c.Proxy.Reveal())
	assert.Equal(t, "5M", c.LimitRate)
}

func TestLoadNetworkSettingsFromFlags(t *testing.T) {
	c, err := Load([]string{
		"--socket-timeout=1s", "--retries=0", "--stall-timeout=1m",
		"--proxy=http://proxy.lan:3128", "--limit-rate=500K",
	}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, time.Second, c.Timings.SocketTimeout)
	assert.Zero(t, c.Timings.Retries)
	assert.Equal(t, time.Minute, c.Timings.StallTimeout)
	assert.Equal(t, "http://proxy.lan:3128", c.Proxy.Reveal())
	assert.Equal(t, "500K", c.LimitRate)
}

func TestLoadNetworkRanges(t *testing.T) {
	tests := []struct {
		env, value string
		ok         bool
	}{
		{"YTDLPARR_SOCKET_TIMEOUT", "1s", true},
		{"YTDLPARR_SOCKET_TIMEOUT", "1.5s", true},
		{"YTDLPARR_SOCKET_TIMEOUT", "999ms", false},
		{"YTDLPARR_SOCKET_TIMEOUT", "0s", false},
		{"YTDLPARR_SOCKET_TIMEOUT", "20", false},
		{"YTDLPARR_SOCKET_TIMEOUT", "11m", false},
		{"YTDLPARR_RETRIES", "0", true},
		{"YTDLPARR_RETRIES", "8", true},
		{"YTDLPARR_RETRIES", "-1", false},
		{"YTDLPARR_RETRIES", "101", false},
		{"YTDLPARR_RETRIES", "many", false},
		{"YTDLPARR_STALL_TIMEOUT", "1h", true},
		{"YTDLPARR_STALL_TIMEOUT", "6h", true},
		{"YTDLPARR_STALL_TIMEOUT", "59s", false},
		{"YTDLPARR_STALL_TIMEOUT", "6h1s", false},
		{"YTDLPARR_STALL_TIMEOUT", "ten minutes", false},
		{"YTDLPARR_LIMIT_RATE", "100", true},
		{"YTDLPARR_LIMIT_RATE", "2G", true},
		{"YTDLPARR_LIMIT_RATE", "1.5M", false},
		{"YTDLPARR_LIMIT_RATE", "5MB", false},
		{"YTDLPARR_LIMIT_RATE", "5M --exec", false},
		{"YTDLPARR_PROXY", "http://proxy.lan:3128", true},
		{"YTDLPARR_PROXY", "https://proxy.lan", true},
		{"YTDLPARR_PROXY", "socks4://proxy.lan:1080", true},
		{"YTDLPARR_PROXY", "socks4a://proxy.lan:1080", true},
		{"YTDLPARR_PROXY", "socks5://u:p@[::1]:1080", true},
		{"YTDLPARR_PROXY", "proxy.lan:3128", false},
		{"YTDLPARR_PROXY", "ftp://proxy.lan", false},
		{"YTDLPARR_PROXY", "http://", false},
		{"YTDLPARR_PROXY", "http://proxy.lan/path", false},
		{"YTDLPARR_PROXY", "http://proxy.lan:3128\n--exec", false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s=%q", tt.env, tt.value), func(t *testing.T) {
			_, err := Load(nil, anyHost(map[string]string{tt.env: tt.value}))
			if tt.ok {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.ErrorContains(t, err, tt.env)
		})
	}
}

func TestLoadStallTimeoutOutlastsRetries(t *testing.T) {
	_, err := Load(nil, anyHost(map[string]string{
		"YTDLPARR_RETRIES":        "19",
		"YTDLPARR_SOCKET_TIMEOUT": "30s",
		"YTDLPARR_STALL_TIMEOUT":  "20m",
	}))
	require.Error(t, err, "20 tries of 30 s plus a 30 s sleep each need exactly 20m")
	require.ErrorContains(t, err, "YTDLPARR_STALL_TIMEOUT")
	require.ErrorContains(t, err, "20m0s")

	_, err = Load(nil, anyHost(map[string]string{
		"YTDLPARR_RETRIES":        "19",
		"YTDLPARR_SOCKET_TIMEOUT": "30s",
		"YTDLPARR_STALL_TIMEOUT":  "20m1s",
	}))
	require.NoError(t, err)

	_, err = Load(nil, anyHost(map[string]string{"YTDLPARR_RETRIES": "100"}))
	require.Error(t, err, "the default stall timeout is too short for 100 retries")
	assert.ErrorContains(t, err, "YTDLPARR_STALL_TIMEOUT")
}

func TestLoadRangeErrorsReadWell(t *testing.T) {
	_, err := Load(nil, anyHost(map[string]string{"YTDLPARR_STALL_TIMEOUT": "59s"}))
	require.EqualError(t, err, "YTDLPARR_STALL_TIMEOUT: 59s must be at least 1m")
	_, err = Load(nil, anyHost(map[string]string{"YTDLPARR_SOCKET_TIMEOUT": "11m"}))
	require.EqualError(t, err, "YTDLPARR_SOCKET_TIMEOUT: 11m is outside 1s to 10m")
}

func TestLoadStallTimeoutWithinJobTimeout(t *testing.T) {
	_, err := Load(nil, anyHost(map[string]string{
		"YTDLPARR_JOB_TIMEOUT":   "5m",
		"YTDLPARR_STALL_TIMEOUT": "10m",
	}))
	require.ErrorContains(t, err, "YTDLPARR_STALL_TIMEOUT")
	require.ErrorContains(t, err, "YTDLPARR_JOB_TIMEOUT")
}

func TestLoadShortJobTimeoutTurnsOffTheDefaultStallTimer(t *testing.T) {
	for _, job := range []string{"5m", "10m"} {
		t.Run(job, func(t *testing.T) {
			c, err := Load(nil, anyHost(map[string]string{"YTDLPARR_JOB_TIMEOUT": job}))
			require.NoError(t, err)
			assert.Zero(t, c.Timings.StallTimeout)
		})
	}

	c, err := Load(nil, anyHost(map[string]string{"YTDLPARR_JOB_TIMEOUT": "10m1s"}))
	require.NoError(t, err)
	assert.Equal(t, DefaultStallTimeout, c.Timings.StallTimeout)

	c, err = Load([]string{"--job-timeout=5m"}, anyHost(map[string]string{"YTDLPARR_RETRIES": "100"}))
	require.NoError(t, err, "with the stall timer off the retry budget doesn't apply")
	assert.Zero(t, c.Timings.StallTimeout)
}

func TestLoadExplicitStallTimeoutIsStillValidated(t *testing.T) {
	_, err := Load(nil, anyHost(map[string]string{
		"YTDLPARR_JOB_TIMEOUT":   "10m",
		"YTDLPARR_STALL_TIMEOUT": "10m1s",
	}))
	require.ErrorContains(t, err, "YTDLPARR_JOB_TIMEOUT")

	_, err = Load([]string{"--stall-timeout=10m"}, anyHost(map[string]string{
		"YTDLPARR_JOB_TIMEOUT": "10m",
		"YTDLPARR_RETRIES":     "100",
	}))
	require.ErrorContains(t, err, "YTDLPARR_RETRIES")

	c, err := Load(nil, anyHost(map[string]string{
		"YTDLPARR_JOB_TIMEOUT":   "10m",
		"YTDLPARR_STALL_TIMEOUT": "10m",
	}))
	require.NoError(t, err)
	assert.Equal(t, 10*time.Minute, c.Timings.StallTimeout)
}

func TestProxyNeverInErrors(t *testing.T) {
	const sentinel = "SENTINEL-proxy-pw-7c2e"
	for _, v := range []string{
		"ftp://user:" + sentinel + "@proxy.lan",
		"http://user:" + sentinel + "@",
		"http://user:" + sentinel + "@proxy.lan/x",
		"user:" + sentinel + "@proxy.lan:3128",
		"http://user:" + sentinel + "@proxy.lan:3128\n",
		"http://user:" + sentinel + "@proxy.lan:bad",
	} {
		_, err := Load(nil, anyHost(map[string]string{"YTDLPARR_PROXY": v}))
		require.Error(t, err, "%q", v)
		assert.NotContains(t, err.Error(), sentinel)
		assert.NotContains(t, err.Error(), "proxy.lan")
		assert.ErrorContains(t, err, "YTDLPARR_PROXY")
	}
}

func TestProxyNeverPrinted(t *testing.T) {
	const sentinel = "SENTINEL-proxy-pw-7c2e"
	c, err := Load(nil, anyHost(map[string]string{"YTDLPARR_PROXY": "http://user:" + sentinel + "@proxy.lan:3128"}))
	require.NoError(t, err)
	for _, s := range []string{
		fmt.Sprint(c), fmt.Sprintf("%v", c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c), c.Proxy.String(),
	} {
		assert.NotContains(t, s, sentinel)
	}
	var b strings.Builder
	slog.New(slog.NewTextHandler(&b, nil)).InfoContext(t.Context(), "config", slog.Any(logKeyProxy, c.Proxy), slog.Any(logKeyConfig, c))
	assert.NotContains(t, b.String(), sentinel)
	assert.Contains(t, b.String(), "<redacted>")
}

func TestUsageListsNetworkSettings(t *testing.T) {
	var b strings.Builder
	Usage(&b)
	for _, s := range []string{
		"YTDLPARR_SOCKET_TIMEOUT", `default "20s"`,
		"YTDLPARR_RETRIES", `default "10"`,
		"YTDLPARR_STALL_TIMEOUT", `default "10m"`,
		"YTDLPARR_PROXY", "YTDLPARR_LIMIT_RATE",
		`default "6h"`, `default "24h"`,
	} {
		assert.Contains(t, b.String(), s)
	}
}

func TestSOCKSProxy(t *testing.T) {
	for proxy, want := range map[string]bool{
		"":                                false,
		"http://proxy.lan:3128":           false,
		"https://proxy.lan:3128":          false,
		"socks4://proxy.lan:1080":         true,
		"socks4a://proxy.lan:1080":        true,
		"socks5://user:pw@proxy.lan:1080": true,
		"SOCKS5H://proxy.lan:1080":        true,
	} {
		c, err := Load([]string{"--proxy=" + proxy}, anyHost(nil))
		require.NoError(t, err, proxy)
		assert.Equal(t, want, c.SOCKSProxy(), proxy)
	}
}
