package files_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

func TestFreeSpace(t *testing.T) {
	free, err := files.FreeSpace(t.TempDir())
	require.NoError(t, err)
	assert.Positive(t, free)
}

func TestFreeSpaceMissingFolder(t *testing.T) {
	_, err := files.FreeSpace(filepath.Join(t.TempDir(), "missing"))
	assert.Error(t, err)
}
