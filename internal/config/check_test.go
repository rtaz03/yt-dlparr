package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func okLookPath(name string) (string, error) { return "/opt/bin/" + name, nil }

func okVersion(_ context.Context, bin string, args ...string) (string, error) {
	switch filepath.Base(bin) {
	case "yt-dlp":
		return "2026.12.06\n", nil
	case "ffmpeg":
		return "ffmpeg version 9.1 Copyright\nbuilt with clang\n", nil
	case "deno":
		return "deno 2.9.8 (stable)\nv8 14\ntypescript 5\n", nil
	}
	return "", errors.New("unexpected binary " + bin + " " + strings.Join(args, " "))
}

func checkConfig(t *testing.T) Config {
	t.Helper()
	return Config{
		Port:          8080,
		DataDir:       t.TempDir(),
		VideoDir:      t.TempDir(),
		AudioDir:      t.TempDir(),
		VideoTemplate: "%(title)s.%(ext)s",
		AudioTemplate: "%(title)s.%(ext)s",
		MaxConcurrent: 2,
	}
}

func TestCheckOK(t *testing.T) {
	c := checkConfig(t)
	var calls []string
	version := func(ctx context.Context, bin string, args ...string) (string, error) {
		_, ok := ctx.Deadline()
		assert.True(t, ok, "version(%s) called without a deadline", bin)
		calls = append(calls, filepath.Base(bin)+" "+strings.Join(args, " "))
		return okVersion(ctx, bin, args...)
	}
	tools, err := Check(t.Context(), c, okLookPath, version)
	require.NoError(t, err)
	want := Tools{
		YtDlp: "/opt/bin/yt-dlp", Ffmpeg: "/opt/bin/ffmpeg", Deno: "/opt/bin/deno",
		YtDlpVersion: "2026.12.06", FfmpegVersion: "9.1", DenoVersion: "2.9.8",
	}
	require.Equal(t, want, tools)
	wantCalls := []string{"yt-dlp --version", "ffmpeg -version", "deno --version"}
	require.Equal(t, wantCalls, calls)
	for _, d := range []string{c.DataDir, c.VideoDir, c.AudioDir} {
		entries, err := os.ReadDir(d)
		require.NoError(t, err)
		assert.Empty(t, entries, "%s", d)
	}
}

func TestVersionTokenIsTheFirstWordStartingWithADigit(t *testing.T) {
	for line, want := range map[string]string{
		"2026.12.06": "2026.12.06",
		"ffmpeg version 7.1.1-1+b1 Copyright (c)": "7.1.1-1+b1",
		"deno 2.9.8 (stable, release, aarch64)":   "2.9.8",
		"ffmpeg version N-118000-g1234 Copyright": "ffmpeg version N-118000-g1234 Copyright",
	} {
		assert.Equal(t, want, versionToken(line), line)
	}
}

func TestCheckFolderProbesWritability(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, CheckFolder(dir))

	missing := filepath.Join(dir, "missing")
	err := CheckFolder(missing)
	require.Error(t, err)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestCheckSaveFoldersOptional(t *testing.T) {
	c := checkConfig(t)
	c.VideoDir, c.AudioDir = "", ""
	_, err := Check(t.Context(), c, okLookPath, okVersion)
	require.NoError(t, err)
}

func TestCheckFolders(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(t *testing.T, c *Config)
		setting string
	}{
		{"data dir missing", func(t *testing.T, c *Config) {
			t.Helper()
			c.DataDir = filepath.Join(t.TempDir(), "absent")
		}, "YTDLPARR_DATA_DIR"},
		{"video dir missing", func(t *testing.T, c *Config) {
			t.Helper()
			c.VideoDir = filepath.Join(t.TempDir(), "absent")
		}, "YTDLPARR_VIDEO_DIR"},
		{"audio dir is a file", func(t *testing.T, c *Config) {
			t.Helper()
			p := filepath.Join(t.TempDir(), "file")
			require.NoError(t, os.WriteFile(p, nil, 0o600))
			c.AudioDir = p
		}, "YTDLPARR_AUDIO_DIR"},
		{"audio dir unwritable", func(t *testing.T, c *Config) {
			t.Helper()
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("permissions not enforced")
			}
			d := t.TempDir()
			require.NoError(t, os.Chmod(d, 0o500))       //nolint:gosec // test folder
			t.Cleanup(func() { _ = os.Chmod(d, 0o700) }) //nolint:gosec // test folder
			c.AudioDir = d
		}, "YTDLPARR_AUDIO_DIR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := checkConfig(t)
			tt.mutate(t, &c)
			_, err := Check(t.Context(), c, okLookPath, okVersion)
			require.Error(t, err)
			assert.ErrorContains(t, err, tt.setting)
		})
	}
}

func TestCheckMissingBinary(t *testing.T) {
	for _, missing := range []string{"yt-dlp", "ffmpeg", "deno"} {
		t.Run(missing, func(t *testing.T) {
			lookPath := func(name string) (string, error) {
				if name == missing {
					return "", errors.New("executable file not found in $PATH")
				}
				return okLookPath(name)
			}
			_, err := Check(t.Context(), checkConfig(t), lookPath, okVersion)
			require.Error(t, err)
			require.ErrorContains(t, err, missing)
			assert.ErrorContains(t, err, "PATH")
		})
	}
}

