package config

import (
	"errors"
	"flag"
	"io/fs"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func anyHost(m map[string]string) func(string) string {
	env := map[string]string{"YTDLPARR_ALLOWED_HOSTS": "*"}
	maps.Copy(env, m)
	return envMap(env)
}

func TestLoadDefaults(t *testing.T) {
	c, err := Load(nil, anyHost(nil))
	require.NoError(t, err)
	want := Config{
		Port:              8080,
		AllowedHosts:      []string{"*"},
		LogLevel:          slog.LevelInfo,
		LogFormat:         "text",
		DataDir:           "/data",
		StagingDir:        "/data/staging",
		VideoTemplate:     "%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s",
		AudioTemplate:     "%(uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s",
		RestrictFilenames: false,
		MaxConcurrent:     2,
		MaxQueued:         50,
		MaxJobs:           500,
		Timings:           DefaultTimings(),
		MinFreeSpace:      1 << 30,
		Umask:             0o022,
	}
	assert.Equal(t, want, c)
}

func TestLoadEnv(t *testing.T) {
	env := map[string]string{
		"YTDLPARR_PORT":               "9000",
		"YTDLPARR_UMASK":              "002",
		"YTDLPARR_DATA_DIR":           "/srv/data",
		"YTDLPARR_STAGING_DIR":        "/media/.yt-dlparr-staging",
		"YTDLPARR_VIDEO_DIR":          "/media/video",
		"YTDLPARR_AUDIO_DIR":          "/media/audio",
		"YTDLPARR_VIDEO_TEMPLATE":     "%(uploader)s/%(title)s.%(ext)s",
		"YTDLPARR_AUDIO_TEMPLATE":     "%(title)s.%(ext)s",
		"YTDLPARR_RESTRICT_FILENAMES": "true",
		"YTDLPARR_MAX_CONCURRENT":     "4",
		"YTDLPARR_ALLOWED_HOSTS":      "nas.local:8080, Media.Example ",
		"YTDLPARR_MAX_QUEUED":         "10",
		"YTDLPARR_JOB_TIMEOUT":        "90m",
		"YTDLPARR_STALL_TIMEOUT":      "90m",
		"YTDLPARR_STAGING_TTL":        "2h30m",
		"YTDLPARR_MIN_FREE_SPACE":     "500MB",
		"YTDLPARR_MAX_FILESIZE":       "2G",
		"YTDLPARR_LOG_LEVEL":          "debug",
	}
	c, err := Load(nil, envMap(env))
	require.NoError(t, err)
	timings := DefaultTimings()
	timings.JobTimeout = 90 * time.Minute
	timings.StagingTTL = 150 * time.Minute
	timings.StallTimeout = 90 * time.Minute
	want := Config{
		Port:              9000,
		DataDir:           "/srv/data",
		StagingDir:        "/media/.yt-dlparr-staging",
		VideoDir:          "/media/video",
		AudioDir:          "/media/audio",
		VideoTemplate:     "%(uploader)s/%(title)s.%(ext)s",
		AudioTemplate:     "%(title)s.%(ext)s",
		RestrictFilenames: true,
		MaxConcurrent:     4,
		AllowedHosts:      []string{"nas.local:8080", "media.example"},
		MaxQueued:         10,
		MaxJobs:           100,
		Timings:           timings,
		MinFreeSpace:      500_000_000,
		MaxFilesize:       "2G",
		LogLevel:          slog.LevelDebug,
		LogFormat:         "text",
		Umask:             0o002,
	}
	assert.Equal(t, want, c)
}

func TestLoadPrecedence(t *testing.T) {
	env := map[string]string{
		"YTDLPARR_PORT":               "9000",
		"YTDLPARR_VIDEO_DIR":          "/env/video",
		"YTDLPARR_AUDIO_DIR":          "/env/audio",
		"YTDLPARR_RESTRICT_FILENAMES": "true",
		"YTDLPARR_MAX_CONCURRENT":     "3",
	}
	args := []string{
		"--port=9100",
		"--video-dir", "/flag/video",
		"--audio-dir=",
		"--restrict-filenames=false",
	}
	c, err := Load(args, anyHost(env))
	require.NoError(t, err)
	assert.Equal(t, 9100, c.Port)
	assert.Equal(t, "/flag/video", c.VideoDir)
	assert.Empty(t, c.AudioDir)
	assert.False(t, c.RestrictFilenames)
	assert.Equal(t, 3, c.MaxConcurrent)
	assert.Equal(t, "/data", c.DataDir)
}

func TestLoadBoolFlagWithoutValue(t *testing.T) {
	c, err := Load([]string{"--restrict-filenames"}, anyHost(nil))
	require.NoError(t, err)
	assert.True(t, c.RestrictFilenames)
}

func TestLoadFlagNames(t *testing.T) {
	for _, name := range []string{
		"port", "data-dir", "video-dir", "audio-dir", "video-template",
		"audio-template", "restrict-filenames", "max-concurrent", "allowed-hosts",
		"max-queued", "job-timeout", "staging-ttl", "min-free-space", "max-filesize",
		"log-level", "staging-dir", "socket-timeout", "retries", "stall-timeout", "proxy", "limit-rate", "max-jobs",
		"trusted-proxies", "user-header",
	} {
		_, err := Load([]string{"--" + name + "=x"}, envMap(nil))
		if err != nil {
			assert.NotContains(t, err.Error(), "not defined", "flag --%s", name)
		}
	}
}

func TestLoadPhase2SettingsFromFlags(t *testing.T) {
	args := []string{
		"--max-queued=5", "--job-timeout=1h", "--staging-ttl=30m",
		"--min-free-space=0", "--max-filesize=500M",
	}
	c, err := Load(args, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, 5, c.MaxQueued)
	assert.Equal(t, time.Hour, c.Timings.JobTimeout)
	assert.Equal(t, 30*time.Minute, c.Timings.StagingTTL)
	assert.Zero(t, c.MinFreeSpace)
	assert.Equal(t, "500M", c.MaxFilesize)
}

func TestUsageListsPhase2Settings(t *testing.T) {
	var b strings.Builder
	Usage(&b)
	for _, env := range []string{
		"YTDLPARR_MAX_QUEUED", "YTDLPARR_JOB_TIMEOUT", "YTDLPARR_STAGING_TTL",
		"YTDLPARR_MIN_FREE_SPACE", "YTDLPARR_MAX_FILESIZE", "YTDLPARR_LOG_LEVEL", "YTDLPARR_STAGING_DIR",
	} {
		assert.Contains(t, b.String(), env)
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		in   string
		want uint64
		ok   bool
	}{
		{"0", 0, true},
		{"0GiB", 0, true},
		{"1234", 1234, true},
		{"10B", 10, true},
		{"1KB", 1000, true},
		{"500MB", 500_000_000, true},
		{"1GB", 1_000_000_000, true},
		{"2TB", 2_000_000_000_000, true},
		{"1KiB", 1 << 10, true},
		{"3MiB", 3 << 20, true},
		{"1GiB", 1 << 30, true},
		{"1TiB", 1 << 40, true},
		{" 1GiB ", 1 << 30, true},
		{"", 0, false},
		{"-1", 0, false},
		{"-1GiB", 0, false},
		{"1.5GiB", 0, false},
		{"GiB", 0, false},
		{"1 GiB", 0, false},
		{"1gib", 0, false},
		{"1G", 0, false},
		{"1PiB", 0, false},
		{"99999999999999999999", 0, false},
		{"20000000TiB", 0, false},
	}
	for _, tt := range tests {
		got, err := parseSize(tt.in)
		if !tt.ok {
			require.Error(t, err, "%q", tt.in)
			continue
		}
		if assert.NoError(t, err, "%q", tt.in) {
			assert.Equal(t, tt.want, got, "%q", tt.in)
		}
	}
}

func TestLoadHelp(t *testing.T) {
	_, err := Load([]string{"-h"}, envMap(nil))
	assert.ErrorIs(t, err, flag.ErrHelp)
}

func TestLoadPositionalArgs(t *testing.T) {
	_, err := Load([]string{"extra"}, envMap(nil))
	assert.Error(t, err)
}

func TestLoadErrorsNameSetting(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		setting string
	}{
		{"port not a number", map[string]string{"YTDLPARR_PORT": "http"}, nil, "YTDLPARR_PORT"},
		{"port zero", map[string]string{"YTDLPARR_PORT": "0"}, nil, "YTDLPARR_PORT"},
		{"port too big", map[string]string{"YTDLPARR_PORT": "65536"}, nil, "YTDLPARR_PORT"},
		{"port from flag", nil, []string{"--port=-1"}, "YTDLPARR_PORT"},
		{"max concurrent zero", map[string]string{"YTDLPARR_MAX_CONCURRENT": "0"}, nil, "YTDLPARR_MAX_CONCURRENT"},
		{"max concurrent text", map[string]string{"YTDLPARR_MAX_CONCURRENT": "two"}, nil, "YTDLPARR_MAX_CONCURRENT"},
		{"restrict not bool", map[string]string{"YTDLPARR_RESTRICT_FILENAMES": "yes please"}, nil, "YTDLPARR_RESTRICT_FILENAMES"},
		{"data dir empty flag", nil, []string{"--data-dir="}, "YTDLPARR_DATA_DIR"},
		{"video template absolute", map[string]string{"YTDLPARR_VIDEO_TEMPLATE": "/etc/%(title)s.%(ext)s"}, nil, "YTDLPARR_VIDEO_TEMPLATE"},
		{"audio template dotdot", map[string]string{"YTDLPARR_AUDIO_TEMPLATE": "../%(title)s.%(ext)s"}, nil, "YTDLPARR_AUDIO_TEMPLATE"},
		{"audio template empty flag", nil, []string{"--audio-template="}, "YTDLPARR_AUDIO_TEMPLATE"},
		{"allowed hosts bad port", map[string]string{"YTDLPARR_ALLOWED_HOSTS": "nas.local:http"}, nil, "YTDLPARR_ALLOWED_HOSTS"},
		{"allowed hosts scheme", map[string]string{"YTDLPARR_ALLOWED_HOSTS": "http://nas.local"}, nil, "YTDLPARR_ALLOWED_HOSTS"},
		{"allowed hosts space inside", map[string]string{"YTDLPARR_ALLOWED_HOSTS": "nas local"}, nil, "YTDLPARR_ALLOWED_HOSTS"},
		{"allowed hosts empty host", map[string]string{"YTDLPARR_ALLOWED_HOSTS": ":8080"}, nil, "YTDLPARR_ALLOWED_HOSTS"},
		{"max queued zero", map[string]string{"YTDLPARR_MAX_QUEUED": "0"}, nil, "YTDLPARR_MAX_QUEUED"},
		{"max queued negative", map[string]string{"YTDLPARR_MAX_QUEUED": "-3"}, nil, "YTDLPARR_MAX_QUEUED"},
		{"max queued text", nil, []string{"--max-queued=many"}, "YTDLPARR_MAX_QUEUED"},
		{"job timeout no unit", map[string]string{"YTDLPARR_JOB_TIMEOUT": "60"}, nil, "YTDLPARR_JOB_TIMEOUT"},
		{"job timeout zero", map[string]string{"YTDLPARR_JOB_TIMEOUT": "0s"}, nil, "YTDLPARR_JOB_TIMEOUT"},
		{"job timeout negative", map[string]string{"YTDLPARR_JOB_TIMEOUT": "-1h"}, nil, "YTDLPARR_JOB_TIMEOUT"},
		{"staging ttl text", map[string]string{"YTDLPARR_STAGING_TTL": "a day"}, nil, "YTDLPARR_STAGING_TTL"},
		{"staging ttl negative", nil, []string{"--staging-ttl=-24h"}, "YTDLPARR_STAGING_TTL"},
		{"staging ttl empty flag", nil, []string{"--staging-ttl="}, "YTDLPARR_STAGING_TTL"},
		{"min free space negative", map[string]string{"YTDLPARR_MIN_FREE_SPACE": "-1GiB"}, nil, "YTDLPARR_MIN_FREE_SPACE"},
		{"min free space unit", map[string]string{"YTDLPARR_MIN_FREE_SPACE": "1PB"}, nil, "YTDLPARR_MIN_FREE_SPACE"},
		{"min free space empty flag", nil, []string{"--min-free-space="}, "YTDLPARR_MIN_FREE_SPACE"},
		{"max filesize unit", map[string]string{"YTDLPARR_MAX_FILESIZE": "1GB"}, nil, "YTDLPARR_MAX_FILESIZE"},
		{"max filesize negative", map[string]string{"YTDLPARR_MAX_FILESIZE": "-5M"}, nil, "YTDLPARR_MAX_FILESIZE"},
		{"max filesize decimal", nil, []string{"--max-filesize=1.5G"}, "YTDLPARR_MAX_FILESIZE"},
		{"max filesize option", nil, []string{"--max-filesize=1G --exec"}, "YTDLPARR_MAX_FILESIZE"},
		{"allowed hosts star with others", map[string]string{"YTDLPARR_ALLOWED_HOSTS": "*,nas.local"}, nil, "YTDLPARR_ALLOWED_HOSTS"},
		{"max jobs text", map[string]string{"YTDLPARR_MAX_JOBS": "lots"}, nil, "YTDLPARR_MAX_JOBS"},
		{"max jobs zero", map[string]string{"YTDLPARR_MAX_JOBS": "0"}, nil, "YTDLPARR_MAX_JOBS"},
		{"log level unknown", map[string]string{"YTDLPARR_LOG_LEVEL": "verbose"}, nil, "YTDLPARR_LOG_LEVEL"},
		{"log level number", nil, []string{"--log-level=-4"}, "YTDLPARR_LOG_LEVEL"},
		{"log level empty flag", nil, []string{"--log-level="}, "YTDLPARR_LOG_LEVEL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(tt.args, envMap(tt.env))
			require.Error(t, err)
			assert.ErrorContains(t, err, tt.setting)
		})
	}
}

