package ytdlp

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMeta(t *testing.T) {
	tests := []struct {
		name string
		line string
		want Meta
	}{
		{
			name: "every field",
			line: `YTDLPARR_M {"title": "Short Test Video", "uploader": "Some Channel", "duration": 754.4, "extractor_key": "Youtube", "playlist_title": "Mix", "playlist_count": 12}`,
			want: Meta{
				Title: "Short Test Video", Uploader: "Some Channel", DurationSeconds: new(754), Site: "YouTube",
				PlaylistTitle: "Mix", PlaylistCount: new(12),
			},
		},
		{
			name: "missing fields are left out",
			line: `YTDLPARR_M {"title": "a", "extractor_key": "Generic"}`,
			want: Meta{Title: "a"},
		},
		{
			name: "empty object",
			line: `YTDLPARR_M {}`,
			want: Meta{},
		},
		{
			name: "unknown extractor keeps its key",
			line: `YTDLPARR_M {"extractor_key": "PeerTube"}`,
			want: Meta{Site: "PeerTube"},
		},
		{
			name: "known extractors get their usual names",
			line: `YTDLPARR_M {"extractor_key": "SoundCloud"}`,
			want: Meta{Site: "SoundCloud"},
		},
		{
			name: "escaped non-ASCII",
			line: `YTDLPARR_M {"title": "Caf\u00e9 \ud83c\udfb5"}`,
			want: Meta{Title: "Café 🎵"},
		},
		{
			name: "wrong types and nonsense numbers are dropped, not fatal",
			line: `YTDLPARR_M {"title": 7, "uploader": null, "duration": -3, "playlist_title": ["x"], "playlist_count": 2.5, "extractor_key": {"a": 1}}`,
			want: Meta{},
		},
		{
			name: "control characters and bidi overrides are stripped",
			line: "YTDLPARR_M {\"title\": \"a\\u0000b\\nc\u202Ed\u2066e\u200Ff\\u001b[31m\", \"uploader\": \"  x\\ty  \"}",
			want: Meta{Title: "abcdef[31m", Uploader: "xy"},
		},
		{
			name: "invalid UTF-8 becomes replacement characters",
			line: "YTDLPARR_M {\"title\": \"a\xffb\"}",
			want: Meta{Title: "a�b"},
		},
		{
			name: "duration rounds to whole seconds",
			line: `YTDLPARR_M {"duration": 14.6}`,
			want: Meta{DurationSeconds: new(15)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev, ok := ParseLine(tt.line)
			require.True(t, ok)
			assert.Equal(t, tt.want, ev)
		})
	}
}

func TestParseMetaCapsLength(t *testing.T) {
	long := strings.Repeat("é", 1000)
	ev, ok := ParseLine(`YTDLPARR_M {"title": "` + long + `", "uploader": "` + long + `", "playlist_title": "` + long + `", "extractor_key": "` + strings.Repeat("K", 500) + `"}`)
	require.True(t, ok)
	m, isMeta := ev.(Meta)
	require.True(t, isMeta)
	assert.Equal(t, 300, utf8.RuneCountInString(m.Title))
	assert.Equal(t, 120, utf8.RuneCountInString(m.Uploader))
	assert.Equal(t, 120, utf8.RuneCountInString(m.PlaylistTitle))
	assert.Equal(t, 120, utf8.RuneCountInString(m.Site))
}

func TestParseMetaRejectsNonJSON(t *testing.T) {
	for _, line := range []string{
		`YTDLPARR_M NA`,
		`YTDLPARR_M {"title":`,
		`YTDLPARR_M ["a"]`,
		`YTDLPARR_M "a"`,
		`YTDLPARR_M null`,
		`YTDLPARR_M {"title": "a"} extra`,
		`YTDLPARR_M{"title": "a"}`,
	} {
		t.Run(line, func(t *testing.T) {
			ev, ok := ParseLine(line)
			assert.False(t, ok)
			assert.Nil(t, ev)
		})
	}
}

func TestMetaIsZero(t *testing.T) {
	assert.True(t, Meta{}.IsZero())
	assert.False(t, Meta{Site: "YouTube"}.IsZero())
	assert.False(t, Meta{DurationSeconds: new(0)}.IsZero())
}
