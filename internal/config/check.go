package config

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

var (
	errNotFolder    = errors.New("is not a folder")
	errNoVersion    = errors.New("printed no version")
	errOverlapsData = errors.New("must not be the data folder, contain it or sit inside it")
	errOverlapsSave = errors.New("must not be a save folder, contain one or sit inside one")
	errHoldsData    = errors.New("must not be the data folder, contain it or sit inside its cookies folder")
)

type Tools struct {
	YtDlp, Ffmpeg, Deno                      string
	YtDlpVersion, FfmpegVersion, DenoVersion string
}

func Check(
	ctx context.Context,
	c Config,
	lookPath func(string) (string, error),
	version func(ctx context.Context, bin string, args ...string) (string, error),
) (Tools, error) {
	var errs []error
	folders := []struct{ env, path string }{
		{"YTDLPARR_DATA_DIR", c.DataDir},
		{"YTDLPARR_VIDEO_DIR", c.VideoDir},
		{"YTDLPARR_AUDIO_DIR", c.AudioDir},
	}
	ok := map[string]bool{}
	for _, d := range folders {
		if d.path == "" {
			continue
		}
		if err := CheckFolder(d.path); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", d.env, err))
			continue
		}
		ok[d.env] = true
	}
	if ok[folders[0].env] {
		for _, d := range folders[1:] {
			if ok[d.env] && overlaps(c.DataDir, d.path) {
				errs = append(errs, fmt.Errorf("%s: %w", d.env, errOverlapsData))
			}
		}
		if err := checkStaging(c, ok[folders[1].env], ok[folders[2].env]); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", stagingDirEnv, err))
		}
	}

	var t Tools
	for _, b := range []struct {
		name    string
		args    []string
		path    *string
		version *string
	}{
		{"yt-dlp", []string{"--version"}, &t.YtDlp, &t.YtDlpVersion},
		{"ffmpeg", []string{"-version"}, &t.Ffmpeg, &t.FfmpegVersion},
		{"deno", []string{"--version"}, &t.Deno, &t.DenoVersion},
	} {
		path, v, err := checkTool(ctx, b.name, b.args, c.Timings.VersionCheck, lookPath, version)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		*b.path = path
		*b.version = versionToken(v)
	}
	if err := errors.Join(errs...); err != nil {
		return Tools{}, err
	}
	return t, nil
}

func CheckFolder(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("folder %s: %w", dir, pathErr(err))
	}
	if !info.IsDir() {
		return fmt.Errorf("%s %w", dir, errNotFolder)
	}
	f, err := os.CreateTemp(dir, ".yt-dlparr-probe-*")
	if err != nil {
		return fmt.Errorf("folder %s is not writable: %w", dir, pathErr(err))
	}
	name := f.Name()
	cerr := f.Close()
	rerr := os.Remove(name)
	if err := errors.Join(cerr, rerr); err != nil {
		return fmt.Errorf("folder %s: probe file: %w", dir, err)
	}
	return nil
}

func checkStaging(c Config, videoOK, audioOK bool) error {
	staging, err := realPath(c.StagingDir)
	if err != nil {
		return fmt.Errorf("folder %s: %w", c.StagingDir, pathErr(err))
	}
	for _, save := range []struct {
		path string
		ok   bool
	}{{c.VideoDir, videoOK}, {c.AudioDir, audioOK}} {
		if save.ok && overlapsReal(staging, save.path) {
			return errOverlapsSave
		}
	}
	data, err := realDir(c.DataDir)
	if err != nil {
		return fmt.Errorf("folder %s: %w", c.DataDir, pathErr(err))
	}
	if pathsafe.Within(staging, data) || pathsafe.Within(filepath.Join(data, "cookies"), staging) {
		return errHoldsData
	}
	if err := makeFolder(c.StagingDir); err != nil {
		return err
	}
	return CheckFolder(c.StagingDir)
}

func makeFolder(dir string) error {
	err := os.Mkdir(dir, 0o755) //nolint:gosec // folders are 0755 by design
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("folder %s: %w", dir, pathErr(err))
	}
	return os.Chmod(dir, 0o755) //nolint:gosec // folders are 0755 by design
}

func overlapsReal(resolved, dir string) bool {
	rd, err := realDir(dir)
	if err != nil {
		return true
	}
	return pathsafe.Within(resolved, rd) || pathsafe.Within(rd, resolved)
}

func realPath(dir string) (string, error) {
	p, err := realDir(dir)
	if !errors.Is(err, fs.ErrNotExist) {
		return p, err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(abs)), nil
}

func overlaps(a, b string) bool {
	ra, err := realDir(a)
	if err != nil {
		return true
	}
	rb, err := realDir(b)
	if err != nil {
		return true
	}
	return pathsafe.Within(ra, rb) || pathsafe.Within(rb, ra)
}

func realDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func pathErr(err error) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err
	}
	return err
}

func checkTool(
	ctx context.Context,
	name string,
	args []string,
	timeout time.Duration,
	lookPath func(string) (string, error),
	version func(ctx context.Context, bin string, args ...string) (string, error),
) (path, firstLine string, err error) {
	p, err := lookPath(name)
	if err != nil {
		return "", "", fmt.Errorf("%s not found on PATH: %w", name, err)
	}
	if p, err = filepath.Abs(p); err != nil {
		return "", "", fmt.Errorf("%s: %w", name, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := version(ctx, p, args...)
	if err != nil {
		return "", "", fmt.Errorf("%s %s failed: %w", name, strings.Join(args, " "), err)
	}
	firstLine, _, _ = strings.Cut(strings.TrimSpace(out), "\n")
	firstLine = strings.TrimSpace(firstLine)
	if firstLine == "" {
		return "", "", fmt.Errorf("%s %s %w", name, strings.Join(args, " "), errNoVersion)
	}
	return p, firstLine, nil
}

func RunVersion(ctx context.Context, bin string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, bin, args...).Output() //nolint:gosec // bin comes from exec.LookPath for a fixed name and args are constants
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func versionToken(line string) string {
	for f := range strings.FieldsSeq(line) {
		if f[0] >= '0' && f[0] <= '9' {
			return f
		}
	}
	return line
}
