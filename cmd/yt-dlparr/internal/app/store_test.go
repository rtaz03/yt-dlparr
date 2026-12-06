package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
)

type flakyStore struct {
	*jobstore.Memory
	err error
}

func (s *flakyStore) Put(ctx context.Context, r jobs.Record) error {
	if s.err != nil {
		return s.err
	}
	return s.Memory.Put(ctx, r)
}

func (s *flakyStore) Delete(ctx context.Context, id string) error {
	if s.err != nil {
		return s.err
	}
	return s.Memory.Delete(ctx, id)
}

func TestTrackedStoreReportsTheLastWrite(t *testing.T) {
	inner := &flakyStore{Memory: jobstore.NewMemory()}
	s := &trackedStore{store: inner}
	ctx := t.Context()
	require.NoError(t, s.check(ctx))

	inner.err = errors.New("disk full at /secret/path")
	require.Error(t, s.Put(ctx, jobs.Record{ID: "a"}))
	err := s.check(ctx)
	require.ErrorIs(t, err, errStoreWrite)
	assert.NotContains(t, err.Error(), "/secret/path", "the readiness reason never names a path")

	inner.err = nil
	require.NoError(t, s.Put(ctx, jobs.Record{ID: "a"}))
	require.NoError(t, s.check(ctx))

	inner.err = errors.New("read-only")
	require.Error(t, s.Delete(ctx, "a"))
	require.ErrorIs(t, s.check(ctx), errStoreWrite)
	inner.err = nil
	require.NoError(t, s.Delete(ctx, "a"))
	require.NoError(t, s.check(ctx))

	got, err := s.Get(ctx, "a")
	require.ErrorIs(t, err, jobs.ErrNotFound)
	assert.Empty(t, got.ID)
	list, err := s.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, list)
}
