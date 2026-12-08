package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

const maxFileDownloads = 64

var errNotServable = errors.New("httpapi: file is outside every file root or not a regular file")

func (s *server) GetJobFile(w http.ResponseWriter, r *http.Request, jobID api.JobId, fileID api.FileId) {
	v, err := viewerFrom(r.Context())
	if err != nil {
		s.hooks.responseError(w, r, err)
		return
	}
	select {
	case s.downloads <- struct{}{}:
		defer func() { <-s.downloads }()
	default:
		writeUnavailable(w, r, s.retryAfter, errTooManyDownloads)
		return
	}
	p, err := s.jobs.FilePath(r.Context(), v, jobID.String(), fileID.String())
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, errNoFile)
		return
	case errors.Is(err, jobs.ErrMissing):
		writeMissing(w, r)
		return
	case err != nil:
		s.hooks.responseError(w, r, err)
		return
	}

	f, err := openContained(s.fileRoots(jobID.String()), s.dataDir, p)
	if err != nil {
		s.hooks.log.WarnContext(r.Context(), "file not served", slog.String(logattr.JobID, jobID.String()), slog.Any(logattr.Err, err))
		writeMissing(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		writeMissing(w, r)
		return
	}
	name := filepath.Base(p)
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Time{}); err != nil {
		s.log.WarnContext(r.Context(), "download read deadline not cleared", slog.Any(logattr.Err, err))
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", contentDisposition(name))
	http.ServeContent(&rollingDeadline{ResponseWriter: w, rc: rc, now: s.now, window: s.fileWindow}, r, name, info.ModTime(), f)
}

type rollingDeadline struct {
	http.ResponseWriter
	rc     *http.ResponseController
	now    func() time.Time
	window time.Duration
}

func (d *rollingDeadline) Write(b []byte) (int, error) {
	if err := d.rc.SetWriteDeadline(d.now().Add(d.window)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	return d.ResponseWriter.Write(b)
}

func (d *rollingDeadline) Unwrap() http.ResponseWriter { return d.ResponseWriter }

func writeMissing(w http.ResponseWriter, r *http.Request) {
	p := problem(r.Context(), http.StatusGone, errFileMissing)
	p.Type, p.Title = typeMissing, "File missing"
	writeJSONProblem(w, http.StatusGone, p)
}

func (s *server) fileRoots(jobID string) []string {
	if s.staging == "" {
		return s.roots
	}
	own, err := pathsafe.Join(s.staging, jobID)
	if err != nil {
		return s.roots
	}
	return append([]string{own}, s.roots...)
}

func openContained(roots []string, dataDir, p string) (*os.File, error) {
	if files.InCookies(dataDir, p) {
		return nil, files.ErrCookiesFolder
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		resolved, err := files.Contained(root, p)
		if err != nil || files.InCookies(dataDir, resolved) {
			continue
		}
		realRoot, err := files.Contained(root, root)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(realRoot, resolved)
		if err != nil || rel == "." {
			continue
		}
		return os.OpenInRoot(realRoot, rel)
	}
	return nil, errNotServable
}

func contentDisposition(name string) string {
	var fallback, encoded strings.Builder
	for _, c := range name {
		switch {
		case c < 0x20 || c == 0x7f || c > 0x7e || c == '"' || c == '\\':
			fallback.WriteByte('_')
		default:
			fallback.WriteRune(c)
		}
	}
	for _, b := range []byte(name) {
		if isAttrChar(b) {
			encoded.WriteByte(b)
		} else {
			fmt.Fprintf(&encoded, "%%%02X", b)
		}
	}
	return `attachment; filename="` + fallback.String() + `"; filename*=UTF-8''` + encoded.String()
}

func isAttrChar(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("!#$&+-.^_`|~", b) >= 0
}
