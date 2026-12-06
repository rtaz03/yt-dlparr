package config

import (
	"flag"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	c, err := Load(nil, envMap(nil))
	require.NoError(t, err)
	want := Config{
		Port:              8080,
		DataDir:           "/data",
		VideoTemplate:     "%(title)s [%(id)s].%(ext)s",
		AudioTemplate:     "%(title)s [%(id)s].%(ext)s",
		RestrictFilenames: false,
		MaxConcurrent:     2,
	}
	assert.Equal(t, want, c)
}

func TestLoadEnv(t *testing.T) {
	env := map[string]string{
		"YTDLPARR_PORT":               "9000",
		"YTDLPARR_DATA_DIR":           "/srv/data",
		"YTDLPARR_VIDEO_DIR":          "/media/video",
		"YTDLPARR_AUDIO_DIR":          "/media/audio",
		"YTDLPARR_VIDEO_TEMPLATE":     "%(uploader)s/%(title)s.%(ext)s",
		"YTDLPARR_AUDIO_TEMPLATE":     "%(title)s.%(ext)s",
		"YTDLPARR_RESTRICT_FILENAMES": "true",
		"YTDLPARR_MAX_CONCURRENT":     "4",
		"YTDLPARR_ALLOWED_HOSTS":      "nas.local:8080, Media.Example ",
	}
	c, err := Load(nil, envMap(env))
	require.NoError(t, err)
	want := Config{
		Port:              9000,
		DataDir:           "/srv/data",
		VideoDir:          "/media/video",
		AudioDir:          "/media/audio",
		VideoTemplate:     "%(uploader)s/%(title)s.%(ext)s",
		AudioTemplate:     "%(title)s.%(ext)s",
		RestrictFilenames: true,
		MaxConcurrent:     4,
		AllowedHosts:      []string{"nas.local:8080", "media.example"},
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
	c, err := Load(args, envMap(env))
	require.NoError(t, err)
	assert.Equal(t, 9100, c.Port)
	assert.Equal(t, "/flag/video", c.VideoDir)
	assert.Empty(t, c.AudioDir)
	assert.False(t, c.RestrictFilenames)
	assert.Equal(t, 3, c.MaxConcurrent)
	assert.Equal(t, "/data", c.DataDir)
}

func TestLoadBoolFlagWithoutValue(t *testing.T) {
	c, err := Load([]string{"--restrict-filenames"}, envMap(nil))
	require.NoError(t, err)
	assert.True(t, c.RestrictFilenames)
}

func TestLoadFlagNames(t *testing.T) {
	for _, name := range []string{
		"port", "data-dir", "video-dir", "audio-dir", "video-template",
		"audio-template", "restrict-filenames", "max-concurrent", "allowed-hosts",
	} {
		_, err := Load([]string{"--" + name + "=x"}, envMap(nil))
		if err != nil {
			assert.NotContains(t, err.Error(), "not defined", "flag --%s", name)
		}
	}
}

func TestLoadPhase2SettingsNotFlags(t *testing.T) {
	for _, name := range []string{"max-queued", "job-timeout", "staging-ttl", "min-free-space", "max-filesize"} {
		_, err := Load([]string{"--" + name + "=1"}, envMap(nil))
		assert.Error(t, err, "--%s", name)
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
		{"", nil, true},
		{"   ", nil, true},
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
