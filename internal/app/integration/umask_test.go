package integration_test

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheUmaskSettingSetsTheModesOfSavedFilesAndFolders(t *testing.T) {
	f := newFolders(t)
	in := start(t, f, map[string]string{"YTDLPARR_UMASK": "002"})
	r, err := in.do(t, http.MethodPost, "/api/jobs", `{"url": "https://fixtures.invalid/video", "options": {"audioOnly": false, "saveToServer": true}}`)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var created job
	require.NoError(t, json.Unmarshal(r.body, &created))
	in.waitState(t, created.ID, "completed")
	in.shutdown(t)

	modes := map[string]fs.FileMode{}
	require.NoError(t, filepath.WalkDir(f.video, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == f.video {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(f.video, path)
		modes[filepath.ToSlash(rel)] = info.Mode()
		return err
	}))
	const stem = "Short Test Video 7 At 15 Seconds [almHxrDJeuE]"
	const folder = "Unknown"
	assert.Equal(t, map[string]fs.FileMode{
		folder:                       fs.ModeDir | 0o775,
		folder + "/" + stem + ".mp4": 0o664,
		folder + "/" + stem + ".nfo": 0o664,
	}, modes)
}
