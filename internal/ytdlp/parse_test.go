package ytdlp

import (
	"testing"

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
			line: `YTDLPARR_P {"status":"downloading","downloaded":1024,"total":4096,"estimate":4100.5,"speed":512.25,"eta":6,"frag":2,"frags":9,"format":"251"}`,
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
