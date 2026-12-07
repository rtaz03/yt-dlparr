package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

var ErrNotContained = errors.New("path is outside its folder")

func Contained(root, path string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(rootAbs, path)
	}
	resolved, err := resolve(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	if !pathsafe.Within(rootReal, resolved) {
		return "", fmt.Errorf("%w: %s", ErrNotContained, path)
	}
	return resolved, nil
}

func resolve(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if _, lerr := os.Lstat(path); lerr == nil {
		return "", fmt.Errorf("%w: dangling symlink %s", ErrNotContained, path)
	}
	parent := filepath.Dir(path)
	if parent == path {
		return "", err
	}
	realParent, err := resolve(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(realParent, filepath.Base(path)), nil
}

var ErrCookiesFolder = errors.New("path is in the cookies folder")

const cookiesFolder = "cookies"

func InCookies(dataDir, path string) bool {
	if dataDir == "" {
		return false
	}
	cookies, err := realPath(filepath.Join(dataDir, cookiesFolder))
	if err != nil {
		return true
	}
	p, err := realPath(path)
	if err != nil {
		return true
	}
	return pathsafe.Within(cookies, p)
}

func realPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return resolve(abs)
}
