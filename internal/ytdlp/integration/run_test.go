package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

const (
	maxLineBytes = 64 << 10
	killGrace    = time.Second

	fixtureUploadDate = "2021-08-31"
)

var fakeDir string

type runFunc func() int

func (f runFunc) Run() int { return f() }

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(runFunc(func() int { return ytdlptest.Main(context.Background(), m, &fakeDir) }))
}

func fakeBin() string { return filepath.Join(fakeDir, "yt-dlp") }

type recorded struct {
	progress, postprocess []ytdlp.Event
	files                 []string
	meta                  []ytdlp.MetaEvent
	retries               []ytdlp.RetryEvent
	outputs               int
}

func runFake(ctx context.Context, t *testing.T, scenario string, extra ...string) (ytdlp.Result, *recorded, string) {
	t.Helper()
	staging := t.TempDir()
	r := ytdlp.Runner{Binary: fakeBin(), KillGrace: killGrace}
	argv := append([]string{
		"--paths=" + staging,
		"--output=%(title)s [%(id)s].%(ext)s",
	}, extra...)
	argv = append(argv, "--", "https://fixtures.invalid/"+scenario)
	rec := &recorded{}
	res := r.Run(ctx, argv, func(e ytdlp.Event) {
		switch e := e.(type) {
		case ytdlp.ProgressEvent:
			rec.progress = append(rec.progress, e)
		case ytdlp.PostprocessEvent:
			rec.postprocess = append(rec.postprocess, e)
		case ytdlp.FileEvent:
			rec.files = append(rec.files, e.Path)
		case ytdlp.MetaEvent:
			rec.meta = append(rec.meta, e)
		case ytdlp.RetryEvent:
			rec.retries = append(rec.retries, e)
		case ytdlp.OutputEvent:
			rec.outputs++
		default:
			assert.Failf(t, "unexpected event", "%#v", e)
		}
	})
	return res, rec, staging
}

