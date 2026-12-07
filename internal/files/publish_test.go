package files_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

type fixture struct {
	base, staging, save, staged string
}

func newFixture(t *testing.T, rel string) fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	f := fixture{
		base:    base,
		staging: filepath.Join(base, "data", "staging", "job-1"),
		save:    filepath.Join(base, "save"),
	}
	f.staged = filepath.Join(f.staging, rel)
	writeFile(t, f.staged, "staged content")
	require.NoError(t, os.MkdirAll(f.save, 0o750))
	return f
}

type linkFunc struct {
	mu         sync.Mutex
	staged     string
	fromStaged error
	fromTemp   error
	calls      []string
}

func (l *linkFunc) link(oldname, newname string) error {
	l.mu.Lock()
	l.calls = append(l.calls, filepath.Base(newname))
	l.mu.Unlock()
	errno := l.fromTemp
	if oldname == l.staged {
		errno = l.fromStaged
	}
	if errno != nil {
		return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: errno}
	}
	return os.Link(oldname, newname)
}

func (l *linkFunc) rootLink(root *os.Root, oldname, newname string) error {
	l.mu.Lock()
	l.calls = append(l.calls, filepath.Base(newname))
	l.mu.Unlock()
	if l.fromTemp != nil {
		return &os.LinkError{Op: "linkat", Old: oldname, New: newname, Err: l.fromTemp}
	}
	return root.Link(oldname, newname)
}

func TestPublishLink(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	rel, err := files.Publisher{}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	assert.Equal(t, "Title.mp3", rel)
	dest := filepath.Join(f.save, "Title.mp3")
	assert.Equal(t, "staged content", readFile(t, dest))
	assertMode(t, dest, 0o644)
	assert.False(t, exists(t, f.staged), "staged file not removed")
	assertNoTemp(t, f.base)
}

func TestPublishTemplateSubfolders(t *testing.T) {
	f := newFixture(t, filepath.Join("Artist", "Album", "Title.mp3"))
	rel, err := files.Publisher{}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	want := filepath.Join("Artist", "Album", "Title.mp3")
	assert.Equal(t, want, rel)
	assertMode(t, filepath.Join(f.save, "Artist"), 0o755)
	assertMode(t, filepath.Join(f.save, "Artist", "Album"), 0o755)
	assertMode(t, filepath.Join(f.save, want), 0o644)
}

func TestPublishSubfolderAlreadyExists(t *testing.T) {
	f := newFixture(t, filepath.Join("Artist", "Title.mp3"))
	writeFile(t, filepath.Join(f.save, "Artist", "Other.mp3"), "other")
	rel, err := files.Publisher{}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("Artist", "Title.mp3"), rel)
}

func TestPublishSuffixes(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		existing []string
		want     string
	}{
		{"first suffix", "Title.mp3", []string{"Title.mp3"}, "Title (2).mp3"},
		{"third", "Title.mp3", []string{"Title.mp3", "Title (2).mp3"}, "Title (3).mp3"},
		{"gap is reused", "Title.mp3", []string{"Title.mp3", "Title (3).mp3"}, "Title (2).mp3"},
		{"no extension", "Title", []string{"Title"}, "Title (2)"},
		{"double extension keeps the last", "a.b.mp3", []string{"a.b.mp3"}, "a.b (2).mp3"},
	}
	modes := []struct {
		name string
		link func(f fixture) files.Publisher
	}{
		{"link", func(fixture) files.Publisher { return files.Publisher{} }},
		{"exdev", func(f fixture) files.Publisher {
			l := &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV}
			return files.Publisher{Link: l.link, RootLink: l.rootLink}
		}},
		{"refused", func(f fixture) files.Publisher {
			l := &linkFunc{staged: f.staged, fromStaged: syscall.EPERM, fromTemp: syscall.EPERM}
			return files.Publisher{Link: l.link, RootLink: l.rootLink}
		}},
	}
	for _, m := range modes {
		for _, tt := range tests {
			t.Run(m.name+"/"+tt.name, func(t *testing.T) {
				f := newFixture(t, tt.file)
				for _, e := range tt.existing {
					writeFile(t, filepath.Join(f.save, e), "existing "+e)
				}
				rel, err := m.link(f).Publish(t.Context(), f.staged, f.staging, f.save, nil)
				require.NoError(t, err)
				assert.Equal(t, tt.want, rel)
				assert.Equal(t, "staged content", readFile(t, filepath.Join(f.save, tt.want)))
				for _, e := range tt.existing {
					assert.Equal(t, "existing "+e, readFile(t, filepath.Join(f.save, e)), "%s", e)
				}
				assertMode(t, filepath.Join(f.save, tt.want), 0o644)
				assert.False(t, exists(t, f.staged), "staged file not removed")
				assertNoTemp(t, f.base)
			})
		}
	}
}