func TestCheckVersionFailure(t *testing.T) {
	for _, bad := range []string{"yt-dlp", "ffmpeg", "deno"} {
		t.Run(bad, func(t *testing.T) {
			version := func(ctx context.Context, bin string, args ...string) (string, error) {
				if filepath.Base(bin) == bad {
					return "", errors.New("exit status 1")
				}
				return okVersion(ctx, bin, args...)
			}
			_, err := Check(t.Context(), checkConfig(t), okLookPath, version)
			assert.ErrorContains(t, err, bad)
		})
	}
}

func TestCheckEmptyVersion(t *testing.T) {
	version := func(ctx context.Context, bin string, args ...string) (string, error) {
		if filepath.Base(bin) == "yt-dlp" {
			return " \n", nil
		}
		return okVersion(ctx, bin, args...)
	}
	_, err := Check(t.Context(), checkConfig(t), okLookPath, version)
	assert.ErrorContains(t, err, "yt-dlp")
}

func TestCheckRelativeLookPathMadeAbsolute(t *testing.T) {
	lookPath := func(name string) (string, error) { return filepath.Join("bin", name), nil }
	tools, err := Check(t.Context(), checkConfig(t), lookPath, okVersion)
	require.NoError(t, err)
	for _, p := range []string{tools.YtDlp, tools.Ffmpeg, tools.Deno} {
		assert.True(t, filepath.IsAbs(p), "%q", p)
	}
}

func TestCheckVersionTimeout(t *testing.T) {
	old := versionTimeout
	versionTimeout = 20 * time.Millisecond
	t.Cleanup(func() { versionTimeout = old })
	version := func(ctx context.Context, bin string, _ ...string) (string, error) {
		if filepath.Base(bin) == "deno" {
			<-ctx.Done()
			return "", ctx.Err()
		}
		return okVersion(ctx, bin)
	}
	_, err := Check(t.Context(), checkConfig(t), okLookPath, version)
	assert.ErrorContains(t, err, "deno")
}

func TestRunVersion(t *testing.T) {
	t.Setenv("YTDLPARR_CONFIG_HELPER", "1")
	out, err := RunVersion(t.Context(), os.Args[0], "-test.run=^TestHelperProcess$", "--", "--version")
	require.NoError(t, err)
	require.Equal(t, "helper 1.0", strings.TrimSpace(out))
	t.Setenv("YTDLPARR_CONFIG_HELPER", "fail")
	_, err = RunVersion(t.Context(), os.Args[0], "-test.run=^TestHelperProcess$")
	assert.Error(t, err)
}

func TestHelperProcess(_ *testing.T) {
	switch os.Getenv("YTDLPARR_CONFIG_HELPER") {
	case "1":
		_, _ = os.Stdout.WriteString("helper 1.0\n")
		os.Exit(0)
	case "fail":
		os.Exit(3)
	}
}

func TestCheckSaveFoldersMustNotOverlapTheDataFolder(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(t *testing.T, c *Config)
		setting string
	}{
		{"video dir is the data dir", func(_ *testing.T, c *Config) {
			c.VideoDir = c.DataDir
		}, "YTDLPARR_VIDEO_DIR"},
		{"audio dir is inside the data dir", func(t *testing.T, c *Config) {
			t.Helper()
			c.AudioDir = filepath.Join(c.DataDir, "audio")
			require.NoError(t, os.Mkdir(c.AudioDir, 0o750))
		}, "YTDLPARR_AUDIO_DIR"},
		{"video dir contains the data dir", func(t *testing.T, c *Config) {
			t.Helper()
			c.DataDir = filepath.Join(c.VideoDir, "data")
			require.NoError(t, os.Mkdir(c.DataDir, 0o750))
		}, "YTDLPARR_VIDEO_DIR"},
		{"audio dir symlinks into the data dir", func(t *testing.T, c *Config) {
			t.Helper()
			require.NoError(t, os.Mkdir(filepath.Join(c.DataDir, "cookies"), 0o700))
			c.AudioDir = filepath.Join(t.TempDir(), "link")
			require.NoError(t, os.Symlink(filepath.Join(c.DataDir, "cookies"), c.AudioDir))
		}, "YTDLPARR_AUDIO_DIR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := checkConfig(t)
			tt.mutate(t, &c)
			_, err := Check(t.Context(), c, okLookPath, okVersion)
			require.ErrorIs(t, err, errOverlapsData)
			assert.ErrorContains(t, err, tt.setting)
		})
	}
}

func TestCheckSiblingFoldersDoNotOverlap(t *testing.T) {
	base := t.TempDir()
	c := checkConfig(t)
	c.DataDir = filepath.Join(base, "data")
	c.VideoDir = filepath.Join(base, "data-video")
	for _, d := range []string{c.DataDir, c.VideoDir} {
		require.NoError(t, os.Mkdir(d, 0o750))
	}
	_, err := Check(t.Context(), c, okLookPath, okVersion)
	require.NoError(t, err)
}