func TestRunAudio(t *testing.T) {
	res, rec, staging := runFake(t.Context(), t, "audio")
	require.NoError(t, res.Err)
	require.Equal(t, 101, res.ExitCode)
	require.True(t, res.Succeeded(), "%+v", res)
	want := filepath.Join(staging, "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3")
	require.Equal(t, []string{want}, res.Files)
	require.Equal(t, []string{want}, rec.files)
	require.FileExists(t, want)
	require.NotEmpty(t, rec.progress)
	require.NotEmpty(t, rec.postprocess)
	require.Equal(t, ytdlp.PostprocessEvent{Status: "started", Postprocessor: "MetadataParser"}, rec.postprocess[0], "--parse-metadata runs before the download")
	require.Contains(t, rec.postprocess, ytdlp.PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"})
	require.Equal(t, []ytdlp.MetaEvent{{
		Meta:    ytdlp.Meta{Title: "Short Test Video 7 At 15 Seconds", Uploader: "Test Uploader", DurationSeconds: new(15), Site: "YouTube"},
		Details: ytdlp.Details{ID: "almHxrDJeuE", ExtractorKey: "Youtube", UploadDate: fixtureUploadDate, Description: "Test description."},
	}}, rec.meta)
	require.False(t, res.LiveSkipped)
	require.Empty(t, res.ErrorText)
}

func TestRunVideo(t *testing.T) {
	res, rec, staging := runFake(t.Context(), t, "video")
	require.NoError(t, res.Err)
	require.True(t, res.Succeeded(), "%+v", res)
	want := filepath.Join(staging, "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp4")
	require.Equal(t, []string{want}, res.Files)
	require.FileExists(t, want)
	require.NotEmpty(t, rec.progress)
	require.NotEmpty(t, rec.postprocess)
	require.Empty(t, res.ErrorText)
}

func TestRunNoFile(t *testing.T) {
	res, rec, staging := runFake(t.Context(), t, "no-file")
	require.ErrorIs(t, res.Err, ytdlp.ErrNoFile)
	require.Equal(t, 101, res.ExitCode)
	require.False(t, res.Succeeded())
	require.Empty(t, res.Files)
	require.Empty(t, rec.files)
	entries, err := os.ReadDir(staging)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestRunLiveStreamSkippedByTheMatchFilter(t *testing.T) {
	res, rec, _ := runFake(t.Context(), t, "live-skipped")
	require.ErrorIs(t, res.Err, ytdlp.ErrNoFile)
	require.Equal(t, 0, res.ExitCode)
	assert.True(t, res.LiveSkipped, "yt-dlp printed the match filter's skip line")
	assert.Empty(t, rec.meta)
	assert.Empty(t, res.ErrorText)
}

func TestRunSlowCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	start := time.Now()
	res, rec, _ := runFakeCancelAfter(ctx, t, cancel, "slow", 3)
	require.ErrorIs(t, res.Err, context.Canceled)
	require.False(t, res.Succeeded())
	require.GreaterOrEqual(t, len(rec.progress), 3)
	require.Empty(t, res.Files)
	require.Less(t, time.Since(start), 3*time.Second, "slow honours SIGTERM")
}

func runFakeCancelAfter(ctx context.Context, t *testing.T, cancel func(), scenario string, n int) (ytdlp.Result, *recorded, string) {
	t.Helper()
	staging := t.TempDir()
	rec := &recorded{}
	res := ytdlp.Runner{Binary: fakeBin(), KillGrace: time.Second}.Run(ctx,
		[]string{"--paths=" + staging, "--", "https://fixtures.invalid/" + scenario},
		func(e ytdlp.Event) {
			if p, ok := e.(ytdlp.ProgressEvent); ok {
				rec.progress = append(rec.progress, p)
				if len(rec.progress) == n {
					cancel()
				}
			}
		})
	return res, rec, staging
}

func TestRunCookiesCheck(t *testing.T) {
	const sentinel = "SENTINEL-cookie-value-7f3a"
	jar := filepath.Join(t.TempDir(), "JOB.txt")
	text := "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tname\t" + sentinel + "\n"
	require.NoError(t, os.WriteFile(jar, []byte(text), 0o600))

	t.Run("without --cookies", func(t *testing.T) {
		res, _, _ := runFake(t.Context(), t, "cookies-check")
		require.False(t, res.Succeeded())
		require.Equal(t, 1, res.ExitCode)
		require.Contains(t, res.ErrorText, "ERROR:")
	})
	t.Run("missing file", func(t *testing.T) {
		res, _, _ := runFake(t.Context(), t, "cookies-check", "--cookies="+filepath.Join(t.TempDir(), "gone.txt"))
		require.False(t, res.Succeeded())
		require.Equal(t, 1, res.ExitCode)
	})
	t.Run("video", func(t *testing.T) {
		res, rec, _ := runFake(t.Context(), t, "cookies-check", "--cookies="+jar)
		require.True(t, res.Succeeded(), "%+v", res)
		require.Len(t, rec.files, 1)
		assert.Equal(t, ".mp4", filepath.Ext(rec.files[0]))
		assert.NotContains(t, res.ErrorText, sentinel)
		assert.NotContains(t, fmt.Sprint(rec), sentinel)
	})
	t.Run("audio", func(t *testing.T) {
		res, rec, _ := runFake(t.Context(), t, "cookies-check", "-x", "--cookies="+jar)
		require.True(t, res.Succeeded(), "%+v", res)
		require.Len(t, rec.files, 1)
		assert.Equal(t, ".mp3", filepath.Ext(rec.files[0]))
	})

	b, err := os.ReadFile(jar) //nolint:gosec // test temp folder.
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(b), text), "the jar keeps its cookies")
	assert.Greater(t, len(b), len(text), "the fake writes the jar back, like yt-dlp")
}

