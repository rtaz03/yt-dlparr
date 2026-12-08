package integration_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const slowJob = `{"url": "https://fixtures.invalid/slow", "options": {"audioOnly": true}}`

var (
	asAlice = map[string]string{userHeader: "alice"}
	asBob   = map[string]string{userHeader: "bob"}
)

func (e env) createAs(t *testing.T, header map[string]string, body string) job {
	t.Helper()
	r := e.do(t, http.MethodPost, "/api/jobs", body, header)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var j job
	require.NoError(t, json.Unmarshal(r.body, &j))
	return j
}

func (e env) getAs(t *testing.T, header map[string]string, id string) (int, job) {
	t.Helper()
	r := e.do(t, http.MethodGet, "/api/jobs/"+id, "", header)
	var j job
	if r.status == http.StatusOK {
		require.NoError(t, json.Unmarshal(r.body, &j))
	}
	return r.status, j
}

func (e env) waitTerminalAs(t *testing.T, header map[string]string, id string) job {
	t.Helper()
	var j job
	require.Eventually(t, func() bool {
		var status int
		status, j = e.getAs(t, header, id)
		return status == http.StatusOK && (j.State == "completed" || j.State == "failed" || j.State == "cancelled")
	}, 30*time.Second, 20*time.Millisecond)
	return j
}

func (e env) listAs(t *testing.T, header map[string]string) []string {
	t.Helper()
	r := e.do(t, http.MethodGet, "/api/jobs", "", header)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	var list []job
	require.NoError(t, json.Unmarshal(r.body, &list))
	ids := make([]string, 0, len(list))
	for _, j := range list {
		ids = append(ids, j.ID)
	}
	return ids
}

func TestAnotherUsersJobIsNotFoundOnEveryRoute(t *testing.T) {
	e := startServer(t, withUsers)
	done := e.createAs(t, asAlice, audioJob)
	finished := e.waitTerminalAs(t, asAlice, done.ID)
	require.Equal(t, "completed", finished.State, "error: %v", finished.Error)
	require.Len(t, finished.Files, 1)
	file := finished.Files[0]
	running := e.createAs(t, asAlice, slowJob)

	for _, id := range []string{done.ID, running.ID} {
		status, _ := e.getAs(t, asBob, id)
		assert.Equal(t, http.StatusNotFound, status, "get %s", id)
		r := e.do(t, http.MethodPost, "/api/jobs/"+id+"/cancel", "", asBob)
		assert.Equal(t, http.StatusNotFound, r.status, "cancel %s, whatever its state", id)
		r = e.do(t, http.MethodDelete, "/api/jobs/"+id, "", asBob)
		assert.Equal(t, http.StatusNoContent, r.status, "delete %s", id)
		assert.Empty(t, r.body)
	}
	fileURL := "/api/jobs/" + done.ID + "/files/" + file.ID
	r := e.do(t, http.MethodGet, fileURL, "", asBob)
	assert.Equal(t, http.StatusNotFound, r.status)
	assert.Contains(t, string(r.body), `"code":"no_file"`)

	status, again := e.getAs(t, asAlice, done.ID)
	require.Equal(t, http.StatusOK, status, "bob's delete left the job alone")
	assert.Equal(t, "completed", again.State)
	status, again = e.getAs(t, asAlice, running.ID)
	require.Equal(t, http.StatusOK, status)
	assert.NotEqual(t, "cancelled", again.State, "bob's cancel left the job alone")
	assert.Equal(t, http.StatusOK, e.do(t, http.MethodGet, fileURL, "", asAlice).status)

	require.NotNil(t, file.SavedPath)
	require.NoError(t, os.Remove(filepath.Join(e.audioDir, *file.SavedPath)))
	r = e.do(t, http.MethodGet, fileURL, "", asBob)
	assert.Equal(t, http.StatusNotFound, r.status, "another user's missing file is a 404, not a 410")
	r = e.do(t, http.MethodGet, fileURL, "", asAlice)
	assert.Equal(t, http.StatusGone, r.status, "the owner learns the file is missing")

	r = e.do(t, http.MethodPost, "/api/jobs/"+running.ID+"/cancel", "", asAlice)
	assert.Equal(t, http.StatusOK, r.status, string(r.body))
}