func TestPublishSuffixCap(t *testing.T) {
	modes := map[string]func(f fixture) *linkFunc{
		"link":  func(fixture) *linkFunc { return nil },
		"exdev": func(f fixture) *linkFunc { return &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV} },
		"refused": func(f fixture) *linkFunc {
			return &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV, fromTemp: syscall.ENOTSUP}
		},
	}
	for name, mk := range modes {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "Title.mp3")
			writeFile(t, filepath.Join(f.save, "Title.mp3"), "existing")
			for n := 2; n <= 999; n++ {
				writeFile(t, filepath.Join(f.save, fmt.Sprintf("Title (%d).mp3", n)), "existing")
			}
			p := files.Publisher{}
			if l := mk(f); l != nil {
				p.Link = l.link
				p.RootLink = l.rootLink
			}
			_, err := p.Publish(t.Context(), f.staged, f.staging, f.save, nil)
			require.ErrorIs(t, err, files.ErrNoFreeName)
			assert.False(t, exists(t, filepath.Join(f.save, "Title (1000).mp3")), "went past the (999) cap")
			assert.True(t, exists(t, f.staged), "staged file removed after a failure")
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishEXDEVCopies(t *testing.T) {
	f := newFixture(t, filepath.Join("Artist", "Title.mp3"))
	l := &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV}
	rel, err := files.Publisher{Link: l.link, RootLink: l.rootLink}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	dest := filepath.Join(f.save, rel)
	assert.Equal(t, "staged content", readFile(t, dest))
	assertMode(t, dest, 0o644)
	assert.False(t, exists(t, f.staged), "staged file not removed")
	assertNoTemp(t, f.base)
	assert.Len(t, l.calls, 2)
}

type cancelAfter struct {
	checks atomic.Int32
	left   int32
}

func (*cancelAfter) Deadline() (time.Time, bool) { return time.Time{}, false }
func (*cancelAfter) Done() <-chan struct{}       { return nil }
func (*cancelAfter) Value(any) any               { return nil }

func (c *cancelAfter) Err() error {
	if c.checks.Add(1) > c.left {
		return context.Canceled
	}
	return nil
}

