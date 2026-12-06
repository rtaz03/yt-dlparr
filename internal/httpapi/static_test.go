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

func TestStaticUIWithoutABuild(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.UI = fstest.MapFS{".gitkeep": {}} })
	w := h.get("/")
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "just build")
}
