package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const audioJob = `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}}`

func TestContentTypeIsChecked(t *testing.T) {
	for _, tt := range []struct {
		contentType string
		status      int
	}{
		{"application/json", http.StatusCreated},
		{"application/json; charset=utf-8", http.StatusCreated},
		{"Application/JSON", http.StatusCreated},
		{"text/plain", http.StatusUnsupportedMediaType},
		{"application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"multipart/form-data; boundary=x", http.StatusUnsupportedMediaType},
		{"", http.StatusUnsupportedMediaType},
		{"application/json;;", http.StatusUnsupportedMediaType},
	} {
		t.Run(tt.contentType, func(t *testing.T) {
			h := newHarness(t)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", strings.NewReader(audioJob))
			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}
			w := h.do(r)
			if tt.status != http.StatusCreated {
				requireProblem(t, w, tt.status)
				assert.Empty(t, h.jobs.createCalls())
				return
			}
			assert.Equal(t, tt.status, w.Code, w.Body.String())
		})
	}
}

func TestCrossOriginWritesAreRefused(t *testing.T) {
	for _, tt := range []struct {
		name    string
		headers map[string]string
		status  int
	}{
		{"same origin", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusCreated},
		{"no browser headers", nil, http.StatusCreated},
		{"cross-site fetch", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"same-site fetch", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"foreign origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"matching origin", map[string]string{"Origin": "http://example.com"}, http.StatusCreated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", strings.NewReader(audioJob))
			r.Header.Set("Content-Type", "application/json")
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			w := h.do(r)
			if tt.status == http.StatusForbidden {
				requireProblem(t, w, tt.status)
				assert.Empty(t, h.jobs.createCalls())
				return
			}
			assert.Equal(t, tt.status, w.Code, w.Body.String())
		})
	}
}

func TestCrossOriginCancelAndDeleteAreRefused(t *testing.T) {
	for _, tt := range []struct{ method, path string }{
		{http.MethodPost, "/api/jobs/" + jobID + "/cancel"},
		{http.MethodDelete, "/api/jobs/" + jobID},
	} {
		t.Run(tt.method, func(t *testing.T) {
			h := newHarness(t)
			h.jobs.jobs[jobID] = sampleJob()
			r := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)
			r.Header.Set("Origin", "https://evil.example")
			requireProblem(t, h.do(r), http.StatusForbidden)
			assert.Empty(t, h.jobs.cancels)
			assert.Empty(t, h.jobs.deletes)
		})
	}
}

func TestAPIResponsesAreNotStored(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.mp3")
	require.NoError(t, os.WriteFile(p, []byte("data"), 0o600))
	h := newHarness(t, func(d *Deps) {
		d.FileRoots = []string{dir}
		d.AllowedHosts = []string{"example.com"}
	})
	h.jobs.paths[jobID+"/"+fileID] = p
	h.jobs.jobs[jobID] = sampleJob()

	for _, path := range []string{
		"/api/info", "/api/jobs", "/api/jobs/" + jobID, "/api/jobs/" + fileID, "/api/nope",
		"/api/jobs/" + jobID + "/files/" + fileID,
	} {
		assert.Equal(t, "no-store", h.get(path).Header().Get("Cache-Control"), path)
	}
	assert.Equal(t, "no-store", h.postJob(audioJob).Header().Get("Cache-Control"), "POST /api/jobs")

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/info", nil)
	r.Host = "evil.example"
	assert.Equal(t, "no-store", requireForbidden(t, h.do(r)).Get("Cache-Control"), "a refused host")

	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", strings.NewReader(audioJob))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	assert.Equal(t, "no-store", requireForbidden(t, h.do(r)).Get("Cache-Control"), "a cross-origin write")

	assert.Equal(t, "no-cache", h.get("/").Header().Get("Cache-Control"))
	assert.Empty(t, h.get("/livez").Header().Get("Cache-Control"))
	s := openStream(t, newHarness(t))
	assert.Equal(t, "no-cache", s.header.Get("Cache-Control"), "/api/events")
}