func TestPublishCopyStopsWhenCancelled(t *testing.T) {
	for _, left := range []int32{0, 2} {
		t.Run(fmt.Sprintf("after %d chunks", left), func(t *testing.T) {
			f := newFixture(t, "Title.mp3")
			l := &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV}
			ctx := &cancelAfter{left: left}
			p := files.Publisher{Link: l.link, RootLink: l.rootLink, CopyChunk: 4}
			_, err := p.Publish(ctx, f.staged, f.staging, f.save, nil)
			require.ErrorIs(t, err, context.Canceled)
			assert.Equal(t, left+1, ctx.checks.Load(), "the copy checks the context before each chunk")
			assert.True(t, exists(t, f.staged), "the staged file stays for a retry")
			assert.False(t, exists(t, filepath.Join(f.save, "Title.mp3")), "destination created after a cancel")
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishCopiesInChunks(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	l := &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV}
	ctx := &cancelAfter{left: 100}
	rel, err := files.Publisher{Link: l.link, RootLink: l.rootLink, CopyChunk: 4}.Publish(ctx, f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	assert.Equal(t, "staged content", readFile(t, filepath.Join(f.save, rel)))
	assert.Equal(t, int32(len("staged content")/4+1), ctx.checks.Load())
}

func TestPublishLinksRefused(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EPERM, syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.EMLINK, syscall.ENOSYS} {
		t.Run(errno.Error(), func(t *testing.T) {
			f := newFixture(t, "Title.mp3")
			l := &linkFunc{staged: f.staged, fromStaged: errno, fromTemp: errno}
			rel, err := files.Publisher{Link: l.link, RootLink: l.rootLink}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
			require.NoError(t, err)
			dest := filepath.Join(f.save, rel)
			assert.Equal(t, "staged content", readFile(t, dest))
			assertMode(t, dest, 0o644)
			assert.False(t, exists(t, f.staged), "staged file not removed")
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishFailuresCleanUp(t *testing.T) {
	tests := []struct {
		name       string
		fromStaged error
		fromTemp   error
	}{
		{"staged link fails", syscall.EIO, nil},
		{"temp link fails", syscall.EXDEV, syscall.EIO},
		{"temp link denied", syscall.EXDEV, syscall.EACCES},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, "Title.mp3")
			l := &linkFunc{staged: f.staged, fromStaged: tt.fromStaged, fromTemp: tt.fromTemp}
			_, err := files.Publisher{Link: l.link, RootLink: l.rootLink}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
			require.Error(t, err)
			assert.True(t, exists(t, f.staged), "staged file removed after a failure")
			assert.False(t, exists(t, filepath.Join(f.save, "Title.mp3")), "destination created after a failure")
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishContainment(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, f fixture) (staged, staging, save string)
	}{
		{"staged dot dot", func(_ *testing.T, f fixture) (string, string, string) {
			return filepath.Join(f.staging, "..", "..", "secret"), f.staging, f.save
		}},
		{"staged absolute elsewhere", func(_ *testing.T, f fixture) (string, string, string) {
			return filepath.Join(f.base, "secret"), f.staging, f.save
		}},
		{"staged symlink out", func(t *testing.T, f fixture) (string, string, string) {
			t.Helper()
			link := filepath.Join(f.staging, "evil.mp3")
			symlink(t, filepath.Join(f.base, "secret"), link)
			return link, f.staging, f.save
		}},
		{"staged folder symlink out", func(t *testing.T, f fixture) (string, string, string) {
			t.Helper()
			symlink(t, f.base, filepath.Join(f.staging, "up"))
			return filepath.Join(f.staging, "up", "secret"), f.staging, f.save
		}},
		{"symlinked staging root", func(t *testing.T, f fixture) (string, string, string) {
			t.Helper()
			link := filepath.Join(f.base, "data", "staging", "job-2")
			symlink(t, filepath.Join(f.base, "elsewhere"), link)
			return filepath.Join(link, "secret"), link, f.save
		}},
		{"save subfolder symlink out", func(t *testing.T, f fixture) (string, string, string) {
			t.Helper()
			staged := filepath.Join(f.staging, "Artist", "Title.mp3")
			writeFile(t, staged, "staged content")
			symlink(t, filepath.Join(f.base, "elsewhere"), filepath.Join(f.save, "Artist"))
			return staged, f.staging, f.save
		}},
		{"staged is the staging folder", func(_ *testing.T, f fixture) (string, string, string) {
			return f.staging, f.staging, f.save
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, "Title.mp3")
			writeFile(t, filepath.Join(f.base, "secret"), "secret")
			writeFile(t, filepath.Join(f.base, "elsewhere", "secret"), "secret")
			staged, staging, save := tt.setup(t, f)
			_, err := files.Publisher{}.Publish(t.Context(), staged, staging, save, nil)
			require.Error(t, err)
			assert.True(t, exists(t, filepath.Join(f.base, "secret")), "a file outside staging was moved")
			assert.True(t, exists(t, filepath.Join(f.base, "elsewhere", "secret")), "a file outside staging was moved")
			entries, _ := os.ReadDir(filepath.Join(f.base, "elsewhere"))
			assert.Len(t, entries, 1)
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishEscapesAreNotContained(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	writeFile(t, filepath.Join(f.base, "secret"), "secret")
	_, err := files.Publisher{}.Publish(t.Context(), filepath.Join(f.staging, "..", "..", "secret"), f.staging, f.save, nil)
	require.ErrorIs(t, err, files.ErrNotContained)
}

func TestPublishRemovesTheTempCopyBeforeSyncingTheFolder(t *testing.T) {
	for name, fromTemp := range map[string]error{"link": nil, "rename": syscall.EPERM} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "Title.mp3")
			l := &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV, fromTemp: fromTemp}
			var synced []string
			sync := func(dir string) error {
				assertNoTemp(t, dir)
				assert.True(t, exists(t, f.staged), "staged file removed before the folder sync")
				synced = append(synced, dir)
				return nil
			}
			_, err := files.Publisher{Link: l.link, RootLink: l.rootLink, SyncDir: sync}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
			require.NoError(t, err)
			assert.Equal(t, []string{f.save}, synced)
			assert.False(t, exists(t, f.staged), "staged file not removed")
		})
	}
}

func TestPublishRefusesTheCookiesFolder(t *testing.T) {
	tests := []struct {
		name string
		save func(t *testing.T, f fixture) string
		rel  string
	}{
		{"save folder is the cookies folder", func(_ *testing.T, f fixture) string {
			return filepath.Join(f.base, "data", "cookies")
		}, "Title.mp3"},
		{"save folder is inside the cookies folder", func(_ *testing.T, f fixture) string {
			return filepath.Join(f.base, "data", "cookies", "inner")
		}, "Title.mp3"},
		{"save subfolder inside the cookies folder", func(_ *testing.T, f fixture) string {
			return filepath.Join(f.base, "data")
		}, filepath.Join("cookies", "Title.mp3")},
		{"save folder symlinks to the cookies folder", func(t *testing.T, f fixture) string {
			t.Helper()
			link := filepath.Join(f.base, "link")
			symlink(t, filepath.Join(f.base, "data", "cookies"), link)
			return link
		}, "Title.mp3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.rel)
			cookies := filepath.Join(f.base, "data", "cookies")
			require.NoError(t, os.MkdirAll(filepath.Join(cookies, "inner"), 0o700))
			_, err := files.Publisher{DataDir: filepath.Join(f.base, "data")}.Publish(t.Context(), f.staged, f.staging, tt.save(t, f), nil)
			require.ErrorIs(t, err, files.ErrCookiesFolder)
			assert.True(t, exists(t, f.staged), "staged file removed after a refusal")
			entries, err := os.ReadDir(filepath.Join(cookies, "inner"))
			require.NoError(t, err)
			assert.Empty(t, entries)
			entries, err = os.ReadDir(cookies)
			require.NoError(t, err)
			assert.Len(t, entries, 1)
		})
	}
}

func TestInCookies(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	data := filepath.Join(base, "data")
	require.NoError(t, os.MkdirAll(filepath.Join(data, "cookies"), 0o700))
	symlink(t, filepath.Join(data, "cookies"), filepath.Join(base, "link"))
	for p, want := range map[string]bool{
		filepath.Join(data, "cookies"):                   true,
		filepath.Join(data, "cookies", "job.txt"):        true,
		filepath.Join(data, "staging", "..", "cookies"):  true,
		filepath.Join(base, "link", "job.txt"):           true,
		filepath.Join(data, "staging", "job", "a.mp3"):   false,
		filepath.Join(data, "cookies-not", "a.mp3"):      false,
		filepath.Join(base, "elsewhere", "cookies", "x"): false,
	} {
		assert.Equal(t, want, files.InCookies(data, p), p)
	}
	assert.False(t, files.InCookies("", filepath.Join(data, "cookies", "x")))
}

func swapForSymlink(t *testing.T, staged, target string) {
	t.Helper()
	require.NoError(t, os.Remove(staged))
	require.NoError(t, os.Symlink(target, staged))
}

func TestPublishCopiesTheFileItCheckedEvenIfSwappedForASymlink(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	secret := filepath.Join(f.base, "secret.txt")
	writeFile(t, secret, "secret")
	link := func(oldname, newname string) error {
		if oldname == f.staged {
			swapForSymlink(t, f.staged, secret)
			return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: syscall.EXDEV}
		}
		return os.Link(oldname, newname)
	}
	rel, err := files.Publisher{Link: link}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	assert.Equal(t, "staged content", readFile(t, filepath.Join(f.save, rel)))
}

func TestPublishRefusesALinkAfterTheFileWasSwapped(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	secret := filepath.Join(f.base, "secret.txt")
	writeFile(t, secret, "secret")
	calls := 0
	link := func(oldname, newname string) error {
		calls++
		if calls == 1 {
			swapForSymlink(t, f.staged, secret)
			return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: syscall.EEXIST}
		}
		return os.Link(oldname, newname)
	}
	_, err := files.Publisher{Link: link}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.Error(t, err)
	entries, err := os.ReadDir(f.save)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestConcurrentPublishesOfOneNameNeverCollide(t *testing.T) {
	for range 20 {
		base, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		save := filepath.Join(base, "save")
		require.NoError(t, os.MkdirAll(save, 0o750))
		const jobs = 4
		var wg sync.WaitGroup
		got := make([]string, jobs)
		for i := range jobs {
			staging := filepath.Join(base, "staging", fmt.Sprint(i))
			staged := filepath.Join(staging, "Title.mp3")
			writeFile(t, staged, fmt.Sprint(i))
			wg.Go(func() {
				rel, err := files.Publisher{}.Publish(t.Context(), staged, staging, save, nil)
				assert.NoError(t, err)
				got[i] = rel
			})
		}
		wg.Wait()
		assert.ElementsMatch(t, []string{"Title.mp3", "Title (2).mp3", "Title (3).mp3", "Title (4).mp3"}, got)
		for i, rel := range got {
			assert.Equal(t, fmt.Sprint(i), readFile(t, filepath.Join(save, rel)))
		}
	}
}

type copied struct {
	mu    sync.Mutex
	calls [][2]int64
}

func (c *copied) report(done, total int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, [2]int64{done, total})
}

