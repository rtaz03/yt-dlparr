package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/nfo"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const (
	videoName   = "Title [x].mp4"
	nfoName     = "Title [x].nfo"
	description = "A secret-looking description\nwith two lines"
)

func videoMeta() ytdlp.MetaEvent {
	return ytdlp.MetaEvent{
		Meta: ytdlp.Meta{Title: "Title", Uploader: "Channel", Site: "YouTube"},
		Details: ytdlp.Details{
			ID: "x", ExtractorKey: "Youtube", UploadDate: "2024-01-31", Description: description,
		},
	}
}

func wantNFO(t *testing.T) string {
	t.Helper()
	b, err := nfo.Render(nfo.Meta{
		Title: "Title", Plot: description, Premiered: "2024-01-31", Studio: "Channel", Site: "Youtube", ID: "x",
	})
	require.NoError(t, err)
	return string(b)
}

func succeedVideo(events []ytdlp.Event, before func(dir string) error) runnerFunc {
	return func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		for _, e := range events {
			on(e)
		}
		dir := filepath.Join(stagingDir(argv), "video")
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		if before != nil {
			if err := before(dir); err != nil {
				return ytdlp.Result{ExitCode: -1, Err: err}
			}
		}
		p := filepath.Join(dir, videoName)
		if err := os.WriteFile(p, []byte("fake mp4"), 0o600); err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		on(ytdlp.FileEvent{Path: p})
		return ytdlp.Result{ExitCode: 101, Files: []string{p}}
	}
}

type videoHarness struct {
	*harness
	videoDir string
	capture  *testutil.LogCapture
}

func newVideoHarness(t *testing.T, r jobs.Runner) videoHarness {
	t.Helper()
	v := videoHarness{videoDir: t.TempDir(), capture: &testutil.LogCapture{}}
	v.harness = newHarness(t, r, capturing(v.capture), func(d *jobs.Deps) { d.VideoDir = v.videoDir })
	return v
}

func videoOptions(save bool) ytdlp.Options {
	return ytdlp.Options{SaveToServer: new(save), DownloadToBrowser: new(true)}
}

func roles(fs []jobs.File) []jobs.FileRole {
	out := make([]jobs.FileRole, len(fs))
	for i, f := range fs {
		out[i] = f.Role
	}
	return out
}

func TestVideoJobStagesAnNFOBesideTheFile(t *testing.T) {
	h := newVideoHarness(t, succeedVideo([]ytdlp.Event{videoMeta()}, nil))
	id := h.create(t, videoOptions(false)).ID
	j := h.waitTerminal(t, id)
	require.Equal(t, jobs.StateCompleted, j.State, j.Error)
	require.Len(t, j.Files, 2)
	assert.Equal(t, []jobs.FileRole{jobs.FileRoleMain, jobs.FileRoleNFO}, roles(j.Files))
	assert.Equal(t, videoName, j.Files[0].Name)
	assert.Equal(t, nfoName, j.Files[1].Name)
	assert.NotEqual(t, j.Files[0].ID, j.Files[1].ID)
	assert.Nil(t, j.Files[1].SavedPath)
	assert.Equal(t, int64(len(wantNFO(t))), j.Files[1].Size)

	p, err := h.m.FilePath(t.Context(), jobs.Anyone, id, j.Files[1].ID)
	require.NoError(t, err)
	assert.Equal(t, nfoName, filepath.Base(p))
	got, err := os.ReadFile(p) //nolint:gosec // the path comes from the manager under test
	require.NoError(t, err)
	assert.Equal(t, wantNFO(t), string(got))

	assertDescriptionNeverLeaks(t, h, j)
}

func assertDescriptionNeverLeaks(t *testing.T, h videoHarness, j jobs.Job) {
	t.Helper()
	b, err := json.Marshal(j.Record)
	require.NoError(t, err)
	assert.NotContains(t, string(b), "secret-looking")
	recs, err := h.store.List(t.Context())
	require.NoError(t, err)
	b, err = json.Marshal(recs)
	require.NoError(t, err)
	assert.NotContains(t, string(b), "secret-looking")
	assert.NotContains(t, h.capture.String(), "secret-looking")
}

func TestVideoJobPublishesTheNFOWithTheFile(t *testing.T) {
	h := newVideoHarness(t, succeedVideo([]ytdlp.Event{videoMeta()}, nil))
	id := h.create(t, videoOptions(true)).ID
	j := h.waitTerminal(t, id)
	require.Equal(t, jobs.StateCompleted, j.State, j.Error)
	require.Len(t, j.Files, 2)
	assert.Equal(t, []jobs.FileRole{jobs.FileRoleMain, jobs.FileRoleNFO}, roles(j.Files))
	require.NotNil(t, j.Files[1].SavedPath)
	assert.Equal(t, nfoName, *j.Files[1].SavedPath)
	got, err := os.ReadFile(filepath.Join(h.videoDir, nfoName))
	require.NoError(t, err)
	assert.Equal(t, wantNFO(t), string(got))
	assert.Equal(t, int32(1), h.pub.sidecars.Load())
	assert.Equal(t, "2", one(t, h.capture, "job completed").Attrs[logattr.Files])
	assertDescriptionNeverLeaks(t, h, j)
}

func TestAnExistingNFOIsSkippedWithAWarning(t *testing.T) {
	h := newVideoHarness(t, succeedVideo([]ytdlp.Event{videoMeta()}, nil))
	require.NoError(t, os.WriteFile(filepath.Join(h.videoDir, nfoName), []byte("the user's own"), 0o600))
	id := h.create(t, videoOptions(true)).ID
	j := h.waitTerminal(t, id)
	require.Equal(t, jobs.StateCompleted, j.State, j.Error)
	assert.Equal(t, []jobs.FileRole{jobs.FileRoleMain}, roles(j.Files))
	got, err := os.ReadFile(filepath.Join(h.videoDir, nfoName))
	require.NoError(t, err)
	assert.Equal(t, "the user's own", string(got))
	assert.Equal(t, id, one(t, h.capture, "nfo skipped").Attrs[logattr.JobID])
}

