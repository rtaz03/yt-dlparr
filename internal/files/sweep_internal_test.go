package files

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempPatternIsWellFormed(t *testing.T) {
	_, err := filepath.Match(tempPattern, "")
	require.NoError(t, err)
	for name, want := range map[string]bool{
		".song.mp3.123456" + tempSuffix: true,
		"song.mp3" + tempSuffix:         false,
		".song.mp3":                     false,
	} {
		ok, err := isTempName(name)
		require.NoError(t, err)
		assert.Equal(t, want, ok, name)
	}
}
