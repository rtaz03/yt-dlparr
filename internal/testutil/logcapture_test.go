package testutil_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

const (
	keyComponent = "component"
	keyJobID     = "job_id"
	keyStep      = "step"
	keyConfig    = "config"
	keyPort      = "port"
)

func TestLogCaptureKeepsRecordsWithTheirAttributes(t *testing.T) {
	c := &testutil.LogCapture{}
	log := slog.New(c).With(slog.String(keyComponent, "jobs"))

	log.InfoContext(t.Context(), "job started", slog.String(keyJobID, "j1"), slog.Group(keyConfig, slog.Int(keyPort, 8080)))
	log.DebugContext(t.Context(), "step", slog.String(keyStep, "merge"))

	recs := c.Records()
	require.Len(t, recs, 2)
	assert.Equal(t, slog.LevelInfo, recs[0].Level)
	assert.Equal(t, "job started", recs[0].Message)
	assert.Equal(t, map[string]string{"component": "jobs", "job_id": "j1", "config.port": "8080"}, recs[0].Attrs)
	assert.Equal(t, slog.LevelDebug, recs[1].Level)
}

func TestLogCaptureFindsRecordsByMessage(t *testing.T) {
	c := &testutil.LogCapture{}
	log := slog.New(c)
	log.InfoContext(t.Context(), "job created", slog.String(keyJobID, "j1"))
	log.InfoContext(t.Context(), "job created", slog.String(keyJobID, "j2"))
	log.InfoContext(t.Context(), "job started", slog.String(keyJobID, "j1"))

	assert.Len(t, c.Find("job created"), 2)
	assert.Len(t, c.FindWith("job created", "job_id", "j2"), 1)
	assert.Equal(t, "job created job_id=j1\njob created job_id=j2\njob started job_id=j1\n", c.String())
}