func TestEachUserListsOnlyTheirOwnJobs(t *testing.T) {
	e := startServer(t, withUsers)
	a1 := e.createAs(t, asAlice, slowJob)
	b1 := e.createAs(t, asBob, slowJob)
	a2 := e.createAs(t, asAlice, slowJob)

	assert.Equal(t, []string{a2.ID, a1.ID}, e.listAs(t, asAlice), "newest first")
	assert.Equal(t, []string{b1.ID}, e.listAs(t, asBob))
	assert.Empty(t, e.listAs(t, map[string]string{userHeader: "carol"}))

	for _, j := range []struct {
		id     string
		header map[string]string
	}{{a1.ID, asAlice}, {b1.ID, asBob}, {a2.ID, asAlice}} {
		r := e.do(t, http.MethodPost, "/api/jobs/"+j.id+"/cancel", "", j.header)
		require.Equal(t, http.StatusOK, r.status, string(r.body))
	}
}

func TestTheEventStreamNeverShowsAnotherUsersJob(t *testing.T) {
	e := startServer(t, withUsers)
	bobs := e.eventsWith(t, asBob)
	alices := e.eventsWith(t, asAlice)

	hidden := e.createAs(t, asAlice, audioJob)
	alices.until(t, jobFrame(hidden.ID, "completed"))
	r := e.do(t, http.MethodDelete, "/api/jobs/"+hidden.ID, "", asAlice)
	require.Equal(t, http.StatusNoContent, r.status)
	alices.until(t, func(f frame) bool { return f.event == "job-removed" && strings.Contains(f.data, hidden.ID) })

	own := e.createAs(t, asBob, audioJob)
	seen := bobs.until(t, jobFrame(own.ID, "completed"))
	assert.NotContains(t, bobs.raw.String(), hidden.ID)
	assert.False(t, slices.ContainsFunc(seen, func(f frame) bool { return strings.Contains(f.data, hidden.ID) }))
}

func TestSignInIsRequiredOnTheAPIWhenOn(t *testing.T) {
	e := startServer(t, withUsers)
	r := e.do(t, http.MethodGet, "/api/jobs", "", nil)
	assert.Equal(t, http.StatusForbidden, r.status)
	assert.Contains(t, string(r.body), `"code":"sign_in_required"`)

	r = e.do(t, http.MethodGet, "/api/info", "", asAlice)
	require.Equal(t, http.StatusOK, r.status)
	var info struct {
		User *string `json:"user"`
	}
	require.NoError(t, json.Unmarshal(r.body, &info))
	require.NotNil(t, info.User)
	assert.Equal(t, "alice", *info.User)

	assert.Equal(t, http.StatusOK, e.do(t, http.MethodGet, "/livez", "", nil).status)
	assert.Contains(t, e.logs.String(), "reason=user")
	assert.Contains(t, e.logs.String(), "user=alice")
}

func TestWithUsersOffEveryJobIsShared(t *testing.T) {
	e := startServer(t)
	a := e.createAs(t, asAlice, slowJob)
	b := e.createAs(t, asBob, slowJob)
	assert.Equal(t, []string{b.ID, a.ID}, e.listAs(t, nil))
	assert.Equal(t, []string{b.ID, a.ID}, e.listAs(t, asBob), "the header is ignored when the feature is off")
	status, _ := e.getAs(t, asBob, a.ID)
	assert.Equal(t, http.StatusOK, status)

	r := e.do(t, http.MethodGet, "/api/info", "", asAlice)
	require.Equal(t, http.StatusOK, r.status)
	assert.Contains(t, string(r.body), `"user":null`)

	r = e.do(t, http.MethodPost, "/api/jobs/"+a.ID+"/cancel", "", asBob)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	r = e.do(t, http.MethodPost, "/api/jobs/"+b.ID+"/cancel", "", nil)
	require.Equal(t, http.StatusOK, r.status, string(r.body))
	assert.NotContains(t, e.logs.String(), "user=")
}
