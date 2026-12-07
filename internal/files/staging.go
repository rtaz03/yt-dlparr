package files

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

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
