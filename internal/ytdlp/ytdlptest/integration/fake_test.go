package integration_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

var fakeDir string

type runFunc func() int

func (f runFunc) Run() int { return f() }

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(runFunc(func() int { return ytdlptest.Main(context.Background(), m, &fakeDir) }))
}

type result struct {
	stdout, stderr string
	code           int
}

func run(t *testing.T, name string, args ...string) result {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), filepath.Join(fakeDir, name), args...) //nolint:gosec // the fake built for this test.
	cmd.Env = []string{}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		require.ErrorAs(t, err, &ee, "run %s", name)
		code = ee.ExitCode()
	}
	return result{out.String(), errb.String(), code}
}

func TestVersions(t *testing.T) {
	tests := []struct {
		bin, flag, want string
	}{
		{"yt-dlp", "--version", "2026.12.06"},
		{"ffmpeg", "-version", "ffmpeg version"},
		{"ffmpeg", "--version", "ffmpeg version"},
		{"deno", "--version", "deno 2."},
		{"deno", "-version", "deno 2."},
	}
	for _, tt := range tests {
		r := run(t, tt.bin, tt.flag)
		assert.Equal(t, 0, r.code, "%s %s", tt.bin, tt.flag)
		assert.True(t, strings.HasPrefix(r.stdout, tt.want), "%s %s = %q, want prefix %q", tt.bin, tt.flag, r.stdout, tt.want)
	}
}

func TestToolsOnlyAnswerVersion(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "deno"} {
		assert.NotZero(t, run(t, bin, "-i", "x").code, "%s -i x exited 0", bin)
	}
}

func TestBuildFakeHelper(t *testing.T) {
	dir := ytdlptest.BuildFake(t)
	for _, name := range []string{"yt-dlp", "ffmpeg", "deno"} {
		_, err := os.Stat(filepath.Join(dir, name))
		assert.NoError(t, err, "missing %s", name)
	}
}

func TestReplayWritesFile(t *testing.T) {
	staging := t.TempDir()
	r := run(t, "yt-dlp", "--no-playlist", "--paths="+staging, "--output=%(title)s [%(id)s].%(ext)s",
		"--", "https://fixtures.invalid/audio")
	require.Equal(t, 101, r.code, "stderr %q", r.stderr)
	want := filepath.Join(staging, "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3")
	require.Contains(t, r.stdout, `YTDLPARR_F "`+want+`"`)
	require.NotContains(t, r.stdout+r.stderr, "{{STAGING}}")
	require.Contains(t, r.stdout, `YTDLPARR_PP {"status":"started","pp":"ExtractAudio"}`, "with --no-quiet, post-processing lines go to stdout")
	require.Empty(t, r.stderr)
	b, err := os.ReadFile(want) //nolint:gosec // test temp folder.
	require.NoError(t, err)
	require.NotEmpty(t, b)
}

func TestReplayRendersTemplateSubfolder(t *testing.T) {
	staging := t.TempDir()
	r := run(t, "yt-dlp", "--paths="+staging, "--output=%(uploader)s/%(id)s - %(title)s.%(ext)s",
		"--", "https://fixtures.invalid/audio")
	require.Equal(t, 101, r.code, "stderr %q", r.stderr)
	want := filepath.Join(staging, "NA", "almHxrDJeuE - Short Test Video 7 At 15 Seconds.mp3")
	require.Contains(t, r.stdout, `YTDLPARR_F "`+want+`"`)
	_, err := os.Stat(want)
	require.NoError(t, err)
}

func TestEscapeWritesAboveItsPaths(t *testing.T) {
	job := t.TempDir()
	home := filepath.Join(job, "_")
	r := run(t, "yt-dlp", "--paths="+home, "--output=%(uploader)s/%(title)s.%(ext)s", "-x",
		"--", "https://fixtures.invalid/escape")
	require.Equal(t, 101, r.code, "stderr %q", r.stderr)
	want := filepath.Join(job, "Escaped [escape].mp3")
	require.Contains(t, r.stdout, `YTDLPARR_F "`+want+`"`)
	require.FileExists(t, want)
	require.DirExists(t, home)
}

func TestSlowLastsSeveralSeconds(t *testing.T) {
	t.Parallel()
	staging := t.TempDir()
	start := time.Now()
	r := run(t, "yt-dlp", "--paths="+staging, "--output=%(title)s [%(id)s].%(ext)s",
		"--", "https://fixtures.invalid/slow")
	require.Equal(t, 101, r.code, "stderr %q", r.stderr)
	assert.GreaterOrEqual(t, time.Since(start), 3*time.Second)
	assert.GreaterOrEqual(t, strings.Count(r.stdout, "YTDLPARR_P "), 20)
	assert.Equal(t, 1, strings.Count(r.stdout, "YTDLPARR_F "))
	assert.FileExists(t, filepath.Join(staging, "Slow Download [sssssssssss].mp3"))
}

