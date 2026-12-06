package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLivez(t *testing.T) {
	failing := func(d *Deps) {
		d.Ready = ReadyChecks{{Name: "startup", Check: func(context.Context) error { return errors.New("starting") }}}
	}
	h := newHarness(t, failing)
	w := h.get("/livez")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/plain", w.Header().Get("Content-Type"))
	assert.Equal(t, "ok", w.Body.String())

	head := h.do(httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/livez", nil))
	assert.Equal(t, http.StatusOK, head.Code)
}

type switchCheck struct{ err atomic.Pointer[error] }

func (s *switchCheck) set(err error) { s.err.Store(&err) }

func (s *switchCheck) check(context.Context) error {
	if p := s.err.Load(); p != nil {
		return *p
	}
	return nil
}

func readinessHarness(t *testing.T) (*harness, map[string]*switchCheck) {
	t.Helper()
	checks := map[string]*switchCheck{"startup": {}, "shutdown": {}, "folders": {}}
	h := newHarness(t, func(d *Deps) {
		d.Ready = ReadyChecks{
			{Name: "startup", Check: checks["startup"].check},
			{Name: "shutdown", Check: checks["shutdown"].check},
			{Name: "folders", Check: checks["folders"].check},
		}
	})
	return h, checks
}

func TestReadyz(t *testing.T) {
	h, checks := readinessHarness(t)

	w := h.get("/readyz")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/plain", w.Header().Get("Content-Type"))
	assert.Equal(t, "ok", w.Body.String())

	w = h.get("/readyz?verbose")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "[+]startup ok\n[+]shutdown ok\n[+]folders ok\nreadyz check passed\n", w.Body.String())

	head := h.do(httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/readyz", nil))
	assert.Equal(t, http.StatusOK, head.Code)

	for _, tt := range []struct {
		name, check, reason string
	}{
		{"before startup", "startup", "starting"},
		{"after shutdown starts", "shutdown", "shutting down"},
		{"a folder becomes unwritable", "folders", "YTDLPARR_AUDIO_DIR is not writable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checks[tt.check].set(errors.New(tt.reason))
			t.Cleanup(func() { checks[tt.check].set(nil) })

			w := h.get("/readyz")
			require.Equal(t, http.StatusServiceUnavailable, w.Code)
			assert.Equal(t, "5", w.Header().Get("Retry-After"))
			assert.Equal(t, "text/plain", w.Header().Get("Content-Type"))
			assert.Contains(t, w.Body.String(), "[-]"+tt.check+" failed: "+tt.reason+"\n")
			assert.Contains(t, w.Body.String(), "readyz check failed\n")

			head := h.do(httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/readyz", nil))
			assert.Equal(t, http.StatusServiceUnavailable, head.Code)

			one := h.get("/readyz/" + tt.check)
			require.Equal(t, http.StatusServiceUnavailable, one.Code)
			assert.Equal(t, "5", one.Header().Get("Retry-After"))
			assert.Equal(t, "[-]"+tt.check+" failed: "+tt.reason+"\n", one.Body.String())
		})
	}
}

func TestReadyzOneCheck(t *testing.T) {
	h, _ := readinessHarness(t)

	w := h.get("/readyz/folders")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "ok", w.Body.String())

	w = h.get("/readyz/folders?verbose")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "[+]folders ok\n", w.Body.String())

	w = h.get("/readyz/nope")
	require.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "text/plain", w.Header().Get("Content-Type"))
}