func TestRunDropsCookieWarnings(t *testing.T) {
	const sentinel = "SENTINEL-cookie-value-9b2c"
	jar := filepath.Join(t.TempDir(), "JOB.txt")
	text := "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tname\t" + sentinel + "\n"
	require.NoError(t, os.WriteFile(jar, []byte(text), 0o600))

	res, _, _ := runFake(t.Context(), t, "cookies-warning", "--cookies="+jar)
	require.False(t, res.Succeeded())
	require.Equal(t, 1, res.ExitCode)
	assert.NotContains(t, res.ErrorText, sentinel)
	assert.NotContains(t, res.ErrorText, "skipping cookie file entry")
	assert.Equal(t, "fake: giving up after the cookie warnings", res.ErrorText)
}

func runLogged(t *testing.T, scenario string, level slog.Level, extra ...string) string {
	t.Helper()
	var logs bytes.Buffer
	r := ytdlp.Runner{Binary: fakeBin(), KillGrace: killGrace, Log: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: level}))}
	argv := append([]string{"--paths=" + t.TempDir(), "--output=%(title)s [%(id)s].%(ext)s"}, extra...)
	argv = append(argv, "--", "https://fixtures.invalid/"+scenario)
	r.Run(t.Context(), argv, nil)
	return logs.String()
}

func TestRunLogsOutputAtDebug(t *testing.T) {
	logs := runLogged(t, "failure", slog.LevelDebug)
	assert.Contains(t, logs, "level=DEBUG")
	assert.Contains(t, logs, `line="ERROR: [youtube] yTdLpArR000: This video is unavailable"`)
	assert.NotContains(t, logs, "YTDLPARR_P ", "tagged lines are parsed, not logged")

	logs = runLogged(t, "failure", slog.LevelInfo)
	assert.Empty(t, logs)
}

func TestRunNeverLogsCookieWarnings(t *testing.T) {
	const sentinel = "SENTINEL-cookie-value-4f1a"
	jar := filepath.Join(t.TempDir(), "JOB.txt")
	text := "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tname\t" + sentinel + "\n"
	require.NoError(t, os.WriteFile(jar, []byte(text), 0o600))

	logs := runLogged(t, "cookies-warning", slog.LevelDebug, "--cookies="+jar)
	assert.Contains(t, logs, "fake: giving up after the cookie warnings")
	assert.NotContains(t, logs, sentinel)
	assert.NotContains(t, logs, "skipping cookie file entry")
}

func TestRunFailure(t *testing.T) {
	res, rec, _ := runFake(t.Context(), t, "failure")
	require.False(t, res.Succeeded())
	require.Equal(t, 1, res.ExitCode)
	require.NoError(t, res.Err)
	require.Equal(t, "ERROR: [youtube] yTdLpArR000: This video is unavailable", res.ErrorText)
	require.Empty(t, rec.files)
}

func TestRunReportsUntaggedLinesWithoutText(t *testing.T) {
	_, rec, _ := runFake(t.Context(), t, "untagged-failure")
	assert.Equal(t, 7, rec.outputs)

	_, rec, _ = runFake(t.Context(), t, "retry")
	assert.Equal(t, 9, rec.outputs, "chatter and retry lines are output too, for the stall timer")
}

func TestRunReportsRetries(t *testing.T) {
	res, rec, _ := runFake(t.Context(), t, "retry")
	require.True(t, res.Succeeded(), "%+v", res)
	assert.Equal(t, []ytdlp.RetryEvent{{Attempt: 1, Max: 3}, {Attempt: 2, Max: 3}}, rec.retries)
	assert.Empty(t, res.ErrorText, "retry and sleep lines are chatter, not error text")
}

func TestRunKeepsChatterOutOfTheErrorText(t *testing.T) {
	res, _, _ := runFake(t.Context(), t, "chatter-failure")
	require.False(t, res.Succeeded())
	require.Equal(t, 1, res.ExitCode)
	assert.Equal(t, "untagged 1\nuntagged 2", res.ErrorText)
}

