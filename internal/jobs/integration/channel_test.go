package integration_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const (
	defaultVideoTemplate = "%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s"
	defaultAudioTemplate = "%(uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s"
	videoStem            = "Short Test Video 7 At 15 Seconds [almHxrDJeuE]"
)

type channelHarness struct {
	m        *jobs.Manager
	base     string
	videoDir string
	audioDir string
	staging  string
}

func newChannelHarness(t *testing.T, videoTemplate, audioTemplate string) channelHarness {
	t.Helper()
	base := t.TempDir()
	h := channelHarness{
		base:     base,
		videoDir: filepath.Join(base, "video"),
		audioDir: filepath.Join(base, "audio"),
		staging:  filepath.Join(base, "data", "staging"),
	}
	require.NoError(t, os.MkdirAll(h.videoDir, 0o750))
	require.NoError(t, os.MkdirAll(h.audioDir, 0o750))
	m, err := jobs.New(t.Context(), jobs.Deps{
		Runner:         ytdlp.Runner{Binary: filepath.Join(fakeDir, "yt-dlp"), KillGrace: time.Second},
		Stager:         files.Staging{Root: h.staging},
		StagingDir:     h.staging,
		Publisher:      files.Publisher{},
		Store:          jobstore.NewMemory(),
		DataDir:        filepath.Join(base, "data"),
		VideoDir:       h.videoDir,
		AudioDir:       h.audioDir,
		VideoTemplate:  videoTemplate,
		AudioTemplate:  audioTemplate,
		DenoPath:       filepath.Join(fakeDir, "deno"),
		MaxConcurrent:  1,
		ExpiryInterval: time.Minute,
		CrashAttempts:  3,
		Now:            (&clock{now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}).Now,
		NewID:          sequentialIDs(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Shutdown(t.Context()) })
	h.m = m
	return h
}

func (h channelHarness) run(t *testing.T, scenario string, query url.Values, o ytdlp.Options) jobs.Job {
	t.Helper()
	u := "https://fixtures.invalid/" + scenario
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	created, err := h.m.Create(t.Context(), jobs.Anyone, u, o, "")
	require.NoError(t, err)
	var j jobs.Job
	require.Eventually(t, func() bool {
		j, err = h.m.Get(t.Context(), jobs.Anyone, created.ID)
		return err == nil && j.State.Terminal()
	}, 30*time.Second, 20*time.Millisecond)
	require.Equal(t, jobs.StateCompleted, j.State, "error: %s", j.Error)
	return j
}

func (h channelHarness) assertNothingOutsideTheSaveFolders(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(h.base)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"audio", "data", "video"}, names)
}

func TestDefaultVideoTemplateGroupsByChannel(t *testing.T) {
	tests := []struct {
		name   string
		query  url.Values
		folder string
	}{
		{"channel", url.Values{"channel": {"Some Channel"}, "uploader": {"Up"}}, "Some Channel"},
		{"dotdot", url.Values{"channel": {".."}}, "_"},
		{"dot", url.Values{"channel": {"."}}, "_"},
		{"three dots", url.Values{"channel": {"..."}}, "_"},
		{"slash", url.Values{"channel": {"a/b"}}, "a⧸b"},
		{"emoji", url.Values{"channel": {"🎵 Mix: Café"}}, "🎵 Mix： Café"},
		{"empty channel falls to the uploader", url.Values{"channel": {""}, "uploader": {"Up"}}, "Up"},
		{"no channel falls to the uploader", url.Values{"uploader": {"Up"}}, "Up"},
		{"neither", nil, "Unknown"},
		{"long name cut to 80 bytes", url.Values{"channel": {strings.Repeat("é", 300)}}, strings.Repeat("é", 40)},
		{"sanitised long name stays under 255 bytes", url.Values{"channel": {strings.Repeat("/", 300)}}, strings.Repeat("⧸", 80)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newChannelHarness(t, defaultVideoTemplate, defaultAudioTemplate)
			j := h.run(t, "video", tt.query, ytdlp.Options{})

			require.Len(t, j.Files, 2)
			main, nfo := j.Files[0], j.Files[1]
			assert.Equal(t, jobs.FileRoleMain, main.Role)
			assert.Equal(t, jobs.FileRoleNFO, nfo.Role)
			require.NotNil(t, main.SavedPath)
			require.NotNil(t, nfo.SavedPath)
			assert.Equal(t, tt.folder+"/"+videoStem+".mp4", *main.SavedPath)
			assert.Equal(t, tt.folder+"/"+videoStem+".nfo", *nfo.SavedPath)

			folder := filepath.Join(h.videoDir, tt.folder)
			assert.FileExists(t, filepath.Join(folder, videoStem+".mp4"))
			assert.FileExists(t, filepath.Join(folder, videoStem+".nfo"))
			info, err := os.Stat(folder)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
			inFolder, err := os.ReadDir(folder)
			require.NoError(t, err)
			assert.Len(t, inFolder, 2)
			inRoot, err := os.ReadDir(h.videoDir)
			require.NoError(t, err)
			assert.Len(t, inRoot, 1, "only the channel folder")
			h.assertNothingOutsideTheSaveFolders(t)
			assert.NoDirExists(t, filepath.Join(h.staging, j.ID))
		})
	}
}

