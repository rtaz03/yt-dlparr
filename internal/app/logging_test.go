package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/httpapi"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

func TestLogHandlerSwitchesBetweenTextAndJSON(t *testing.T) {
	var buf bytes.Buffer
	var level slog.LevelVar
	var format LogFormat
	log := slog.New(NewLogHandler(&buf, &level, &format)).With(slog.String(logattr.Component, "app"))

	log.InfoContext(t.Context(), "listening", slog.String(logattr.Addr, ":8080"))
	format.SetJSON(true)
	log.InfoContext(t.Context(), "listening", slog.String(logattr.Addr, ":8080"))
	level.Set(slog.LevelWarn)
	log.InfoContext(t.Context(), "hidden")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 2, buf.String())
	assert.Contains(t, lines[0], `level=INFO msg=listening component=app addr=:8080`)
	var rec map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &rec), lines[1])
	assert.Equal(t, "listening", rec["msg"])
	assert.Equal(t, "app", rec["component"])
	assert.Equal(t, ":8080", rec["addr"])
}

func TestRunAppliesTheLogFormat(t *testing.T) {
	var buf bytes.Buffer
	var level slog.LevelVar
	var format LogFormat
	code := Run(t.Context(), Env{
		Args: []string{"--data-dir=" + filepath.Join(t.TempDir(), "missing")},
		Getenv: func(k string) string {
			return map[string]string{"YTDLPARR_ALLOWED_HOSTS": "*", "YTDLPARR_LOG_FORMAT": "json"}[k]
		},
		Stdout:    io.Discard,
		Log:       slog.New(NewLogHandler(&buf, &level, &format)),
		LogLevel:  &level,
		LogFormat: &format,
		LookPath:  func(name string) (string, error) { return "", errors.New(name + " not here") },
	})
	require.Equal(t, 1, code)
	for line := range strings.Lines(strings.TrimSpace(buf.String())) {
		var rec map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &rec), line)
		assert.Equal(t, "startup check failed", rec["msg"])
		assert.Equal(t, "app", rec["component"])
	}
}

func TestReadinessChangesAreLoggedOncePerChange(t *testing.T) {
	c := &testutil.LogCapture{}
	var failing error
	w := watchReady("folders", func(context.Context) error { return failing }, slog.New(c))

	require.NoError(t, w(t.Context()))
	failing = errors.New("not writable: YTDLPARR_AUDIO_DIR")
	require.Error(t, w(t.Context()))
	require.Error(t, w(t.Context()))
	failing = nil
	require.NoError(t, w(t.Context()))
	require.NoError(t, w(t.Context()))

	recs := c.Find("readiness changed")
	require.Len(t, recs, 2, c.String())
	assert.Equal(t, slog.LevelWarn, recs[0].Level)
	assert.Equal(t, map[string]string{logattr.Check: "folders", logattr.Ready: "false", logattr.Err: "not writable: YTDLPARR_AUDIO_DIR"}, recs[0].Attrs)
	assert.Equal(t, slog.LevelInfo, recs[1].Level)
	assert.Equal(t, map[string]string{logattr.Check: "folders", logattr.Ready: "true"}, recs[1].Attrs)
}

func TestReadinessLogEndsOnTheLatestResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &testutil.LogCapture{}
		entered, release := make(chan struct{}), make(chan struct{})
		calls := 0
		w := watchReady("job-store", func(context.Context) error {
			calls++
			if calls == 1 {
				close(entered)
				<-release
				return errors.New("store unwritable")
			}
			return nil
		}, slog.New(c))

		var wg sync.WaitGroup
		wg.Go(func() { _ = w(t.Context()) })
		<-entered
		wg.Go(func() { _ = w(t.Context()) })
		synctest.Wait()
		close(release)
		wg.Wait()

		recs := c.Find("readiness changed")
		require.NotEmpty(t, recs, c.String())
		assert.Equal(t, "true", recs[len(recs)-1].Attrs[logattr.Ready], "a check that finished first never logs last")
	})
}

func TestReadinessWaitingForAnotherCheckHonoursItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered, release := make(chan struct{}), make(chan struct{})
		w := watchReady("job-store", func(context.Context) error {
			close(entered)
			<-release
			return nil
		}, slog.New(&testutil.LogCapture{}))

		var wg sync.WaitGroup
		wg.Go(func() { _ = w(t.Context()) })
		<-entered
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.ErrorIs(t, w(ctx), context.Canceled)
		close(release)
		wg.Wait()
	})
}

func TestFolderCheckLogsOncePerChange(t *testing.T) {
	c := &testutil.LogCapture{}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	broken := false
	check := &folderCheck{
		folders: []folder{{"YTDLPARR_AUDIO_DIR", "/audio"}},
		probe: func(string) error {
			if broken {
				return errors.New("permission denied")
			}
			return nil
		},
		now:   func() time.Time { return now },
		every: 30 * time.Second,
		log:   slog.New(c),
	}
	broken = true
	for range 3 {
		_ = check.check(t.Context())
		now = now.Add(time.Minute)
	}
	broken = false
	for range 2 {
		_ = check.check(t.Context())
		now = now.Add(time.Minute)
	}

	bad := c.Find("folder not writable")
	require.Len(t, bad, 1, c.String())
	assert.Equal(t, "YTDLPARR_AUDIO_DIR", bad[0].Attrs[logattr.Setting])
	good := c.Find("folder writable again")
	require.Len(t, good, 1, c.String())
	assert.Equal(t, slog.LevelInfo, good[0].Level)
}

func TestAFolderChangeLogsOneLine(t *testing.T) {
	c := &testutil.LogCapture{}
	var started, stopping atomic.Bool
	started.Store(true)
	broken := false
	folders := &folderCheck{
		folders: []folder{{"YTDLPARR_AUDIO_DIR", "/audio"}},
		probe: func(string) error {
			if broken {
				return errors.New("permission denied")
			}
			return nil
		},
		now: time.Now,
		log: slog.New(c),
	}
	checks := readyChecks(&started, &stopping, folders, func(context.Context) error { return nil }, slog.New(c))
	run := func() {
		for _, ch := range checks {
			_ = ch.Check(t.Context())
		}
	}

	run()
	broken = true
	run()
	broken = false
	run()

	assert.Len(t, c.Find("folder not writable"), 1, c.String())
	assert.Len(t, c.Find("folder writable again"), 1, c.String())
	assert.Empty(t, c.FindWith("readiness changed", logattr.Check, "folders"), "the folder lines already say it")
	assert.Equal(t, []string{"startup", "shutdown", "folders", "job-store"}, checkNames(checks))
}

func checkNames(checks httpapi.ReadyChecks) []string {
	var names []string
	for _, c := range checks {
		names = append(names, c.Name)
	}
	return names
}
