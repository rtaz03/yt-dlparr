package jobstore

import (
	"context"
	"encoding/json"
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

const (
	idA = "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3a"
	idB = "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3b"
	idC = "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3c"
)

func testID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", n)
}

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

type reopened struct {
	*JSONL
	t    *testing.T
	path string
}

func (r reopened) fresh() *JSONL {
	r.t.Helper()
	s, err := Open(r.path)
	require.NoError(r.t, err)
	require.Empty(r.t, s.LoadReport().SkippedLines, "a record Put stored was dropped on Open")
	return s
}

func (r reopened) Get(ctx context.Context, id string) (jobs.Record, error) {
	return r.fresh().Get(ctx, id)
}

func (r reopened) List(ctx context.Context) ([]jobs.Record, error) {
	return r.fresh().List(ctx)
}

func TestJSONLWhatPutStoredSurvivesOpen(t *testing.T) {
	jobstoretest.Run(t, func(t *testing.T) jobstoretest.Store {
		t.Helper()
		path := storePath(t)
		return reopened{JSONL: openStore(t, path), t: t, path: path}
	})
}

func TestJSONLPutRefusesANonCanonicalID(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	s := openStore(t, path)
	for _, id := range []string{"", "a", "../../etc", strings.ToUpper(idA), "{" + idA + "}", idA + "0"} {
		require.ErrorIs(t, s.Put(ctx, jobstoretest.FullRecord(id, base)), ErrInvalidID, "id %q", id)
	}
	got, err := s.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.NoFileExists(t, path)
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
	a := jobstoretest.FullRecord(idA, base)
	b := jobstoretest.FullRecord(idB, base.Add(time.Minute))
	b.ErrorCode = jobs.ErrorCodeStorage
	require.NoError(t, s.Put(ctx, a))
	require.NoError(t, s.Put(ctx, b))
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord(idC, base)))
	require.NoError(t, s.Delete(ctx, idC))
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
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord(idA, base)))
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord(idB, base)))
	data := readFile(t, path)
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	assert.Len(t, lines, 2)
	assert.True(t, strings.HasSuffix(data, "\n"))
}

