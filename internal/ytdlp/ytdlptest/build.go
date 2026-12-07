package ytdlptest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const inputsRoot = "testdata"

var errUnsupportedPath = errors.New("ytdlptest: unsupported path")

func Build(ctx context.Context, dir string) error {
	src := filepath.Join(dir, "src")
	if err := extract(src); err != nil {
		return fmt.Errorf("ytdlptest: %w", err)
	}
	fixtures := filepath.Join(src, "fixtures")
	if strings.Contains(fixtures, "'") {
		return fmt.Errorf("%w %q", errUnsupportedPath, fixtures)
	}
	fake := filepath.Join(src, "fakeytdlp")
	if err := os.WriteFile(filepath.Join(fake, "go.mod"), []byte(fakeModule()), 0o600); err != nil {
		return fmt.Errorf("ytdlptest: %w", err)
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("ytdlptest: %w", err)
	}
	out := filepath.Join(dir, "yt-dlp")
	cmd := exec.CommandContext(ctx, goBin, "build", //nolint:gosec // fixed arguments.
		"-trimpath",
		"-o", out,
		"-ldflags=-X 'main.fixturesDir="+fixtures+"'",
		".")
	cmd.Dir = fake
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

func fakeModule() string {
	return "module fakeytdlp\n\ngo " + strings.TrimPrefix(runtime.Version(), "go") + "\n"
}

func extract(dst string) error {
	return fs.WalkDir(inputs, inputsRoot, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(name, inputsRoot), "/")
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		b, err := fs.ReadFile(inputs, path.Clean(name))
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o600)
	})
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
