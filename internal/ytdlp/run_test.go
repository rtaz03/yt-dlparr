package ytdlp

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunSucceeded(t *testing.T) {
	tests := []struct {
		r    Result
		want bool
	}{
		{Result{ExitCode: 0, Files: []string{"a"}}, true},
		{Result{ExitCode: 101, Files: []string{"a"}}, true},
		{Result{ExitCode: 101}, false},
		{Result{ExitCode: 1, Files: []string{"a"}}, false},
		{Result{ExitCode: 2, Files: []string{"a"}}, false},
		{Result{ExitCode: -1, Files: []string{"a"}}, false},
		{Result{ExitCode: 0, Files: []string{"a", "b"}}, false},
		{Result{ExitCode: 0, Files: []string{"a"}, Err: context.Canceled}, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.r.Succeeded(), "%+v", tt.r)
	}
	assert.False(t, Result{ExitCode: 101, Err: ErrNoFile}.Succeeded())
}

func TestIsClosed(t *testing.T) {
	ch := make(chan struct{})
	require.False(t, isClosed(ch))
	close(ch)
	require.True(t, isClosed(ch))
}

func TestErrorTextIsCleanedAndCapped(t *testing.T) {
	r := newRing()
	r.push("ERROR: \x1b[31mred\x1b[0m and \u202Egnp.exe")
	r.push("ERROR: " + strings.Repeat("é", 35<<10))
	got := r.errorText()
	assert.LessOrEqual(t, len(got), maxErrorBytes)
	assert.True(t, utf8.ValidString(got))
	assert.NotContains(t, got, "\x1b")
	assert.NotContains(t, got, "\u202E")
	assert.True(t, strings.HasPrefix(got, "ERROR: [31mred[0m and gnp.exe\nERROR: éé"), got[:80])
	assert.True(t, strings.HasSuffix(got, "…"))
}

func TestErrorTextKeepsTheFirstErrorLines(t *testing.T) {
	r := newRing()
	for _, l := range []string{"WARNING: w", "ERROR: 1", "ERROR: 2", "ERROR: 3", "ERROR: 4", "ERROR: 5", "ERROR: 6", "ERROR: 7"} {
		r.push(l)
	}
	assert.Equal(t, "ERROR: 1\nERROR: 2\nERROR: 3\nERROR: 4\nERROR: 5", r.errorText())
}

func TestErrorTextFallsBackToTheLastCleanLines(t *testing.T) {
	r := newRing()
	for _, l := range []string{"a", "b", "c\x07", "d", "e", "\u2066f"} {
		r.push(l)
	}
	assert.Equal(t, "b\nc\nd\ne\nf", r.errorText())
}

func TestProxyEnv(t *testing.T) {
	assert.Empty(t, proxyEnv(""))
	p := "socks5h://u:p@proxy.lan:1080"
	assert.Equal(t, []string{
		"http_proxy=" + p, "https_proxy=" + p, "all_proxy=" + p,
		"HTTP_PROXY=" + p, "HTTPS_PROXY=" + p, "ALL_PROXY=" + p,
	}, proxyEnv(p))
}

func TestRedactorHidesEveryFormOfThePassword(t *testing.T) {
	hide := redactor("http://user:p%40ss%2Fword@proxy.lan:3128")
	for _, in := range []string{
		"via http://user:p%40ss%2Fword@proxy.lan:3128 failed",
		"password p@ss/word rejected",
		"raw p%40ss%2Fword here",
	} {
		got := hide(in)
		assert.NotContains(t, got, "p@ss/word", in)
		assert.NotContains(t, got, "p%40ss%2Fword", in)
		assert.Contains(t, got, redacted, in)
	}
	assert.Equal(t, "plain", redactor("")("plain"))
	assert.Equal(t, "via <redacted>", redactor("http://proxy.lan:3128")("via http://proxy.lan:3128"))
}

func TestUntaggedLinesAreCutToTheLineCap(t *testing.T) {
	long := "ERROR: " + strings.Repeat("é", maxLineBytes)
	got := capLine(long)
	assert.LessOrEqual(t, len(got), maxLineBytes)
	assert.True(t, utf8.ValidString(got))
	assert.True(t, strings.HasPrefix(long, got))
	assert.Equal(t, "short", capLine("short"))
}

func TestShellQuote(t *testing.T) {
	tests := []struct {
		words []string
		want  string
	}{
		{[]string{"yt-dlp", "--no-mtime", "--paths=/data/staging/J", "-x", "a,b@c%d+e"}, "yt-dlp --no-mtime --paths=/data/staging/J -x a,b@c%d+e"},
		{[]string{"two words"}, "'two words'"},
		{[]string{"it's"}, `'it'\''s'`},
		{[]string{"$HOME"}, "'$HOME'"},
		{[]string{"%(title)s"}, "'%(title)s'"},
		{[]string{"a\nb"}, "'a\nb'"},
		{[]string{""}, "''"},
		{[]string{"a", "", "b"}, "a '' b"},
		{[]string{"x?y", "a*b", "~/c", "a;b", "a|b", "a&b", "a`b", `a"b`, `a\b`}, `'x?y' 'a*b' '~/c' 'a;b' 'a|b' 'a&b' 'a` + "`" + `b' 'a"b' 'a\b'`},
		{[]string{"=word", ":x", ",x", "@x", "%x", "+x", "a=b", "-x", "/x", ".x", "_x"}, "'=word' ':x' ',x' '@x' '%x' '+x' a=b -x /x .x _x"},
		{nil, ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, shellQuote(tt.words), "%q", tt.words)
	}
}

func TestDebugCommandIsTheArgvReadyToPaste(t *testing.T) {
	c := ArgvConfig{StagingDir: "/data/staging/J", CacheDir: "/data/cache", DenoPath: "/usr/local/bin/deno", Template: "%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s"}
	argv := BuildArgv(c, Options{}, "https://www.youtube.com/watch?v=yTdLpArR000&t=1")
	got := debugCommand(argv, redactor(""))

	assert.True(t, strings.HasPrefix(got, "yt-dlp --ignore-config "), got)
	assert.Contains(t, got, "(?P<channel>_)")
	assert.Contains(t, got, `'--output=%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s'`)
	assert.NotContains(t, got, tagPrefix)
	assert.NotContains(t, got, "--progress-template")
	assert.NotContains(t, got, "--print")
	assert.True(t, strings.HasSuffix(got, " -- 'https://www.youtube.com/watch?<redacted>'"), got)
	assert.NotContains(t, got, "yTdLpArR000")
}

func TestDebugCommandHidesTheCookiesProxyAndQuery(t *testing.T) {
	const (
		jar   = "/data/SENTINEL-cookies-dir/JOB.txt"
		plant = "SENTINEL-pw%40x"
	)
	proxy := "http://user:" + plant + "@proxy.lan:3128"
	argv := []string{
		"--cookies=" + jar, "--cookies", jar, "--paths=" + jar + "/x",
		"--downloader=native", "--proxy=" + proxy, "SENTINEL-pw@x", "SENTINEL-pw%40x",
		"--", "https://example.com/v?token=SENTINEL-q#SENTINEL-frag", "https://example.com/w?SENTINEL-second",
	}
	got := debugCommand(argv, redactor(proxy))

	assert.Contains(t, got, "yt-dlp '--cookies=<cookies>' --cookies '<cookies>' '--paths=<cookies>/x' ")
	assert.Contains(t, got, "'https://example.com/v?<redacted>' 'https://example.com/w?<redacted>'")
	assert.NotContains(t, got, "SENTINEL")
}
