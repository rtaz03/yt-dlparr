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

func TestModesFor(t *testing.T) {
	tests := []struct {
		umask     fs.FileMode
		file, dir fs.FileMode
	}{
		{0o022, 0o644, 0o755},
		{0o002, 0o664, 0o775},
		{0o000, 0o666, 0o777},
		{0o077, 0o600, 0o700},
	}
	for _, tt := range tests {
		got := files.ModesFor(tt.umask)
		assert.Equal(t, tt.file, got.File)
		assert.Equal(t, tt.dir, got.Dir)
	}
}

func TestPublishWithAUmaskSetsTheModesOfEverythingItCreates(t *testing.T) {
	linkers := []struct {
		name string
		pub  func(path string) files.Publisher
	}{
		{"link", func(string) files.Publisher { return files.Publisher{Modes: files.ModesFor(0o002)} }},
		{"exdev", func(path string) files.Publisher {
			l := &linkFunc{staged: path, fromStaged: syscall.EXDEV}
			return files.Publisher{Link: l.link, RootLink: l.rootLink, Modes: files.ModesFor(0o002)}
		}},
		{"refused", func(path string) files.Publisher {
			l := &linkFunc{staged: path, fromStaged: syscall.EPERM, fromTemp: syscall.EPERM}
			return files.Publisher{Link: l.link, RootLink: l.rootLink, Modes: files.ModesFor(0o002)}
		}},
	}
	for _, lk := range linkers {
		t.Run(lk.name, func(t *testing.T) {
			f := newFixture(t, filepath.Join("Artist", "Album", "Title.mp4"))
			nfo := filepath.Join(f.staging, "Artist", "Album", "Title.nfo")
			writeFile(t, nfo, "nfo")

			rel, err := lk.pub(f.staged).Publish(t.Context(), f.staged, f.staging, f.save, nil)
			require.NoError(t, err)
			assertMode(t, filepath.Join(f.save, rel), 0o664)
			assertMode(t, filepath.Join(f.save, "Artist"), 0o775)
			assertMode(t, filepath.Join(f.save, "Artist", "Album"), 0o775)

			nfoRel, err := lk.pub(nfo).PublishSidecar(t.Context(), nfo, f.staging, f.save, rel)
			require.NoError(t, err)
			assertMode(t, filepath.Join(f.save, nfoRel), 0o664)
			assertNoTemp(t, f.base)
		})
	}
}

func TestPublishWithAZeroModesKeepsTheDefaults(t *testing.T) {
	f := newFixture(t, filepath.Join("Artist", "Title.mp3"))
	rel, err := files.Publisher{Modes: files.Modes{}}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	assertMode(t, filepath.Join(f.save, rel), 0o644)
	assertMode(t, filepath.Join(f.save, "Artist"), 0o755)
}

func TestPublishLeavesStagingAndExistingFoldersAlone(t *testing.T) {
	f := newFixture(t, filepath.Join("Artist", "Title.mp3"))
	s := files.Staging{Root: filepath.Join(f.base, "newstaging")}
	dir, err := s.Create("job-1")
	require.NoError(t, err)
	assertMode(t, dir, 0o755)

	require.NoError(t, os.Mkdir(filepath.Join(f.save, "Artist"), 0o700))
	_, err = files.Publisher{Modes: files.ModesFor(0o002)}.Publish(t.Context(), f.staged, f.staging, f.save, nil)
	require.NoError(t, err)
	assertMode(t, filepath.Join(f.save, "Artist"), 0o700)
}
