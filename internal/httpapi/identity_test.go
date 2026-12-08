package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	trustedPeer = "192.0.2.1:41000"
	userHeader  = "Remote-User"
	alice       = "alice"
)

func withUsers(d *Deps) {
	d.UserHeader = userHeader
	d.TrustedProxies = NewTrustedProxies([]string{"192.0.2.1"}, nil, 0, nil)
}

func asUser(r *http.Request, user string) *http.Request {
	r.RemoteAddr = trustedPeer
	r.Header.Set(userHeader, user)
	return r
}

func newGet(t *testing.T, path string) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
}

func TestSignInRefusals(t *testing.T) {
	for _, tt := range []struct {
		name   string
		peer   string
		header http.Header
		detail string
	}{
		{"untrusted peer", "198.51.100.7:5000", http.Header{userHeader: {alice}}, "untrusted_peer"},
		{"untrusted peer without a header", "198.51.100.7:5000", nil, "untrusted_peer"},
		{"unparseable peer", "pipe", http.Header{userHeader: {alice}}, "untrusted_peer"},
		{"trusted peer without the header", trustedPeer, nil, "missing"},
		{"an empty value", trustedPeer, http.Header{userHeader: {""}}, "missing"},
		{"two fields", trustedPeer, http.Header{userHeader: {alice, "bob"}}, "multiple"},
		{"lowercase and canonical names", trustedPeer, http.Header{"remote-user": {alice}, userHeader: {"bob"}}, "multiple"},
		{"an underscore name only", trustedPeer, http.Header{"Remote_user": {alice}}, "missing"},
		{"a comma", trustedPeer, http.Header{userHeader: {"alice,bob"}}, "multiple"},
		{"257 bytes", trustedPeer, http.Header{userHeader: {strings.Repeat("a", 257)}}, "invalid"},
		{"a control character", trustedPeer, http.Header{userHeader: {"ali\x01ce"}}, "invalid"},
		{"a tab", trustedPeer, http.Header{userHeader: {"ali\tce"}}, "invalid"},
		{"a bidi override", trustedPeer, http.Header{userHeader: {"ali\u202ece"}}, "invalid"},
		{"invalid UTF-8", trustedPeer, http.Header{userHeader: {"ali\xffce"}}, "invalid"},
		{"a leading space", trustedPeer, http.Header{userHeader: {" alice"}}, "invalid"},
		{"a trailing space", trustedPeer, http.Header{userHeader: {"alice "}}, "invalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, withUsers)
			h.jobs.jobs[jobID] = sampleJob()
			r := newGet(t, "/api/jobs")
			r.RemoteAddr = tt.peer
			maps.Copy(r.Header, tt.header)
			w := h.do(r)
			p := requireProblem(t, w, http.StatusForbidden)
			assert.Equal(t, "sign_in_required", p.Code)
			assert.Equal(t, "Sign in through your proxy to use yt-dlparr.", p.Detail)
			assert.Contains(t, w.Body.String(), `"requestId":"`+firstRequestID+`"`)
			assert.Equal(t, firstRequestID, w.Header().Get(requestIDHeader))
			assertSecurityHeaders(t, w.Header(), tt.name, wantPolicy)
			assert.Empty(t, h.jobs.viewerCalls(), "the job service is never reached")

			refused := h.logs.Find("request refused")
			require.Len(t, refused, 1)
			assert.Equal(t, slog.LevelWarn, refused[0].Level)
			assert.Equal(t, "user", refused[0].Attrs[logattr.Reason])
			assert.Equal(t, tt.detail, refused[0].Attrs[logattr.Detail])
			wantPeer := tt.peer
			if host, _, ok := strings.Cut(tt.peer, ":"); ok {
				wantPeer = host
			}
			assert.Equal(t, wantPeer, refused[0].Attrs[logattr.Peer])
			for _, rec := range h.logs.Records() {
				for _, vs := range tt.header {
					for _, v := range vs {
						if v != "" {
							assert.NotContains(t, rec.String(), v, "the header value never reaches the log")
						}
					}
				}
				assert.NotContains(t, rec.Attrs, logattr.User)
			}
		})
	}
}

func TestSignInAccepted(t *testing.T) {
	for _, tt := range []struct{ name, peer, user string }{
		{"a plain name", trustedPeer, alice},
		{"an IPv4-mapped peer", "[::ffff:192.0.2.1]:41000", alice},
		{"an email address", trustedPeer, "alice@example.com"},
		{"a space inside", trustedPeer, "Alice Liddell"},
		{"non-ASCII", trustedPeer, "Zoë"},
		{"256 bytes", trustedPeer, strings.Repeat("a", 256)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, withUsers)
			r := newGet(t, "/api/jobs")
			r.RemoteAddr = tt.peer
			r.Header.Set(userHeader, tt.user)
			w := h.do(r)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			assert.Equal(t, []jobs.Viewer{{User: tt.user}}, h.jobs.viewerCalls())
			assert.Empty(t, h.logs.Find("request refused"))
		})
	}
}