func TestDefaultAudioTemplateGroupsByUploader(t *testing.T) {
	const stem = "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3"
	tests := []struct {
		name, uploader, folder string
	}{
		{"uploader", "Up", "Up"},
		{"dotdot", "..", "_"},
		{"dot", ".", "_"},
		{"three dots", "...", "_"},
		{"slash", "a/b", "a⧸b"},
		{"long name cut to 80 bytes", strings.Repeat("ü", 300), strings.Repeat("ü", 40)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newChannelHarness(t, defaultVideoTemplate, defaultAudioTemplate)
			j := h.run(t, "audio", url.Values{"uploader": {tt.uploader}, "channel": {"Ignored"}}, ytdlp.Options{AudioOnly: true})

			require.Len(t, j.Files, 1)
			require.NotNil(t, j.Files[0].SavedPath)
			assert.Equal(t, tt.folder+"/"+stem, *j.Files[0].SavedPath)
			assert.FileExists(t, filepath.Join(h.audioDir, tt.folder, stem))
			h.assertNothingOutsideTheSaveFolders(t)
		})
	}
}

func TestAUserTemplateOverridesTheChannelDefault(t *testing.T) {
	h := newChannelHarness(t, "%(title)s [%(id)s].%(ext)s", "Music/%(title)s [%(id)s].%(ext)s")
	j := h.run(t, "video", url.Values{"channel": {"Some Channel"}}, ytdlp.Options{})

	require.NotNil(t, j.Files[0].SavedPath)
	assert.Equal(t, videoStem+".mp4", *j.Files[0].SavedPath)
	assert.FileExists(t, filepath.Join(h.videoDir, videoStem+".mp4"))
	assert.NoDirExists(t, filepath.Join(h.videoDir, "Some Channel"))
}

func TestBrowserDownloadsUseTheBasenameOnly(t *testing.T) {
	h := newChannelHarness(t, defaultVideoTemplate, defaultAudioTemplate)
	query := url.Values{"channel": {"Some Channel"}}

	browserOnly := h.run(t, "video", query, ytdlp.Options{SaveToServer: new(false), DownloadToBrowser: new(true)})
	require.Len(t, browserOnly.Files, 2)
	for _, f := range browserOnly.Files {
		assert.Nil(t, f.SavedPath)
		assert.NotContains(t, f.Name, "/")
		path, err := h.m.FilePath(t.Context(), jobs.Anyone, browserOnly.ID, f.ID)
		require.NoError(t, err)
		assert.FileExists(t, path)
		assert.Equal(t, f.Name, filepath.Base(path))
	}
	assert.Equal(t, videoStem+".mp4", browserOnly.Files[0].Name)
	assert.Equal(t, videoStem+".nfo", browserOnly.Files[1].Name)
	entries, err := os.ReadDir(h.videoDir)
	require.NoError(t, err)
	assert.Empty(t, entries, "nothing published")

	both := h.run(t, "video", query, ytdlp.Options{DownloadToBrowser: new(true)})
	assert.Equal(t, videoStem+".mp4", both.Files[0].Name)
	require.NotNil(t, both.Files[0].SavedPath)
	assert.Equal(t, "Some Channel/"+videoStem+".mp4", *both.Files[0].SavedPath)
	path, err := h.m.FilePath(t.Context(), jobs.Anyone, both.ID, both.Files[0].ID)
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(filepath.Join(h.videoDir, "Some Channel", videoStem+".mp4"))
	require.NoError(t, err)
	assert.Equal(t, want, path)
}
