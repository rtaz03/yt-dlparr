package integration_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const testURL = "https://www.youtube.com/watch?v=almHxrDJeuE"

func TestArgvMatchesRecorder(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	for _, kind := range []ytdlp.Kind{ytdlp.KindAudio, ytdlp.KindVideo} {
		t.Run(string(kind), func(t *testing.T) {
			script := `source scripts/record-fixtures.sh; RF_DATA=S RF_DENO=DENO; rf_argv "$1" S/staging/JOB; printf "%s\n" "${RF_ARGV[@]}"`
			cmd := exec.CommandContext(t.Context(), bash, "-c", script, "bash", string(kind)) //nolint:gosec // fixed script.
			cmd.Dir = filepath.Join("..", "..", "..")
			out, err := cmd.Output()
			require.NoError(t, err)
			got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")

			o := ytdlp.Options{AudioOnly: kind == ytdlp.KindAudio}
			o.ApplyDefaults(ytdlp.Env{AudioDir: true, VideoDir: true})
			want := ytdlp.BuildArgv(ytdlp.ArgvConfig{
				StagingDir: "S/staging/JOB",
				CacheDir:   "S/cache/yt-dlp",
				DenoPath:   "DENO",
				Template:   "%(title)s [%(id)s].%(ext)s",
				Network: ytdlp.Network{
					SocketTimeout: 20 * time.Second, Retries: 10, ExtractorRetries: 3, FileAccessRetries: 3,
					RetrySleepStart: time.Second, RetrySleepMax: 30 * time.Second, ConcurrentFragments: 1,
				},
			}, o, testURL)
			require.Equal(t, []string{"--", testURL}, want[len(want)-2:])
			require.Equal(t, want[:len(want)-2], got)
		})
	}
}
