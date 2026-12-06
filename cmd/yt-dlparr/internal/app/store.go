package app

import (
	"context"
	"errors"
	"sync"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
)

var errStoreWrite = errors.New("last write failed")

type trackedStore struct {
	store jobs.Store

	mu  sync.Mutex
	err error
}

func (s *trackedStore) Put(ctx context.Context, r jobs.Record) error {
	return s.track(s.store.Put(ctx, r))
}

func (s *trackedStore) Get(ctx context.Context, id string) (jobs.Record, error) {
	return s.store.Get(ctx, id)
}

func (s *trackedStore) List(ctx context.Context) ([]jobs.Record, error) {
	return s.store.List(ctx)
}

func (s *trackedStore) Delete(ctx context.Context, id string) error {
	return s.track(s.store.Delete(ctx, id))
}

func (s *trackedStore) track(err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
	return err
}

func (s *trackedStore) check(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return errStoreWrite
	}
	return nil
}
