package ytdlp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestURLValidate(t *testing.T) {
	long := "https://example.com/" + strings.Repeat("a", 2048)
	cases := []struct {
		name     string
		raw      string
		want     string
		playlist bool
		bad      bool
	}{
		{name: "youtube watch", raw: "https://www.youtube.com/watch?v=almHxrDJeuE", want: "https://www.youtube.com/watch?v=almHxrDJeuE"},
		{name: "http allowed", raw: "http://example.com/video", want: "http://example.com/video"},
		{name: "surrounding whitespace trimmed", raw: "  https://youtu.be/almHxrDJeuE\n", want: "https://youtu.be/almHxrDJeuE"},
		{name: "upper-case scheme", raw: "HTTPS://example.com/v", want: "HTTPS://example.com/v"},
		{name: "watch with list is a video", raw: "https://www.youtube.com/watch?v=almHxrDJeuE&list=PL123", want: "https://www.youtube.com/watch?v=almHxrDJeuE&list=PL123"},
		{name: "youtu.be with list is a video", raw: "https://youtu.be/almHxrDJeuE?list=PL123", want: "https://youtu.be/almHxrDJeuE?list=PL123"},
		{name: "handle with v is a video", raw: "https://www.youtube.com/@someone?v=almHxrDJeuE", want: "https://www.youtube.com/@someone?v=almHxrDJeuE"},
		{name: "list on another site", raw: "https://example.com/watch?list=1", want: "https://example.com/watch?list=1"},
		{name: "exactly 2048 bytes", raw: long[:2048], want: long[:2048]},

		{name: "empty", raw: "", bad: true},
		{name: "blank", raw: "   ", bad: true},
		{name: "dash prefix", raw: "-x", bad: true},
		{name: "dash flag prefix", raw: "--exec=touch pwned", bad: true},
		{name: "dash before url", raw: "-https://example.com", bad: true},
		{name: "ytsearch", raw: "ytsearch:never gonna", bad: true},
		{name: "ytsearch with count", raw: "ytsearch5:cats", bad: true},
		{name: "file scheme", raw: "file:///etc/passwd", bad: true},
		{name: "javascript scheme", raw: "javascript:alert(1)", bad: true},
		{name: "ftp scheme", raw: "ftp://example.com/v", bad: true},
		{name: "schemeless", raw: "www.youtube.com/watch?v=almHxrDJeuE", bad: true},
		{name: "scheme-relative", raw: "//example.com/v", bad: true},
		{name: "opaque http", raw: "http:example.com", bad: true},
		{name: "no host", raw: "https:///path", bad: true},
		{name: "over 2048 bytes", raw: long[:2049], bad: true},
		{name: "newline inside", raw: "https://example.com/a\nb", bad: true},
		{name: "tab inside", raw: "https://example.com/a\tb", bad: true},
		{name: "NUL inside", raw: "https://example.com/a\x00b", bad: true},
		{name: "DEL inside", raw: "https://example.com/a\x7fb", bad: true},
		{name: "C1 control inside", raw: "https://example.com/a\u0085b", bad: true},
		{name: "invalid UTF-8", raw: "https://example.com/a\xffb", bad: true},
		{name: "user and password", raw: "https://alice:" + "secret@cdn.example/v.mp4", bad: true},
		{name: "user only", raw: "https://alice@cdn.example/v.mp4", bad: true},
		{name: "empty userinfo", raw: "https://@cdn.example/v.mp4", bad: true},

		{name: "playlist page", raw: "https://www.youtube.com/playlist?list=PL123", playlist: true},
		{name: "playlist page mobile", raw: "https://m.youtube.com/playlist?list=PL123", playlist: true},
		{name: "playlist page music", raw: "https://music.youtube.com/playlist?list=PL123", playlist: true},
		{name: "playlist bare host", raw: "https://youtube.com/playlist?list=PL123", playlist: true},
		{name: "playlist upper-case host", raw: "https://WWW.YouTube.com/playlist?list=PL123", playlist: true},
		{name: "playlist trailing slash", raw: "https://www.youtube.com/playlist/?list=PL123", playlist: true},
		{name: "channel", raw: "https://www.youtube.com/channel/UC123", playlist: true},
		{name: "channel videos", raw: "https://www.youtube.com/channel/UC123/videos", playlist: true},
		{name: "custom c", raw: "https://www.youtube.com/c/Someone", playlist: true},
		{name: "user", raw: "https://www.youtube.com/user/someone", playlist: true},
		{name: "handle", raw: "https://www.youtube.com/@someone", playlist: true},
		{name: "handle videos", raw: "https://www.youtube.com/@someone/videos", playlist: true},
		{name: "handle with port", raw: "https://www.youtube.com:443/@someone", playlist: true},
		{name: "watch list without v", raw: "https://www.youtube.com/watch?list=PL123", playlist: true},
		{name: "embed videoseries", raw: "https://www.youtube.com/embed/videoseries?list=PL123", playlist: true},
		{name: "youtu.be list without video", raw: "https://youtu.be/?list=PL123", playlist: true},
		{name: "nocookie list", raw: "https://www.youtube-nocookie.com/embed/videoseries?list=PL123", playlist: true},
		{name: "empty v with list", raw: "https://www.youtube.com/watch?v=&list=PL123", playlist: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateURL(tc.raw)
			switch {
			case tc.playlist:
				require.ErrorIs(t, err, ErrPlaylist)
				require.EqualError(t, err, "Playlists and channels aren't supported yet. Paste a single video's URL.")
			case tc.bad:
				require.Error(t, err)
				require.NotErrorIs(t, err, ErrPlaylist)
				require.False(t, strings.ContainsAny(err.Error(), "\x00\n"), "%q", err.Error())
			default:
				require.NoError(t, err)
				require.Equal(t, tc.want, got)
			}
		})
	}
}

func TestURLWithCredentialsSaysWhy(t *testing.T) {
	_, err := ValidateURL("https://alice:hunter2@cdn.example/v.mp4")
	require.EqualError(t, err, "Remove the user name and password from the URL.")
}

func TestRedactURLHidesTheQuery(t *testing.T) {
	redactions := map[string]string{
		"https://example.com/v?q=PLANTED&x=1#t=10": "https://example.com/v?<redacted>",
		"https://example.com/v":                    "https://example.com/v",
		"https://example.com/v#frag":               "https://example.com/v",
		"not a url\x7f":                            "<redacted>",
	}
	for raw, want := range redactions {
		require.Equal(t, want, RedactURL(raw), raw)
	}
}

func TestURLHost(t *testing.T) {
	require.Equal(t, "www.youtube.com", URLHost("https://www.youtube.com/watch?v=x&token=SECRET"))
	require.Equal(t, "example.com", URLHost("https://EXAMPLE.com:8443/v"))
	require.Empty(t, URLHost("not a url\x7f"))
}
