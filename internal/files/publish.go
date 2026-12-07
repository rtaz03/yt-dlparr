package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

var (
	errNotRegular = errors.New("is not a regular file")
	errNotFolder  = errors.New("is not a folder")
	errSwapped    = errors.New("was replaced while publishing")
)

var (
	ErrNoFreeName    = errors.New("no free file name up to (999)")
	ErrSidecarExists = errors.New("a file already has the sidecar's name")
)

const maxSuffix = 999

const tempSuffix = ".yt-dlparr-tmp"

const maxTempPrefix = 200

const defaultCopyChunk = 8 << 20

type Publisher struct {
	DataDir   string
	Link      func(oldname, newname string) error
	SyncDir   func(dir string) error
	CopyChunk int64
}

type naming struct {
	name  string
	limit int
	full  error
}

func (n naming) at(i int) string {
	return suffixed(n.name, i)
}

func (p Publisher) Publish(ctx context.Context, staged, stagingDir, saveDir string, progress func(copied, total int64)) (string, error) {
	return p.publish(ctx, staged, stagingDir, saveDir, progress, func(rel string) (naming, error) {
		return naming{name: filepath.Base(rel), limit: maxSuffix, full: ErrNoFreeName}, nil
	})
}

func (p Publisher) PublishSidecar(ctx context.Context, staged, stagingDir, saveDir, mainSaved string) (string, error) {
	return p.publish(ctx, staged, stagingDir, saveDir, nil, func(rel string) (naming, error) {
		main := filepath.FromSlash(mainSaved)
		if !filepath.IsLocal(main) || filepath.Dir(main) != filepath.Dir(rel) {
			return naming{}, fmt.Errorf("%w: %s is not beside %s", ErrNotContained, rel, mainSaved)
		}
		return naming{name: besideName(filepath.Base(main), filepath.Ext(rel)), limit: 1, full: ErrSidecarExists}, nil
	})
}

func (p Publisher) publish(ctx context.Context, staged, stagingDir, saveDir string, progress func(copied, total int64), names func(rel string) (naming, error)) (string, error) {
	if p.CopyChunk <= 0 {
		p.CopyChunk = defaultCopyChunk
	}
	if p.Link == nil {
		p.Link = os.Link
	}
	if p.SyncDir == nil {
		p.SyncDir = syncDir
	}

	info, err := os.Lstat(stagingDir)
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("publish: %w: staging folder %s is not a real folder", ErrNotContained, stagingDir)
	}
	stagingReal, err := Contained(stagingDir, stagingDir)
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	src, err := Contained(stagingDir, staged)
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	rel, err := filepath.Rel(stagingReal, src)
	if err != nil || rel == "." {
		return "", fmt.Errorf("publish: %w: %s is not a file in staging", ErrNotContained, staged)
	}
	nm, err := names(rel)
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	in, opened, err := openRegular(stagingReal, rel)
	if err != nil {
		return "", fmt.Errorf("publish: %s: %w", staged, err)
	}
	defer func() { _ = in.Close() }()

	subdir := filepath.Dir(rel)
	destDir, err := p.makeDestDir(saveDir, subdir)
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	if err := os.Chmod(src, 0o644); err != nil { //nolint:gosec // published files are 0644 by design
		return "", fmt.Errorf("publish: %w", err)
	}

	for n := 1; n <= nm.limit; n++ {
		if err := unchanged(src, opened); err != nil {
			return "", fmt.Errorf("publish: %s: %w", staged, err)
		}
		final := nm.at(n)
		err := p.Link(src, filepath.Join(destDir, final))
		switch {
		case err == nil:
			p.finish(src, destDir)
			return filepath.Join(subdir, final), nil
		case errors.Is(err, syscall.EEXIST):
			continue
		case errors.Is(err, syscall.EXDEV) || linkRefused(err):
			final, err := p.viaTemp(ctx, in, opened.Size(), progress, src, destDir, nm)
			if err != nil {
				return "", fmt.Errorf("publish: %w", err)
			}
			return filepath.Join(subdir, final), nil
		default:
			return "", fmt.Errorf("publish: %w", err)
		}
	}
	return "", fmt.Errorf("publish: %s: %w", rel, nm.full)
}

func openRegular(root, rel string) (*os.File, os.FileInfo, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = r.Close() }()
	before, err := r.Lstat(rel)
	if err != nil {
		return nil, nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, nil, errNotRegular
	}
	f, err := r.Open(rel)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) {
		_ = f.Close()
		return nil, nil, errors.Join(errSwapped, err)
	}
	return f, info, nil
}

