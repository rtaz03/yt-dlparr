package jobs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func seed(id string, created time.Time, s jobs.State) jobs.Record {
	o := audioOptions()
	o.ApplyDefaults(ytdlp.Env{AudioDir: true})
	r := jobs.Record{ID: id, URL: testURL, Kind: ytdlp.KindAudio, Options: o, State: s, CreatedAt: created, Files: []jobs.File{}}
	if s == jobs.StateRunning {
		r.StartedAt = new(created.Add(time.Second))
		r.Phase = new(jobs.PhaseDownloading)
	}
	return r
}

func finished(r jobs.Record, at time.Time, ttl time.Duration) jobs.Record {
	r.FinishedAt = new(at)
	r.ExpiresAt = new(at.Add(ttl))
	return r
}

func TestStartupRecovery(t *testing.T) {
	base := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	crash := seed("crash", base, jobs.StateRunning)
	q1 := seed("q1", base.Add(time.Minute), jobs.StateQueued)
	q2 := seed("q2", base.Add(2*time.Minute), jobs.StateQueued)
	crash3 := seed("crash3", base.Add(3*time.Minute), jobs.StateRunning)
	crash3.Attempts = 2
	saving := seed("saving", base.Add(4*time.Minute), jobs.StateRunning)
	saving.Phase = new(jobs.PhaseSaving)
	cookiesQueued := seed("cookies-queued", base.Add(5*time.Minute), jobs.StateQueued)
	cookiesQueued.Options.UseCookies = true
	cookiesRunning := seed("cookies-running", base.Add(6*time.Minute), jobs.StateRunning)
	cookiesRunning.Options.UseCookies = true
	done := finished(seed("done", base.Add(7*time.Minute), jobs.StateCompleted), base.Add(8*time.Minute), 24*time.Hour)
	expired := finished(seed("expired", base.Add(-48*time.Hour), jobs.StateFailed), base.Add(-47*time.Hour), 24*time.Hour)
	expired.Error, expired.ErrorCode = "ERROR: gone", jobs.ErrorCodeYtdlp

	mem := jobstore.NewMemory()
	for _, r := range []jobs.Record{crash, q1, q2, crash3, saving, cookiesQueued, cookiesRunning, done, expired} {
		require.NoError(t, mem.Put(t.Context(), r))
	}

	var mu sync.Mutex
	var order []string
	leftover := false
	started := make(chan struct{}, 8)
	release := make(chan struct{})
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, _ func(ytdlp.Event)) ytdlp.Result {
		dir := stagingDir(argv)
		mu.Lock()
		order = append(order, filepath.Base(dir))
		if _, err := os.Stat(filepath.Join(dir, "partial.webm.part")); err == nil {
			leftover = true
		}
		mu.Unlock()
		started <- struct{}{}
		<-release
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}), func(d *jobs.Deps) {
		d.MaxConcurrent = 1
		d.Store = &putLog{Memory: mem, puts: map[string][]string{}}
		for _, id := range []string{"crash", "expired", "done"} {
			dir := filepath.Join(d.StagingDir, id)
			require.NoError(t, os.MkdirAll(dir, 0o750))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "partial.webm.part"), nil, 0o600))
		}
	})
	ctx := t.Context()
	<-started

	get := func(id string) jobs.Job {
		t.Helper()
		j, err := h.m.Get(ctx, jobs.Anyone, id)
		require.NoError(t, err, id)
		return j
	}

	j := get("crash")
	assert.Equal(t, jobs.StateRunning, j.State, "the oldest requeued job runs first")
	assert.Equal(t, 1, j.Attempts)
	assert.Equal(t, jobs.StateQueued, get("q1").State)
	assert.Equal(t, jobs.StateQueued, get("q2").State)
	assert.Zero(t, get("q1").Attempts)

	for id, want := range map[string]struct {
		code    jobs.ErrorCode
		msgCode ytdlp.Code
		msg     string
	}{
		"crash3":          {jobs.ErrorCodeInterrupted, ytdlp.CodeInterruptedTooMany, "Interrupted too many times."},
		"saving":          {jobs.ErrorCodeInterrupted, ytdlp.CodeInterruptedSaving, "Interrupted while saving. Check the save folder."},
		"cookies-queued":  {jobs.ErrorCodeCookiesLost, ytdlp.CodeCookiesLost, "Cookies aren't kept across restarts. Retry from the browser."},
		"cookies-running": {jobs.ErrorCodeCookiesLost, ytdlp.CodeCookiesLost, "Cookies aren't kept across restarts. Retry from the browser."},
	} {
		j := get(id)
		assert.Equal(t, jobs.StateFailed, j.State, id)
		assert.Equal(t, want.code, j.ErrorCode, id)
		assert.Equal(t, want.msg, j.Error, id)
		assert.Equal(t, ytdlp.UserError{Code: want.msgCode}, j.ErrorMessage, id)
		assert.Nil(t, j.Phase, id)
		require.NotNil(t, j.FinishedAt, id)
		require.NotNil(t, j.ExpiresAt, id)
		assert.Equal(t, j.FinishedAt.Add(24*time.Hour), *j.ExpiresAt, id)
	}
	assert.Equal(t, 3, get("crash3").Attempts)

	assert.Equal(t, done, get("done").Record, "finished jobs are kept unchanged")
	assert.FileExists(t, filepath.Join(h.stagingDir, "done", "partial.webm.part"))
	_, err := h.m.Get(ctx, jobs.Anyone, "expired")
	require.ErrorIs(t, err, jobs.ErrNotFound)
	_, err = mem.Get(ctx, "expired")
	require.ErrorIs(t, err, jobs.ErrNotFound)
	assert.NoDirExists(t, filepath.Join(h.stagingDir, "expired"))

	for _, id := range []string{"crash3", "saving", "cookies-queued", "cookies-running"} {
		stored, err := mem.Get(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, get(id).Record, stored, "recovery is stored before New returns")
	}

	close(release)
	for _, id := range []string{"crash", "q1", "q2"} {
		h.waitTerminal(t, id)
	}
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"crash", "q1", "q2"}, order, "requeued in createdAt order")
	assert.False(t, leftover, "a requeued job's staging folder is deleted")
}

