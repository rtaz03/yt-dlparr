package jobstore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore/jobstoretest"
)

var base = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func storePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "jobs.jsonl")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // test reads a file it created in t.TempDir
	require.NoError(t, err)
	return string(b)
}

func openStore(t *testing.T, path string) *JSONL {
	t.Helper()
	s, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestJSONL(t *testing.T) {
	jobstoretest.Run(t, func(t *testing.T) jobstoretest.Store {
		t.Helper()
		return openStore(t, storePath(t))
	})
}

func TestJSONLMissingFileIsEmpty(t *testing.T) {
	path := storePath(t)
	s := openStore(t, path)
	got, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, LoadReport{}, s.LoadReport())
	assert.NoFileExists(t, path, "opening must not create the file")
}

func TestJSONLReopenReturnsWhatWasPut(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	s := openStore(t, path)
	a := jobstoretest.FullRecord("a", base)
	b := jobstoretest.FullRecord("b", base.Add(time.Minute))
	b.ErrorCode = jobs.ErrorCodeStorage
	require.NoError(t, s.Put(ctx, a))
	require.NoError(t, s.Put(ctx, b))
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord("c", base)))
	require.NoError(t, s.Delete(ctx, "c"))
	require.NoError(t, s.Close())

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.NoFileExists(t, path+".tmp")

	again := openStore(t, path)
	got, err := again.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []jobs.Record{b, a}, got)
}

func TestJSONLWritesOneRecordPerLine(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	s := openStore(t, path)
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord("a", base)))
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord("b", base)))
	data := readFile(t, path)
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	assert.Len(t, lines, 2)
	assert.True(t, strings.HasSuffix(data, "\n"))
}

func TestJSONLSkipsCorruptLinesAndKeepsTheOriginal(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	writer := openStore(t, path)
	a := jobstoretest.FullRecord("a", base)
	b := jobstoretest.FullRecord("b", base.Add(time.Minute))
	require.NoError(t, writer.Put(ctx, a))
	require.NoError(t, writer.Put(ctx, b))
	require.NoError(t, writer.Close())

	good := readFile(t, path)
	lines := strings.SplitAfter(good, "\n")
	require.Len(t, lines, 3)
	torn := lines[1][:len(lines[1])/2]
	original := lines[0] + "not json at all\n" + `{"id":""}` + "\n" + lines[1] + torn
	require.NoError(t, os.WriteFile(path, []byte(original), 0o600))

	s, err := Open(path, withNow(func() time.Time { return base }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	got, err := s.List(ctx)
	require.NoError(t, err)
	ids := make([]string, len(got))
	for i, r := range got {
		ids[i] = r.ID
	}
	assert.Equal(t, []string{"b", "a"}, ids)

	wantCopy := path + ".corrupt-20261206T100000Z"
	assert.Equal(t, LoadReport{SkippedLines: []int{2, 3, 5}, CorruptCopy: wantCopy}, s.LoadReport())
	kept := readFile(t, wantCopy)
	assert.Equal(t, original, kept)
	info, err := os.Stat(wantCopy)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	clean := readFile(t, path)
	assert.Equal(t, good, clean, "the store file is rewritten without the bad lines")

	again := openStore(t, path)
	assert.Equal(t, LoadReport{}, again.LoadReport())
}

func TestJSONLCorruptCopyNeverOverwrites(t *testing.T) {
	path := storePath(t)
	require.NoError(t, os.WriteFile(path, []byte("garbage\n"), 0o600))
	existing := path + ".corrupt-20261206T100000Z"
	require.NoError(t, os.WriteFile(existing, []byte("older"), 0o600))

	s, err := Open(path, withNow(func() time.Time { return base }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	report := s.LoadReport()
	require.NotEqual(t, existing, report.CorruptCopy)
	assert.True(t, strings.HasPrefix(report.CorruptCopy, existing))
	kept := readFile(t, report.CorruptCopy)
	assert.Equal(t, "garbage\n", kept)
	older := readFile(t, existing)
	assert.Equal(t, "older", older)
}

func TestJSONLFailedRenameKeepsOldFileAndReturnsError(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	boom := errors.New("rename failed")
	var fail atomic.Bool
	s, err := Open(path, withRename(func(oldpath, newpath string) error {
		if fail.Load() {
			return boom
		}
		return os.Rename(oldpath, newpath)
	}))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	a := jobstoretest.FullRecord("a", base)
	require.NoError(t, s.Put(ctx, a))
	before := readFile(t, path)

	fail.Store(true)
	b := jobstoretest.FullRecord("b", base)
	require.ErrorIs(t, s.Put(ctx, b), boom)
	require.ErrorIs(t, s.Delete(ctx, "a"), boom)

	after := readFile(t, path)
	assert.Equal(t, before, after, "the old file is intact")
	_, err = s.Get(ctx, "b")
	require.NoError(t, err, "the change stays in memory")
	_, err = s.Get(ctx, "a")
	require.ErrorIs(t, err, jobs.ErrNotFound)

	fail.Store(false)
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord("c", base)))
	again := openStore(t, path)
	got, err := again.List(ctx)
	require.NoError(t, err)
	assert.Len(t, got, 2, "the next successful write carries the earlier changes")
}

func TestJSONLFailedSyncReturnsError(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	boom := errors.New("sync failed")
	s, err := Open(path, withSync(func(*os.File) error { return boom }))
	require.NoError(t, err)
	require.ErrorIs(t, s.Put(ctx, jobstoretest.FullRecord("a", base)), boom)
	assert.NoFileExists(t, path)
	require.ErrorIs(t, s.Close(), boom)
}

func TestJSONLConcurrentPutsAllPersist(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	s := openStore(t, path)
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			assert.NoError(t, s.Put(ctx, jobstoretest.FullRecord(fmt.Sprintf("job-%02d", i), base)))
		})
	}
	wg.Wait()
	require.NoError(t, s.Close())
	again := openStore(t, path)
	got, err := again.List(ctx)
	require.NoError(t, err)
	assert.Len(t, got, 32)
}

