package files

import (
	"context"
	"crypto/rand"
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
	RootLink  func(root *os.Root, oldname, newname string) error
	SyncDir   func(dir string) error
	CopyChunk int64
	Modes     Modes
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
	if p.RootLink == nil {
		p.RootLink = (*os.Root).Link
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

	if InCookies(p.DataDir, saveDir) {
		return "", fmt.Errorf("publish: %w: %s", ErrCookiesFolder, saveDir)
	}
	saveReal, err := Contained(saveDir, saveDir)
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	root, err := os.OpenRoot(saveReal)
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	defer func() { _ = root.Close() }()

	d := dest{root: root, real: saveReal, subdir: filepath.Dir(rel)}
	if err := p.makeDestDir(d); err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	if err := in.Chmod(p.Modes.file()); err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	if err := unchanged(src, opened); err != nil {
		return "", fmt.Errorf("publish: %s: %w", staged, err)
	}

	final, err := p.viaLink(src, opened, d, nm)
	if errors.Is(err, errLinkUnavailable) {
		final, err = p.viaTemp(ctx, in, opened.Size(), progress, src, d, nm)
	}
	if err != nil {
		return "", fmt.Errorf("publish: %w", err)
	}
	return filepath.Join(d.subdir, final), nil
}

var errLinkUnavailable = errors.New("hard links unavailable")

type dest struct {
	root   *os.Root
	real   string
	subdir string
}

func (d dest) path(name string) string {
	return filepath.Join(d.subdir, name)
}

func (d dest) tempName(name string) string {
	return "." + truncate(name, maxTempPrefix) + "." + rand.Text() + tempSuffix
}

func (p Publisher) viaLink(src string, opened os.FileInfo, d dest, nm naming) (string, error) {
	tmp := d.tempName(nm.name)
	err := p.Link(src, filepath.Join(d.real, tmp))
	switch {
	case err == nil:
	case errors.Is(err, syscall.EXDEV) || linkRefused(err):
		return "", errLinkUnavailable
	default:
		return "", err
	}
	defer func() { _ = d.root.Remove(tmp) }()
	linked, err := d.root.Lstat(tmp)
	if err != nil {
		return "", err
	}
	if !linked.Mode().IsRegular() || !os.SameFile(linked, opened) {
		return "", errSwapped
	}
	for n := 1; n <= nm.limit; n++ {
		final := nm.at(n)
		err := p.RootLink(d.root, tmp, d.path(final))
		switch {
		case err == nil:
			_ = d.root.Remove(tmp)
			p.finish(src, d)
			return final, nil
		case errors.Is(err, syscall.EEXIST):
			continue
		case errors.Is(err, syscall.EXDEV) || linkRefused(err):
			return "", errLinkUnavailable
		default:
			return "", err
		}
	}
	return "", nm.full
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

func (p Publisher) viaTemp(ctx context.Context, in io.Reader, size int64, progress func(copied, total int64), src string, d dest, nm naming) (string, error) {
	tmp, err := copyToTemp(ctx, in, d, nm.name, p.Modes.file(), chunked{size: p.CopyChunk, total: size, progress: progress})
	if err != nil {
		return "", err
	}
	defer func() { _ = d.root.Remove(tmp) }()

	refused := false
	for n := 1; n <= nm.limit; n++ {
		final := nm.at(n)
		dest := d.path(final)
		if !refused {
			err := p.RootLink(d.root, tmp, dest)
			switch {
			case err == nil:
				_ = d.root.Remove(tmp)
				p.finish(src, d)
				return final, nil
			case errors.Is(err, syscall.EEXIST):
				continue
			case linkRefused(err):
				refused = true
			default:
				return "", err
			}
		}
		reserved, err := d.root.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, p.Modes.file())
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := reserved.Close(); err != nil {
			_ = d.root.Remove(dest)
			return "", err
		}
		if err := d.root.Rename(tmp, dest); err != nil {
			_ = d.root.Remove(dest)
			return "", err
		}
		p.finish(src, d)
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

func copyToTemp(ctx context.Context, in io.Reader, d dest, name string, mode os.FileMode, chunk chunked) (_ string, err error) {
	path := d.path(d.tempName(name))
	out, err := d.root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = d.root.Remove(path)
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
	if err = d.root.Chmod(path, mode); err != nil {
		return "", err
	}
	return path, nil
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

func (p Publisher) finish(src string, d dest) {
	_ = p.SyncDir(filepath.Join(d.real, d.subdir))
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

func (p Publisher) makeDestDir(d dest) error {
	cur := "."
	if d.subdir != "." {
		for part := range strings.SplitSeq(d.subdir, string(filepath.Separator)) {
			cur = filepath.Join(cur, part)
			if InCookies(p.DataDir, filepath.Join(d.real, cur)) {
				return fmt.Errorf("%w: %s", ErrCookiesFolder, cur)
			}
			err := d.root.Mkdir(cur, 0o755)
			switch {
			case err == nil:
				if err := d.root.Chmod(cur, p.Modes.dir()); err != nil {
					return err
				}
			case errors.Is(err, os.ErrExist):
			default:
				return err
			}
			if err := isFolder(d.root, cur); err != nil {
				return err
			}
		}
	}
	return isFolder(d.root, cur)
}

func isFolder(root *os.Root, name string) error {
	info, err := root.Stat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s %w", name, errNotFolder)
	}
	return nil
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
