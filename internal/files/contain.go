package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
	if !within(rootReal, resolved) {
		return "", fmt.Errorf("%w: %s", ErrNotContained, path)
	}
	return resolved, nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
	return within(cookies, p)
}

func realPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return resolve(abs)
}
