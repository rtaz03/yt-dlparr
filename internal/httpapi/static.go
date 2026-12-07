package httpapi

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const errNoUIBuild ytdlp.UserError = "The web UI isn't built. Run just build."

var errNotSeekable = errors.New("httpapi: UI file is not seekable")

var uiContentTypes = map[string]string{
	".ico":         "image/x-icon",
	".webmanifest": "application/manifest+json",
}

func staticUI(ui fs.FS, newNonce func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || !isFile(ui, name) {
			name = "index.html"
		}
		serve := serveFile
		if name == "index.html" {
			serve = func(w http.ResponseWriter, r *http.Request, ui fs.FS, name string) error {
				return servePage(w, r, ui, name, newNonce)
			}
		}
		if err := serve(w, r, ui, name); err != nil {
			w.Header().Del("Cache-Control")
			http.Error(w, string(errNoUIBuild), http.StatusNotFound)
		}
	})
}

func isFile(ui fs.FS, name string) bool {
	if ui == nil {
		return false
	}
	info, err := fs.Stat(ui, name)
	return err == nil && info.Mode().IsRegular()
}

func servePage(w http.ResponseWriter, r *http.Request, ui fs.FS, name string, newNonce func() string) error {
	if ui == nil {
		return fs.ErrNotExist
	}
	page, err := fs.ReadFile(ui, name)
	if err != nil {
		return err
	}
	nonce := newNonce()
	page = bytes.ReplaceAll(page, []byte(noncePlaceholder), []byte(nonce))
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", pagePolicy(nonce))
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(page))
	return nil
}

func serveFile(w http.ResponseWriter, r *http.Request, ui fs.FS, name string) error {
	if ui == nil {
		return fs.ErrNotExist
	}
	f, err := ui.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		return errNotSeekable
	}
	if ct, ok := uiContentTypes[path.Ext(name)]; ok {
		w.Header().Set("Content-Type", ct)
	}
	var mod time.Time
	if info, err := f.Stat(); err == nil {
		mod = info.ModTime()
	}
	http.ServeContent(w, r, name, mod, rs)
	return nil
}