func TestSignInComparesExactly(t *testing.T) {
	h := newHarness(t, withUsers)
	for _, u := range []string{"Alice", "alice", "ALICE"} {
		require.Equal(t, http.StatusOK, h.do(asUser(newGet(t, "/api/jobs"), u)).Code)
	}
	assert.Equal(t, []jobs.Viewer{{User: "Alice"}, {User: "alice"}, {User: "ALICE"}}, h.jobs.viewerCalls())
}

func TestSignInUsesTheConfiguredHeader(t *testing.T) {
	h := newHarness(t, withUsers, func(d *Deps) { d.UserHeader = "X-Forwarded-User" })
	r := newGet(t, "/api/jobs")
	r.RemoteAddr = trustedPeer
	r.Header.Set(userHeader, alice)
	requireProblem(t, h.do(r), http.StatusForbidden)

	r = newGet(t, "/api/jobs")
	r.RemoteAddr = trustedPeer
	r.Header.Set("X-Forwarded-User", alice)
	assert.Equal(t, http.StatusOK, h.do(r).Code)
}

func TestSignInExemptsProbesAndTheUI(t *testing.T) {
	h := newHarness(t, withUsers)
	for _, path := range []string{"/livez", "/readyz", "/readyz/startup", "/", "/index.html", "/assets/app.js", "/downloads"} {
		r := newGet(t, path)
		r.RemoteAddr = "198.51.100.7:5000"
		assert.Equal(t, http.StatusOK, h.do(r).Code, path)
	}
	assert.Empty(t, h.logs.Find("request refused"))
}

func TestSignInGuardsEveryAPIRoute(t *testing.T) {
	h := newHarness(t, withUsers)
	for _, tt := range []struct{ method, path string }{
		{http.MethodGet, "/api/info"},
		{http.MethodGet, "/api/jobs"},
		{http.MethodPost, "/api/jobs"},
		{http.MethodGet, "/api/jobs/" + jobID},
		{http.MethodPost, "/api/jobs/" + jobID + "/cancel"},
		{http.MethodDelete, "/api/jobs/" + jobID},
		{http.MethodGet, "/api/jobs/" + jobID + "/files/" + fileID},
		{http.MethodGet, "/api/events"},
		{http.MethodGet, "/api/nope"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, strings.NewReader(strings.Repeat("a", 300000)))
		r.Header.Set("Content-Type", "text/plain")
		p := requireProblem(t, h.do(r), http.StatusForbidden)
		assert.Equal(t, "sign_in_required", p.Code, "%s %s is decided before the content type and size checks", tt.method, tt.path)
	}
	assert.Empty(t, h.jobs.viewerCalls())
}

func TestSignInComesAfterTheHostCheck(t *testing.T) {
	h := newHarness(t, withUsers, func(d *Deps) { d.AllowedHosts = []string{"nas.local"} })
	r := newGet(t, "/api/jobs")
	r.Host = "evil.example"
	p := requireProblem(t, h.do(r), http.StatusForbidden)
	assert.Equal(t, "host_not_allowed", p.Code)
}

func TestSignInComesBeforeReadiness(t *testing.T) {
	h := newHarness(t, withUsers, func(d *Deps) {
		d.Ready = ReadyChecks{{Name: "startup", Check: func(context.Context) error { return errStartingForTest }}}
	})
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", strings.NewReader(audioJob))
	r.Header.Set("Content-Type", "application/json")
	p := requireProblem(t, h.do(r), http.StatusForbidden)
	assert.Equal(t, "sign_in_required", p.Code)
}