func TestAnNFOPublishFailureOnlyWarns(t *testing.T) {
	h := newVideoHarness(t, succeedVideo([]ytdlp.Event{videoMeta()}, nil))
	h.pub.sidecarErr = errors.New("disk on fire")
	id := h.create(t, videoOptions(true)).ID
	j := h.waitTerminal(t, id)
	require.Equal(t, jobs.StateCompleted, j.State, j.Error)
	assert.Equal(t, []jobs.FileRole{jobs.FileRoleMain}, roles(j.Files))
	rec := one(t, h.capture, "nfo not published")
	assert.Equal(t, id, rec.Attrs[logattr.JobID])
	assert.Contains(t, rec.Attrs[logattr.Err], "disk on fire")
}

func TestAFailedMainPublishLeavesNoNFO(t *testing.T) {
	var staged string
	record := func(dir string) error {
		staged = dir
		return nil
	}
	h := newVideoHarness(t, succeedVideo([]ytdlp.Event{videoMeta()}, record))
	h.pub.err = errors.New("disk on fire")
	id := h.create(t, videoOptions(true)).ID
	j := h.waitTerminal(t, id)
	require.Equal(t, jobs.StateFailed, j.State)
	require.NotEmpty(t, staged)
	assert.NoFileExists(t, filepath.Join(staged, nfoName))
	assert.FileExists(t, filepath.Join(staged, videoName), "the staged main file stays, as before")
	assert.NoFileExists(t, filepath.Join(h.videoDir, nfoName))
	assert.Equal(t, int32(0), h.pub.sidecars.Load())
	assert.Empty(t, h.capture.Find("nfo not written"))
}

func TestAnNFOWriteFailureOnlyWarns(t *testing.T) {
	blockNFO := func(dir string) error { return os.Mkdir(filepath.Join(dir, nfoName), 0o750) }
	for _, save := range []bool{false, true} {
		t.Run(map[bool]string{false: "browser", true: "saved"}[save], func(t *testing.T) {
			h := newVideoHarness(t, succeedVideo([]ytdlp.Event{videoMeta()}, blockNFO))
			id := h.create(t, videoOptions(save)).ID
			j := h.waitTerminal(t, id)
			require.Equal(t, jobs.StateCompleted, j.State, j.Error)
			assert.Equal(t, []jobs.FileRole{jobs.FileRoleMain}, roles(j.Files))
			assert.Equal(t, id, one(t, h.capture, "nfo not written").Attrs[logattr.JobID])
			assert.Equal(t, int32(0), h.pub.sidecars.Load())
		})
	}
}

func TestNoNFOWithoutVideoMetadata(t *testing.T) {
	off := videoOptions(true)
	off.EmbedMetadata = new(false)
	audio := audioOptions()
	tests := []struct {
		name   string
		runner runnerFunc
		opts   ytdlp.Options
	}{
		{"embed metadata off", succeedVideo([]ytdlp.Event{videoMeta()}, nil), off},
		{"no metadata line", succeedVideo(nil, nil), videoOptions(true)},
		{"audio", succeed(), audio},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newVideoHarness(t, tt.runner)
			id := h.create(t, tt.opts).ID
			j := h.waitTerminal(t, id)
			require.Equal(t, jobs.StateCompleted, j.State, j.Error)
			assert.Equal(t, []jobs.FileRole{jobs.FileRoleMain}, roles(j.Files))
			assert.Equal(t, int32(0), h.pub.sidecars.Load())
			for _, dir := range []string{h.videoDir, h.audioDir} {
				entries, err := os.ReadDir(dir)
				require.NoError(t, err)
				for _, e := range entries {
					assert.False(t, strings.HasSuffix(e.Name(), ".nfo"), "%s", e.Name())
				}
			}
		})
	}
}

func TestTheNFOUsesTheRunsOwnMetadata(t *testing.T) {
	second := videoMeta()
	second.Meta.Title = "Second item"
	second.Details.Description = "second"
	h := newVideoHarness(t, succeedVideo([]ytdlp.Event{videoMeta(), second}, nil))
	id := h.create(t, videoOptions(true)).ID
	j := h.waitTerminal(t, id)
	require.Equal(t, jobs.StateCompleted, j.State, j.Error)
	got, err := os.ReadFile(filepath.Join(h.videoDir, nfoName))
	require.NoError(t, err)
	assert.Equal(t, wantNFO(t), string(got), "the first metadata line wins, as it does for meta")
}

func TestStrayRemovalNeverAllowsNFOFiles(t *testing.T) {
	h := newVideoHarness(t, runnerFunc(func(_ context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(videoMeta())
		p := filepath.Join(filepath.Dir(filepath.Dir(stagingDir(argv))), "Stray.mp4")
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			return ytdlp.Result{ExitCode: -1, Err: err}
		}
		on(ytdlp.FileEvent{Path: p})
		return ytdlp.Result{ExitCode: 101, Files: []string{p}}
	}))
	id := h.create(t, videoOptions(true)).ID
	j := h.waitTerminal(t, id)
	require.Equal(t, jobs.StateFailed, j.State)
	require.Len(t, h.stager.strayLimits, 1)
	assert.NotContains(t, h.stager.strayLimits[0], ".nfo")
	assert.Empty(t, j.Files)
}
