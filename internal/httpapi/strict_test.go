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
		"saveFolders": {"video": null, "audio": "/media/audio"},
		"limits": {"maxFilesize": "500M", "maxQueued": 50},
		"eventsRetryMs": 3000,
		"user": null
	}`, w.Body.String())
}

func TestGetInfoNeverShowsTheProxy(t *testing.T) {
	w := newHarness(t).get("/api/info")
	assert.NotContains(t, w.Body.String(), "proxy")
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
		"state": "queued", "phase": null, "progress": null, "error": null, "errorCode": null, "errorMessage": null,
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
			createErr: &jobs.ValidationError{Fields: ytdlp.FieldErrors{"url": {Code: ytdlp.CodeURLEmpty}, "audioOnly": {Code: ytdlp.CodeMustBeBool}}},
			body:      `{"url": ""}`,
			status:    http.StatusBadRequest,
			fields:    map[string]string{"url": "Enter a video URL.", "audioOnly": "Must be true or false."},
		},
		{
			name:       "shutting down",
			createErr:  jobs.ErrShuttingDown,
			body:       audioJob,
			status:     http.StatusServiceUnavailable,
			retryAfter: true,
		},
		{
			name:      "unexpected error",
			createErr: errors.New("disk on fire"),
			body:      audioJob,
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
			name:      "queue full",
			createErr: jobs.ErrQueueFull,
			body:      audioJob,
			status:    http.StatusTooManyRequests,
		},
		{
			name:      "every held job active",
			createErr: jobs.ErrTooManyJobs,
			body:      audioJob,
			status:    http.StatusTooManyRequests,
		},
		{
			name:      "low disk",
			createErr: jobs.ErrLowDisk,
			body:      audioJob,
			status:    http.StatusInsufficientStorage,
		},
		{
			name:     "cookies over 200 KiB",
			body:     `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "useCookies": true}, "cookies": "#` + strings.Repeat("a", 204800) + `"}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"cookies": "Cookies must be at most 200 KiB."},
			noCreate: true,
		},
		{
			name:     "cookies with a NUL byte",
			body:     `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "useCookies": true}, "cookies": "SENTINEL-COOKIE\u0000"}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"cookies": "Cookies must be UTF-8 text without NUL bytes."},
			noCreate: true,
		},
		{
			name:     "cookies not in cookies.txt format",
			body:     `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "useCookies": true}, "cookies": "# Netscape HTTP Cookie File\nSENTINEL-COOKIE"}`,
			status:   http.StatusBadRequest,
			fields:   map[string]string{"cookies": "Line 2 isn't a cookies.txt entry. Export the file again in Netscape format."},
			noCreate: true,
		},
		{
			name:   "bad cookies are reported with every other invalid field",
			body:   `{"url": "ftp://fixtures.invalid/a", "options": {"videoQuality": "4k", "useCookies": true}, "cookies": "SENTINEL-COOKIE"}`,
			status: http.StatusBadRequest,
			fields: map[string]string{
				"url":          "Enter a full http:// or https:// URL.",
				"videoQuality": "Must be one of best, 2160, 1440, 1080, 720, 480.",
				"cookies":      "Line 1 isn't a cookies.txt entry. Export the file again in Netscape format.",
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

func TestCreateJobPassesCookiesToTheJobServiceOnly(t *testing.T) {
	const cookieText = "# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tSID\tSENTINEL-COOKIE\n"
	h := newHarness(t)
	body, err := json.Marshal(map[string]any{
		"url": "https://fixtures.invalid/audio", "options": map[string]any{"audioOnly": true, "useCookies": true}, "cookies": cookieText,
	})
	require.NoError(t, err)
	w := h.postJob(string(body))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	calls := h.jobs.createCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, cookieText, calls[0].cookies)
	assert.True(t, calls[0].o.UseCookies)
	assert.NotContains(t, w.Body.String(), "SENTINEL-COOKIE")
	assert.NotContains(t, h.logs.String(), "SENTINEL-COOKIE")
}

func TestCreateJobWithoutCookiesPassesNone(t *testing.T) {
	h := newHarness(t)
	w := h.postJob(audioJob)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	calls := h.jobs.createCalls()
	require.Len(t, calls, 1)
	assert.Empty(t, calls[0].cookies)
}

func TestCreateJobUnexpectedErrorIsLoggedNotShown(t *testing.T) {
	h := newHarness(t)
	h.jobs.createErr = errors.New("disk on fire")
	w := h.postJob(audioJob)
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
	for _, path := range []string{"/api/x", "/api/", "/api/jobs/" + jobID + "/archive"} {
		requireProblem(t, h.get(path), http.StatusNotFound)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/jobs/"+jobID, nil)
	requireProblem(t, h.do(r), http.StatusNotFound)
}

func (h *harness) send(method, path string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(httptest.NewRequestWithContext(h.t.Context(), method, path, nil))
}

func TestCancelJob(t *testing.T) {
	h := newHarness(t)
	h.jobs.jobs[jobID] = sampleJob()

	w := h.send(http.MethodPost, "/api/jobs/"+jobID+"/cancel")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, jobID, got["id"])
	assert.Equal(t, "cancelled", got["state"])
	assert.Equal(t, []string{jobID}, h.jobs.cancels)
}

func TestCancelJobProblems(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		path   string
		status int
	}{
		{name: "unknown job", err: jobs.ErrNotFound, path: "/api/jobs/" + fileID + "/cancel", status: http.StatusNotFound},
		{name: "not a UUID", path: "/api/jobs/nope/cancel", status: http.StatusNotFound},
		{name: "already finished", err: jobs.ErrConflict, path: "/api/jobs/" + jobID + "/cancel", status: http.StatusConflict},
		{name: "unexpected error", err: errors.New("disk on fire"), path: "/api/jobs/" + jobID + "/cancel", status: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.jobs.cancelErr = tt.err
			w := h.send(http.MethodPost, tt.path)
			requireProblem(t, w, tt.status)
			assert.NotContains(t, w.Body.String(), "disk on fire")
		})
	}
}

func TestDeleteJob(t *testing.T) {
	h := newHarness(t)
	h.jobs.jobs[jobID] = sampleJob()

	w := h.send(http.MethodDelete, "/api/jobs/"+jobID)
	assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.Empty(t, w.Body.String())
	assert.Equal(t, []string{jobID}, h.jobs.deletes)
	assert.Empty(t, h.jobs.jobs)
}

func TestDeleteJobIsIdempotent(t *testing.T) {
	h := newHarness(t)
	h.jobs.jobs[jobID] = sampleJob()

	first := h.send(http.MethodDelete, "/api/jobs/"+jobID)
	again := h.send(http.MethodDelete, "/api/jobs/"+jobID)
	unknown := h.send(http.MethodDelete, "/api/jobs/"+fileID)

	withoutID := func(w *httptest.ResponseRecorder) http.Header {
		h := w.Header().Clone()
		assert.NotEmpty(t, h.Get(requestIDHeader))
		h.Del(requestIDHeader)
		return h
	}
	for _, w := range []*httptest.ResponseRecorder{first, again, unknown} {
		assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
		assert.Empty(t, w.Body.String())
		assert.Equal(t, withoutID(first), withoutID(w), "the response must not tell whether the job existed")
	}
	assert.Equal(t, []string{jobID, jobID, fileID}, h.jobs.deletes)
}

func TestDeleteJobProblems(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		path   string
		status int
	}{
		{name: "not a UUID", path: "/api/jobs/nope", status: http.StatusNotFound},
		{name: "not finished", err: jobs.ErrConflict, path: "/api/jobs/" + jobID, status: http.StatusConflict},
		{name: "unexpected error", err: errors.New("disk on fire"), path: "/api/jobs/" + jobID, status: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.jobs.deleteErr = tt.err
			w := h.send(http.MethodDelete, tt.path)
			requireProblem(t, w, tt.status)
			assert.NotContains(t, w.Body.String(), "disk on fire")
		})
	}
}

func TestCookieFieldsKnowWhichSaveFoldersExist(t *testing.T) {
	save := true
	audioOnly := &strictServer{d: Deps{Info: Info{AudioDir: "/media/audio"}}}
	videoOnly := &strictServer{d: Deps{Info: Info{VideoDir: "/media/video"}}}
	video := ytdlp.Options{SaveToServer: &save}
	audio := ytdlp.Options{AudioOnly: true, SaveToServer: &save}

	assert.Contains(t, audioOnly.cookieFields("https://fixtures.invalid/video", video, nil), "saveToServer")
	assert.NotContains(t, audioOnly.cookieFields("https://fixtures.invalid/audio", audio, nil), "saveToServer")
	assert.NotContains(t, videoOnly.cookieFields("https://fixtures.invalid/video", video, nil), "saveToServer")
	assert.Contains(t, videoOnly.cookieFields("https://fixtures.invalid/audio", audio, nil), "saveToServer")
}
