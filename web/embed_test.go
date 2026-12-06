package web

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFSContainsGitkeep(t *testing.T) {
	t.Parallel()

	_, err := fs.Stat(FS(), ".gitkeep")
	require.NoError(t, err)
}

func TestFSServesIndexAfterBuild(t *testing.T) {
	t.Parallel()

	f, err := FS().Open("index.html")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("web/dist/index.html not built; run the web build first")
	}
	require.NoError(t, err)
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	require.NoError(t, err)
	assert.NotZero(t, info.Size())
}
