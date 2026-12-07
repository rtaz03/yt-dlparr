package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

func TestReadinessChangesAreLoggedOncePerChange(t *testing.T) {
	c := &testutil.LogCapture{}
	var failing error
	w := watchReady("folders", func(context.Context) error { return failing }, slog.New(c))

	require.NoError(t, w(t.Context()))
	failing = errors.New("not writable: YTDLPARR_AUDIO_DIR")
	require.Error(t, w(t.Context()))
	require.Error(t, w(t.Context()))
	failing = nil
	require.NoError(t, w(t.Context()))
	require.NoError(t, w(t.Context()))

	recs := c.Find("readiness changed")
	require.Len(t, recs, 2, c.String())
	assert.Equal(t, slog.LevelWarn, recs[0].Level)
	assert.Equal(t, map[string]string{logattr.Check: "folders", logattr.Ready: "false", logattr.Err: "not writable: YTDLPARR_AUDIO_DIR"}, recs[0].Attrs)
	assert.Equal(t, slog.LevelInfo, recs[1].Level)
	assert.Equal(t, map[string]string{logattr.Check: "folders", logattr.Ready: "true"}, recs[1].Attrs)
}

func TestFolderCheckLogsOncePerChange(t *testing.T) {
	c := &testutil.LogCapture{}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	broken := false
	check := &folderCheck{
		folders: []folder{{"YTDLPARR_AUDIO_DIR", "/audio"}},
		probe: func(string) error {
			if broken {
				return errors.New("permission denied")
			}
			return nil
		},
		now:   func() time.Time { return now },
		every: 30 * time.Second,
		log:   slog.New(c),
	}
	broken = true
	for range 3 {
		_ = check.check(t.Context())
		now = now.Add(time.Minute)
	}
	broken = false
	for range 2 {
		_ = check.check(t.Context())
		now = now.Add(time.Minute)
	}

	bad := c.Find("folder not writable")
	require.Len(t, bad, 1, c.String())
	assert.Equal(t, "YTDLPARR_AUDIO_DIR", bad[0].Attrs[logattr.Setting])
	good := c.Find("folder writable again")
	require.Len(t, good, 1, c.String())
	assert.Equal(t, slog.LevelInfo, good[0].Level)
}