func TestLoadJoinsErrors(t *testing.T) {
	_, err := Load(nil, envMap(map[string]string{
		"YTDLPARR_PORT":           "x",
		"YTDLPARR_MAX_CONCURRENT": "y",
	}))
	require.Error(t, err)
	for _, s := range []string{"YTDLPARR_PORT", "YTDLPARR_MAX_CONCURRENT"} {
		assert.ErrorContains(t, err, s)
	}
}

func TestParseAllowedHosts(t *testing.T) {
	tests := []struct {
		in   string
		want []string
		ok   bool
	}{
		{"*", []string{"*"}, true},
		{" * ", []string{"*"}, true},
		{"nas.local", []string{"nas.local"}, true},
		{"nas.local:8080", []string{"nas.local:8080"}, true},
		{"NAS.Local:8080,media.example", []string{"nas.local:8080", "media.example"}, true},
		{"a.example, ,b.example,", []string{"a.example", "b.example"}, true},
		{"192.168.1.10:8080", []string{"192.168.1.10:8080"}, true},
		{"[::1]:8080", []string{"[::1]:8080"}, true},
		{"[::1]", []string{"[::1]"}, true},
		{"localhost", []string{"localhost"}, true},
		{"nas.local:0", nil, false},
		{"nas.local:70000", nil, false},
		{"nas.local:", nil, false},
		{"::1", nil, false},
		{"[::1", nil, false},
		{"nas.local/path", nil, false},
		{"user@nas.local", nil, false},
		{"https://nas.local", nil, false},
		{"*,nas.local", nil, false},
		{"*.example", nil, false},
	}
	for _, tt := range tests {
		got, err := parseAllowedHosts(tt.in)
		if !tt.ok {
			require.Error(t, err, "%q", tt.in)
			continue
		}
		if assert.NoError(t, err, "%q", tt.in) {
			assert.Equal(t, tt.want, got, "%q", tt.in)
		}
	}
}