func TestPublishReportsCopyProgress(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	l := &linkFunc{staged: f.staged, fromStaged: syscall.EXDEV}
	var c copied
	_, err := files.Publisher{Link: l.link, RootLink: l.rootLink, CopyChunk: 4}.Publish(t.Context(), f.staged, f.staging, f.save, c.report)
	require.NoError(t, err)
	size := int64(len("staged content"))
	assert.Equal(t, [][2]int64{{0, size}, {4, size}, {8, size}, {12, size}, {14, size}}, c.calls)
}

func TestPublishLinkReportsNoCopy(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	var c copied
	_, err := files.Publisher{}.Publish(t.Context(), f.staged, f.staging, f.save, c.report)
	require.NoError(t, err)
	assert.Empty(t, c.calls, "a hard link is instant")
}

func TestPublishNeverFollowsAChannelFolderSwappedForASymlink(t *testing.T) {
	for name, fromStaged := range map[string]error{"link": nil, "copy": syscall.EXDEV, "refused": syscall.EPERM} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, filepath.Join("Channel", "Title.mp4"))
			outside := filepath.Join(f.base, "outside")
			require.NoError(t, os.MkdirAll(outside, 0o750))
			channel := filepath.Join(f.save, "Channel")
			var swapped bool
			link := func(oldname, newname string) error {
				if !swapped {
					swapped = true
					require.NoError(t, os.Remove(channel))
					require.NoError(t, os.Symlink(outside, channel))
				}
				if fromStaged != nil {
					return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: fromStaged}
				}
				return os.Link(oldname, newname)
			}
			_, err := files.Publisher{Link: link}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
			require.Error(t, err)
			require.True(t, swapped, "the hook ran between the folder check and the link")
			entries, err := os.ReadDir(outside)
			require.NoError(t, err)
			assert.Empty(t, entries, "a file landed outside the save folder")
			assert.True(t, exists(t, f.staged), "the staged file stays for a retry")
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishRefusesALinkedFileThatIsNotTheOneItOpened(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	secret := filepath.Join(f.base, "secret.txt")
	writeFile(t, secret, "secret")
	link := func(_, newname string) error {
		return os.Link(secret, newname)
	}
	_, err := files.Publisher{Link: link}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.Error(t, err)
	entries, err := os.ReadDir(f.save)
	require.NoError(t, err)
	assert.Empty(t, entries)
	assert.True(t, exists(t, f.staged))
}
