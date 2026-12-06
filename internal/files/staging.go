package files

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Staging struct {
	Root string
}

var errBadJobID = errors.New("invalid job ID")

func validJobID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case (c == '-' || c == '_') && i > 0:
		default:
			return false
		}
	}
	return true
}

func (s Staging) Create(jobID string) (string, error) {
	if !validJobID(jobID) {
		return "", fmt.Errorf("%w: %q", errBadJobID, jobID)
	}
	if err := mkdirAll0755(s.Root); err != nil {
		return "", err
	}
	dir := filepath.Join(s.Root, jobID)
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
	if !validJobID(jobID) {
		return fmt.Errorf("%w: %q", errBadJobID, jobID)
	}
	return os.RemoveAll(filepath.Join(s.Root, jobID))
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