func TestRunLogsChatterAtDebugWithTheJob(t *testing.T) {
	var logs bytes.Buffer
	r := ytdlp.Runner{Binary: fakeBin(), KillGrace: killGrace, Log: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	argv := []string{"--paths=" + t.TempDir(), "--output=%(title)s [%(id)s].%(ext)s", "--", "https://fixtures.invalid/retry"}
	r.Run(ytdlp.WithJobID(t.Context(), "JOB-7"), argv, nil)
	out := logs.String()
	assert.Contains(t, out, `line="Sleeping 1.00 seconds ..."`)
	assert.Contains(t, out, `line="Aborting remaining downloads"`)
	for line := range strings.Lines(out) {
		if strings.Contains(line, "Sleeping 1.00") {
			assert.Contains(t, line, "level=DEBUG")
			assert.Contains(t, line, "job_id=JOB-7")
		}
	}
}

func TestRunRedactsTheProxy(t *testing.T) {
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	const sentinel = "SENTINEL-proxy-pw-3d9a"
	proxy := "http://user:" + sentinel + "%40x@proxy.lan:3128"
	script := `echo "connecting through $http_proxy"; echo "password ${HTTPS_PROXY#*:*:}" | sed 's/%40/@/'; ` +
		`[ "$all_proxy" = "$ALL_PROXY" ] && [ "$https_proxy" = "$http_proxy" ] && echo "ERROR: Unable to connect to proxy $https_proxy" >&2; exit 1`
	var logs bytes.Buffer
	r := ytdlp.Runner{
		Binary: sh, Env: []string{"PATH=/usr/bin:/bin"}, Proxy: proxy, KillGrace: killGrace,
		Log: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	argv := []string{"-c", script, "--", "https://example.com/v"}
	res := r.Run(t.Context(), argv, nil)

	assert.Equal(t, "ERROR: Unable to connect to proxy <redacted>", res.ErrorText)
	assert.Contains(t, logs.String(), "connecting through <redacted>")
	assert.NotContains(t, logs.String(), sentinel)
	assert.NotContains(t, strings.Join(argv, " "), sentinel, "the proxy never reaches the argv")
}

func TestRunRedactsTheURLQueryAndCookiesPathInLogs(t *testing.T) {
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	const planted = "SENTINEL-url-query-7c1e"
	jar := filepath.Join(t.TempDir(), "SENTINEL-cookies-dir", "JOB.txt")
	script := `echo "[generic] Extracting URL: $2"; echo "reading ${0#--cookies=}"; exit 1`
	var logs bytes.Buffer
	r := ytdlp.Runner{
		Binary: sh, Env: []string{"PATH=/usr/bin:/bin"}, KillGrace: killGrace,
		Log: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	r.Run(t.Context(), []string{"-c", script, "--cookies=" + jar, "--", "https://example.com/v?token=" + planted}, nil)

	out := logs.String()
	assert.Contains(t, out, "[generic] Extracting URL: https://example.com/v?<redacted>")
	assert.Contains(t, out, `command="yt-dlp -c `)
	assert.Contains(t, out, `'--cookies=<cookies>' -- 'https://example.com/v?<redacted>'`)
	assert.Contains(t, out, "reading <cookies>")
	assert.NotContains(t, out, planted)
	assert.NotContains(t, out, "SENTINEL-cookies-dir")
}

func TestRunLogsTheArgvAtDebug(t *testing.T) {
	logs := runLogged(t, "failure", slog.LevelDebug)
	assert.Contains(t, logs, `msg="yt-dlp argv"`)
	assert.Contains(t, logs, `command="yt-dlp --paths=`)
	assert.Contains(t, logs, ` -- https://fixtures.invalid/failure"`)
	assert.NotContains(t, logs, "argv=")

	logs = runLogged(t, "failure", slog.LevelInfo)
	assert.NotContains(t, logs, "yt-dlp argv")
}

func TestRunErrorTextLastUntaggedLines(t *testing.T) {
	res, _, _ := runFake(t.Context(), t, "untagged-failure")
	require.False(t, res.Succeeded())
	require.Equal(t, 2, res.ExitCode)
	require.Equal(t, "untagged 3\nuntagged 4\nuntagged 5\nuntagged 6\nuntagged 7", res.ErrorText)
}

func TestRunSecondFileFails(t *testing.T) {
	res, rec, _ := runFake(t.Context(), t, "second-file")
	require.False(t, res.Succeeded())
	require.ErrorIs(t, res.Err, ytdlp.ErrMultipleFiles)
	require.Len(t, res.Files, 2)
	require.Len(t, rec.files, 2)
}

func TestRunProgressOnStderr(t *testing.T) {
	res, rec, _ := runFake(t.Context(), t, "progress-stderr")
	require.True(t, res.Succeeded(), "%+v", res)
	require.Equal(t, 0, res.ExitCode)
	require.Len(t, rec.progress, 3)
}

func TestRunHangCancel(t *testing.T) {
	const grace = 300 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	staging := t.TempDir()
	start := time.Now()
	res := ytdlp.Runner{Binary: fakeBin(), KillGrace: grace}.Run(ctx,
		[]string{"--paths=" + staging, "--", "https://fixtures.invalid/hang"},
		func(e ytdlp.Event) {
			if _, ok := e.(ytdlp.ProgressEvent); ok {
				cancel()
			}
		})
	elapsed := time.Since(start)
	require.ErrorIs(t, res.Err, context.Canceled)
	require.False(t, res.Succeeded())
	require.GreaterOrEqual(t, elapsed, grace, "SIGTERM was not ignored")

	term, err := os.ReadFile(filepath.Join(staging, "fake-hang.sigterm")) //nolint:gosec // test temp folder.
	require.NoError(t, err, "the child records SIGTERM; a SIGKILL first would leave no record")
	assert.Equal(t, "SIGTERM\n", string(term))

	requireGone(t, staging, "fake-hang.pids")
}

func requireGone(t *testing.T, staging, pidsFile string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(staging, pidsFile)) //nolint:gosec // test temp folder.
	require.NoError(t, err)
	var pid, child int
	_, err = fmt.Sscan(string(b), &pid, &child)
	require.NoError(t, err)
	gone := func() bool {
		return errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH) && errors.Is(syscall.Kill(child, 0), syscall.ESRCH)
	}
	if !assert.Eventually(t, gone, 5*time.Second, 10*time.Millisecond, "the orphaned child is reaped by init, which can take a moment") {
		msg := fmt.Sprintf("kill(-%d, 0) = %v, kill(%d, 0) = %v", pid, syscall.Kill(-pid, 0), child, syscall.Kill(child, 0))
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		require.Fail(t, "processes survive", msg)
	}
}

func TestRunKillsStragglersAfterExit(t *testing.T) {
	const grace = 2 * time.Second
	staging := t.TempDir()
	start := time.Now()
	res := ytdlp.Runner{Binary: fakeBin(), KillGrace: grace}.Run(t.Context(),
		[]string{"--paths=" + staging, "--", "https://fixtures.invalid/orphan"}, nil)
	elapsed := time.Since(start)

	require.ErrorIs(t, res.Err, ytdlp.ErrNoFile)
	require.Equal(t, 0, res.ExitCode)
	require.Less(t, elapsed, grace, "the group is killed on exit, so the child releases stdout at once")
	requireGone(t, staging, "fake-orphan.pids")
}

func TestRunCancelledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res, _, _ := runFake(ctx, t, "audio")
	require.ErrorIs(t, res.Err, context.Canceled)
	require.False(t, res.Succeeded())
}

