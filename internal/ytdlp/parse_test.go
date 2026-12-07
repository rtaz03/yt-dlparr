package ytdlp

import (
	"math"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		name string
		line string
		want Event
		ok   bool
	}{
		{
			name: "progress with every field",
			line: `YTDLPARR_P {"status":"downloading","downloaded":1024,"total":4096,"estimate":4100.5,"speed":512.25,"eta":6,"frag":2,"frags":9,"format":"251","vcodec":"none","acodec":"opus"}`,
			want: ProgressEvent{
				Status:     "downloading",
				Downloaded: new(1024.0),
				Total:      new(4096.0),
				Estimate:   new(4100.5),
				Speed:      new(512.25),
				ETA:        new(6.0),
				Frag:       new(2),
				Frags:      new(9),
				Format:     "251",
				VCodec:     "none",
				ACodec:     "opus",
			},
			ok: true,
		},
		{
			name: "progress with null fields",
			line: `YTDLPARR_P {"status":"downloading","downloaded":10,"total":null,"estimate":null,"speed":null,"eta":null,"frag":null,"frags":null,"format":null}`,
			want: ProgressEvent{Status: "downloading", Downloaded: new(10.0)},
			ok:   true,
		},
		{
			name: "postprocess",
			line: `YTDLPARR_PP {"status":"started","pp":"ExtractAudio"}`,
			want: PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"},
			ok:   true,
		},
		{
			name: "postprocess with null fields",
			line: `YTDLPARR_PP {"status":null,"pp":null}`,
			want: PostprocessEvent{},
			ok:   true,
		},
		{
			name: "file",
			line: `YTDLPARR_F "/staging/Short Test Video [almHxrDJeuE].mp3"`,
			want: FileEvent{Path: "/staging/Short Test Video [almHxrDJeuE].mp3"},
			ok:   true,
		},
		{
			name: "file with escaped non-ASCII",
			line: `YTDLPARR_F "/staging/Café [x].mp3"`,
			want: FileEvent{Path: "/staging/Café [x].mp3"},
			ok:   true,
		},
		{
			name: "carriage return is trimmed",
			line: "YTDLPARR_F \"/s/a.mp3\"\r",
			want: FileEvent{Path: "/s/a.mp3"},
			ok:   true,
		},
		{name: "progress not JSON", line: `YTDLPARR_P NA`},
		{name: "progress truncated JSON", line: `YTDLPARR_P {"status":`},
		{name: "progress trailing data", line: `YTDLPARR_P {"status":"downloading"} extra`},
		{name: "postprocess not JSON", line: `YTDLPARR_PP oops`},
		{name: "file not a JSON string", line: `YTDLPARR_F /staging/a.mp3`},
		{name: "file null", line: `YTDLPARR_F null`},
		{name: "file empty string", line: `YTDLPARR_F ""`},
		{name: "prefix without space", line: `YTDLPARR_F"/a.mp3"`},
		{name: "unknown sentinel", line: `YTDLPARR_X {}`},
		{name: "error line", line: `ERROR: [youtube] xxxxxxxxxxx: Video unavailable`},
		{name: "warning line", line: `WARNING: something`},
		{name: "empty line", line: ``},
		{name: "sentinel not at start", line: ` YTDLPARR_F "/a.mp3"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseLine(tt.line)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func FuzzParseLine(f *testing.F) {
	for _, seed := range []string{
		`YTDLPARR_P {"status":"downloading","downloaded":1024,"total":4096,"estimate":4100.5,"speed":512.25,"eta":6,"frag":2,"frags":9,"format":"251"}`,
		`YTDLPARR_P {"frag":1e300,"frags":-3.6}`,
		`YTDLPARR_P {"status":null}` + "\r",
		`YTDLPARR_P []`,
		`YTDLPARR_PP {"status":"started","pp":"ExtractAudio"}`,
		`YTDLPARR_PP "started"`,
		`YTDLPARR_F "/staging/Title [x].mp3"`,
		`YTDLPARR_F ""`,
		`YTDLPARR_F null`,
		`YTDLPARR_M {"title": "a\u202eb", "uploader": "c", "duration": 12.5, "extractor_key": "Youtube", "playlist_title": "d", "playlist_count": 3}`,
		`YTDLPARR_M {"duration": 1e300, "playlist_count": -1}`,
		`YTDLPARR_M {"id": "x", "upload_date": "20240229", "description": "a\r\n\u202eb"}`,
		`[download] 50.0% of 4.00MiB`,
		`ERROR: [youtube] x: This video is unavailable`,
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, line string) {
		ev, ok := ParseLine(line)
		require.Equal(t, ok, ev != nil, "an event comes with ok and only with ok")
		if !strings.HasPrefix(line, "YTDLPARR_") {
			require.False(t, ok, "only tagged lines are events")
		}
		if !strings.HasSuffix(line, "\r") {
			again, againOK := ParseLine(line + "\r")
			require.Equal(t, ok, againOK, "a trailing carriage return changes nothing")
			require.Equal(t, ev, again)
		}
		switch ev := ev.(type) {
		case FileEvent:
			require.NotEmpty(t, ev.Path)
		case ProgressEvent:
			for _, n := range []*int{ev.Frag, ev.Frags} {
				if n != nil {
					require.LessOrEqual(t, *n, math.MaxInt32)
					require.GreaterOrEqual(t, *n, -math.MaxInt32)
				}
			}
		case MetaEvent:
			for _, f := range []string{ev.Meta.Title, ev.Meta.Uploader, ev.Meta.Site, ev.Meta.PlaylistTitle, ev.Details.ID, ev.Details.ExtractorKey, ev.Details.UploadDate} {
				require.True(t, utf8.ValidString(f))
				require.LessOrEqual(t, utf8.RuneCountInString(f), maxTitleRunes)
				require.False(t, strings.ContainsFunc(f, func(r rune) bool { return unicode.IsControl(r) || isBidiControl(r) }))
			}
			d := ev.Details.Description
			require.True(t, utf8.ValidString(d))
			require.LessOrEqual(t, utf8.RuneCountInString(d), maxDescriptionRunes)
			require.False(t, strings.ContainsFunc(d, func(r rune) bool { return r != '\n' && unicode.IsControl(r) || isBidiControl(r) }))
		case PostprocessEvent, nil:
		}
	})
}