func TestLoadRequiresAllowedHosts(t *testing.T) {
	for _, v := range []string{"", "   ", " , ,"} {
		_, err := Load(nil, envMap(map[string]string{"YTDLPARR_ALLOWED_HOSTS": v}))
		require.Error(t, err, "%q", v)
		msg, ok := errors.AsType[UserError](err)
		require.True(t, ok, "%q: %v", v, err)
		assert.Contains(t, string(msg), "YTDLPARR_ALLOWED_HOSTS")
		assert.Contains(t, string(msg), "*")
		assert.Equal(t, string(msg), err.Error(), "the message names the setting itself, without a prefix")
	}
	_, err := Load([]string{"--allowed-hosts="}, anyHost(nil))
	assert.ErrorIs(t, err, errAllowedHostsRequired)
}

func TestLoadLogLevels(t *testing.T) {
	for in, want := range map[string]slog.Level{
		"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn,
		"error": slog.LevelError, "DEBUG": slog.LevelDebug, "Warn": slog.LevelWarn,
	} {
		c, err := Load(nil, anyHost(map[string]string{"YTDLPARR_LOG_LEVEL": in}))
		require.NoError(t, err, "%q", in)
		assert.Equal(t, want, c.LogLevel, "%q", in)
	}
	c, err := Load([]string{"--log-level=error"}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, slog.LevelError, c.LogLevel)
}