func TestRunMissingBinary(t *testing.T) {
	res := ytdlp.Runner{Binary: filepath.Join(t.TempDir(), "nope"), KillGrace: killGrace}.Run(t.Context(), nil, nil)
	require.Error(t, res.Err)
	require.Equal(t, -1, res.ExitCode)
	require.False(t, res.Succeeded())
}

func TestRunEnvironment(t *testing.T) {
	envBin := "/usr/bin/env"
	if _, err := os.Stat(envBin); err != nil {
		t.Skip("no /usr/bin/env")
	}
	res := ytdlp.Runner{Binary: envBin, KillGrace: killGrace, Env: []string{"ONLY=1"}}.Run(t.Context(), nil, nil)
	require.Equal(t, "ONLY=1", res.ErrorText)
	t.Setenv("YTDLPARR_LEAK_CHECK", "leak")
	res = ytdlp.Runner{Binary: envBin, KillGrace: killGrace}.Run(t.Context(), nil, nil)
	require.Empty(t, res.ErrorText, "nil Env leaked the parent environment")
}

func TestRunLongLine(t *testing.T) {
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	script := `i=0; while [ $i -lt 20000 ]; do printf 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx'; i=$((i+1)); done; echo; echo 'YTDLPARR_F "/s/a.mp3"'`
	var files []string
	res := ytdlp.Runner{Binary: sh, KillGrace: killGrace}.Run(t.Context(), []string{"-c", script}, func(e ytdlp.Event) {
		if f, ok := e.(ytdlp.FileEvent); ok {
			files = append(files, f.Path)
		}
	})
	require.True(t, res.Succeeded(), "%+v", res)
	require.Equal(t, []string{"/s/a.mp3"}, files)
	require.LessOrEqual(t, len(res.ErrorText), maxLineBytes)
}