func TestJSONLCoalescesWaitingWrites(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	release := make(chan struct{})
	var renames atomic.Int32
	s, err := Open(path, withRename(func(oldpath, newpath string) error {
		if renames.Add(1) == 1 {
			<-release
		}
		return os.Rename(oldpath, newpath)
	}))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	var wg sync.WaitGroup
	wg.Go(func() { assert.NoError(t, s.Put(ctx, jobstoretest.FullRecord("first", base))) })
	require.Eventually(t, func() bool { return renames.Load() == 1 }, time.Second, time.Millisecond)
	for i := range 3 {
		wg.Go(func() { assert.NoError(t, s.Put(ctx, jobstoretest.FullRecord(fmt.Sprintf("w%d", i), base))) })
	}
	require.Eventually(t, func() bool { return s.generation() == 4 }, time.Second, time.Millisecond)
	close(release)
	wg.Wait()

	assert.Equal(t, int32(2), renames.Load(), "the three waiting writes share one rewrite")
	again := openStore(t, path)
	got, err := again.List(ctx)
	require.NoError(t, err)
	assert.Len(t, got, 4)
}

func TestJSONLCloseFlushes(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	var fail atomic.Bool
	fail.Store(true)
	s, err := Open(path, withRename(func(oldpath, newpath string) error {
		if fail.Load() {
			return errors.New("rename failed")
		}
		return os.Rename(oldpath, newpath)
	}))
	require.NoError(t, err)
	require.Error(t, s.Put(ctx, jobstoretest.FullRecord("a", base)))
	assert.NoFileExists(t, path)

	fail.Store(false)
	require.NoError(t, s.Close())
	require.NoError(t, s.Close(), "closing twice is fine")
	require.ErrorIs(t, s.Put(ctx, jobstoretest.FullRecord("b", base)), ErrClosed)
	require.ErrorIs(t, s.Delete(ctx, "a"), ErrClosed)

	again := openStore(t, path)
	got, err := again.Get(ctx, "a")
	require.NoError(t, err)
	assert.Equal(t, "a", got.ID)
}

func TestJSONLFailedWriteReportsTheTempCleanupError(t *testing.T) {
	ctx := t.Context()
	boom, stuck := errors.New("rename failed"), errors.New("remove failed")
	var fail atomic.Bool
	rename := withRename(func(oldpath, newpath string) error {
		if fail.Load() {
			return boom
		}
		return os.Rename(oldpath, newpath)
	})
	syncs := withSync(func(f *os.File) error {
		if fail.Load() && strings.HasSuffix(f.Name(), ".tmp") {
			return boom
		}
		return f.Sync()
	})
	remove := withRemove(func(name string) error {
		if fail.Load() {
			return stuck
		}
		return os.Remove(name)
	})
	for name, opt := range map[string]option{"rename": rename, "temp write": syncs} {
		t.Run(name, func(t *testing.T) {
			fail.Store(false)
			s, err := Open(storePath(t), opt, remove)
			require.NoError(t, err)
			t.Cleanup(func() { _ = s.Close() })
			fail.Store(true)
			err = s.Put(ctx, jobstoretest.FullRecord("a", base))
			require.ErrorIs(t, err, boom)
			assert.ErrorIs(t, err, stuck)
		})
	}
}