func TestLoadLogFormats(t *testing.T) {
	for in, want := range map[string]string{"text": "text", "json": "json", "JSON": "json", "Text": "text"} {
		c, err := Load(nil, anyHost(map[string]string{"YTDLPARR_LOG_FORMAT": in}))
		require.NoError(t, err, "%q", in)
		assert.Equal(t, want, c.LogFormat, "%q", in)
	}
	c, err := Load([]string{"--log-format=json"}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, "json", c.LogFormat)

	_, err = Load(nil, anyHost(map[string]string{"YTDLPARR_LOG_FORMAT": "xml"}))
	require.EqualError(t, err, `YTDLPARR_LOG_FORMAT: "xml" is not text or json`)
}

func TestConfigLogsItsEffectiveSettings(t *testing.T) {
	const sentinel = "SENTINEL-proxy-pw-61b0"
	c, err := Load([]string{"--video-dir=/media/video", "--max-jobs=60"}, anyHost(map[string]string{
		"YTDLPARR_PROXY": "socks5://user:" + sentinel + "@proxy.lan:1080",
	}))
	require.NoError(t, err)
	var b strings.Builder
	slog.New(slog.NewTextHandler(&b, nil)).InfoContext(t.Context(), "starting", slog.Any(logKeyConfig, c))
	out := b.String()

	for _, want := range []string{
		"cfg.port=8080", "cfg.umask=022", "cfg.video_dir=/media/video", "cfg.audio_dir=\"\"", "cfg.max_jobs=60",
		"cfg.job_timeout=6h0m0s", "cfg.stall_timeout=10m0s", "cfg.min_free_space=1073741824",
		"cfg.allowed_hosts=*", "cfg.proxy=<redacted>", "cfg.log_level=INFO", "cfg.log_format=text",
		"cfg.video_template=\"%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s\"",
	} {
		assert.Contains(t, out, want)
	}
	assert.NotContains(t, out, sentinel)
	var names []string
	for _, s := range settings {
		names = append(names, "cfg."+settingKey(s.env)+"=")
	}
	for _, n := range names {
		assert.Contains(t, out, n, "every setting is logged")
	}
}