func TestNoFilePrintsMetadataButNoFile(t *testing.T) {
	staging := t.TempDir()
	r := run(t, "yt-dlp", "--paths="+staging, "--", "https://fixtures.invalid/no-file")
	require.Equal(t, 101, r.code)
	assert.Equal(t, "YTDLPARR_M {\"title\": \"Too Big\"}\n", r.stdout, "a size-limit skip comes after the metadata line")
	assert.NotContains(t, r.stdout, "YTDLPARR_F ")
	assert.Empty(t, r.stderr)
	entries, err := os.ReadDir(staging)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestScenarioFallsBackToSynthetic(t *testing.T) {
	r := run(t, "yt-dlp", "--paths="+t.TempDir(), "--", "https://fixtures.invalid/untagged-failure")
	require.Equal(t, 2, r.code)
	require.Contains(t, r.stdout, "untagged 7")
}

func TestUnknownScenario(t *testing.T) {
	r := run(t, "yt-dlp", "--paths="+t.TempDir(), "--", "https://fixtures.invalid/no-such-scenario")
	require.Equal(t, 2, r.code)
	require.Contains(t, r.stderr, "no-such-scenario")
}

func TestMissingURL(t *testing.T) {
	require.Equal(t, 2, run(t, "yt-dlp", "--paths="+t.TempDir()).code)
}

func TestCookiesWarningPrintsTheEntry(t *testing.T) {
	const sentinel = "SENTINEL-cookie-value-4e1d"
	jar := filepath.Join(t.TempDir(), "JOB.txt")
	require.NoError(t, os.WriteFile(jar, []byte("# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tname\t"+sentinel+"\n"), 0o600))

	r := run(t, "yt-dlp", "--paths="+t.TempDir(), "--cookies="+jar, "--", "https://fixtures.invalid/cookies-warning")
	require.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "WARNING: skipping cookie file entry due to ")
	assert.Contains(t, r.stderr, sentinel)
	assert.NotContains(t, r.stdout+r.stderr, "ERROR:")
}

func TestReplayRendersChannelFolderLikeYtDlp(t *testing.T) {
	const template = "%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s"
	const rule = `--parse-metadata=_%(channel)s:^(?P<channel>_)[\W_]*\.[\W_]*\Z`
	tests := []struct {
		name, query, folder string
	}{
		{"channel", "channel=Some+Channel&uploader=Up", "Some Channel"},
		{"slash", "channel=a%2Fb", "a⧸b"},
		{"colon", "channel=Mix:+Caf%C3%A9", "Mix： Café"},
		{"dots become an underscore", "channel=...", "_"},
		{"dotdot rewritten", "channel=..", "_"},
		{"empty falls to uploader", "channel=&uploader=Up", "Up"},
		{"missing falls to the default", "", "Unknown"},
		{"cut to 80 bytes before sanitising", "channel=" + strings.Repeat("%C3%A9", 50), strings.Repeat("é", 40)},
		{"a cut never splits a character", "channel=a" + strings.Repeat("%C3%A9", 50), "a" + strings.Repeat("é", 39)},
		{"sanitising after the cut can triple it", "channel=" + strings.Repeat("%2F", 100), strings.Repeat("⧸", 80)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := t.TempDir()
			home := filepath.Join(job, "_")
			r := run(t, "yt-dlp", "--paths="+home, "--output="+template, rule, "--", "https://fixtures.invalid/audio?"+tt.query)
			require.Equal(t, 101, r.code, "stderr %q", r.stderr)
			want := filepath.Join(home, tt.folder, "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3")
			require.Contains(t, r.stdout, `YTDLPARR_F "`+want+`"`)
			assert.FileExists(t, want)
		})
	}
}

func TestHugeMetaPrintsOneMetadataLineOverOneMebibyte(t *testing.T) {
	r := run(t, "yt-dlp", "--paths="+t.TempDir(), "--", "https://fixtures.invalid/huge-meta")
	require.Equal(t, 1, r.code)
	assert.Empty(t, r.stderr)
	require.Equal(t, 1, strings.Count(r.stdout, "\n"))
	assert.True(t, strings.HasPrefix(r.stdout, `YTDLPARR_M {"title": "Huge", "description": "SENTINEL-huge-description-5e1d `))
	assert.Greater(t, len(r.stdout), 1<<20)
}

func TestPathsFolderIsCreatedOnlyWhenAFileIsWritten(t *testing.T) {
	staging := filepath.Join(t.TempDir(), "job", "_")
	r := run(t, "yt-dlp", "--paths="+staging, "--", "https://fixtures.invalid/failure")
	require.Equal(t, 1, r.code)
	assert.NoDirExists(t, staging)

	r = run(t, "yt-dlp", "--paths="+staging, "--output=%(title)s [%(id)s].%(ext)s", "-x", "--", "https://fixtures.invalid/audio")
	require.Equal(t, 101, r.code, "stderr %q", r.stderr)
	assert.FileExists(t, filepath.Join(staging, "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3"))
}
