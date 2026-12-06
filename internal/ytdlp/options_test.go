package ytdlp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOptionsDefaults(t *testing.T) {
	cases := []struct {
		name string
		in   Options
		env  Env
		want Options
	}{
		{
			name: "audio with audio folder",
			in:   Options{AudioOnly: true},
			env:  Env{AudioDir: true},
			want: Options{
				AudioOnly: true, VideoQuality: "best", VideoContainer: "mp4", AudioFormat: "mp3",
				EmbedThumbnail: new(true), EmbedMetadata: new(true), EmbedChapters: new(true),
				SubtitleLangs: "en", SponsorblockMode: "off",
				SponsorblockCategories: []string{"sponsor", "selfpromo"},
				SaveToServer:           new(true), DownloadToBrowser: new(true),
			},
		},
		{
			name: "audio without audio folder",
			in:   Options{AudioOnly: true},
			env:  Env{VideoDir: true},
			want: Options{
				AudioOnly: true, VideoQuality: "best", VideoContainer: "mp4", AudioFormat: "mp3",
				EmbedThumbnail: new(true), EmbedMetadata: new(true), EmbedChapters: new(true),
				SubtitleLangs: "en", SponsorblockMode: "off",
				SponsorblockCategories: []string{"sponsor", "selfpromo"},
				SaveToServer:           new(false), DownloadToBrowser: new(true),
			},
		},
		{
			name: "video with video folder",
			in:   Options{},
			env:  Env{VideoDir: true},
			want: Options{
				VideoQuality: "best", VideoContainer: "mp4", AudioFormat: "mp3",
				EmbedThumbnail: new(true), EmbedMetadata: new(true), EmbedChapters: new(true),
				SubtitleLangs: "en", SponsorblockMode: "off",
				SponsorblockCategories: []string{"sponsor", "selfpromo"},
				SaveToServer:           new(true), DownloadToBrowser: new(true),
			},
		},
		{
			name: "wav gets no thumbnail by default",
			in:   Options{AudioOnly: true, AudioFormat: "wav"},
			want: Options{
				AudioOnly: true, VideoQuality: "best", VideoContainer: "mp4", AudioFormat: "wav",
				EmbedThumbnail: new(false), EmbedMetadata: new(true), EmbedChapters: new(true),
				SubtitleLangs: "en", SponsorblockMode: "off",
				SponsorblockCategories: []string{"sponsor", "selfpromo"},
				SaveToServer:           new(false), DownloadToBrowser: new(true),
			},
		},
		{
			name: "webm gets no thumbnail by default",
			in:   Options{VideoContainer: "webm"},
			want: Options{
				VideoQuality: "best", VideoContainer: "webm", AudioFormat: "mp3",
				EmbedThumbnail: new(false), EmbedMetadata: new(true), EmbedChapters: new(true),
				SubtitleLangs: "en", SponsorblockMode: "off",
				SponsorblockCategories: []string{"sponsor", "selfpromo"},
				SaveToServer:           new(false), DownloadToBrowser: new(true),
			},
		},
		{
			name: "explicit values are kept",
			in: Options{
				AudioOnly: true, AudioFormat: "opus", AudioQuality: new(0),
				EmbedThumbnail: new(false), EmbedMetadata: new(false), EmbedChapters: new(false),
				SubtitleLangs: "all", SponsorblockMode: "cut",
				SponsorblockCategories: []string{},
				SaveToServer:           new(false), DownloadToBrowser: new(false),
			},
			env: Env{AudioDir: true},
			want: Options{
				AudioOnly: true, VideoQuality: "best", VideoContainer: "mp4", AudioFormat: "opus", AudioQuality: new(0),
				EmbedThumbnail: new(false), EmbedMetadata: new(false), EmbedChapters: new(false),
				SubtitleLangs: "all", SponsorblockMode: "cut",
				SponsorblockCategories: []string{},
				SaveToServer:           new(false), DownloadToBrowser: new(false),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.in
			got.ApplyDefaults(tc.env)
			require.Equal(t, tc.want, got)
			again := got
			again.ApplyDefaults(tc.env)
			require.Equal(t, got, again, "ApplyDefaults is not idempotent")
		})
	}
}

