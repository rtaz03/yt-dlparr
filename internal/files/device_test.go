package files_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

func TestDeviceIDMatchesWithinOneFolder(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	require.NoError(t, os.Mkdir(sub, 0o750))
	a, err := files.DeviceID(dir)
	require.NoError(t, err)
	b, err := files.DeviceID(sub)
	require.NoError(t, err)
	assert.Equal(t, a, b)
}

func TestDeviceIDMissingFolder(t *testing.T) {
	_, err := files.DeviceID(filepath.Join(t.TempDir(), "missing"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}
