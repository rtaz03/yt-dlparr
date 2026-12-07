package cookies_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
)

const sentinel = "SENTINEL-c00k1e-value"

func entry(name string) string {
	return ".youtube.com\tTRUE\t/\tTRUE\t1893456000\t" + name + "\t" + sentinel
}

func TestValidate(t *testing.T) {
	valid := "# Netscape HTTP Cookie File\n# https://curl.se/docs/http-cookies.html\n\n" +
		entry("SID") + "\n" + entry("HSID") + "\r\n"
	cases := []struct {
		name string
		text string
		ok   bool
	}{
		{"valid export", valid, true},
		{"httponly entries", "#HttpOnly_" + entry("SSID") + "\n" + entry("SID"), true},
		{"blank lines with spaces", entry("SID") + "\n   \n\t\n", true},
		{"empty", "", false},
		{"comments only", "# Netscape HTTP Cookie File\n\n", false},
		{"httponly only", "#HttpOnly_" + entry("SSID"), true},
		{"six fields", ".youtube.com\tTRUE\t/\tTRUE\t1893456000\t" + sentinel, false},
		{"eight fields", entry("SID") + "\textra", false},
		{"space separated", strings.ReplaceAll(entry("SID"), "\t", " "), false},
		{"nul byte", entry("SID") + "\x00", false},
		{"invalid utf-8", entry("SID") + "\xff\xfe", false},
		{"at the limit", entry("SID") + "\n#" + strings.Repeat("a", 200*1024-len(entry("SID"))-2), true},
		{"bare carriage return inside a line", entry("SID") + "\r" + entry("HSID"), false},
		{"bare carriage return at the end", entry("SID") + "\r", false},
		{"bare carriage return in a comment", "# exported\rby hand\n" + entry("SID"), false},
		{"carriage return before a newline", entry("SID") + "\r\n" + entry("HSID") + "\r\n", true},
		{"empty expiry", ".youtube.com\tTRUE\t/\tTRUE\t\tSID\t" + sentinel, true},
		{"expiry not digits", ".youtube.com\tTRUE\t/\tTRUE\t1893456000.5\tSID\t" + sentinel, false},
		{"negative expiry", ".youtube.com\tTRUE\t/\tTRUE\t-1\tSID\t" + sentinel, false},
		{"httponly expiry not digits", "#HttpOnly_.youtube.com\tTRUE\t/\tTRUE\tsoon\tSID\t" + sentinel, false},
		{"over 200 KiB", entry("SID") + "\n#" + strings.Repeat("a", 200*1024), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := cookies.Validate(tc.text)
			if tc.ok {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			_, ok := errors.AsType[*cookies.InvalidError](err)
			require.True(t, ok, "%T", err)
			assert.NotContains(t, err.Error(), sentinel)
			assert.NotContains(t, err.Error(), "youtube")
		})
	}
}

func TestValidateNamesTheReason(t *testing.T) {
	cases := []struct {
		name string
		text string
		want cookies.InvalidError
	}{
		{"too large", entry("SID") + "\n#" + strings.Repeat("a", 200*1024), cookies.InvalidError{Reason: cookies.ReasonTooLarge}},
		{"not text", entry("SID") + "\x00", cookies.InvalidError{Reason: cookies.ReasonNotText}},
		{"no entries", "# Netscape HTTP Cookie File\n", cookies.InvalidError{Reason: cookies.ReasonNoEntries}},
		{"bad second line", entry("SID") + "\nnot a cookie", cookies.InvalidError{Reason: cookies.ReasonBadLine, Line: 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := cookies.Validate(tc.text)
			got, ok := errors.AsType[*cookies.InvalidError](err)
			require.True(t, ok, "%T", err)
			assert.Equal(t, tc.want, *got)
		})
	}
}

func TestValidateAtLimitIsExact(t *testing.T) {
	text := entry("SID") + "\n#" + strings.Repeat("a", 200*1024-len(entry("SID"))-2)
	require.Len(t, text, 200*1024)
	require.NoError(t, cookies.Validate(text))
	assert.Error(t, cookies.Validate(text+"a"))
}

func perm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	return info.Mode().Perm()
}