func TestOptionsJSONNames(t *testing.T) {
	var o Options
	o.ApplyDefaults(Env{AudioDir: true})
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(jsonOf(t, o)), &m))
	want := []string{
		"audioOnly", "videoQuality", "videoContainer", "audioFormat", "audioQuality",
		"embedThumbnail", "embedMetadata", "embedChapters", "subtitles", "subtitleLangs",
		"sponsorblockMode", "sponsorblockCategories", "useCookies", "saveToServer", "downloadToBrowser",
	}
	require.Len(t, m, len(want))
	for _, k := range want {
		assert.Contains(t, m, k)
	}
	assert.Nil(t, m["audioQuality"])

	var in Options
	require.NoError(t, json.Unmarshal([]byte(`{"embedThumbnail":false,"sponsorblockCategories":[]}`), &in))
	assert.Equal(t, new(false), in.EmbedThumbnail)
	assert.Nil(t, in.EmbedMetadata)
	assert.NotNil(t, in.SponsorblockCategories)
}

func TestOptionsKind(t *testing.T) {
	assert.Equal(t, KindAudio, (Options{AudioOnly: true}).Kind())
	assert.Equal(t, KindVideo, (Options{}).Kind())
}

func TestOptionsValidate(t *testing.T) {
	const notYet = "Not supported yet."
	audio := Env{AudioDir: true, VideoDir: true}
	cases := []struct {
		name string
		in   Options
		env  Env
		want FieldErrors
	}{
		{name: "default audio", in: Options{AudioOnly: true}, env: audio},
		{name: "audio without any folder", in: Options{AudioOnly: true}},
		{name: "explicit mp3", in: Options{AudioOnly: true, AudioFormat: "mp3"}, env: audio},
		{name: "embeds off", in: Options{AudioOnly: true, EmbedThumbnail: new(false), EmbedMetadata: new(false), EmbedChapters: new(false)}, env: audio},
		{name: "save only", in: Options{AudioOnly: true, DownloadToBrowser: new(false)}, env: audio},
		{name: "browser only", in: Options{AudioOnly: true, SaveToServer: new(false)}, env: audio},
		{name: "explicit defaults everywhere", in: Options{
			AudioOnly: true, VideoQuality: "best", VideoContainer: "mp4", AudioFormat: "mp3",
			SubtitleLangs: "en", SponsorblockMode: "off", SponsorblockCategories: []string{"sponsor", "selfpromo"},
		}, env: audio},

		{
			name: "save without folder", in: Options{AudioOnly: true, SaveToServer: new(true)}, env: Env{VideoDir: true},
			want: FieldErrors{"saveToServer": "No save folder is configured for audio."},
		},
		{
			name: "both toggles off", in: Options{AudioOnly: true, SaveToServer: new(false), DownloadToBrowser: new(false)}, env: audio,
			want: FieldErrors{"downloadToBrowser": "Turn on Save to server or Download to browser."},
		},
		{
			name: "no folder and no browser", in: Options{AudioOnly: true, DownloadToBrowser: new(false)},
			want: FieldErrors{"downloadToBrowser": "Turn on Save to server or Download to browser."},
		},

		{
			name: "bad audio format", in: Options{AudioOnly: true, AudioFormat: "aac"}, env: audio,
			want: FieldErrors{"audioFormat": "Must be one of mp3, m4a, opus, flac, wav, best."},
		},
		{
			name: "bad video quality", in: Options{AudioOnly: true, VideoQuality: "-1"}, env: audio,
			want: FieldErrors{"videoQuality": "Must be one of best, 2160, 1440, 1080, 720, 480."},
		},
		{
			name: "bad container", in: Options{AudioOnly: true, VideoContainer: "--exec"}, env: audio,
			want: FieldErrors{"videoContainer": "Must be one of mp4, mkv, webm."},
		},
		{
			name: "audio quality out of range", in: Options{AudioOnly: true, AudioQuality: new(11)}, env: audio,
			want: FieldErrors{"audioQuality": "Must be a whole number from 0 to 10."},
		},
		{
			name: "audio quality negative", in: Options{AudioOnly: true, AudioQuality: new(-1)}, env: audio,
			want: FieldErrors{"audioQuality": "Must be a whole number from 0 to 10."},
		},
		{
			name: "audio quality with flac", in: Options{AudioOnly: true, AudioFormat: "flac", AudioQuality: new(2)}, env: audio,
			want: FieldErrors{"audioFormat": notYet, "audioQuality": "Only applies to mp3, m4a and opus."},
		},
		{
			name: "thumbnail with wav", in: Options{AudioOnly: true, AudioFormat: "wav", EmbedThumbnail: new(true)}, env: audio,
			want: FieldErrors{"audioFormat": notYet, "embedThumbnail": "Can't embed a thumbnail in wav."},
		},
		{
			name: "thumbnail with webm", in: Options{VideoContainer: "webm", EmbedThumbnail: new(true)}, env: audio,
			want: FieldErrors{"audioOnly": notYet, "videoContainer": notYet, "embedThumbnail": "Can't embed a thumbnail in webm."},
		},
		{
			name: "bad subtitle lang", in: Options{AudioOnly: true, SubtitleLangs: "en,-live_chat"}, env: audio,
			want: FieldErrors{"subtitleLangs": "Use all, or up to 10 comma-separated language codes such as en or pt-BR."},
		},
		{
			name: "too many subtitle langs", in: Options{AudioOnly: true, SubtitleLangs: "en,fr,de,es,it,pt,nl,sv,da,fi,no"}, env: audio,
			want: FieldErrors{"subtitleLangs": "Use all, or up to 10 comma-separated language codes such as en or pt-BR."},
		},
		{
			name: "bad sponsorblock mode", in: Options{AudioOnly: true, SponsorblockMode: "skip"}, env: audio,
			want: FieldErrors{"sponsorblockMode": "Must be one of off, cut, mark."},
		},
		{
			name: "unknown category", in: Options{AudioOnly: true, SponsorblockCategories: []string{"sponsor", "all"}}, env: audio,
			want: FieldErrors{"sponsorblockCategories": "Unknown category \"all\"."},
		},
		{
			name: "duplicate category", in: Options{AudioOnly: true, SponsorblockCategories: []string{"sponsor", "sponsor"}}, env: audio,
			want: FieldErrors{"sponsorblockCategories": "Category \"sponsor\" is listed twice."},
		},
		{
			name: "empty categories with cut", in: Options{AudioOnly: true, SponsorblockMode: "cut", SponsorblockCategories: []string{}}, env: audio,
			want: FieldErrors{"sponsorblockMode": notYet, "sponsorblockCategories": "Pick at least one category."},
		},
		{
			name: "cookies flag without cookies", in: Options{AudioOnly: true, UseCookies: true}, env: audio,
			want: FieldErrors{"useCookies": "No cookies were sent with this job."},
		},
		{
			name: "cookies sent without flag", in: Options{AudioOnly: true}, env: Env{AudioDir: true, CookiesAvailable: true},
			want: FieldErrors{"useCookies": "Cookies were sent but useCookies is off."},
		},

		{name: "video job", in: Options{}, env: audio, want: FieldErrors{"audioOnly": notYet}},
		{name: "m4a", in: Options{AudioOnly: true, AudioFormat: "m4a"}, env: audio, want: FieldErrors{"audioFormat": notYet}},
		{name: "best audio", in: Options{AudioOnly: true, AudioFormat: "best"}, env: audio, want: FieldErrors{"audioFormat": notYet}},
		{name: "audio quality", in: Options{AudioOnly: true, AudioQuality: new(0)}, env: audio, want: FieldErrors{"audioQuality": notYet}},
		{name: "video quality", in: Options{AudioOnly: true, VideoQuality: "1080"}, env: audio, want: FieldErrors{"videoQuality": notYet}},
		{name: "mkv", in: Options{AudioOnly: true, VideoContainer: "mkv"}, env: audio, want: FieldErrors{"videoContainer": notYet}},
		{name: "subtitles", in: Options{AudioOnly: true, Subtitles: true}, env: audio, want: FieldErrors{"subtitles": notYet}},
		{name: "subtitle langs", in: Options{AudioOnly: true, SubtitleLangs: "all"}, env: audio, want: FieldErrors{"subtitleLangs": notYet}},
		{name: "sponsorblock mark", in: Options{AudioOnly: true, SponsorblockMode: "mark"}, env: audio, want: FieldErrors{"sponsorblockMode": notYet}},
		{name: "categories", in: Options{AudioOnly: true, SponsorblockCategories: []string{"intro"}}, env: audio, want: FieldErrors{"sponsorblockCategories": notYet}},
		{name: "cookies", in: Options{AudioOnly: true, UseCookies: true}, env: Env{AudioDir: true, CookiesAvailable: true}, want: FieldErrors{"useCookies": notYet}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.in.Validate(tc.env)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			require.Equal(t, tc.want, got)
		})
	}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}
