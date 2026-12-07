package cookies

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
)

type Jar struct {
	Dir string
}

func (j Jar) Path(jobID string) string {
	return filepath.Join(j.Dir, jobID+".txt")
}

func (j Jar) safePath(jobID string) (string, error) {
	if _, err := pathsafe.Join(j.Dir, jobID); err != nil {
		return "", err
	}
	return pathsafe.Join(j.Dir, jobID+".txt")
}

func (j Jar) Write(jobID, text string) error {
	path, err := j.safePath(jobID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(j.Dir, dirMode); err != nil {
		return fmt.Errorf("create cookies folder: %w", err)
	}
	if err := os.Chmod(j.Dir, dirMode); err != nil {
		return fmt.Errorf("restrict cookies folder: %w", err)
	}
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
	path, err := j.safePath(jobID)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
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
