package logattr_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

func TestRequestIDRoundTripsThroughTheContext(t *testing.T) {
	ctx := logattr.WithRequestID(t.Context(), "r-1")

	assert.Equal(t, "r-1", logattr.RequestIDFrom(ctx))
	assert.Empty(t, logattr.RequestIDFrom(t.Context()))
}

func TestContextHandlerAddsTheRequestID(t *testing.T) {
	c := &testutil.LogCapture{}
	log := slog.New(logattr.ContextHandler{Handler: c}).With(slog.String(logattr.Component, "http"))

	log.InfoContext(logattr.WithRequestID(t.Context(), "r-1"), "request")
	log.InfoContext(t.Context(), "listening")

	recs := c.Records()
	require.Len(t, recs, 2)
	assert.Equal(t, map[string]string{logattr.Component: "http", logattr.RequestID: "r-1"}, recs[0].Attrs)
	assert.Equal(t, map[string]string{logattr.Component: "http"}, recs[1].Attrs)
}

func TestContextHandlerKeepsAnExplicitRequestID(t *testing.T) {
	c := &testutil.LogCapture{}
	log := slog.New(logattr.ContextHandler{Handler: c})

	log.InfoContext(logattr.WithRequestID(t.Context(), "r-1"), "job created", slog.String(logattr.RequestID, "r-0"))

	recs := c.Records()
	require.Len(t, recs, 1)
	assert.Equal(t, "r-0", recs[0].Attrs[logattr.RequestID])
}

func TestUserRoundTripsThroughTheContext(t *testing.T) {
	assert.Equal(t, "alice", logattr.UserFrom(logattr.WithUser(t.Context(), "alice")))
	assert.Empty(t, logattr.UserFrom(t.Context()))
}

func TestContextHandlerAddsTheUserOnlyWhenSet(t *testing.T) {
	c := &testutil.LogCapture{}
	log := slog.New(logattr.ContextHandler{Handler: c})

	log.InfoContext(logattr.WithUser(t.Context(), "alice"), "yt-dlp argv")
	log.InfoContext(logattr.WithUser(t.Context(), ""), "yt-dlp argv")
	log.InfoContext(logattr.WithUser(t.Context(), "alice"), "job created", slog.String(logattr.User, "bob"))

	recs := c.Records()
	require.Len(t, recs, 3)
	assert.Equal(t, map[string]string{logattr.User: "alice"}, recs[0].Attrs)
	assert.Empty(t, recs[1].Attrs)
	assert.Equal(t, "bob", recs[2].Attrs[logattr.User])
}
