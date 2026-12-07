package integration_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCustomStagingFolderBesideTheSaveFolders(t *testing.T) {
	f := newFolders(t)
	staging := filepath.Join(filepath.Dir(f.audio), ".yt-dlparr-staging")
	settings := map[string]string{"YTDLPARR_STAGING_DIR": staging}

	first := start(t, f, settings)
	kept := first.create(t, "https://fixtures.invalid/audio", false)
	done := first.waitState(t, kept.ID, "completed")
	require.Len(t, done.Files, 1)
	assert.DirExists(t, filepath.Join(staging, kept.ID), "an unsaved file waits in the configured staging folder")
	assert.NoDirExists(t, filepath.Join(f.data, "staging"))
	saved := first.create(t, "https://fixtures.invalid/audio", true)
	first.waitState(t, saved.ID, "completed")
	assert.NoDirExists(t, filepath.Join(staging, saved.ID))
	first.shutdown(t)

	orphan := filepath.Join(staging, "00000000-0000-4000-8000-000000000999")
	require.NoError(t, os.MkdirAll(orphan, 0o750))
	other := filepath.Join(staging, "not-a-job", "keep.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(other), 0o750))
	require.NoError(t, os.WriteFile(other, []byte("x"), 0o600))

	second := start(t, f, settings)
	assert.NoDirExists(t, orphan)
	assert.FileExists(t, other, "the sweep only removes job folders")
	r, err := second.get(t, "/api/jobs/"+kept.ID+"/files/"+done.Files[0].ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, r.status)
	second.shutdown(t)
}
