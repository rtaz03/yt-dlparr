package cookies

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
)

var errBadJobID = errors.New("invalid job ID")

type Jar struct {
	Dir string
}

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

func (j Jar) Path(jobID string) string {
	return filepath.Join(j.Dir, jobID+".txt")
}

func (j Jar) Write(jobID, text string) error {
	if !validJobID(jobID) {
		return errBadJobID
	}
	if err := os.MkdirAll(j.Dir, dirMode); err != nil {
		return fmt.Errorf("create cookies folder: %w", err)
	}
	if err := os.Chmod(j.Dir, dirMode); err != nil {
		return fmt.Errorf("restrict cookies folder: %w", err)
	}
	path := j.Path(jobID)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode) //nolint:gosec // jobID is validated and the folder is the operator's data folder
	if err != nil {
		return fmt.Errorf("create cookies file: %w", err)
	}
	_, werr := f.WriteString(text)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		if rerr := os.Remove(path); rerr != nil {
			err = errors.Join(err, fmt.Errorf("remove partial cookies file: %w", rerr))
		}
		return fmt.Errorf("write cookies file for job %s: %w", jobID, err)
	}
	return nil
}

func (j Jar) Remove(jobID string) error {
	if !validJobID(jobID) {
		return errBadJobID
	}
	if err := os.Remove(j.Path(jobID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove cookies file: %w", err)
	}
	return nil
}

func (j Jar) Sweep() error {
	if err := os.RemoveAll(j.Dir); err != nil {
		return fmt.Errorf("sweep cookies folder: %w", err)
	}
	return nil
}
