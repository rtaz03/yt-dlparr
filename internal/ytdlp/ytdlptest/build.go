package ytdlptest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	errNoSource        = errors.New("ytdlptest: cannot locate source")
	errUnsupportedPath = errors.New("ytdlptest: unsupported path")
)

func Build(ctx context.Context, dir string) error {
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		return errNoSource
	}
	testdata := filepath.Join(filepath.Dir(self), "..", "testdata")
	fixtures, err := filepath.Abs(filepath.Join(testdata, "fixtures"))
	if err != nil {
		return err
	}
	if strings.Contains(fixtures, "'") {
		return fmt.Errorf("%w %q", errUnsupportedPath, fixtures)
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("ytdlptest: %w", err)
	}
	out := filepath.Join(dir, "yt-dlp")
	cmd := exec.CommandContext(ctx, goBin, "build", //nolint:gosec // fixed arguments.
		"-o", out,
		"-ldflags=-X 'main.fixturesDir="+fixtures+"'",
		".")
	cmd.Dir = filepath.Join(testdata, "fakeytdlp")
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ytdlptest: go build: %w\n%s", err, b)
	}
	for _, name := range []string{"ffmpeg", "deno"} {
		if err := os.Symlink("yt-dlp", filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("ytdlptest: %w", err)
		}
	}
	return nil
}

func Main(ctx context.Context, m *testing.M, dir *string) int {
	tmp, err := os.MkdirTemp("", "yt-dlparr-fake-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := Build(ctx, tmp); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	*dir = tmp
	return m.Run()
}

func BuildFake(tb testing.TB) string {
	tb.Helper()
	dir := tb.TempDir()
	require.NoError(tb, Build(tb.Context(), dir))
	return dir
}