func TestStartupRecoveryGivesAStoredFailureWithoutAMessageOne(t *testing.T) {
	base := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	fixed := finished(seed("fixed", base, jobs.StateFailed), base.Add(time.Minute), 24*time.Hour)
	fixed.Error, fixed.ErrorCode = "Interrupted too many times.", jobs.ErrorCodeInterrupted
	text := finished(seed("text", base.Add(time.Second), jobs.StateFailed), base.Add(time.Minute), 24*time.Hour)
	text.Error, text.ErrorCode = "ERROR: gone", jobs.ErrorCodeYtdlp
	coded := finished(seed("coded", base.Add(2*time.Second), jobs.StateFailed), base.Add(time.Minute), 24*time.Hour)
	coded.Error, coded.ErrorCode = "yt-dlp exited with code 3.", jobs.ErrorCodeYtdlp
	coded.ErrorMessage = ytdlp.UserError{Code: ytdlp.CodeYtdlpExitCode, Params: ytdlp.Params{"exitCode": ytdlp.Number(3)}}
	mem := jobstore.NewMemory()
	for _, r := range []jobs.Record{fixed, text, coded} {
		require.NoError(t, mem.Put(t.Context(), r))
	}
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Store = mem })

	for id, want := range map[string]ytdlp.UserError{
		"fixed": {Code: ytdlp.CodeInterruptedTooMany},
		"text":  {Code: ytdlp.CodeYtdlpError},
		"coded": coded.ErrorMessage,
	} {
		j, err := h.m.Get(t.Context(), jobs.Anyone, id)
		require.NoError(t, err, id)
		assert.Equal(t, want, j.ErrorMessage, id)
	}
}

func TestStartupRecoveryKeepsAttemptsAcrossRestarts(t *testing.T) {
	mem := jobstore.NewMemory()
	r := seed("crash", time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC), jobs.StateRunning)
	r.Attempts = 1
	require.NoError(t, mem.Put(t.Context(), r))

	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Store = &putLog{Memory: mem, puts: map[string][]string{}} })

	j := h.waitTerminal(t, "crash")
	assert.Equal(t, jobs.StateCompleted, j.State)
	assert.Equal(t, 2, j.Attempts)
}

type listFailingStore struct{ jobs.Store }

func (listFailingStore) List(context.Context) ([]jobs.Record, error) {
	return nil, errors.New("disk on fire")
}

