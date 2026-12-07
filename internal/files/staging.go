package files

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

type Staging struct {
	Root string
}

func (s Staging) Create(jobID string) (string, error) {
	dir, err := pathsafe.Join(s.Root, jobID)
	if err != nil {
		return "", err
	}
	if err := mkdirAll0755(s.Root); err != nil {
		return "", err
	}
	if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // folders are 0755 by design
		return "", err
	}
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // folders are 0755 by design
		_ = os.Remove(dir)
		return "", err
	}
	return dir, nil
}

func (s Staging) Remove(jobID string) error {
	dir, err := pathsafe.Join(s.Root, jobID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func mkdirAll0755(dir string) error {
	dir = filepath.Clean(dir)
	if info, err := os.Stat(dir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s %w", dir, errNotFolder)
		}
		return nil
	}
	if parent := filepath.Dir(dir); parent != dir {
		if err := mkdirAll0755(parent); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // folders are 0755 by design
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return err
	}
	return os.Chmod(dir, 0o755) //nolint:gosec // folders are 0755 by design
}

var (
	errStrayInJob   = errors.New("path is in a job's staging folder")
	errStrayTooDeep = errors.New("path is deeper than the template's folders")
	errStrayExt     = errors.New("path has another extension than the job's file")
)

func (s Staging) RemoveStray(path string, maxFolders int, exts []string) error {
	rootAbs, err := filepath.Abs(s.Root)
	if err != nil {
		return err
	}
	rel, err := strayRel(rootAbs, path)
	if err != nil {
		return err
	}
	slashed := filepath.ToSlash(rel)
	if first, _, _ := strings.Cut(slashed, "/"); jobIDName(first) {
		return fmt.Errorf("%w: %s", errStrayInJob, path)
	}
	if strings.Count(slashed, "/") > maxFolders {
		return fmt.Errorf("%w: %s", errStrayTooDeep, path)
	}
	if !slices.ContainsFunc(exts, func(ext string) bool { return strings.EqualFold(filepath.Ext(rel), ext) }) {
		return fmt.Errorf("%w: %s", errStrayExt, path)
	}
	root, err := os.OpenRoot(rootAbs)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := root.Remove(rel); err != nil {
		return err
	}
	for dir := filepath.Dir(rel); dir != "."; dir = filepath.Dir(dir) {
		if root.Remove(dir) != nil {
			break
		}
	}
	return nil
}

func strayRel(rootAbs, path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%w: %s", ErrNotContained, path)
	}
	path = filepath.Clean(path)
	roots := []string{rootAbs}
	if resolved, err := filepath.EvalSymlinks(rootAbs); err == nil && resolved != rootAbs {
		roots = append(roots, resolved)
	}
	for _, r := range roots {
		if rel, err := filepath.Rel(r, path); err == nil && rel != "." && filepath.IsLocal(rel) {
			return rel, nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrNotContained, path)
}
