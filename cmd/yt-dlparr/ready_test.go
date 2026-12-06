package main

import (
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFolderCheckRechecksEvery30Seconds(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	broken := map[string]bool{}
	probes := 0
	c := &folderCheck{
		folders: []folder{{"YTDLPARR_DATA_DIR", "/data"}, {"YTDLPARR_VIDEO_DIR", ""}, {"YTDLPARR_AUDIO_DIR", "/audio"}},
		probe: func(dir string) error {
			probes++
			if broken[dir] {
				return errors.New("permission denied: " + dir)
			}
			return nil
		},
		now:   func() time.Time { return now },
		every: 30 * time.Second,
		log:   slog.New(slog.DiscardHandler),
	}

	require.NoError(t, c.check(t.Context()))
	assert.Equal(t, 2, probes)

	broken["/audio"] = true
	now = now.Add(29 * time.Second)
	require.NoError(t, c.check(t.Context()), "cached until 30 s have passed")
	assert.Equal(t, 2, probes)

	now = now.Add(time.Second)
	err := c.check(t.Context())
	require.Error(t, err)
	assert.Equal(t, "not writable: YTDLPARR_AUDIO_DIR", err.Error())
	assert.NotContains(t, err.Error(), "/audio")

	broken["/data"] = true
	now = now.Add(30 * time.Second)
	require.EqualError(t, c.check(t.Context()), "not writable: YTDLPARR_DATA_DIR, YTDLPARR_AUDIO_DIR")

	broken = map[string]bool{}
	now = now.Add(30 * time.Second)
	assert.NoError(t, c.check(t.Context()))
}
