package files_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"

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

func TestPublishLink(t *testing.T) {
	f := newFixture(t, "Title.mp3")
	rel, err := files.Publisher{}.Publish(f.staged, f.staging, f.save)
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
	rel, err := files.Publisher{}.Publish(f.staged, f.staging, f.save)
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
	rel, err := files.Publisher{}.Publish(f.staged, f.staging, f.save)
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
			return files.Publisher{Link: l.link}
		}},
		{"refused", func(f fixture) files.Publisher {
			l := &linkFunc{staged: f.staged, fromStaged: syscall.EPERM, fromTemp: syscall.EPERM}
			return files.Publisher{Link: l.link}
		}},
	}
	for _, m := range modes {
		for _, tt := range tests {
			t.Run(m.name+"/"+tt.name, func(t *testing.T) {
				f := newFixture(t, tt.file)
				for _, e := range tt.existing {
					writeFile(t, filepath.Join(f.save, e), "existing "+e)
				}
				rel, err := m.link(f).Publish(f.staged, f.staging, f.save)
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
			}
			_, err := p.Publish(f.staged, f.staging, f.save)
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
	rel, err := files.Publisher{Link: l.link}.Publish(f.staged, f.staging, f.save)
	require.NoError(t, err)
	dest := filepath.Join(f.save, rel)
	assert.Equal(t, "staged content", readFile(t, dest))
	assertMode(t, dest, 0o644)
	assert.False(t, exists(t, f.staged), "staged file not removed")
	assertNoTemp(t, f.base)
	assert.Len(t, l.calls, 2)
}

func TestPublishLinksRefused(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EPERM, syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.EMLINK, syscall.ENOSYS} {
		t.Run(errno.Error(), func(t *testing.T) {
			f := newFixture(t, "Title.mp3")
			l := &linkFunc{staged: f.staged, fromStaged: errno, fromTemp: errno}
			rel, err := files.Publisher{Link: l.link}.Publish(f.staged, f.staging, f.save)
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
			_, err := files.Publisher{Link: l.link}.Publish(f.staged, f.staging, f.save)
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
			_, err := files.Publisher{}.Publish(staged, staging, save)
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
	_, err := files.Publisher{}.Publish(filepath.Join(f.staging, "..", "..", "secret"), f.staging, f.save)
	require.ErrorIs(t, err, files.ErrNotContained)
}