func TestRunLongMetaLine(t *testing.T) {
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	script := `printf 'YTDLPARR_M {"title": "T", "description": "'; i=0; while [ $i -lt 2000 ]; do printf '\\u00e9\\u00e9\\u00e9\\u00e9\\u00e9\\u00e9\\u00e9\\u00e9\\u00e9\\u00e9'; i=$((i+1)); done; echo '"}'; echo 'YTDLPARR_F "/s/a.mp4"'`
	var meta []ytdlp.MetaEvent
	res := ytdlp.Runner{Binary: sh, KillGrace: killGrace}.Run(t.Context(), []string{"-c", script}, func(e ytdlp.Event) {
		if m, ok := e.(ytdlp.MetaEvent); ok {
			meta = append(meta, m)
		}
	})
	require.True(t, res.Succeeded(), "%+v", res)
	require.Len(t, meta, 1, "a 120 KB metadata line still parses")
	assert.Equal(t, "T", meta[0].Meta.Title)
	assert.Equal(t, strings.Repeat("é", 20000), meta[0].Details.Description)
}

func TestRunRingBuffer(t *testing.T) {
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	script := `echo 'ERROR: old'; i=0; while [ $i -lt 200 ]; do echo "line $i"; i=$((i+1)); done; echo 'ERROR: new'; exit 1`
	res := ytdlp.Runner{Binary: sh, KillGrace: killGrace}.Run(t.Context(), []string{"-c", script}, nil)
	require.Equal(t, "ERROR: new", res.ErrorText)
}

func TestRunDropsATaggedLineThatDoesNotParse(t *testing.T) {
	const sentinel = "SENTINEL-huge-description-5e1d"
	res, rec, _ := runFake(t.Context(), t, "huge-meta")
	require.False(t, res.Succeeded())
	require.Equal(t, 1, res.ExitCode)
	assert.Empty(t, res.ErrorText)
	assert.Empty(t, rec.meta)
	assert.Empty(t, rec.files)

	logs := runLogged(t, "huge-meta", slog.LevelDebug)
	assert.Contains(t, logs, "yt-dlp argv", "debug lines were captured")
	assert.NotContains(t, logs, "yt-dlp output")
	assert.NotContains(t, logs, sentinel)
	assert.NotContains(t, logs, "YTDLPARR_M")
}
