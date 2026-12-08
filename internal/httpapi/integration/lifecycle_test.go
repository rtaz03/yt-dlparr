package integration_test

import (
	"bufio"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

const cookieSentinel = "SENTINEL-COOKIE-VALUE"

type frame struct {
	event string
	data  string
}

type eventStream struct {
	frames chan frame
	raw    *testutil.SyncBuffer
}

func (e env) events(t *testing.T) *eventStream {
	t.Helper()
	return e.eventsWith(t, nil)
}

func (e env) eventsWith(t *testing.T, header map[string]string) *eventStream {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, e.url+"/api/events", nil)
	require.NoError(t, err)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))

	s := &eventStream{frames: make(chan frame, 1024), raw: &testutil.SyncBuffer{}}
	go func() {
		defer close(s.frames)
		r := bufio.NewReader(resp.Body)
		var f frame
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			_, _ = s.raw.Write([]byte(line))
			line = strings.TrimSuffix(line, "\n")
			switch {
			case line == "":
				if f.event != "" {
					s.frames <- f
				}
				f = frame{}
			case strings.HasPrefix(line, "event: "):
				f.event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				f.data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	return s
}

func (s *eventStream) until(t *testing.T, match func(frame) bool) []frame {
	t.Helper()
	var seen []frame
	timeout := time.After(30 * time.Second)
	for {
		select {
		case f, ok := <-s.frames:
			require.True(t, ok, "stream ended after %d frames", len(seen))
			seen = append(seen, f)
			if match(f) {
				return seen
			}
		case <-timeout:
			require.FailNow(t, "no matching event", "saw %d frames", len(seen))
		}
	}
}

func jobFrame(id, state string) func(frame) bool {
	return func(f frame) bool {
		if f.event != "job" {
			return false
		}
		var j job
		return json.Unmarshal([]byte(f.data), &j) == nil && j.ID == id && j.State == state
	}
}

func TestCookieJobStreamsEventsAndNeverLeaksTheCookies(t *testing.T) {
	e := startServer(t)
	s := e.events(t)

	cookieText := "# Netscape HTTP Cookie File\n.fixtures.invalid\tTRUE\t/\tTRUE\t0\tSID\t" + cookieSentinel + "\n"
	body, err := json.Marshal(map[string]any{
		"url":     "https://fixtures.invalid/cookies-check",
		"options": map[string]any{"audioOnly": true, "useCookies": true},
		"cookies": cookieText,
	})
	require.NoError(t, err)
	r := e.do(t, http.MethodPost, "/api/jobs", string(body), nil)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	assert.NotContains(t, string(r.body), cookieSentinel)
	var created job
	require.NoError(t, json.Unmarshal(r.body, &created))

	seen := s.until(t, jobFrame(created.ID, "completed"))
	kinds := map[string]bool{}
	for _, f := range seen {
		kinds[f.event] = true
	}
	assert.True(t, kinds["progress"], "progress events were streamed")

	j := e.waitTerminal(t, created.ID)
	require.Equal(t, "completed", j.State, "error: %v", j.Error)
	list := e.do(t, http.MethodGet, "/api/jobs", "", nil)
	one := e.do(t, http.MethodGet, "/api/jobs/"+created.ID, "", nil)
	file := e.do(t, http.MethodGet, "/api/jobs/"+created.ID+"/files/"+j.Files[0].ID, "", nil)
	require.Equal(t, http.StatusOK, file.status)

	for name, text := range map[string]string{
		"list": string(list.body), "job": string(one.body), "file": string(file.body),
		"events": s.raw.String(), "logs": e.logs.String(),
	} {
		assert.NotContains(t, text, cookieSentinel, name)
	}
	entries, err := os.ReadDir(filepath.Join(e.dataDir, "cookies"))
	if err == nil {
		assert.Empty(t, entries, "the cookies file is removed when the run ends")
	}
}

func TestCancelAndDeleteThroughTheAPI(t *testing.T) {
	e := startServer(t)
	s := e.events(t)
	created := e.create(t, `{"url": "https://fixtures.invalid/slow", "options": {"audioOnly": true}}`)

	r := e.do(t, http.MethodDelete, "/api/jobs/"+created.ID, "", nil)
	assert.Equal(t, http.StatusConflict, r.status, "a job that hasn't finished can't be deleted")

	r = e.do(t, http.MethodPost, "/api/jobs/"+created.ID+"/cancel", "", nil)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	s.until(t, jobFrame(created.ID, "cancelled"))

	r = e.do(t, http.MethodPost, "/api/jobs/"+created.ID+"/cancel", "", nil)
	assert.Equal(t, http.StatusConflict, r.status, "a cancelled job can't be cancelled again")

	r = e.do(t, http.MethodDelete, "/api/jobs/"+created.ID, "", nil)
	require.Equal(t, http.StatusNoContent, r.status, string(r.body))
	s.until(t, func(f frame) bool { return f.event == "job-removed" && f.data == `{"id":"`+created.ID+`"}` })

	r = e.do(t, http.MethodGet, "/api/jobs/"+created.ID, "", nil)
	assert.Equal(t, http.StatusNotFound, r.status)
	r = e.do(t, http.MethodDelete, "/api/jobs/"+created.ID, "", nil)
	assert.Equal(t, http.StatusNoContent, r.status, "deleting a job twice is a no-op")
	assert.Empty(t, r.body)
	r = e.do(t, http.MethodPost, "/api/jobs/"+created.ID+"/cancel", "", nil)
	assert.Equal(t, http.StatusNotFound, r.status)
}

func TestEventStreamOutlivesTheReadTimeout(t *testing.T) {
	const readTimeout = 100 * time.Millisecond
	e := startServer(t, func(o *serverOptions) { o.readTimeout = readTimeout })
	s := e.events(t)

	<-time.After(5 * readTimeout)
	created := e.create(t, audioJob)
	s.until(t, jobFrame(created.ID, "completed"))
}

func TestEventStreamDropsAClientPastTheWriteDeadline(t *testing.T) {
	var expired atomic.Bool
	e := startServer(t, func(o *serverOptions) {
		o.now = func() time.Time {
			if expired.Load() {
				return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			}
			return farFuture()
		}
	})
	s := e.events(t)
	first := e.create(t, audioJob)
	s.until(t, jobFrame(first.ID, "completed"))

	expired.Store(true)
	e.create(t, audioJob)
	timeout := time.After(30 * time.Second)
	for {
		select {
		case _, ok := <-s.frames:
			if !ok {
				return
			}
		case <-timeout:
			require.FailNow(t, "the stream stayed open past its write deadline")
		}
	}
}

func TestInvalidCookiesAreRefusedWithACodeThatCarriesNoCookieText(t *testing.T) {
	e := startServer(t)

	for name, cookieText := range map[string]string{
		"bad line":   "# Netscape HTTP Cookie File\n" + cookieSentinel + "\n",
		"no entries": "# " + cookieSentinel + "\n",
	} {
		body, err := json.Marshal(map[string]any{
			"url":     "https://fixtures.invalid/audio",
			"options": map[string]any{"audioOnly": true, "useCookies": true},
			"cookies": cookieText,
		})
		require.NoError(t, err)
		r := e.do(t, http.MethodPost, "/api/jobs", string(body), nil)
		require.Equal(t, http.StatusBadRequest, r.status, string(r.body))
		var p struct {
			Code          string `json:"code"`
			FieldMessages map[string]struct {
				Code   string         `json:"code"`
				Params map[string]any `json:"params"`
			} `json:"fieldMessages"`
		}
		require.NoError(t, json.Unmarshal(r.body, &p), name)
		assert.Equal(t, "invalid_fields", p.Code, name)
		assert.Contains(t, []string{"cookies_bad_line", "cookies_empty"}, p.FieldMessages["cookies"].Code, name)
		assert.NotContains(t, string(r.body), cookieSentinel, name)
		for _, v := range p.FieldMessages["cookies"].Params {
			assert.IsType(t, float64(0), v, "%s: a cookie message's params are only line numbers", name)
		}
	}
	assert.NotContains(t, e.logs.String(), cookieSentinel)
}

func TestEmptyCookiesCountAsAbsent(t *testing.T) {
	e := startServer(t)

	r := e.do(t, http.MethodPost, "/api/jobs", `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "useCookies": true}, "cookies": ""}`, nil)
	require.Equal(t, http.StatusBadRequest, r.status, string(r.body))
	var p struct {
		Fields map[string]string `json:"fields"`
	}
	require.NoError(t, json.Unmarshal(r.body, &p))
	assert.Equal(t, []string{"useCookies"}, slices.Collect(maps.Keys(p.Fields)))

	created := e.create(t, `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true}, "cookies": ""}`)
	j := e.waitTerminal(t, created.ID)
	assert.Equal(t, "completed", j.State)
	_, err := os.Stat(filepath.Join(e.dataDir, "cookies"))
	assert.ErrorIs(t, err, os.ErrNotExist, "no cookies file is written")
}

func TestForeignOriginWritesAreRefused(t *testing.T) {
	e := startServer(t)
	created := e.create(t, `{"url": "https://fixtures.invalid/slow", "options": {"audioOnly": true}}`)
	foreign := map[string]string{"Origin": "https://evil.example"}

	r := e.do(t, http.MethodPost, "/api/jobs", audioJob, foreign)
	assert.Equal(t, http.StatusForbidden, r.status, string(r.body))
	r = e.do(t, http.MethodPost, "/api/jobs/"+created.ID+"/cancel", "", foreign)
	assert.Equal(t, http.StatusForbidden, r.status, string(r.body))
	r = e.do(t, http.MethodDelete, "/api/jobs/"+created.ID, "", foreign)
	assert.Equal(t, http.StatusForbidden, r.status, string(r.body))

	r = e.do(t, http.MethodGet, "/api/jobs", "", nil)
	require.Equal(t, http.StatusOK, r.status)
	var list []job
	require.NoError(t, json.Unmarshal(r.body, &list))
	require.Len(t, list, 1, "the refused create made no job")
	assert.NotEqual(t, "cancelled", list[0].State)

	r = e.do(t, http.MethodPost, "/api/jobs/"+created.ID+"/cancel", "", nil)
	assert.Equal(t, http.StatusOK, r.status, string(r.body))
}

func TestMalformedJobIDsAreNotFoundOnEveryRoute(t *testing.T) {
	e := startServer(t)
	for _, tt := range []struct{ method, path string }{
		{http.MethodGet, "/api/jobs/nope"},
		{http.MethodDelete, "/api/jobs/nope"},
		{http.MethodPost, "/api/jobs/nope/cancel"},
		{http.MethodGet, "/api/jobs/nope/files/00000000-0000-4000-8000-000000000001"},
	} {
		r := e.do(t, tt.method, tt.path, "", nil)
		assert.Equal(t, http.StatusNotFound, r.status, "%s %s", tt.method, tt.path)
	}
}