func unchanged(path string, opened os.FileInfo) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !os.SameFile(info, opened) {
		return errSwapped
	}
	return nil
}

func (p Publisher) viaTemp(ctx context.Context, in io.Reader, size int64, progress func(copied, total int64), src, destDir string, nm naming) (string, error) {
	tmp, err := copyToTemp(ctx, in, destDir, nm.name, chunked{size: p.CopyChunk, total: size, progress: progress})
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp) }()

	refused := false
	for n := 1; n <= nm.limit; n++ {
		final := nm.at(n)
		dest := filepath.Join(destDir, final)
		if !refused {
			err := p.Link(tmp, dest)
			switch {
			case err == nil:
				_ = os.Remove(tmp)
				p.finish(src, destDir)
				return final, nil
			case errors.Is(err, syscall.EEXIST):
				continue
			case linkRefused(err):
				refused = true
			default:
				return "", err
			}
		}
		reserved, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // dest is contained in the save folder
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := reserved.Close(); err != nil {
			_ = os.Remove(dest)
			return "", err
		}
		if err := os.Rename(tmp, dest); err != nil {
			_ = os.Remove(dest)
			return "", err
		}
		p.finish(src, destDir)
		return final, nil
	}
	return "", nm.full
}

type chunked struct {
	size     int64
	total    int64
	progress func(copied, total int64)
}

func (c chunked) report(copied int64) {
	if c.progress != nil {
		c.progress(copied, c.total)
	}
}

func copyToTemp(ctx context.Context, in io.Reader, destDir, name string, chunk chunked) (path string, err error) {
	out, err := os.CreateTemp(destDir, "."+truncate(name, maxTempPrefix)+".*"+tempSuffix)
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(out.Name())
		}
	}()
	if err = copyChunks(ctx, out, in, chunk); err != nil {
		_ = out.Close()
		return "", err
	}
	if err = out.Sync(); err != nil {
		_ = out.Close()
		return "", err
	}
	if err = out.Close(); err != nil {
		return "", err
	}
	if err = os.Chmod(out.Name(), 0o644); err != nil { //nolint:gosec // published files are 0644 by design
		return "", err
	}
	return out.Name(), nil
}

func copyChunks(ctx context.Context, out io.Writer, in io.Reader, chunk chunked) error {
	var copied int64
	chunk.report(copied)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.CopyN(out, in, chunk.size)
		copied += n
		if n > 0 {
			chunk.report(copied)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (p Publisher) finish(src, destDir string) {
	_ = p.SyncDir(destDir)
	_ = os.Remove(src)
}

func syncDir(dir string) error {
	d, err := os.Open(dir) //nolint:gosec // dir is contained in the save folder
	if err != nil {
		return err
	}
	serr := d.Sync()
	return errors.Join(serr, d.Close())
}

func (p Publisher) makeDestDir(saveDir, subdir string) (string, error) {
	if InCookies(p.DataDir, saveDir) {
		return "", fmt.Errorf("%w: %s", ErrCookiesFolder, saveDir)
	}
	cur := saveDir
	if subdir != "." {
		for part := range strings.SplitSeq(subdir, string(filepath.Separator)) {
			cur = filepath.Join(cur, part)
			resolved, err := Contained(saveDir, cur)
			if err != nil {
				return "", err
			}
			if InCookies(p.DataDir, resolved) {
				return "", fmt.Errorf("%w: %s", ErrCookiesFolder, cur)
			}
			err = os.Mkdir(resolved, 0o755) //nolint:gosec // save folders are shared with media servers, 0755 by design
			switch {
			case err == nil:
				if err := os.Chmod(resolved, 0o755); err != nil { //nolint:gosec // folders are 0755 by design
					return "", err
				}
			case errors.Is(err, os.ErrExist):
				info, err := os.Stat(resolved)
				if err != nil {
					return "", err
				}
				if !info.IsDir() {
					return "", fmt.Errorf("%s %w", cur, errNotFolder)
				}
			default:
				return "", err
			}
		}
	}
	resolved, err := Contained(saveDir, cur)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s %w", cur, errNotFolder)
	}
	return resolved, nil
}

func linkRefused(err error) bool {
	for _, errno := range []syscall.Errno{syscall.EPERM, syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.EMLINK, syscall.ENOSYS} {
		if errors.Is(err, errno) {
			return true
		}
	}
	return false
}

func suffixed(name string, n int) string {
	if n == 1 {
		return name
	}
	ext := filepath.Ext(name)
	if ext == name {
		ext = ""
	}
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
