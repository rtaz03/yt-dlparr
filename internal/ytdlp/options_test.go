package ytdlp

import (
	"encoding/json"
	"strconv"
	"strings"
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

func TestOptionsFileExts(t *testing.T) {
	assert.Equal(t, []string{".mp4"}, (Options{VideoContainer: "mp4", AudioFormat: "flac"}).FileExts())
	assert.Equal(t, []string{".flac"}, (Options{AudioOnly: true, VideoContainer: "mp4", AudioFormat: "flac"}).FileExts())
	assert.Equal(t, []string{".m4a", ".opus", ".ogg", ".mp3", ".flac", ".wav"}, (Options{AudioOnly: true, AudioFormat: "best"}).FileExts(), "best keeps the source codec")
}

func TestOptionsValidate(t *testing.T) {
	const quality = "Only applies to mp3 and m4a."
	both := Env{AudioDir: true, VideoDir: true}
	cookies := Env{AudioDir: true, VideoDir: true, CookiesAvailable: true}
	cases := []struct {
		name string
		in   Options
		env  Env
		want map[string]string
	}{
		{name: "default audio", in: Options{AudioOnly: true}, env: both},
		{name: "default video", in: Options{}, env: both},
		{name: "audio without any folder", in: Options{AudioOnly: true}},
		{name: "video without any folder", in: Options{}},
		{name: "explicit mp3", in: Options{AudioOnly: true, AudioFormat: "mp3"}, env: both},
		{name: "embeds off", in: Options{AudioOnly: true, EmbedThumbnail: new(false), EmbedMetadata: new(false), EmbedChapters: new(false)}, env: both},
		{name: "save only", in: Options{AudioOnly: true, DownloadToBrowser: new(false)}, env: both},
		{name: "browser only", in: Options{AudioOnly: true, SaveToServer: new(false)}, env: both},
		{name: "explicit defaults everywhere", in: Options{
			AudioOnly: true, VideoQuality: "best", VideoContainer: "mp4", AudioFormat: "mp3",
			SubtitleLangs: "en", SponsorblockMode: "off", SponsorblockCategories: []string{"sponsor", "selfpromo"},
		}, env: both},
		{name: "every audio format", in: Options{AudioOnly: true, AudioFormat: "best"}, env: both},
		{name: "m4a", in: Options{AudioOnly: true, AudioFormat: "m4a"}, env: both},
		{name: "opus", in: Options{AudioOnly: true, AudioFormat: "opus"}, env: both},
		{name: "flac", in: Options{AudioOnly: true, AudioFormat: "flac"}, env: both},
		{name: "wav", in: Options{AudioOnly: true, AudioFormat: "wav"}, env: both},
		{name: "mp3 quality 0", in: Options{AudioOnly: true, AudioQuality: new(0)}, env: both},
		{name: "m4a quality 10", in: Options{AudioOnly: true, AudioFormat: "m4a", AudioQuality: new(10)}, env: both},
		{name: "video ignores audio quality with flac", in: Options{AudioFormat: "flac", AudioQuality: new(3)}, env: both},
		{name: "video 1080 mkv", in: Options{VideoQuality: "1080", VideoContainer: "mkv"}, env: both},
		{name: "video 2160 webm", in: Options{VideoQuality: "2160", VideoContainer: "webm"}, env: both},
		{name: "video subtitles", in: Options{Subtitles: true, SubtitleLangs: "en,pt-BR"}, env: both},
		{name: "video all subtitles", in: Options{Subtitles: true, SubtitleLangs: "all"}, env: both},
		{name: "audio m4a subtitles are ignored", in: Options{AudioOnly: true, AudioFormat: "m4a", Subtitles: true}, env: both},
		{name: "audio mp3 subtitles are ignored", in: Options{AudioOnly: true, Subtitles: true, SubtitleLangs: "all"}, env: both},
		{name: "sponsorblock cut", in: Options{SponsorblockMode: "cut"}, env: both},
		{name: "sponsorblock mark", in: Options{AudioOnly: true, SponsorblockMode: "mark", SponsorblockCategories: []string{"intro"}}, env: both},
		{name: "categories while off", in: Options{SponsorblockCategories: []string{}}, env: both},
		{name: "cookies", in: Options{UseCookies: true}, env: cookies},
		{name: "video thumbnail off in webm", in: Options{VideoContainer: "webm", EmbedThumbnail: new(false)}, env: both},

		{
			name: "save without folder", in: Options{AudioOnly: true, SaveToServer: new(true)}, env: Env{VideoDir: true},
			want: map[string]string{"saveToServer": "No save folder is configured for audio."},
		},
		{
			name: "video save without folder", in: Options{SaveToServer: new(true)}, env: Env{AudioDir: true},
			want: map[string]string{"saveToServer": "No save folder is configured for video."},
		},
		{
			name: "both toggles off", in: Options{AudioOnly: true, SaveToServer: new(false), DownloadToBrowser: new(false)}, env: both,
			want: map[string]string{"downloadToBrowser": "Turn on Save to server or Download to browser."},
		},
		{
			name: "no folder and no browser", in: Options{AudioOnly: true, DownloadToBrowser: new(false)},
			want: map[string]string{"downloadToBrowser": "Turn on Save to server or Download to browser."},
		},

		{
			name: "bad audio format", in: Options{AudioOnly: true, AudioFormat: "aac"}, env: both,
			want: map[string]string{"audioFormat": "Must be one of mp3, m4a, opus, flac, wav, best."},
		},
		{
			name: "bad audio format on a video job", in: Options{AudioFormat: "aac"}, env: both,
			want: map[string]string{"audioFormat": "Must be one of mp3, m4a, opus, flac, wav, best."},
		},
		{
			name: "bad video quality", in: Options{AudioOnly: true, VideoQuality: "-1"}, env: both,
			want: map[string]string{"videoQuality": "Must be one of best, 2160, 1440, 1080, 720, 480."},
		},
		{
			name: "bad container", in: Options{AudioOnly: true, VideoContainer: "--exec"}, env: both,
			want: map[string]string{"videoContainer": "Must be one of mp4, mkv, webm."},
		},
		{
			name: "audio quality out of range", in: Options{AudioOnly: true, AudioQuality: new(11)}, env: both,
			want: map[string]string{"audioQuality": "Must be a whole number from 0 to 10."},
		},
		{
			name: "audio quality negative", in: Options{AudioOnly: true, AudioQuality: new(-1)}, env: both,
			want: map[string]string{"audioQuality": "Must be a whole number from 0 to 10."},
		},
		{
			name: "audio quality out of range on a video job", in: Options{AudioQuality: new(11)}, env: both,
			want: map[string]string{"audioQuality": "Must be a whole number from 0 to 10."},
		},
		{
			name: "audio quality with flac", in: Options{AudioOnly: true, AudioFormat: "flac", AudioQuality: new(2)}, env: both,
			want: map[string]string{"audioQuality": quality},
		},
		{
			name: "audio quality with opus", in: Options{AudioOnly: true, AudioFormat: "opus", AudioQuality: new(0)}, env: both,
			want: map[string]string{"audioQuality": quality},
		},
		{
			name: "audio quality with wav", in: Options{AudioOnly: true, AudioFormat: "wav", AudioQuality: new(5)}, env: both,
			want: map[string]string{"audioQuality": quality},
		},
		{
			name: "audio quality with best", in: Options{AudioOnly: true, AudioFormat: "best", AudioQuality: new(5)}, env: both,
			want: map[string]string{"audioQuality": quality},
		},
		{
			name: "thumbnail with wav", in: Options{AudioOnly: true, AudioFormat: "wav", EmbedThumbnail: new(true)}, env: both,
			want: map[string]string{"embedThumbnail": "Can't embed a thumbnail in wav."},
		},
		{
			name: "thumbnail with webm", in: Options{VideoContainer: "webm", EmbedThumbnail: new(true)}, env: both,
			want: map[string]string{"embedThumbnail": "Can't embed a thumbnail in webm."},
		},
		{
			name: "bad subtitle lang", in: Options{AudioOnly: true, SubtitleLangs: "en,-live_chat"}, env: both,
			want: map[string]string{"subtitleLangs": "Use all, or up to 10 comma-separated language codes such as en or pt-BR."},
		},
		{
			name: "too many subtitle langs", in: Options{AudioOnly: true, SubtitleLangs: "en,fr,de,es,it,pt,nl,sv,da,fi,no"}, env: both,
			want: map[string]string{"subtitleLangs": "Use all, or up to 10 comma-separated language codes such as en or pt-BR."},
		},
		{
			name: "bad sponsorblock mode", in: Options{AudioOnly: true, SponsorblockMode: "skip"}, env: both,
			want: map[string]string{"sponsorblockMode": "Must be one of off, cut, mark."},
		},
		{
			name: "unknown category", in: Options{AudioOnly: true, SponsorblockCategories: []string{"sponsor", "all"}}, env: both,
			want: map[string]string{"sponsorblockCategories": "Unknown category \"all\"."},
		},
		{
			name: "duplicate category", in: Options{AudioOnly: true, SponsorblockCategories: []string{"sponsor", "sponsor"}}, env: both,
			want: map[string]string{"sponsorblockCategories": "Category \"sponsor\" is listed twice."},
		},
		{
			name: "empty categories with cut", in: Options{AudioOnly: true, SponsorblockMode: "cut", SponsorblockCategories: []string{}}, env: both,
			want: map[string]string{"sponsorblockCategories": "Pick at least one category."},
		},
		{
			name: "empty categories with mark", in: Options{SponsorblockMode: "mark", SponsorblockCategories: []string{}}, env: both,
			want: map[string]string{"sponsorblockCategories": "Pick at least one category."},
		},
		{
			name: "cookies flag without cookies", in: Options{AudioOnly: true, UseCookies: true}, env: both,
			want: map[string]string{"useCookies": "No cookies were sent with this job."},
		},
		{
			name: "cookies sent without flag", in: Options{AudioOnly: true}, env: cookies,
			want: map[string]string{"useCookies": "Cookies were sent but useCookies is off."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.in.Validate(tc.env)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			require.Equal(t, tc.want, got.Details())
		})
	}
}

func TestOptionsValidateGivesEachMessageItsCode(t *testing.T) {
	got := Options{AudioOnly: true, AudioFormat: "wav", EmbedThumbnail: new(true), SponsorblockMode: "cut", SponsorblockCategories: []string{"x"}, SaveToServer: new(true)}.Validate(Env{})
	assert.Equal(t, FieldErrors{
		"embedThumbnail":         {Code: CodeThumbnailUnsupported, Params: Params{"container": Text("wav")}},
		"sponsorblockCategories": {Code: CodeCategoryUnknown, Params: Params{"category": Text(`"x"`)}},
		"saveToServer":           {Code: CodeSaveFolderMissing, Params: Params{"kind": Text("audio")}},
	}, got)
}

func TestValidateCategoriesCutsAnEchoedValueTo64Runes(t *testing.T) {
	long := strings.Repeat("é", 200)
	want := Text(strconv.Quote(strings.Repeat("é", 64)))
	unknown := validateCategories([]string{long}, "mark")
	assert.Equal(t, CodeCategoryUnknown, unknown.Code)
	assert.Equal(t, want, unknown.Params["category"])
	repeated := validateCategories([]string{"sponsor", "sponsor"}, "mark")
	assert.Equal(t, Text(`"sponsor"`), repeated.Params["category"])
}

func TestOptionsValidateEveryCombination(t *testing.T) {
	env := Env{AudioDir: true, VideoDir: true}
	for _, audioOnly := range []bool{false, true} {
		for _, q := range videoQualities {
			for _, vc := range videoContainers {
				for _, af := range audioFormats {
					for _, mode := range sponsorblockModes {
						o := Options{
							AudioOnly: audioOnly, VideoQuality: q, VideoContainer: vc, AudioFormat: af,
							Subtitles: true, SubtitleLangs: "all", SponsorblockMode: mode,
						}
						assert.Empty(t, o.Validate(env), "%+v", o)
					}
				}
			}
		}
	}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}
