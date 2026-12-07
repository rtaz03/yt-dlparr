package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStaticUI(t *testing.T) {
	h := newHarness(t)
	const index = "<!doctype html><title>yt-dlparr</title>"

	for path, want := range map[string]string{
		"/":                index,
		"/index.html":      index,
		"/downloads":       index,
		"/some/deep/route": index,
		"/assets/app.js":   "console.log(1)",
		"/assets/gone.js":  index,
	} {
		w := h.get(path)
		require.Equal(t, http.StatusOK, w.Code, path)
		assert.Equal(t, want, w.Body.String(), path)
	}
	assert.Contains(t, h.get("/").Header().Get("Content-Type"), "text/html")
	assert.Contains(t, h.get("/assets/app.js").Header().Get("Content-Type"), "javascript")
	assert.Equal(t, "no-cache", h.get("/").Header().Get("Cache-Control"))

	head := h.do(httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/downloads", nil))
	assert.Equal(t, http.StatusOK, head.Code)

	post := h.do(httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/downloads", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, post.Code)
	assert.Equal(t, "GET, HEAD", post.Header().Get("Allow"))
}

func TestStaticUIRootAssetTypes(t *testing.T) {
	assets := fstest.MapFS{
		"index.html":              {Data: []byte("<!doctype html><title>yt-dlparr</title>")},
		"third-party-notices.txt": {Data: []byte("Name: react\n")},
		"favicon.svg":             {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		"favicon.ico":             {Data: []byte("\x00\x00\x01\x00\x01\x00")},
		"apple-touch-icon.png":    {Data: []byte("\x89PNG\r\n\x1a\n")},
		"icon-512.png":            {Data: []byte("\x89PNG\r\n\x1a\n")},
		"og-image.png":            {Data: []byte("\x89PNG\r\n\x1a\n")},
		"manifest.webmanifest":    {Data: []byte(`{"name": "yt-dlparr"}`)},
	}
	h := newHarness(t, func(d *Deps) { d.UI = assets })
	notices := h.get("/third-party-notices.txt")

	for path, want := range map[string]string{
		"/favicon.svg":          "image/svg+xml",
		"/favicon.ico":          "image/x-icon",
		"/apple-touch-icon.png": "image/png",
		"/icon-512.png":         "image/png",
		"/og-image.png":         "image/png",
		"/manifest.webmanifest": "application/manifest+json",
	} {
		w := h.get(path)
		require.Equal(t, http.StatusOK, w.Code, path)
		assert.Equal(t, string(assets[path[1:]].Data), w.Body.String(), path)
		assert.Equal(t, want, w.Header().Get("Content-Type"), path)
		assert.Equal(t, notices.Header().Get("Cache-Control"), w.Header().Get("Cache-Control"), path)
	}
}

func TestStaticUIWithoutABuild(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.UI = fstest.MapFS{".gitkeep": {}} })
	w := h.get("/")
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "just build")
}
