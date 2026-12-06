package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

var fakeBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ytdlp-fake-")
	if err != nil {
		panic(err)
	}
	if err := ytdlptest.Build(context.Background(), dir); err != nil {
		_ = os.RemoveAll(dir)
		panic(err)
	}
	fakeBin = filepath.Join(dir, "yt-dlp")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type recorded struct {
	progress, postprocess []Event
	files                 []string
}

func runFake(ctx context.Context, t *testing.T, scenario string) (Result, *recorded, string) {
	t.Helper()
	staging := t.TempDir()
	r := Runner{Binary: fakeBin}
	argv := []string{
		"--paths=" + staging,
		"--output=%(title)s [%(id)s].%(ext)s",
		"--", "https://fixtures.invalid/" + scenario,
	}
	rec := &recorded{}
	res := r.Run(ctx, argv, func(e Event) {
		switch e := e.(type) {
		case ProgressEvent:
			rec.progress = append(rec.progress, e)
		case PostprocessEvent:
			rec.postprocess = append(rec.postprocess, e)
		case FileEvent:
			rec.files = append(rec.files, e.Path)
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
	require.Equal(t, PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"}, rec.postprocess[0])
	require.Empty(t, res.ErrorText)
}

func TestRunFailure(t *testing.T) {
	res, rec, _ := runFake(t.Context(), t, "failure")
	require.False(t, res.Succeeded())
	require.Equal(t, 1, res.ExitCode)
	require.NoError(t, res.Err)
	require.Equal(t, "ERROR: [youtube] yTdLpArR000: This video is unavailable", res.ErrorText)
	require.Empty(t, rec.files)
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
	require.ErrorIs(t, res.Err, ErrMultipleFiles)
	require.Len(t, res.Files, 2)
	require.Len(t, rec.files, 2)
}

func TestRunProgressOnStderr(t *testing.T) {
	res, rec, _ := runFake(t.Context(), t, "progress-stderr")
	require.True(t, res.Succeeded(), "%+v", res)
	require.Equal(t, 0, res.ExitCode)
	require.Len(t, rec.progress, 3)
}

func TestRunSucceeded(t *testing.T) {
	tests := []struct {
		r    Result
		want bool
	}{
		{Result{ExitCode: 0, Files: []string{"a"}}, true},
		{Result{ExitCode: 101, Files: []string{"a"}}, true},
		{Result{ExitCode: 101}, false},
		{Result{ExitCode: 1, Files: []string{"a"}}, false},
		{Result{ExitCode: 2, Files: []string{"a"}}, false},
		{Result{ExitCode: -1, Files: []string{"a"}}, false},
		{Result{ExitCode: 0, Files: []string{"a", "b"}}, false},
		{Result{ExitCode: 0, Files: []string{"a"}, Err: context.Canceled}, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.r.Succeeded(), "%+v", tt.r)
	}
}

func TestRunHangCancel(t *testing.T) {
	const grace = 300 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	staging := t.TempDir()
	start := time.Now()
	res := Runner{Binary: fakeBin, KillGrace: grace}.Run(ctx,
		[]string{"--paths=" + staging, "--", "https://fixtures.invalid/hang"},
		func(e Event) {
			if _, ok := e.(ProgressEvent); ok {
				cancel()
			}
		})
	elapsed := time.Since(start)
	require.ErrorIs(t, res.Err, context.Canceled)
	require.False(t, res.Succeeded())
	require.GreaterOrEqual(t, elapsed, grace, "SIGTERM was not ignored")

	b, err := os.ReadFile(filepath.Join(staging, "fake-hang.pids")) //nolint:gosec // test temp folder.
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

func TestRunCancelledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res, _, _ := runFake(ctx, t, "audio")
	require.ErrorIs(t, res.Err, context.Canceled)
	require.False(t, res.Succeeded())
}

func TestRunMissingBinary(t *testing.T) {
	res := Runner{Binary: filepath.Join(t.TempDir(), "nope")}.Run(t.Context(), nil, nil)
	require.Error(t, res.Err)
	require.Equal(t, -1, res.ExitCode)
	require.False(t, res.Succeeded())
}

func TestRunEnvironment(t *testing.T) {
	envBin := "/usr/bin/env"
	if _, err := os.Stat(envBin); err != nil {
		t.Skip("no /usr/bin/env")
	}
	res := Runner{Binary: envBin, Env: []string{"ONLY=1"}}.Run(t.Context(), nil, nil)
	require.Equal(t, "ONLY=1", res.ErrorText)
	t.Setenv("YTDLPARR_LEAK_CHECK", "leak")
	res = Runner{Binary: envBin}.Run(t.Context(), nil, nil)
	require.Empty(t, res.ErrorText, "nil Env leaked the parent environment")
}

func TestRunLongLine(t *testing.T) {
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	script := `i=0; while [ $i -lt 20000 ]; do printf 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx'; i=$((i+1)); done; echo; echo 'YTDLPARR_F "/s/a.mp3"'`
	var files []string
	res := Runner{Binary: sh}.Run(t.Context(), []string{"-c", script}, func(e Event) {
		if f, ok := e.(FileEvent); ok {
			files = append(files, f.Path)
		}
	})
	require.True(t, res.Succeeded(), "%+v", res)
	require.Equal(t, []string{"/s/a.mp3"}, files)
	require.LessOrEqual(t, len(res.ErrorText), maxLineBytes)
}

func TestRunRingBuffer(t *testing.T) {
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	script := `echo 'ERROR: old'; i=0; while [ $i -lt 200 ]; do echo "line $i"; i=$((i+1)); done; echo 'ERROR: new'; exit 1`
	res := Runner{Binary: sh}.Run(t.Context(), []string{"-c", script}, nil)
	require.Equal(t, "ERROR: new", res.ErrorText)
}

func TestRunNoGoroutineLeak(t *testing.T) {
	before := runtime.NumGoroutine()
	for _, s := range []string{"audio", "failure", "second-file"} {
		runFake(t.Context(), t, s)
	}
	const conditionGoroutine = 1
	if !assert.Eventually(t, func() bool { return runtime.NumGoroutine() <= before+conditionGoroutine }, 2*time.Second, 10*time.Millisecond) {
		buf := make([]byte, 1<<16)
		n := runtime.Stack(buf, true)
		require.Failf(t, "goroutine leak", "goroutines %d > %d\n%s", runtime.NumGoroutine(), before, strings.TrimSpace(string(buf[:n])))
	}
}