func TestJarWrite(t *testing.T) {
	jar := cookies.Jar{Dir: filepath.Join(t.TempDir(), "data", "cookies")}
	require.NoError(t, jar.Write("job-1", entry("SID")))

	path, err := jar.Path("job-1")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(jar.Dir, "job-1.txt"), path)
	b, err := os.ReadFile(path) //nolint:gosec // test paths come from t.TempDir
	require.NoError(t, err)
	assert.Equal(t, entry("SID"), string(b))
	assert.Equal(t, os.FileMode(0o600), perm(t, path))
	assert.Equal(t, os.FileMode(0o700), perm(t, jar.Dir))
}

func TestJarWriteTightensExistingFolder(t *testing.T) {
	jar := cookies.Jar{Dir: filepath.Join(t.TempDir(), "cookies")}
	require.NoError(t, os.Mkdir(jar.Dir, 0o750))
	require.NoError(t, jar.Write("job-1", entry("SID")))
	assert.Equal(t, os.FileMode(0o700), perm(t, jar.Dir))
}

func TestJarWriteRefusesExistingFile(t *testing.T) {
	jar := cookies.Jar{Dir: filepath.Join(t.TempDir(), "cookies")}
	require.NoError(t, jar.Write("job-1", "first"))
	err := jar.Write("job-1", sentinel)
	require.Error(t, err)
	require.ErrorIs(t, err, os.ErrExist)
	assert.NotContains(t, err.Error(), sentinel)
	path, err := jar.Path("job-1")
	require.NoError(t, err)
	b, err := os.ReadFile(path) //nolint:gosec // test paths come from t.TempDir
	require.NoError(t, err)
	assert.Equal(t, "first", string(b))
}

func TestJarRejectsBadJobIDs(t *testing.T) {
	base := t.TempDir()
	jar := cookies.Jar{Dir: filepath.Join(base, "cookies")}
	for _, id := range []string{"", ".", "..", "../escape", "a/b", `a\b`} {
		require.Error(t, jar.Write(id, "x"), "%q", id)
		require.Error(t, jar.Remove(id), "%q", id)
		path, err := jar.Path(id)
		require.ErrorIs(t, err, pathsafe.ErrUnsafeName, "%q", id)
		assert.Empty(t, path)
	}
	_, err := os.Stat(filepath.Join(base, "escape.txt"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestJarRemove(t *testing.T) {
	jar := cookies.Jar{Dir: filepath.Join(t.TempDir(), "cookies")}
	require.NoError(t, jar.Write("job-1", "x"))
	require.NoError(t, jar.Remove("job-1"))
	path, err := jar.Path("job-1")
	require.NoError(t, err)
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.NoError(t, jar.Remove("job-1"))
	assert.NoError(t, cookies.Jar{Dir: filepath.Join(t.TempDir(), "absent")}.Remove("job-2"))
}

func TestJarSweep(t *testing.T) {
	jar := cookies.Jar{Dir: filepath.Join(t.TempDir(), "cookies")}
	require.NoError(t, jar.Write("job-1", "x"))
	require.NoError(t, jar.Write("job-2", "y"))
	require.NoError(t, os.WriteFile(filepath.Join(jar.Dir, "stray"), []byte("z"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(jar.Dir, "sub"), 0o700))

	require.NoError(t, jar.Sweep())
	_, err := os.Stat(jar.Dir)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, jar.Write("job-1", "x"))
	assert.Equal(t, os.FileMode(0o700), perm(t, jar.Dir))
}

func TestJarSweepMissingFolder(t *testing.T) {
	assert.NoError(t, cookies.Jar{Dir: filepath.Join(t.TempDir(), "absent")}.Sweep())
}

func TestJarErrorsNameNoPath(t *testing.T) {
	base := t.TempDir()
	jar := cookies.Jar{Dir: filepath.Join(base, "cookies")}
	require.NoError(t, jar.Write("job-1", "first"))
	writeErr := jar.Write("job-1", "second")
	require.ErrorIs(t, writeErr, os.ErrExist)

	require.NoError(t, os.Mkdir(filepath.Join(jar.Dir, "job-2.txt"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(jar.Dir, "job-2.txt", "inside"), []byte("x"), 0o600))
	removeErr := jar.Remove("job-2")
	require.Error(t, removeErr)

	blocked := cookies.Jar{Dir: filepath.Join(base, "file", "cookies")}
	require.NoError(t, os.WriteFile(filepath.Join(base, "file"), []byte("x"), 0o600))
	folderErr := blocked.Write("job-3", "x")
	require.Error(t, folderErr)

	for _, err := range []error{writeErr, removeErr, folderErr} {
		assert.NotContains(t, err.Error(), base)
		assert.Contains(t, err.Error(), "<cookies>")
	}
}
