package ytdlp

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestArgvMatchesRecorder(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	script := `source scripts/record-fixtures.sh; RF_DATA=S RF_DENO=DENO; rf_argv S/staging/JOB; printf "%s\n" "${RF_ARGV[@]}"`
	cmd := exec.CommandContext(t.Context(), bash, "-c", script) //nolint:gosec // fixed script.
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.Output()
	require.NoError(t, err)
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")

	o := Options{AudioOnly: true}
	o.ApplyDefaults(Env{AudioDir: true})
	want := BuildArgv(ArgvConfig{
		StagingDir: "S/staging/JOB",
		CacheDir:   "S/cache/yt-dlp",
		DenoPath:   "DENO",
		Template:   "%(title)s [%(id)s].%(ext)s",
	}, o, testURL)
	require.Equal(t, []string{"--", testURL}, want[len(want)-2:])
	require.Equal(t, want[:len(want)-2], got)
}
