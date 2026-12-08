package integration_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func TestPhasesFollowTheDownloadNotThePostProcessorOrder(t *testing.T) {
	tests := []struct {
		scenario string
		opts     ytdlp.Options
	}{
		{"sponsorblock", ytdlp.Options{AudioOnly: true}},
		{"video", ytdlp.Options{}},
	}
	for _, tt := range tests {
		t.Run(tt.scenario, func(t *testing.T) {
			base := t.TempDir()
			dataDir := filepath.Join(base, "data")
			audioDir := filepath.Join(base, "audio")
			videoDir := filepath.Join(base, "video")
			require.NoError(t, os.MkdirAll(audioDir, 0o750))
			require.NoError(t, os.MkdirAll(videoDir, 0o750))
			c := &testutil.LogCapture{}
			m, err := jobs.New(t.Context(), jobs.Deps{
				Runner:         ytdlp.Runner{Binary: filepath.Join(fakeDir, "yt-dlp"), KillGrace: time.Second},
				Stager:         files.Staging{Root: filepath.Join(dataDir, "staging")},
				StagingDir:     filepath.Join(dataDir, "staging"),
				Publisher:      files.Publisher{},
				Store:          jobstore.NewMemory(),
				DataDir:        dataDir,
				AudioDir:       audioDir,
				VideoDir:       videoDir,
				VideoTemplate:  audioTemplate,
				AudioTemplate:  audioTemplate,
				DenoPath:       filepath.Join(fakeDir, "deno"),
				MaxConcurrent:  1,
				ExpiryInterval: time.Minute,
				CrashAttempts:  3,
				Now:            (&clock{now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}).Now,
				NewID:          sequentialIDs(),
				Logger:         slog.New(c),
			})
			require.NoError(t, err)
			t.Cleanup(func() { _ = m.Shutdown(t.Context()) })

			events, unsubscribe := m.Subscribe(jobs.Anyone)
			t.Cleanup(unsubscribe)
			created, err := m.Create(t.Context(), jobs.Anyone, "https://fixtures.invalid/"+tt.scenario, tt.opts, "")
			require.NoError(t, err)
			j := waitTerminal(t, events, created.ID)
			require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)

			var phases []string
			for _, r := range c.Find("job phase") {
				phases = append(phases, r.Attrs[logattr.Phase])
			}
			assert.Equal(t, []string{"postprocessing", "saving"}, phases)
		})
	}
}

func waitTerminal(t *testing.T, events <-chan jobs.Event, id string) jobs.Job {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			require.True(t, ok, "the event channel closed")
			if ev.Kind == jobs.EventJob && ev.Job.ID == id && ev.Job.State.Terminal() {
				return *ev.Job
			}
		case <-timeout:
			require.FailNow(t, "the job never finished")
			return jobs.Job{}
		}
	}
}
