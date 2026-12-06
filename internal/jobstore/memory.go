package jobstore

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
)

type Memory struct {
	mu      sync.RWMutex
	records map[string]jobs.Record
}

func NewMemory() *Memory {
	return &Memory{records: map[string]jobs.Record{}}
}

func (m *Memory) Put(_ context.Context, r jobs.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records[r.ID] = r.Clone()
	return nil
}

func (m *Memory) Get(_ context.Context, id string) (jobs.Record, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.records[id]
	if !ok {
		return jobs.Record{}, jobs.ErrNotFound
	}
	return r.Clone(), nil
}

func (m *Memory) List(_ context.Context) ([]jobs.Record, error) {
	m.mu.RLock()
	out := make([]jobs.Record, 0, len(m.records))
	for _, r := range m.records {
		out = append(out, r.Clone())
	}
	m.mu.RUnlock()
	slices.SortFunc(out, func(a, b jobs.Record) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	return out, nil
}

func (m *Memory) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.records, id)
	return nil
}
