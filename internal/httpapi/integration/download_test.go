package integration_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAudioJobEndsInADownload(t *testing.T) {
	e := startServer(t)
	created := e.create(t, audioJob)
	assert.Equal(t, "queued", created.State)

	j := e.waitTerminal(t, created.ID)
	require.Equal(t, "completed", j.State, "error: %v", j.Error)
	require.Len(t, j.Files, 1)
	f := j.Files[0]
	assert.Equal(t, "main", f.Role)
	const name = "Short Test Video 7 At 15 Seconds [almHxrDJeuE].mp3"
	assert.Equal(t, name, f.Name)
	require.NotNil(t, f.SavedPath)
	assert.Equal(t, "Music/"+name, *f.SavedPath)
	assert.Equal(t, map[string]any{
		"title": "Short Test Video 7 At 15 Seconds", "uploader": "Test Uploader", "durationSeconds": 15.0, "site": "YouTube",
	}, j.Meta)

	saved, err := os.ReadFile(filepath.Join(e.audioDir, "Music", name))
	require.NoError(t, err)
	assert.Equal(t, int64(len(saved)), f.Size)

	r := e.do(t, http.MethodGet, "/api/jobs/"+j.ID+"/files/"+f.ID, "", nil)
	require.Equal(t, http.StatusOK, r.status)
	assert.Equal(t, saved, r.body)
	assert.Equal(t, "application/octet-stream", r.header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="`+name+`"; filename*=UTF-8''Short%20Test%20Video%207%20At%2015%20Seconds%20%5BalmHxrDJeuE%5D.mp3`, r.header.Get("Content-Disposition"))

	r = e.do(t, http.MethodGet, "/api/jobs/"+j.ID+"/files/"+f.ID, "", map[string]string{"Range": "bytes=0-1"})
	require.Equal(t, http.StatusPartialContent, r.status)
	assert.Equal(t, saved[:2], r.body)

	r = e.do(t, http.MethodGet, "/api/jobs", "", nil)
	require.Equal(t, http.StatusOK, r.status)
	var list []job
	require.NoError(t, json.Unmarshal(r.body, &list))
	require.Len(t, list, 1)
	assert.Equal(t, j.ID, list[0].ID)

	require.NoError(t, os.Remove(filepath.Join(e.audioDir, "Music", name)))
	r = e.do(t, http.MethodGet, "/api/jobs/"+j.ID+"/files/"+f.ID, "", nil)
	assert.Equal(t, http.StatusGone, r.status)
	assert.Contains(t, string(r.body), `"/problems/missing"`)
}

func TestBrowserOnlyJobIsServedFromStaging(t *testing.T) {
	e := startServer(t)
	created := e.create(t, `{"url": "https://fixtures.invalid/audio", "options": {"audioOnly": true, "saveToServer": false}}`)
	j := e.waitTerminal(t, created.ID)
	require.Equal(t, "completed", j.State, "error: %v", j.Error)
	require.Len(t, j.Files, 1)
	assert.Nil(t, j.Files[0].SavedPath)

	r := e.do(t, http.MethodGet, "/api/jobs/"+j.ID+"/files/"+j.Files[0].ID, "", nil)
	require.Equal(t, http.StatusOK, r.status)
	assert.Len(t, r.body, int(j.Files[0].Size))
	entries, err := os.ReadDir(e.audioDir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestFailedJobCarriesYtDlpsError(t *testing.T) {
	e := startServer(t)
	created := e.create(t, `{"url": "https://fixtures.invalid/failure", "options": {"audioOnly": true}}`)
	j := e.waitTerminal(t, created.ID)
	require.Equal(t, "failed", j.State)
	require.NotNil(t, j.ErrorCode)
	assert.Equal(t, "ytdlp", *j.ErrorCode)
	require.NotNil(t, j.Error)
	assert.Contains(t, *j.Error, "ERROR:")
	assert.Empty(t, j.Files)
	assert.Nil(t, j.Meta, "the job failed before yt-dlp read the page")
}

func TestVideoJobServesItsNFOBesideTheVideo(t *testing.T) {
	for _, save := range []bool{true, false} {
		t.Run(map[bool]string{true: "saved", false: "browser"}[save], func(t *testing.T) {
			e := startServer(t)
			body := `{"url": "https://fixtures.invalid/video", "options": {}}`
			if !save {
				body = `{"url": "https://fixtures.invalid/video", "options": {"saveToServer": false}}`
			}
			j := e.waitTerminal(t, e.create(t, body).ID)
			require.Equal(t, "completed", j.State, "error: %v", j.Error)
			require.Len(t, j.Files, 2)
			const stem = "Short Test Video 7 At 15 Seconds [almHxrDJeuE]"
			assert.Equal(t, []string{"main", "nfo"}, []string{j.Files[0].Role, j.Files[1].Role})
			assert.Equal(t, []string{stem + ".mp4", stem + ".nfo"}, []string{j.Files[0].Name, j.Files[1].Name})

			r := e.do(t, http.MethodGet, "/api/jobs/"+j.ID+"/files/"+j.Files[1].ID, "", nil)
			require.Equal(t, http.StatusOK, r.status)
			assert.Contains(t, string(r.body), `<uniqueid type="youtube" default="true">almHxrDJeuE</uniqueid>`)
			assert.Equal(t, int64(len(r.body)), j.Files[1].Size)
			assert.Contains(t, r.header.Get("Content-Disposition"), `filename="`+stem+`.nfo"`)
			if save {
				saved, err := os.ReadFile(filepath.Join(e.videoDir, stem+".nfo"))
				require.NoError(t, err)
				assert.Equal(t, saved, r.body)
			}
		})
	}
}
