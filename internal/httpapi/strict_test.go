package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func TestGetInfo(t *testing.T) {
	h := newHarness(t)
	w := h.get("/api/info")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	assert.JSONEq(t, `{
		"version": "1.2.3", "commit": "abc123", "goVersion": "go1.27.4",
		"tools": {"ytDlp": "2026.12.06", "ffmpeg": "9.1", "deno": "2.9.8"},
		"saveFolders": {"video": null, "audio": "/media/audio"}
	}`, w.Body.String())
}

func TestListJobs(t *testing.T) {
	t.Run("empty is an empty array", func(t *testing.T) {
		w := newHarness(t).get("/api/jobs")
		require.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `[]`, w.Body.String())
	})
	t.Run("jobs", func(t *testing.T) {
		h := newHarness(t)
		h.jobs.jobs[jobID] = sampleJob()
		w := h.get("/api/jobs")
		require.Equal(t, http.StatusOK, w.Code)
		var got []map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Len(t, got, 1)
		assert.Equal(t, jobID, got[0]["id"])
		assert.Equal(t, "queued", got[0]["state"])
	})
}

func TestGetJob(t *testing.T) {
	h := newHarness(t)
	h.jobs.jobs[jobID] = sampleJob()

	w := h.get("/api/jobs/" + jobID)
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{
		"id": "`+jobID+`", "url": "https://fixtures.invalid/audio", "kind": "audio",
		"options": {
			"audioOnly": true, "videoQuality": "best", "videoContainer": "mp4", "audioFormat": "mp3",
			"embedThumbnail": true, "embedMetadata": true, "embedChapters": true,
			"subtitles": false, "subtitleLangs": "en", "sponsorblockMode": "off",
			"sponsorblockCategories": ["sponsor", "selfpromo"], "useCookies": false,
			"saveToServer": true, "downloadToBrowser": true
		},
		"state": "queued", "phase": null, "progress": null, "error": null, "errorCode": null,
		"createdAt": "2026-12-06T10:00:00Z", "startedAt": null, "finishedAt": null, "expiresAt": null,
		"files": []
	}`, w.Body.String())

	t.Run("unknown job", func(t *testing.T) {
		p := requireProblem(t, h.get("/api/jobs/0b7d4a8e-1c2f-4e6a-9d3b-5f8e7c6a1b2d"), http.StatusNotFound)
		assert.Equal(t, "about:blank", p.Type)
	})
	t.Run("not a UUID", func(t *testing.T) {
		requireProblem(t, h.get("/api/jobs/not-a-uuid"), http.StatusNotFound)
	})
}

func TestCreateJob(t *testing.T) {
	h := newHarness(t)
	w := h.postJob(`{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "embedChapters": false}}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

	calls := h.jobs.createCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, "https://fixtures.invalid/audio", calls[0].url)
	assert.Equal(t, ytdlp.Options{AudioOnly: true, EmbedChapters: new(false)}, calls[0].o)

	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, jobID, got["id"])
	assert.Equal(t, "audio", got["kind"])
}

