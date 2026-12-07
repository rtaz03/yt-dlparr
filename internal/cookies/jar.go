package cookies

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

const (
	dirMode  = 0o700
	fileMode = 0o600

	placeholder = "<cookies>"
)

type Jar struct {
	Dir string
}

func (j Jar) Path(jobID string) (string, error) {
	return j.safePath(jobID)
}

func (j Jar) safePath(jobID string) (string, error) {
	if _, err := pathsafe.Join(j.Dir, jobID); err != nil {
		return "", err
	}
	return pathsafe.Join(j.Dir, jobID+".txt")
}

type pathlessError struct {
	msg   string
	cause error
}

func (e pathlessError) Error() string { return e.msg }

func (e pathlessError) Unwrap() error { return e.cause }

func (j Jar) hidePaths(err error) error {
	if err == nil {
		return nil
	}
	var paths []string
	causes := collectPaths(err, &paths)
	msg := err.Error()
	if j.Dir != "" {
		msg = strings.ReplaceAll(msg, j.Dir, placeholder)
	}
	for _, p := range paths {
		if p != "" {
			msg = strings.ReplaceAll(msg, p, placeholder)
		}
	}
	return pathlessError{msg: msg, cause: errors.Join(causes...)}
}

func collectPaths(err error, paths *[]string) []error {
	if pe, ok := err.(*fs.PathError); ok { //nolint:errorlint // walks the tree itself to reach every path
		*paths = append(*paths, pe.Path)
		return []error{pe.Err}
	}
	if le, ok := err.(*os.LinkError); ok { //nolint:errorlint // walks the tree itself to reach every path
		*paths = append(*paths, le.Old, le.New)
		return []error{le.Err}
	}
	switch u := err.(type) { //nolint:errorlint // walks the tree itself to reach every path
	case interface{ Unwrap() []error }:
		var out []error
		for _, e := range u.Unwrap() {
			out = append(out, collectPaths(e, paths)...)
		}
		return out
	case interface{ Unwrap() error }:
		return collectPaths(u.Unwrap(), paths)
	}
	return []error{err}
}

func (j Jar) Write(jobID, text string) error {
	return j.hidePaths(j.write(jobID, text))
}

func (j Jar) write(jobID, text string) error {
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
	return j.hidePaths(j.remove(jobID))
}

func (j Jar) remove(jobID string) error {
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
	return j.hidePaths(j.sweep())
}

func (j Jar) sweep() error {
	if err := os.RemoveAll(j.Dir); err != nil {
		return fmt.Errorf("sweep cookies folder: %w", err)
	}
	return nil
}
