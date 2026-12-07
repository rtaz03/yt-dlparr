package files_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/files"
)

func TestWriteBeside(t *testing.T) {
	tests := []struct{ main, want string }{
		{"Title [id].mp4", "Title [id].nfo"},
		{"a.b.mkv", "a.b.nfo"},
		{"No extension", "No extension.nfo"},
	}
	for _, tt := range tests {
		t.Run(tt.main, func(t *testing.T) {
			dir := t.TempDir()
			main := filepath.Join(dir, tt.main)
			writeFile(t, main, "video")
			got, err := files.WriteBeside(main, ".nfo", []byte("<movie/>"))
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(dir, tt.want), got)
			assert.Equal(t, "<movie/>", readFile(t, got))
			assertMode(t, got, 0o644)
			assert.Equal(t, "video", readFile(t, main))
		})
	}
}

func TestWriteBesideNeverReplacesAnything(t *testing.T) {
	t.Run("a file", func(t *testing.T) {
		dir := t.TempDir()
		main := filepath.Join(dir, "Title.mp4")
		writeFile(t, main, "video")
		writeFile(t, filepath.Join(dir, "Title.nfo"), "theirs")
		_, err := files.WriteBeside(main, ".nfo", []byte("ours"))
		require.ErrorIs(t, err, fs.ErrExist)
		assert.Equal(t, "theirs", readFile(t, filepath.Join(dir, "Title.nfo")))
	})
	t.Run("a symlink", func(t *testing.T) {
		dir, outside := t.TempDir(), t.TempDir()
		main := filepath.Join(dir, "Title.mp4")
		writeFile(t, main, "video")
		target := filepath.Join(outside, "target")
		symlink(t, target, filepath.Join(dir, "Title.nfo"))
		_, err := files.WriteBeside(main, ".nfo", []byte("ours"))
		require.Error(t, err)
		assert.False(t, exists(t, target), "followed a symlink out of the folder")
	})
	t.Run("a folder", func(t *testing.T) {
		dir := t.TempDir()
		main := filepath.Join(dir, "Title.mp4")
		writeFile(t, main, "video")
		require.NoError(t, os.Mkdir(filepath.Join(dir, "Title.nfo"), 0o750))
		_, err := files.WriteBeside(main, ".nfo", []byte("ours"))
		require.Error(t, err)
	})
}

func publishMain(t *testing.T, f fixture, p files.Publisher) string {
	t.Helper()
	rel, err := p.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	return rel
}

func TestPublishSidecarTakesTheMainFilesSuffix(t *testing.T) {
	modes := []struct {
		name string
		link func(sidecar string) files.Publisher
	}{
		{"link", func(string) files.Publisher { return files.Publisher{} }},
		{"exdev", func(sidecar string) files.Publisher {
			l := &linkFunc{staged: sidecar, fromStaged: syscall.EXDEV}
			return files.Publisher{Link: l.link, RootLink: l.rootLink}
		}},
		{"refused", func(sidecar string) files.Publisher {
			l := &linkFunc{staged: sidecar, fromStaged: syscall.EPERM, fromTemp: syscall.EPERM}
			return files.Publisher{Link: l.link, RootLink: l.rootLink}
		}},
	}
	for _, m := range modes {
		t.Run(m.name, func(t *testing.T) {
			f := newFixture(t, filepath.Join("Channel", "Title.mp4"))
			sidecar := filepath.Join(f.staging, "Channel", "Title.nfo")
			writeFile(t, sidecar, "nfo content")
			writeFile(t, filepath.Join(f.save, "Channel", "Title.mp4"), "older video")
			mainRel := publishMain(t, f, files.Publisher{})
			require.Equal(t, filepath.Join("Channel", "Title (2).mp4"), mainRel)

			rel, err := m.link(sidecar).PublishSidecar(t.Context(), sidecar, f.staging, f.save, mainRel)
			require.NoError(t, err)
			assert.Equal(t, filepath.Join("Channel", "Title (2).nfo"), rel)
			dest := filepath.Join(f.save, rel)
			assert.Equal(t, "nfo content", readFile(t, dest))
			assertMode(t, dest, 0o644)
			assert.False(t, exists(t, sidecar), "staged sidecar not removed")
			assert.False(t, exists(t, filepath.Join(f.save, "Channel", "Title.nfo")), "the sidecar took the older video's name")
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishSidecarSkipsAnExistingFile(t *testing.T) {
	modes := map[string]func(sidecar string) *linkFunc{
		"link":  func(string) *linkFunc { return nil },
		"exdev": func(s string) *linkFunc { return &linkFunc{staged: s, fromStaged: syscall.EXDEV} },
		"refused": func(s string) *linkFunc {
			return &linkFunc{staged: s, fromStaged: syscall.EXDEV, fromTemp: syscall.ENOTSUP}
		},
	}
	for name, mk := range modes {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "Title.mp4")
			sidecar := filepath.Join(f.staging, "Title.nfo")
			writeFile(t, sidecar, "nfo content")
			writeFile(t, filepath.Join(f.save, "Title.nfo"), "the user's own")
			mainRel := publishMain(t, f, files.Publisher{})
			require.Equal(t, "Title.mp4", mainRel)

			p := files.Publisher{}
			if l := mk(sidecar); l != nil {
				p.Link = l.link
				p.RootLink = l.rootLink
			}
			_, err := p.PublishSidecar(t.Context(), sidecar, f.staging, f.save, mainRel)
			require.ErrorIs(t, err, files.ErrSidecarExists)
			assert.Equal(t, "the user's own", readFile(t, filepath.Join(f.save, "Title.nfo")))
			assert.False(t, exists(t, filepath.Join(f.save, "Title (2).nfo")), "a sidecar never takes a suffix of its own")
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishSidecarStaysBesideTheMainFile(t *testing.T) {
	for _, mainRel := range []string{
		filepath.Join("Other", "Title.mp4"),
		filepath.Join("..", "Title.mp4"),
		"/abs/Title.mp4",
		"",
	} {
		t.Run(mainRel, func(t *testing.T) {
			f := newFixture(t, "Title.nfo")
			_, err := files.Publisher{}.PublishSidecar(t.Context(), f.staged, f.staging, f.save, mainRel)
			require.ErrorIs(t, err, files.ErrNotContained)
			assert.True(t, exists(t, f.staged))
			entries, err := os.ReadDir(f.save)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}

func TestPublishSidecarRefusesAStagedFileOutsideStaging(t *testing.T) {
	f := newFixture(t, "Title.mp4")
	outside := filepath.Join(f.base, "elsewhere", "Title.nfo")
	writeFile(t, outside, "x")
	_, err := files.Publisher{}.PublishSidecar(t.Context(), outside, f.staging, f.save, "Title.mp4")
	require.ErrorIs(t, err, files.ErrNotContained)
	assert.False(t, exists(t, filepath.Join(f.save, "Title.nfo")))
}