func TestHostCheck(t *testing.T) {
	allowed := func(d *Deps) { d.AllowedHosts = []string{"yt.example", "nas.local:8080", "[::1]"} }
	for _, tt := range []struct {
		host, path string
		status     int
	}{
		{"yt.example", "/api/info", http.StatusOK},
		{"YT.example:8080", "/api/info", http.StatusOK},
		{"nas.local:8080", "/api/info", http.StatusOK},
		{"nas.local:9090", "/api/info", http.StatusForbidden},
		{"nas.local", "/api/info", http.StatusForbidden},
		{"[::1]:8080", "/api/info", http.StatusOK},
		{"evil.example", "/api/info", http.StatusForbidden},
		{"evil.example", "/", http.StatusForbidden},
		{"evil.example", "/api/nope", http.StatusForbidden},
		{"evil.example", "/livez", http.StatusOK},
		{"evil.example", "/readyz", http.StatusOK},
		{"evil.example", "/readyz/startup", http.StatusOK},
		{"192.168.1.20:8080", "/livez", http.StatusOK},
	} {
		t.Run(tt.host+tt.path, func(t *testing.T) {
			h := newHarness(t, allowed)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)
			r.Host = tt.host
			w := h.do(r)
			if tt.status == http.StatusForbidden {
				requireProblem(t, w, tt.status)
				return
			}
			assert.Equal(t, tt.status, w.Code, w.Body.String())
		})
	}

	t.Run("any host with a star", func(t *testing.T) {
		h := newHarness(t, func(d *Deps) { d.AllowedHosts = []string{"*"} })
		for _, host := range []string{"anything.example", "192.168.1.20:8080", "[::1]:8080"} {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/info", nil)
			r.Host = host
			assert.Equal(t, http.StatusOK, h.do(r).Code, host)
		}
	})

	t.Run("no host when unset", func(t *testing.T) {
		h := newHarness(t, func(d *Deps) { d.AllowedHosts = nil })
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/info", nil)
		r.Host = "anything.example"
		requireProblem(t, h.do(r), http.StatusForbidden)
		r = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/livez", nil)
		r.Host = "anything.example"
		assert.Equal(t, http.StatusOK, h.do(r).Code)
	})
}

func TestBodyLimit(t *testing.T) {
	const limit = 262144
	big := `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}, "cookies": "` + strings.Repeat("a", limit) + `"}`

	t.Run("declared length over the limit", func(t *testing.T) {
		h := newHarness(t)
		w := h.postJob(big)
		requireProblem(t, w, http.StatusRequestEntityTooLarge)
		assert.Empty(t, h.jobs.createCalls())
	})
	t.Run("unknown length over the limit", func(t *testing.T) {
		h := newHarness(t)
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", io.MultiReader(strings.NewReader(big)))
		r.ContentLength = -1
		r.Header.Set("Content-Type", "application/json")
		w := h.do(r)
		requireProblem(t, w, http.StatusRequestEntityTooLarge)
		assert.Empty(t, h.jobs.createCalls())
	})
	t.Run("default limit on other routes", func(t *testing.T) {
		h := newHarness(t)
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/info", strings.NewReader(strings.Repeat("a", 16385)))
		requireProblem(t, h.do(r), http.StatusRequestEntityTooLarge)
	})
	t.Run("at the limit", func(t *testing.T) {
		h := newHarness(t)
		body := `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}, "cookies": "`
		body += strings.Repeat("a", limit-len(body)-2) + `"}`
		require.Len(t, body, limit)
		w := h.postJob(body)
		p := requireProblem(t, w, http.StatusBadRequest)
		assert.Contains(t, p.Fields, "cookies")
	})
}