func TestJSONLSkipsCorruptLinesAndKeepsTheOriginal(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	writer := openStore(t, path)
	a := jobstoretest.FullRecord(idA, base)
	b := jobstoretest.FullRecord(idB, base.Add(time.Minute))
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
	assert.Equal(t, []string{idB, idA}, ids)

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

func TestJSONLSkipsLinesWhoseIDIsNotACanonicalUUID(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	writer := openStore(t, path)
	require.NoError(t, writer.Put(ctx, jobstoretest.FullRecord(idA, base)))
	require.NoError(t, writer.Close())
	good := readFile(t, path)

	var bad strings.Builder
	for _, id := range []string{
		"a",
		"../../etc",
		strings.ToUpper(idB),
		"{" + idB + "}",
		strings.ReplaceAll(idB, "-", ""),
		idB + "0",
		"6f1c2b0e-8a4d-4f3e-9b7a_2c5d1e0f9a3b",
		"6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3g",
	} {
		line, err := json.Marshal(jobstoretest.FullRecord(id, base))
		require.NoError(t, err)
		bad.Write(line)
		bad.WriteByte('\n')
	}
	original := good + bad.String()
	require.NoError(t, os.WriteFile(path, []byte(original), 0o600))

	s, err := Open(path, withNow(func() time.Time { return base }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	got, err := s.List(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, idA, got[0].ID)
	wantCopy := path + ".corrupt-20261206T100000Z"
	assert.Equal(t, LoadReport{SkippedLines: []int{2, 3, 4, 5, 6, 7, 8, 9}, CorruptCopy: wantCopy}, s.LoadReport())
	assert.Equal(t, original, readFile(t, wantCopy))
	assert.Equal(t, good, readFile(t, path))
}

func TestJSONLSkipsLinesWithAnUnknownState(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	writer := openStore(t, path)
	require.NoError(t, writer.Put(ctx, jobstoretest.FullRecord(idA, base)))
	require.NoError(t, writer.Close())
	good := readFile(t, path)

	var bad strings.Builder
	for _, state := range []jobs.State{"x", "", "QUEUED", "expired"} {
		r := jobstoretest.FullRecord(idB, base)
		r.State = state
		line, err := json.Marshal(r)
		require.NoError(t, err)
		bad.Write(line)
		bad.WriteByte('\n')
	}
	require.NoError(t, os.WriteFile(path, []byte(good+bad.String()), 0o600))

	s, err := Open(path, withNow(func() time.Time { return base }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	got, err := s.List(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, idA, got[0].ID)
	assert.Equal(t, []int{2, 3, 4, 5}, s.LoadReport().SkippedLines)
	assert.Equal(t, good, readFile(t, path))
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

	a := jobstoretest.FullRecord(idA, base)
	require.NoError(t, s.Put(ctx, a))
	before := readFile(t, path)

	fail.Store(true)
	b := jobstoretest.FullRecord(idB, base)
	require.ErrorIs(t, s.Put(ctx, b), boom)
	require.ErrorIs(t, s.Delete(ctx, idA), boom)

	after := readFile(t, path)
	assert.Equal(t, before, after, "the old file is intact")
	_, err = s.Get(ctx, idB)
	require.NoError(t, err, "the change stays in memory")
	_, err = s.Get(ctx, idA)
	require.ErrorIs(t, err, jobs.ErrNotFound)

	fail.Store(false)
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord(idC, base)))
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
	require.ErrorIs(t, s.Put(ctx, jobstoretest.FullRecord(idA, base)), boom)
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
			assert.NoError(t, s.Put(ctx, jobstoretest.FullRecord(testID(i), base)))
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
	wg.Go(func() { assert.NoError(t, s.Put(ctx, jobstoretest.FullRecord(idA, base))) })
	require.Eventually(t, func() bool { return renames.Load() == 1 }, time.Second, time.Millisecond)
	for i := range 3 {
		wg.Go(func() { assert.NoError(t, s.Put(ctx, jobstoretest.FullRecord(testID(i), base))) })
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
	require.Error(t, s.Put(ctx, jobstoretest.FullRecord(idA, base)))
	assert.NoFileExists(t, path)

	fail.Store(false)
	require.NoError(t, s.Close())
	require.NoError(t, s.Close(), "closing twice is fine")
	require.ErrorIs(t, s.Put(ctx, jobstoretest.FullRecord(idB, base)), ErrClosed)
	require.ErrorIs(t, s.Delete(ctx, idA), ErrClosed)

	again := openStore(t, path)
	got, err := again.Get(ctx, idA)
	require.NoError(t, err)
	assert.Equal(t, idA, got.ID)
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
			err = s.Put(ctx, jobstoretest.FullRecord(idA, base))
			require.ErrorIs(t, err, boom)
			assert.ErrorIs(t, err, stuck)
		})
	}
}

func TestJSONLCheckWritesReportsTheNewestRewrite(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("disk full at /secret/path")
	inRename, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s, err := Open(storePath(t), withRename(func(oldpath, newpath string) error {
		if calls.Add(1) == 1 {
			close(inRename)
			<-release
			return boom
		}
		return os.Rename(oldpath, newpath)
	}))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	require.NoError(t, s.CheckWrites(ctx))

	results := make(chan error, 2)
	secondDone := make(chan struct{})
	go func() {
		err := s.Put(ctx, jobstoretest.FullRecord(idA, base))
		<-secondDone
		results <- err
	}()
	<-inRename
	go func() {
		defer close(secondDone)
		results <- s.Put(ctx, jobstoretest.FullRecord(idB, base))
	}()
	require.Eventually(t, func() bool { return s.generation() == 2 }, time.Second, time.Millisecond)
	close(release)

	require.NoError(t, <-results, "the second rewrite succeeds")
	require.ErrorIs(t, <-results, boom, "the first rewrite's failure reaches its caller last")
	require.NoError(t, s.CheckWrites(ctx), "a failure that returns late never hides a newer success")
}

func TestJSONLCheckWritesReportsALaterFailure(t *testing.T) {
	ctx := t.Context()
	var fail atomic.Bool
	s, err := Open(storePath(t), withRename(func(oldpath, newpath string) error {
		if fail.Load() {
			return errors.New("rename failed at /secret/path")
		}
		return os.Rename(oldpath, newpath)
	}))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord(idA, base)))
	require.NoError(t, s.CheckWrites(ctx))

	fail.Store(true)
	require.Error(t, s.Delete(ctx, idA))
	err = s.CheckWrites(ctx)
	require.ErrorIs(t, err, ErrLastWriteFailed)
	assert.NotContains(t, err.Error(), "/secret/path", "the readiness reason never names a path")

	fail.Store(false)
	require.NoError(t, s.Put(ctx, jobstoretest.FullRecord(idB, base)))
	require.NoError(t, s.CheckWrites(ctx))
}

func TestJSONLStoresTheOwnerOnlyWhenSet(t *testing.T) {
	ctx := t.Context()
	path := storePath(t)
	s := openStore(t, path)
	owned := jobstoretest.FullRecord(idA, base)
	ownerless := jobstoretest.FullRecord(idB, base)
	ownerless.Owner = ""
	require.NoError(t, s.Put(ctx, owned))
	require.NoError(t, s.Put(ctx, ownerless))

	lines := map[string]map[string]any{}
	for line := range strings.Lines(readFile(t, path)) {
		var fields map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &fields))
		id, ok := fields["id"].(string)
		require.True(t, ok)
		lines[id] = fields
	}
	assert.Equal(t, "owner", lines[idA]["owner"])
	assert.NotContains(t, lines[idB], "owner")
}

func TestJSONLLoadsALineWithoutAnOwnerAsOwnerless(t *testing.T) {
	path := storePath(t)
	r := jobstoretest.FullRecord(idA, base)
	b, err := json.Marshal(r)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(b, &fields))
	delete(fields, "owner")
	line, err := json.Marshal(fields)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, append(line, '\n'), 0o600))

	s := openStore(t, path)
	assert.Equal(t, LoadReport{}, s.LoadReport())
	got, err := s.Get(t.Context(), idA)
	require.NoError(t, err)
	assert.Empty(t, got.Owner)
	r.Owner = ""
	assert.Equal(t, r, got)
}
