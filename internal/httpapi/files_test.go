package httpapi

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
)

const fileURL = "/api/jobs/" + jobID + "/files/" + fileID

func fileHarness(t *testing.T, name string, data []byte) (*harness, string) {
	t.Helper()
	root := t.TempDir()
	p := filepath.Join(root, "Music", name)
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
	require.NoError(t, os.WriteFile(p, data, 0o600))
	h := newHarness(t, func(d *Deps) { d.FileRoots = []string{t.TempDir(), root} })
	h.jobs.paths[jobID+"/"+fileID] = p
	return h, root
}

func TestGetJobFile(t *testing.T) {
	h, _ := fileHarness(t, "Title [id].mp3", []byte("0123456789"))
	w := h.get(fileURL)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "0123456789", w.Body.String())
	assert.Equal(t, "application/octet-stream", w.Header().Get("Content-Type"))
	assert.Equal(t, "10", w.Header().Get("Content-Length"))
	assert.Equal(t, "bytes", w.Header().Get("Accept-Ranges"))
	assert.Equal(t, `attachment; filename="Title [id].mp3"; filename*=UTF-8''Title%20%5Bid%5D.mp3`, w.Header().Get("Content-Disposition"))
}

func TestGetJobFileFromItsOwnStagingFolder(t *testing.T) {
	staging := t.TempDir()
	p := filepath.Join(staging, jobID, "a.mp3")
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
	require.NoError(t, os.WriteFile(p, []byte("mine"), 0o600))
	h := newHarness(t, func(d *Deps) { d.StagingDir = staging })
	h.jobs.paths[jobID+"/"+fileID] = p
	w := h.get(fileURL)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "mine", w.Body.String())
}

func TestGetJobFileRange(t *testing.T) {
	h, _ := fileHarness(t, "a.mp3", []byte("0123456789"))
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fileURL, nil)
	r.Header.Set("Range", "bytes=2-5")
	w := h.do(r)
	require.Equal(t, http.StatusPartialContent, w.Code)
	assert.Equal(t, "2345", w.Body.String())
	assert.Equal(t, "bytes 2-5/10", w.Header().Get("Content-Range"))
	assert.Contains(t, w.Header().Get("Content-Disposition"), "attachment;")
}

func TestContentDisposition(t *testing.T) {
	for name, want := range map[string]string{
		"plain.mp3":               `attachment; filename="plain.mp3"; filename*=UTF-8''plain.mp3`,
		"Ünïcode ✓.mp3":           `attachment; filename="_n_code _.mp3"; filename*=UTF-8''%C3%9Cn%C3%AFcode%20%E2%9C%93.mp3`,
		`quote " and \ slash.mp3`: `attachment; filename="quote _ and _ slash.mp3"; filename*=UTF-8''quote%20%22%20and%20%5C%20slash.mp3`,
		"semi;colon,comma%25.mp3": `attachment; filename="semi;colon,comma%25.mp3"; filename*=UTF-8''semi%3Bcolon%2Ccomma%2525.mp3`,
		"tab\tand\nnewline.mp3":   `attachment; filename="tab_and_newline.mp3"; filename*=UTF-8''tab%09and%0Anewline.mp3`,
		"a\r\nSet-Cookie: x.mp3":  `attachment; filename="a__Set-Cookie: x.mp3"; filename*=UTF-8''a%0D%0ASet-Cookie%3A%20x.mp3`,
		"a\rb.mp3":                `attachment; filename="a_b.mp3"; filename*=UTF-8''a%0Db.mp3`,
		"a%0d%0a.mp3":             `attachment; filename="a%0d%0a.mp3"; filename*=UTF-8''a%250d%250a.mp3`,
		"keeps!#$&+-.^_`|~ok.mp3": "attachment; filename=\"keeps!#$&+-.^_`|~ok.mp3\"; filename*=UTF-8''keeps!#$&+-.^_`|~ok.mp3",
		"日本語のタイトル [abc].mp3":      `attachment; filename="________ [abc].mp3"; filename*=UTF-8''%E6%97%A5%E6%9C%AC%E8%AA%9E%E3%81%AE%E3%82%BF%E3%82%A4%E3%83%88%E3%83%AB%20%5Babc%5D.mp3`,
	} {
		assert.Equal(t, want, contentDisposition(name), name)
	}
}

func TestGetJobFileNonASCIIName(t *testing.T) {
	h, _ := fileHarness(t, "Ünïcode ✓.mp3", []byte("x"))
	w := h.get(fileURL)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, `attachment; filename="_n_code _.mp3"; filename*=UTF-8''%C3%9Cn%C3%AFcode%20%E2%9C%93.mp3`, w.Header().Get("Content-Disposition"))
}