func TestRequiresReady(t *testing.T) {
	notReady := func(d *Deps) {
		d.Ready = append(d.Ready, ReadyCheck{Name: "shutdown", Check: func(context.Context) error { return errors.New("shutting down") }})
	}
	h := newHarness(t, notReady)
	w := h.postJob(audioJob)
	requireProblem(t, w, http.StatusServiceUnavailable)
	assert.Equal(t, "5", w.Header().Get("Retry-After"))
	assert.Empty(t, h.jobs.createCalls())

	assert.Equal(t, http.StatusOK, h.get("/api/jobs").Code)
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	cleared bool
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	if t.IsZero() {
		d.cleared = true
	}
	return nil
}

func TestStreamingRoutesClearTheWriteDeadline(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.mp3")
	require.NoError(t, os.WriteFile(p, []byte("data"), 0o600))
	h := newHarness(t, func(d *Deps) { d.FileRoots = []string{dir} })
	h.jobs.paths[jobID+"/"+fileID] = p

	for path, want := range map[string]bool{
		"/api/jobs/" + jobID + "/files/" + fileID: true,
		"/api/jobs": false,
		"/":         false,
	} {
		w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		h.handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, want, w.cleared, path)
	}
}

const (
	wantPolicy     = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"
	wantPagePolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'nonce-" + testNonce + "'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"
)

var wantSecurityHeaders = map[string]string{
	"X-Content-Type-Options":       "nosniff",
	"Referrer-Policy":              "no-referrer",
	"X-Frame-Options":              "DENY",
	"Cross-Origin-Opener-Policy":   "same-origin",
	"Cross-Origin-Resource-Policy": "same-origin",
	"Permissions-Policy":           "accelerometer=(), browsing-topics=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), hid=(), magnetometer=(), microphone=(), midi=(), payment=(), serial=(), usb=()",
}

func assertSecurityHeaders(t *testing.T, header http.Header, route, policy string) {
	t.Helper()
	assert.Equal(t, []string{policy}, header.Values("Content-Security-Policy"), "Content-Security-Policy on %s", route)
	for name, want := range wantSecurityHeaders {
		assert.Equal(t, []string{want}, header.Values(name), "%s on %s", name, route)
	}
	assert.Empty(t, header.Values("Strict-Transport-Security"), route)
}

func TestEveryResponseSetsTheSecurityHeaders(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.mp3")
	require.NoError(t, os.WriteFile(p, []byte("data"), 0o600))
	h := newHarness(t, func(d *Deps) {
		d.FileRoots = []string{dir}
		d.AllowedHosts = []string{"example.com"}
	})
	h.jobs.paths[jobID+"/"+fileID] = p

	for _, path := range []string{"/", "/index.html", "/downloads"} {
		assertSecurityHeaders(t, h.get(path).Header(), path, wantPagePolicy)
	}
	for _, path := range []string{
		"/assets/app.js",
		"/api/info", "/api/jobs", "/api/nope", "/api/jobs/" + jobID + "/files/" + fileID,
		"/livez", "/readyz",
	} {
		assertSecurityHeaders(t, h.get(path).Header(), path, wantPolicy)
	}

	assertSecurityHeaders(t, h.postJob(audioJob).Header(), "POST /api/jobs", wantPolicy)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/info", nil)
	r.Host = "evil.example"
	assertSecurityHeaders(t, requireForbidden(t, h.do(r)), "a refused host", wantPolicy)

	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", strings.NewReader(audioJob))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	assertSecurityHeaders(t, requireForbidden(t, h.do(r)), "a cross-origin write", wantPolicy)

	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/downloads", nil)
	assertSecurityHeaders(t, h.do(r).Header(), "POST to the UI", wantPolicy)

	s := openStream(t, newHarness(t))
	require.Equal(t, http.StatusOK, s.status)
	assertSecurityHeaders(t, s.header, "/api/events", wantPolicy)
}

func requireForbidden(t *testing.T, w *httptest.ResponseRecorder) http.Header {
	t.Helper()
	requireProblem(t, w, http.StatusForbidden)
	return w.Header()
}
