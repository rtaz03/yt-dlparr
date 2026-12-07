package jobstore

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
)

var (
	ErrClosed          = errors.New("job store closed")
	ErrInvalidID       = errors.New("job ID is not a canonical lowercase UUID")
	ErrLastWriteFailed = errors.New("last write failed")
)

type LoadReport struct {
	SkippedLines []int
	CorruptCopy  string
}

type JSONL struct {
	path   string
	rename func(oldpath, newpath string) error
	remove func(name string) error
	sync   func(f *os.File) error
	now    func() time.Time

	mu      sync.Mutex
	records map[string]jobs.Record
	gen     uint64
	closed  bool
	lastErr error

	wmu     sync.Mutex
	written uint64

	report LoadReport
}

type option func(*JSONL)

func Open(path string, opts ...option) (*JSONL, error) {
	s := &JSONL{
		path:    filepath.Clean(path),
		rename:  os.Rename,
		remove:  os.Remove,
		sync:    (*os.File).Sync,
		now:     time.Now,
		records: map[string]jobs.Record{},
	}
	for _, o := range opts {
		o(s)
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read job store: %w", err)
	}
	s.report.SkippedLines = s.load(data)
	if len(s.report.SkippedLines) == 0 {
		return s, nil
	}
	if s.report.CorruptCopy, err = s.keepCorrupt(data); err != nil {
		return nil, err
	}
	if err := s.write(s.snapshot()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *JSONL) LoadReport() LoadReport {
	r := s.report
	r.SkippedLines = slices.Clone(r.SkippedLines)
	return r
}

func (s *JSONL) load(data []byte) []int {
	var skipped []int
	lines := bytes.Split(data, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		var r jobs.Record
		if err := json.Unmarshal(line, &r); err != nil || !canonicalUUID(r.ID) || !r.State.Valid() {
			skipped = append(skipped, i+1)
			continue
		}
		s.records[r.ID] = r
	}
	return skipped
}

func canonicalUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}

func (s *JSONL) keepCorrupt(data []byte) (string, error) {
	base := s.path + ".corrupt-" + s.now().UTC().Format("20060102T150405Z")
	name := base
	for n := 1; ; n++ {
		f, err := os.OpenFile(filepath.Clean(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			name = fmt.Sprintf("%s-%d", base, n)
			continue
		}
		if err != nil {
			return "", fmt.Errorf("keep corrupt job store: %w", err)
		}
		_, err = f.Write(data)
		err = errors.Join(err, s.sync(f), f.Close())
		if err != nil {
			return "", fmt.Errorf("keep corrupt job store: %w", err)
		}
		return name, nil
	}
}

func (s *JSONL) Put(ctx context.Context, r jobs.Record) error {
	if !canonicalUUID(r.ID) {
		return fmt.Errorf("put job %q: %w", r.ID, ErrInvalidID)
	}
	return s.mutate(ctx, func() { s.records[r.ID] = r.Clone() })
}

func (s *JSONL) Get(_ context.Context, id string) (jobs.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[id]
	if !ok {
		return jobs.Record{}, jobs.ErrNotFound
	}
	return r.Clone(), nil
}

func (s *JSONL) List(_ context.Context) ([]jobs.Record, error) {
	out := s.snapshot()
	slices.Reverse(out)
	return out, nil
}

func (s *JSONL) Delete(ctx context.Context, id string) error {
	return s.mutate(ctx, func() { delete(s.records, id) })
}

func (s *JSONL) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return s.flush(0)
}

func (s *JSONL) mutate(_ context.Context, change func()) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClosed
	}
	change()
	s.gen++
	mine := s.gen
	s.mu.Unlock()
	return s.flush(mine)
}

func (s *JSONL) flush(want uint64) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.mu.Lock()
	if want == 0 {
		want = s.gen
	}
	if s.written >= want {
		s.mu.Unlock()
		return nil
	}
	gen := s.gen
	recs := s.snapshotLocked()
	s.mu.Unlock()
	err := s.write(recs)
	s.mu.Lock()
	s.lastErr = err
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.written = gen
	return nil
}

func (s *JSONL) CheckWrites(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastErr != nil {
		return ErrLastWriteFailed
	}
	return nil
}

func (s *JSONL) generation() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen
}

func (s *JSONL) snapshot() []jobs.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *JSONL) snapshotLocked() []jobs.Record {
	out := make([]jobs.Record, 0, len(s.records))
	for _, r := range s.records {
		out = append(out, r.Clone())
	}
	slices.SortFunc(out, func(a, b jobs.Record) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (s *JSONL) write(recs []jobs.Record) error {
	var buf bytes.Buffer
	for _, r := range recs {
		line, err := json.Marshal(r)
		if err != nil {
			return fmt.Errorf("encode job %s: %w", r.ID, err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	tmp := s.path + ".tmp"
	if err := s.writeTemp(tmp, buf.Bytes()); err != nil {
		return fmt.Errorf("write job store: %w", errors.Join(err, s.removeTemp(tmp)))
	}
	if err := s.rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace job store: %w", errors.Join(err, s.removeTemp(tmp)))
	}
	if err := s.syncDir(); err != nil {
		return fmt.Errorf("sync job store folder: %w", err)
	}
	return nil
}

func (s *JSONL) writeTemp(name string, data []byte) error {
	if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(filepath.Clean(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = s.sync(f)
	}
	return errors.Join(err, f.Close())
}

func (s *JSONL) removeTemp(name string) error {
	if err := s.remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove temporary job store: %w", err)
	}
	return nil
}

func (s *JSONL) syncDir() error {
	d, err := os.Open(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	return errors.Join(s.sync(d), d.Close())
}

func withRename(fn func(oldpath, newpath string) error) option {
	return func(s *JSONL) { s.rename = fn }
}

func withRemove(fn func(name string) error) option {
	return func(s *JSONL) { s.remove = fn }
}

func withSync(fn func(f *os.File) error) option {
	return func(s *JSONL) { s.sync = fn }
}

func withNow(fn func() time.Time) option {
	return func(s *JSONL) { s.now = fn }
}