func TestLoadStagingDirDefaultsUnderTheDataDir(t *testing.T) {
	c, err := Load([]string{"--data-dir=/srv/data/"}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, "/srv/data/staging", c.StagingDir)

	c, err = Load([]string{"--data-dir=/srv/data", "--staging-dir=/media/.staging/"}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, "/media/.staging", c.StagingDir)
}

func TestLoadMaxJobs(t *testing.T) {
	c, err := Load([]string{"--max-queued=5", "--max-concurrent=3"}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, 50, c.MaxJobs, "ten times MAX_QUEUED when unset")

	c, err = Load([]string{"--max-jobs=52"}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, 52, c.MaxJobs, "MAX_QUEUED plus MAX_CONCURRENT is the floor")

	_, err = Load([]string{"--max-jobs=51"}, anyHost(nil))
	require.ErrorContains(t, err, "YTDLPARR_MAX_JOBS: 51 is below YTDLPARR_MAX_QUEUED + YTDLPARR_MAX_CONCURRENT (52)")
}

func TestLoadUmask(t *testing.T) {
	for v, want := range map[string]fs.FileMode{"022": 0o022, "0002": 0o002, "000": 0, "077": 0o077, "0000": 0, "0077": 0o077} {
		t.Run("accepts "+v, func(t *testing.T) {
			c, err := Load(nil, anyHost(map[string]string{"YTDLPARR_UMASK": v}))
			require.NoError(t, err)
			assert.Equal(t, want, c.Umask)
		})
	}
	for _, v := range []string{"122", "1022", "22", "8", " 022", "0o22", "0022x", "022 ", "-022", "0802", "00022", "0122", "0777", "722"} {
		t.Run("refuses "+v, func(t *testing.T) {
			_, err := Load(nil, anyHost(map[string]string{"YTDLPARR_UMASK": v}))
			require.Error(t, err)
			assert.ErrorContains(t, err, "YTDLPARR_UMASK")
		})
	}
}

func TestLoadUmaskFlagAndEmpty(t *testing.T) {
	c, err := Load([]string{"--umask=002"}, anyHost(map[string]string{"YTDLPARR_UMASK": "077"}))
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o002), c.Umask)

	c, err = Load(nil, anyHost(map[string]string{"YTDLPARR_UMASK": ""}))
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o022), c.Umask)

	_, err = Load([]string{"--umask="}, anyHost(nil))
	require.ErrorContains(t, err, "YTDLPARR_UMASK")
}