func TestGetJobFileProblems(t *testing.T) {
	t.Run("unknown job or file", func(t *testing.T) {
		h := newHarness(t)
		p := requireProblem(t, h.get(fileURL), http.StatusNotFound)
		assert.Equal(t, "about:blank", p.Type)
	})
	t.Run("not UUIDs", func(t *testing.T) {
		h := newHarness(t)
		requireProblem(t, h.get("/api/jobs/x/files/"+fileID), http.StatusNotFound)
		requireProblem(t, h.get("/api/jobs/"+jobID+"/files/..%2f..%2fetc%2fpasswd"), http.StatusNotFound)
	})
	t.Run("saved file moved or deleted", func(t *testing.T) {
		h := newHarness(t)
		h.jobs.pathErr = fmt.Errorf("%w: gone", jobs.ErrMissing)
		p := requireProblem(t, h.get(fileURL), http.StatusGone)
		assert.Equal(t, "/problems/missing", p.Type)
		assert.Equal(t, "File missing", p.Title)
	})
	t.Run("removed after the lookup", func(t *testing.T) {
		h, root := fileHarness(t, "a.mp3", []byte("x"))
		require.NoError(t, os.Remove(filepath.Join(root, "Music", "a.mp3")))
		requireProblem(t, h.get(fileURL), http.StatusGone)
	})
	t.Run("outside every file root", func(t *testing.T) {
		h, _ := fileHarness(t, "a.mp3", []byte("x"))
		outside := filepath.Join(t.TempDir(), "secret.txt")
		require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
		h.jobs.paths[jobID+"/"+fileID] = outside
		w := h.get(fileURL)
		requireProblem(t, w, http.StatusGone)
		assert.NotContains(t, w.Body.String(), "secret")
	})
	t.Run("symlink out of the root", func(t *testing.T) {
		h, root := fileHarness(t, "a.mp3", []byte("x"))
		outside := filepath.Join(t.TempDir(), "secret.txt")
		require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
		link := filepath.Join(root, "Music", "link.mp3")
		require.NoError(t, os.Symlink(outside, link))
		h.jobs.paths[jobID+"/"+fileID] = link
		w := h.get(fileURL)
		requireProblem(t, w, http.StatusGone)
		assert.NotContains(t, w.Body.String(), "secret")
	})
	t.Run("inside the cookies folder", func(t *testing.T) {
		data := t.TempDir()
		cookie := filepath.Join(data, "cookies", "job.txt")
		require.NoError(t, os.MkdirAll(filepath.Dir(cookie), 0o700))
		require.NoError(t, os.WriteFile(cookie, []byte("secret-cookie"), 0o600))
		h := newHarness(t, func(d *Deps) {
			d.DataDir = data
			d.FileRoots = []string{data}
		})
		h.jobs.paths[jobID+"/"+fileID] = cookie
		w := h.get(fileURL)
		requireProblem(t, w, http.StatusGone)
		assert.NotContains(t, w.Body.String(), "secret-cookie")
	})
	t.Run("another job's staging folder", func(t *testing.T) {
		staging := t.TempDir()
		other := filepath.Join(staging, fileID, "a.mp3")
		require.NoError(t, os.MkdirAll(filepath.Dir(other), 0o750))
		require.NoError(t, os.WriteFile(other, []byte("not yours"), 0o600))
		h := newHarness(t, func(d *Deps) { d.StagingDir = staging })
		h.jobs.paths[jobID+"/"+fileID] = other
		w := h.get(fileURL)
		requireProblem(t, w, http.StatusGone)
		assert.NotContains(t, w.Body.String(), "not yours")
	})
	t.Run("a folder is not a file", func(t *testing.T) {
		h, root := fileHarness(t, "a.mp3", []byte("x"))
		h.jobs.paths[jobID+"/"+fileID] = filepath.Join(root, "Music")
		requireProblem(t, h.get(fileURL), http.StatusGone)
	})
}

func TestGetJobFileExtendsTheWriteDeadlineOnEveryWrite(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 256<<10)
	h, _ := fileHarness(t, "big.mp3", data)
	s := openPipe(t, h, fileURL)
	require.Equal(t, http.StatusOK, s.status)

	got, err := io.ReadAll(s.r)
	require.NoError(t, err)
	assert.Len(t, got, len(data))

	write, read := s.resp.deadlines()
	require.Greater(t, len(write), 2, "one deadline per write, not one per download")
	for _, d := range write[1:] {
		assert.Equal(t, testNow.Add(h.deps.FileWriteWindow), d)
	}
	assert.Contains(t, read, time.Time{}, "the read deadline is cleared")
}

func TestGetJobFileCapsOpenDownloads(t *testing.T) {
	h, _ := fileHarness(t, "a.mp3", bytes.Repeat([]byte("x"), 256<<10))
	open := make([]*stream, maxFileDownloads)
	for i := range open {
		open[i] = openPipe(t, h, fileURL)
		require.Equal(t, http.StatusOK, open[i].status)
	}

	w := h.get(fileURL)
	p := requireProblem(t, w, http.StatusServiceUnavailable)
	assert.Equal(t, errTooManyDownloads.Detail(), p.Detail)
	assert.Equal(t, "too_many_downloads", p.Code)
	assert.Equal(t, "5", w.Header().Get("Retry-After"))

	_, err := io.Copy(io.Discard, open[0].r)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return h.get(fileURL).Code == http.StatusOK
	}, 5*time.Second, 10*time.Millisecond)
}

func TestContentDispositionEncodesOnlyNonAttributeCharacters(t *testing.T) {
	assert.Contains(t, contentDisposition("azAZ09"), "filename*=UTF-8''azAZ09")
	assert.Contains(t, contentDisposition("@[`{/:"), "filename*=UTF-8''%40%5B`%7B%2F%3A")
}