func TestNewFailsWhenTheStoreCannotList(t *testing.T) {
	_, err := jobs.New(t.Context(), jobs.Deps{Store: listFailingStore{}, Now: newClock().Now, StagingDir: t.TempDir(), ExpiryInterval: time.Minute, CrashAttempts: 3})
	require.ErrorContains(t, err, "disk on fire")
}

func TestNewNeedsTheExpiryIntervalCrashAttemptsAndStagingFolder(t *testing.T) {
	for name, d := range map[string]jobs.Deps{
		"no expiry interval": {Store: jobstore.NewMemory(), Now: newClock().Now, StagingDir: t.TempDir(), CrashAttempts: 3},
		"no crash attempts":  {Store: jobstore.NewMemory(), Now: newClock().Now, StagingDir: t.TempDir(), ExpiryInterval: time.Minute},
		"no staging folder":  {Store: jobstore.NewMemory(), Now: newClock().Now, ExpiryInterval: time.Minute, CrashAttempts: 3},
	} {
		_, err := jobs.New(t.Context(), d)
		assert.Error(t, err, name)
	}
}

func TestStartupRecoveryFailsJobsWhoseStoredRequestIsInvalid(t *testing.T) {
	base := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	badURL := seed("bad-url", base, jobs.StateQueued)
	badURL.URL = "--exec=touch /tmp/pwned"
	badOptions := seed("bad-options", base.Add(time.Minute), jobs.StateRunning)
	badOptions.Options.AudioFormat = "--exec"
	credentials := seed("credentials", base.Add(2*time.Minute), jobs.StateQueued)
	credentials.URL = "https://user:pw@example.com/v"
	good := seed("good", base.Add(3*time.Minute), jobs.StateQueued)
	mem := jobstore.NewMemory()
	for _, r := range []jobs.Record{badURL, badOptions, credentials, good} {
		require.NoError(t, mem.Put(t.Context(), r))
	}

	var mu sync.Mutex
	var ran []string
	h := newHarness(t, runnerFunc(func(_ context.Context, argv []string, _ func(ytdlp.Event)) ytdlp.Result {
		mu.Lock()
		ran = append(ran, filepath.Base(stagingDir(argv)))
		mu.Unlock()
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}), func(d *jobs.Deps) { d.Store = &putLog{Memory: mem, puts: map[string][]string{}} })

	h.waitTerminal(t, "good")
	for _, id := range []string{"bad-url", "bad-options", "credentials"} {
		j, err := h.m.Get(t.Context(), jobs.Anyone, id)
		require.NoError(t, err, id)
		assert.Equal(t, jobs.StateFailed, j.State, id)
		assert.Equal(t, jobs.ErrorCodeInterrupted, j.ErrorCode, id)
		assert.Equal(t, "The saved job was invalid, so it didn't run. Retry from the browser.", j.Error, id)
		assert.Equal(t, ytdlp.CodeStoredInvalid, j.ErrorMessage.Code, id)
	}
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"good"}, ran)
}

func TestNewAcceptsASingleCrashAttempt(t *testing.T) {
	m, err := jobs.New(t.Context(), jobs.Deps{Store: jobstore.NewMemory(), Now: newClock().Now, StagingDir: t.TempDir(), ExpiryInterval: time.Minute, CrashAttempts: 1})
	require.NoError(t, err)
	require.NoError(t, m.Shutdown(t.Context()))
}

func TestStartupRecoveryRunsAStoredVideoJobWhenTheVideoFolderIsConfigured(t *testing.T) {
	r := seed("video", time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC), jobs.StateQueued)
	r.Kind = ytdlp.KindVideo
	r.Options = ytdlp.Options{}
	r.Options.ApplyDefaults(ytdlp.Env{VideoDir: true})
	mem := jobstore.NewMemory()
	require.NoError(t, mem.Put(t.Context(), r))

	h := newHarness(t, runnerFunc(func(context.Context, []string, func(ytdlp.Event)) ytdlp.Result {
		return ytdlp.Result{ExitCode: 1, ErrorText: "ERROR: stop"}
	}), func(d *jobs.Deps) { d.Store = mem; d.VideoDir = t.TempDir() })

	h.waitTerminal(t, "video")
	j, err := h.m.Get(t.Context(), jobs.Anyone, "video")
	require.NoError(t, err)
	assert.Equal(t, jobs.ErrorCodeYtdlp, j.ErrorCode, "the stored request was valid, so yt-dlp ran")
}