func TestCreateJobProblems(t *testing.T) {
	tests := []struct {
		name       string
		createErr  error
		body       string
		status     int
		fields     map[string]string
		noCreate   bool
		retryAfter bool
	}{
		{
			name:      "validation error from the job service",
			createErr: &jobs.ValidationError{Fields: ytdlp.FieldErrors{"url": "Enter a video URL.", "audioOnly": "Not supported yet."}},
			body:      `{"url": ""}`,
			status:    http.StatusBadRequest,
			fields:    map[string]string{"url": "Enter a video URL.", "audioOnly": "Not supported yet."},
		},
		{
			name:       "shutting down",
			createErr:  jobs.ErrShuttingDown,
			body:       `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}}`,
			status:     http.StatusServiceUnavailable,
			retryAfter: true,
		},
		{
			name:      "unexpected error",
			createErr: errors.New("disk on fire"),
			body:      `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}}`,
			status:    http.StatusInternalServerError,
		},
		{
			name:     "malformed JSON",
			body:     `{"url": `,
			status:   http.StatusBadRequest,
			noCreate: true,
		},
		{
			name:     "not an object",
			body:     `["https://fixtures.invalid/audio"]`,
			status:   http.StatusBadRequest,
			noCreate: true,
		},
		{
			name:     "null body",
			body:     `null`,
			status:   http.StatusBadRequest,
			noCreate: true,
		},
		{
			name:     "empty body",
			body:     ``,
			status:   http.StatusBadRequest,
			noCreate: true,
		},
		{
			name:     "unknown fields at both levels",
			body:     `{"url": "https://fixtures.invalid/audio", "priority": 1, "options": {"format": "best", "audioOnly": true}}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"priority": "Unknown field.", "format": "Unknown field."},
			noCreate: true,
		},
		{
			name:     "names are matched exactly",
			body:     `{"URL": "https://fixtures.invalid/audio"}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"URL": "Unknown field."},
			noCreate: true,
		},
		{
			name:   "every type error",
			body:   `{"url": 42, "cookies": {}, "options": {"audioOnly": "yes", "audioQuality": 2.5, "sponsorblockCategories": "sponsor", "videoQuality": 1080}}`,
			status: http.StatusBadRequest,
			fields: map[string]string{
				"url":                    "Must be a string.",
				"cookies":                "Must be a string.",
				"audioOnly":              "Must be true or false.",
				"audioQuality":           "Must be a whole number.",
				"sponsorblockCategories": "Must be a list.",
				"videoQuality":           "Must be a string.",
			},
			noCreate: true,
		},
		{
			name:     "options not an object",
			body:     `{"url": "https://fixtures.invalid/audio", "options": "mp3"}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"options": "Must be an object."},
			noCreate: true,
		},
		{
			name:     "null is not a value",
			body:     `{"url": null, "options": {"audioOnly": null}}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"url": "Must be a string.", "audioOnly": "Must be true or false."},
			noCreate: true,
		},
		{
			name:     "cookies without useCookies",
			body:     `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}, "cookies": "SENTINEL-COOKIE"}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"useCookies": "Cookies were sent but useCookies is off."},
			noCreate: true,
		},
		{
			name:     "cookies with useCookies are not supported yet",
			body:     `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "useCookies": true}, "cookies": "SENTINEL-COOKIE"}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"useCookies": "Not supported yet."},
			noCreate: true,
		},
		{
			name:   "cookies over 200 KiB",
			body:   `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "useCookies": true}, "cookies": "` + strings.Repeat("a", 204801) + `"}`,
			status: http.StatusBadRequest,
			fields: map[string]string{
				"cookies":    "Cookies must be at most 200 KiB.",
				"useCookies": "Not supported yet.",
			},
			noCreate: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.jobs.createErr = tt.createErr
			w := h.postJob(tt.body)
			p := requireProblem(t, w, tt.status)
			assert.Equal(t, tt.fields, p.Fields)
			assert.NotContains(t, w.Body.String(), "SENTINEL-COOKIE")
			assert.NotContains(t, h.logs.String(), "SENTINEL-COOKIE")
			if tt.noCreate {
				assert.Empty(t, h.jobs.createCalls())
			}
			if tt.retryAfter {
				assert.Equal(t, "5", w.Header().Get("Retry-After"))
			}
		})
	}
}

func TestCreateJobUnexpectedErrorIsLoggedNotShown(t *testing.T) {
	h := newHarness(t)
	h.jobs.createErr = errors.New("disk on fire")
	w := h.postJob(`{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}}`)
	requireProblem(t, w, http.StatusInternalServerError)
	assert.NotContains(t, w.Body.String(), "disk on fire")
	assert.Contains(t, h.logs.String(), "disk on fire")
}

func TestGeneratorErrorHooksWriteProblems(t *testing.T) {
	logs := &bytes.Buffer{}
	s := errorHooks{log: slog.New(slog.NewTextHandler(logs, nil))}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", nil)

	t.Run("request decode error", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.requestError(w, r, errors.New("can't decode JSON body: unexpected EOF"))
		p := requireProblem(t, w, http.StatusBadRequest)
		assert.Nil(t, p.Fields)
	})
	t.Run("request body too large", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.requestError(w, r, &http.MaxBytesError{Limit: 10})
		requireProblem(t, w, http.StatusRequestEntityTooLarge)
	})
	t.Run("response error", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.responseError(w, r, errors.New("write failed"))
		requireProblem(t, w, http.StatusInternalServerError)
		assert.Contains(t, logs.String(), "write failed")
	})
	t.Run("parameter error", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.paramError(w, r, errors.New("bad parameter"))
		requireProblem(t, w, http.StatusNotFound)
	})
}

func TestUnknownAPIPathIsAProblem(t *testing.T) {
	h := newHarness(t)
	for _, path := range []string{"/api/x", "/api/", "/api/jobs/" + jobID + "/cancel"} {
		requireProblem(t, h.get(path), http.StatusNotFound)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/jobs/"+jobID, nil)
	requireProblem(t, h.do(r), http.StatusNotFound)
}
