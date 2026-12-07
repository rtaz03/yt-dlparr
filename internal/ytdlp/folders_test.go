package ytdlp

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFolderFields(t *testing.T) {
	tests := []struct {
		tmpl string
		want []string
	}{
		{tmpl: "%(title)s [%(id)s].%(ext)s"},
		{tmpl: "%(uploader)s/%(title)s.%(ext)s", want: []string{"uploader"}},
		{tmpl: "%(channel,uploader|Unknown)s/%(title)s.%(ext)s", want: []string{"channel", "uploader"}},
		{tmpl: "Music/%(album|Singles)s/%(upload_date>%Y)s/%(title)s.%(ext)s", want: []string{"album", "upload_date"}},
		{tmpl: "%(uploader)s/%(uploader)s - %(title)s.%(ext)s", want: []string{"uploader"}},
		{tmpl: "%(title&{} |)s%(id)s/x.%(ext)s", want: []string{"title", "id"}},
		{tmpl: "%(title).2s/%(id)s.%(ext)s", want: []string{"title"}},
		{tmpl: "%(title.2:4)s/%(id)s.%(ext)s", want: []string{"title"}},
		{tmpl: "%(playlist_index+1)03d/%(title)s.%(ext)s", want: []string{"playlist_index"}},
		{tmpl: "%(release_date>%Y,upload_date>%Y|Undated)s/%(title)s.%(ext)s", want: []string{"release_date", "upload_date"}},
		{tmpl: "%()s/%(title)s.%(ext)s"},
		{tmpl: "%(1st)s/%(title)s.%(ext)s"},
		{tmpl: "Fixed/%(title)s.%(ext)s"},
		{tmpl: "%%(uploader)s/%(title)s.%(ext)s"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, folderFields(tt.tmpl), tt.tmpl)
	}
}

func TestOutputDir(t *testing.T) {
	tests := []struct{ tmpl, want string }{
		{tmpl: "%(title)s [%(id)s].%(ext)s", want: "/data/staging/JOB"},
		{tmpl: "%(uploader)s/%(title)s.%(ext)s", want: "/data/staging/JOB/_"},
		{tmpl: "Music/%(uploader)s/%(title)s.%(ext)s", want: "/data/staging/JOB/_/_"},
		{tmpl: "%(uploader|a/b)s.%(ext)s", want: "/data/staging/JOB/_"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, OutputDir("/data/staging/JOB", tt.tmpl), tt.tmpl)
	}
}

func TestArgvTemplateFolders(t *testing.T) {
	const (
		plain      = `[\W_]*\.[\W_]*\Z`
		restricted = `[^A-Za-z0-9]+\Z`
	)
	tests := []struct {
		name       string
		tmpl       string
		restricted bool
		paths      string
		rules      []string
	}{
		{
			name:  "one folder",
			tmpl:  "%(channel,uploader|Unknown)s/%(title)s.%(ext)s",
			paths: "--paths=/data/staging/JOB/_",
			rules: []string{
				`--parse-metadata=_%(channel)s:^(?P<channel>_)` + plain,
				`--parse-metadata=_%(uploader)s:^(?P<uploader>_)` + plain,
			},
		},
		{
			name:       "restricted file names",
			tmpl:       "%(uploader)s/%(title)s.%(ext)s",
			restricted: true,
			paths:      "--paths=/data/staging/JOB/_",
			rules:      []string{`--parse-metadata=_%(uploader)s:^(?P<uploader>_)` + restricted},
		},
		{
			name:  "fixed folders only",
			tmpl:  "Music/Singles/%(title)s.%(ext)s",
			paths: "--paths=/data/staging/JOB/_/_",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := testArgvConfig()
			c.Template = tt.tmpl
			c.RestrictFilenames = tt.restricted
			o := Options{AudioOnly: true}
			o.ApplyDefaults(Env{AudioDir: true})
			got := BuildArgv(c, o, testURL)
			i := slices.IndexFunc(got, func(a string) bool { return strings.HasPrefix(a, "--paths=") })
			require.GreaterOrEqual(t, i, 0)
			want := append([]string{tt.paths, "--output=" + tt.tmpl}, tt.rules...)
			assert.Equal(t, want, got[i:i+len(want)])
			assert.Equal(t, defaultNetworkFlags[0], got[i+len(want)])
		})
	}
}