func TestTheViewerReachesEveryJobRoute(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.mp3")
	require.NoError(t, os.WriteFile(p, []byte("data"), 0o600))
	h := newHarness(t, withUsers, func(d *Deps) { d.FileRoots = []string{dir} })
	h.jobs.jobs[jobID] = sampleJob()
	h.jobs.paths[jobID+"/"+fileID] = p

	post := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs", strings.NewReader(audioJob))
	post.Header.Set("Content-Type", "application/json")
	require.Equal(t, http.StatusCreated, h.do(asUser(post, alice)).Code)
	require.Equal(t, http.StatusOK, h.do(asUser(newGet(t, "/api/jobs"), alice)).Code)
	require.Equal(t, http.StatusOK, h.do(asUser(newGet(t, "/api/jobs/"+jobID), alice)).Code)
	require.Equal(t, http.StatusOK, h.do(asUser(newGet(t, "/api/jobs/"+jobID+"/files/"+fileID), alice)).Code)
	cancel := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/jobs/"+jobID+"/cancel", nil)
	require.Equal(t, http.StatusOK, h.do(asUser(cancel, alice)).Code)
	del := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/jobs/"+jobID, nil)
	require.Equal(t, http.StatusNoContent, h.do(asUser(del, alice)).Code)

	ctx, stop := context.WithCancel(t.Context())
	stop()
	h.do(asUser(httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/events", nil), alice))

	viewers := h.jobs.viewerCalls()
	require.Len(t, viewers, 7)
	for _, v := range viewers {
		assert.Equal(t, jobs.Viewer{User: alice}, v)
	}
}

func TestTheViewerIsAnyoneWhenOff(t *testing.T) {
	h := newHarness(t)
	h.jobs.jobs[jobID] = sampleJob()
	r := newGet(t, "/api/jobs")
	r.RemoteAddr = "198.51.100.7:5000"
	r.Header.Set(userHeader, alice)
	require.Equal(t, http.StatusOK, h.do(r).Code)
	require.Equal(t, http.StatusOK, h.get("/api/jobs/"+jobID).Code)
	assert.Equal(t, []jobs.Viewer{jobs.Anyone, jobs.Anyone}, h.jobs.viewerCalls())
	for _, rec := range h.logs.Records() {
		assert.NotContains(t, rec.Attrs, logattr.User, rec.String())
	}
}

func TestInfoNamesTheUser(t *testing.T) {
	h := newHarness(t, withUsers)
	w := h.do(asUser(newGet(t, "/api/info"), alice))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var info map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &info))
	assert.Equal(t, alice, info["user"])

	w = newHarness(t).get("/api/info")
	require.Equal(t, http.StatusOK, w.Code)
	info = nil
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &info))
	require.Contains(t, info, "user")
	assert.Nil(t, info["user"], "null when the feature is off")
}

func TestTheRequestLineNamesTheUser(t *testing.T) {
	h := newHarness(t, withUsers)
	h.do(asUser(newGet(t, "/api/jobs"), alice))
	h.do(newGet(t, "/api/jobs"))
	h.do(newGet(t, "/livez"))

	lines := accessLines(h.logs)
	require.Len(t, lines, 3)
	assert.Equal(t, alice, lines[0].Attrs[logattr.User])
	assert.NotContains(t, lines[1].Attrs, logattr.User, "a refused request has no user")
	assert.NotContains(t, lines[2].Attrs, logattr.User, "a probe has no user")
}

var errStartingForTest = errors.New("starting")

func bareServer(h *harness) *server {
	return &server{
		jobs: h.jobs, hooks: errorHooks{log: discardLogger()}, log: discardLogger(), now: h.deps.Now, ticker: h.ticker.start, ping: h.deps.Ping,
		streams: make(chan struct{}, 1), downloads: make(chan struct{}, 1),
	}
}

func TestHandlersWithoutAViewerFail(t *testing.T) {
	h := newHarness(t)
	h.jobs.jobs[jobID] = sampleJob()
	id := uuid.MustParse(jobID)
	for _, tt := range []struct {
		name string
		call func(w http.ResponseWriter, r *http.Request)
	}{
		{"file", func(w http.ResponseWriter, r *http.Request) {
			bareServer(h).GetJobFile(w, r, id, uuid.MustParse(fileID))
		}},
		{"events", func(w http.ResponseWriter, r *http.Request) { bareServer(h).StreamEvents(w, r) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tt.call(w, newGet(t, "/"))
			requireProblem(t, w, http.StatusInternalServerError)
		})
	}

	s := &strictServer{d: h.deps}
	ctx := t.Context()
	body := &api.CreateJobJSONRequestBody{Url: "https://fixtures.invalid/audio"}
	for name, call := range map[string]func() error{
		"info":   func() error { _, err := s.GetInfo(ctx, api.GetInfoRequestObject{}); return err },
		"list":   func() error { _, err := s.ListJobs(ctx, api.ListJobsRequestObject{}); return err },
		"create": func() error { _, err := s.CreateJob(ctx, api.CreateJobRequestObject{Body: body}); return err },
		"get":    func() error { _, err := s.GetJob(ctx, api.GetJobRequestObject{JobId: id}); return err },
		"cancel": func() error { _, err := s.CancelJob(ctx, api.CancelJobRequestObject{JobId: id}); return err },
		"delete": func() error { _, err := s.DeleteJob(ctx, api.DeleteJobRequestObject{JobId: id}); return err },
	} {
		require.ErrorIs(t, call(), errNoViewer, name)
	}
	assert.Empty(t, h.jobs.viewerCalls(), "never a default viewer")
}
