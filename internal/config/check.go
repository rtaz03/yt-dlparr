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
)

var (
	errNotFolder    = errors.New("is not a folder")
	errNoVersion    = errors.New("printed no version")
	errOverlapsData = errors.New("must not be the data folder, contain it or sit inside it")
)

type Tools struct {
	YtDlp, Ffmpeg, Deno                      string
	YtDlpVersion, FfmpegVersion, DenoVersion string
}

var versionTimeout = 30 * time.Second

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
		path, v, err := checkTool(ctx, b.name, b.args, lookPath, version)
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

func overlaps(a, b string) bool {
	ra, err := realDir(a)
	if err != nil {
		return true
	}
	rb, err := realDir(b)
	if err != nil {
		return true
	}
	return inside(ra, rb) || inside(rb, ra)
}

func realDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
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
