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
		want MetaEvent
	}{
		{
			name: "every field",
			line: `YTDLPARR_M {"title": "Short Test Video", "uploader": "Some Channel", "duration": 754.4, "extractor_key": "Youtube", "playlist_title": "Mix", "playlist_count": 12}`,
			want: MetaEvent{Meta: Meta{
				Title: "Short Test Video", Uploader: "Some Channel", DurationSeconds: new(754), Site: "YouTube",
				PlaylistTitle: "Mix", PlaylistCount: new(12),
			}, Details: Details{ExtractorKey: "Youtube"}},
		},
		{
			name: "missing fields are left out",
			line: `YTDLPARR_M {"title": "a", "extractor_key": "Generic"}`,
			want: MetaEvent{Meta: Meta{Title: "a"}, Details: Details{ExtractorKey: "Generic"}},
		},
		{
			name: "empty object",
			line: `YTDLPARR_M {}`,
			want: MetaEvent{Meta: Meta{}},
		},
		{
			name: "unknown extractor keeps its key",
			line: `YTDLPARR_M {"extractor_key": "PeerTube"}`,
			want: MetaEvent{Meta: Meta{Site: "PeerTube"}, Details: Details{ExtractorKey: "PeerTube"}},
		},
		{
			name: "known extractors get their usual names",
			line: `YTDLPARR_M {"extractor_key": "SoundCloud"}`,
			want: MetaEvent{Meta: Meta{Site: "SoundCloud"}, Details: Details{ExtractorKey: "SoundCloud"}},
		},
		{
			name: "escaped non-ASCII",
			line: `YTDLPARR_M {"title": "Caf\u00e9 \ud83c\udfb5"}`,
			want: MetaEvent{Meta: Meta{Title: "Café 🎵"}},
		},
		{
			name: "wrong types and nonsense numbers are dropped, not fatal",
			line: `YTDLPARR_M {"title": 7, "uploader": null, "duration": -3, "playlist_title": ["x"], "playlist_count": 2.5, "extractor_key": {"a": 1}}`,
			want: MetaEvent{Meta: Meta{}},
		},
		{
			name: "control characters and bidi overrides are stripped",
			line: "YTDLPARR_M {\"title\": \"a\\u0000b\\nc\u202Ed\u2066e\u200Ff\\u001b[31m\", \"uploader\": \"  x\\ty  \"}",
			want: MetaEvent{Meta: Meta{Title: "abcdef[31m", Uploader: "xy"}},
		},
		{
			name: "invalid UTF-8 becomes replacement characters",
			line: "YTDLPARR_M {\"title\": \"a\xffb\"}",
			want: MetaEvent{Meta: Meta{Title: "a�b"}},
		},
		{
			name: "duration rounds to whole seconds",
			line: `YTDLPARR_M {"duration": 14.6}`,
			want: MetaEvent{Meta: Meta{DurationSeconds: new(15)}},
		},
		{
			name: "the details a jellyfin nfo needs",
			line: `YTDLPARR_M {"title": "T", "extractor_key": "Youtube", "id": "almHxrDJeuE", "upload_date": "20240131", "description": "First line\nSecond \"quoted\" line\n\nCaf\u00e9 \ud83c\udfb5"}`,
			want: MetaEvent{Meta: Meta{Title: "T", Site: "YouTube"}, Details: Details{
				ID: "almHxrDJeuE", ExtractorKey: "Youtube", UploadDate: "2024-01-31",
				Description: "First line\nSecond \"quoted\" line\n\nCafé 🎵",
			}},
		},
		{
			name: "a description keeps line breaks and loses other controls",
			line: "YTDLPARR_M {\"description\": \"  a\\r\\nb\\tc\\u0000d\u202Ee\\u001b[1m\\rf  \"}",
			want: MetaEvent{Details: Details{Description: "a\nb cde[1m\nf"}},
		},
		{
			name: "an upload date that isn't a real YYYYMMDD date is dropped",
			line: `YTDLPARR_M {"upload_date": "20241341", "id": 7}`,
			want: MetaEvent{},
		},
		{
			name: "upload dates of the wrong shape are dropped",
			line: `YTDLPARR_M {"upload_date": "2024-01-31"}`,
			want: MetaEvent{},
		},
		{
			name: "the ID is cleaned like the other fields",
			line: "YTDLPARR_M {\"id\": \" a\\u0000b\u202Ec \"}",
			want: MetaEvent{Details: Details{ID: "abc"}},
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
	me, isMeta := ev.(MetaEvent)
	require.True(t, isMeta)
	m := me.Meta
	assert.Equal(t, 300, utf8.RuneCountInString(m.Title))
	assert.Equal(t, 120, utf8.RuneCountInString(m.Uploader))
	assert.Equal(t, 120, utf8.RuneCountInString(m.PlaylistTitle))
	assert.Equal(t, 120, utf8.RuneCountInString(m.Site))
	assert.Equal(t, 120, utf8.RuneCountInString(me.Details.ExtractorKey))
}

func TestParseMetaCapsTheDescriptionAndID(t *testing.T) {
	ev, ok := ParseLine(`YTDLPARR_M {"id": "` + strings.Repeat("i", 500) + `", "description": "` + strings.Repeat("\\u00e9", 30000) + `"}`)
	require.True(t, ok)
	me, isMeta := ev.(MetaEvent)
	require.True(t, isMeta)
	assert.Equal(t, 20000, utf8.RuneCountInString(me.Details.Description))
	assert.Equal(t, strings.Repeat("é", 20000), me.Details.Description)
	assert.Equal(t, 120, utf8.RuneCountInString(me.Details.ID))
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
