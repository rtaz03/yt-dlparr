package ytdlp

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	progressTemplate    = `--progress-template=download:YTDLPARR_P {"status":%(progress.status|null)j,"downloaded":%(progress.downloaded_bytes|null)j,"total":%(progress.total_bytes|null)j,"estimate":%(progress.total_bytes_estimate|null)j,"speed":%(progress.speed|null)j,"eta":%(progress.eta|null)j,"frag":%(progress.fragment_index|null)j,"frags":%(progress.fragment_count|null)j,"format":%(info.format_id|null)j,"vcodec":%(info.vcodec|null)j,"acodec":%(info.acodec|null)j}`
	postprocessTemplate = `--progress-template=postprocess:YTDLPARR_PP {"status":%(progress.status|null)j,"pp":%(progress.postprocessor|null)j}`
	printFile           = `--print=after_move:YTDLPARR_F %(filepath)j`
	printMeta           = `--print=before_dl:YTDLPARR_M %(.{title,uploader,duration,extractor_key,playlist_title,playlist_count,id,upload_date,description})j`
	testURL             = "https://www.youtube.com/watch?v=almHxrDJeuE"
	parseDate           = "--parse-metadata=%(upload_date>%Y-%m-%d|)s:%(meta_date)s"
	parseAlbum          = "--parse-metadata=%(album,channel,uploader|)s:%(meta_album)s"
)

func testNetwork() Network {
	return Network{
		SocketTimeout:       20 * time.Second,
		Retries:             10,
		ExtractorRetries:    3,
		FileAccessRetries:   3,
		RetrySleepStart:     time.Second,
		RetrySleepMax:       30 * time.Second,
		ConcurrentFragments: 1,
	}
}

func testArgvConfig() ArgvConfig {
	return ArgvConfig{
		StagingDir: "/data/staging/JOB",
		CacheDir:   "/data/cache/yt-dlp",
		DenoPath:   "/usr/local/bin/deno",
		Template:   "%(title)s [%(id)s].%(ext)s",
		Network:    testNetwork(),
	}
}

var defaultNetworkFlags = []string{
	"--socket-timeout=20", "--retries=10", "--fragment-retries=10",
	"--extractor-retries=3", "--file-access-retries=3",
	"--retry-sleep=http:exp=1:30", "--retry-sleep=fragment:exp=1:30", "--retry-sleep=extractor:exp=1:30",
	"--concurrent-fragments=1", "--abort-on-unavailable-fragments",
}

var commonHead = []string{
	"--ignore-config", "--no-plugin-dirs", "--no-exec",
	"--no-playlist", "--max-downloads=1",
	"--no-mtime", "--no-quiet", "--progress", "--newline", "--color=no_color",
	"--cache-dir=/data/cache/yt-dlp",
	"--js-runtimes=deno:/usr/local/bin/deno",
	"--paths=/data/staging/JOB",
	"--output=%(title)s [%(id)s].%(ext)s",
	"--socket-timeout=20", "--retries=10", "--fragment-retries=10",
	"--extractor-retries=3", "--file-access-retries=3",
	"--retry-sleep=http:exp=1:30", "--retry-sleep=fragment:exp=1:30", "--retry-sleep=extractor:exp=1:30",
	"--concurrent-fragments=1", "--abort-on-unavailable-fragments",
}

var commonTail = []string{progressTemplate, postprocessTemplate, printFile, printMeta}

func joinArgv(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestArgvGoldenDefaultAudio(t *testing.T) {
	o := Options{AudioOnly: true}
	o.ApplyDefaults(Env{AudioDir: true})
	got := BuildArgv(testArgvConfig(), o, testURL)
	want := joinArgv(commonHead, commonTail, []string{
		"-x", "--audio-format=mp3",
		"--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters",
		"--", testURL,
	})
	assertArgv(t, got, want)
}

func TestArgvNetwork(t *testing.T) {
	head := slices.Clone(commonHead[:len(commonHead)-len(defaultNetworkFlags)])
	tail := joinArgv(commonTail, []string{"-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters", "--", testURL})
	cases := []struct {
		name string
		net  func(*Network)
		want []string
	}{
		{name: "defaults", want: defaultNetworkFlags},
		{
			name: "fractional seconds and no retries",
			net: func(n *Network) {
				n.SocketTimeout = 1500 * time.Millisecond
				n.Retries = 0
				n.RetrySleepStart = 500 * time.Millisecond
				n.RetrySleepMax = 10 * time.Minute
			},
			want: []string{
				"--socket-timeout=1.5", "--retries=0", "--fragment-retries=0",
				"--extractor-retries=3", "--file-access-retries=3",
				"--retry-sleep=http:exp=0.5:600", "--retry-sleep=fragment:exp=0.5:600", "--retry-sleep=extractor:exp=0.5:600",
				"--concurrent-fragments=1", "--abort-on-unavailable-fragments",
			},
		},
		{
			name: "no retry sleep",
			net:  func(n *Network) { n.RetrySleepStart = 0 },
			want: []string{
				"--socket-timeout=20", "--retries=10", "--fragment-retries=10",
				"--extractor-retries=3", "--file-access-retries=3",
				"--concurrent-fragments=1", "--abort-on-unavailable-fragments",
			},
		},
		{
			name: "rate limit and proxy",
			net: func(n *Network) {
				n.LimitRate = "5M"
				n.Proxied = true
			},
			want: append(slices.Clone(defaultNetworkFlags), "--limit-rate=5M", "--downloader=native"),
		},
		{
			name: "socks proxy refuses live streams",
			net: func(n *Network) {
				n.Proxied = true
				n.SOCKS = true
			},
			want: append(slices.Clone(defaultNetworkFlags), "--downloader=native", "--match-filter=!is_live"),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testArgvConfig()
			if tc.net != nil {
				tc.net(&c.Network)
			}
			got := BuildArgv(c, Options{AudioOnly: true}, testURL)
			assertArgv(t, got, joinArgv(head, tc.want, tail))
		})
	}
}

func TestArgvOptions(t *testing.T) {
	cases := []struct {
		name string
		cfg  func(*ArgvConfig)
		in   Options
		want []string
	}{
		{
			name: "restrict filenames and max filesize",
			cfg: func(c *ArgvConfig) {
				c.RestrictFilenames = true
				c.MaxFilesize = "500M"
			},
			in:   Options{AudioOnly: true},
			want: []string{"--restrict-filenames", "--max-filesize=500M", "-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "opus",
			in:   Options{AudioOnly: true, AudioFormat: "opus"},
			want: []string{"-x", "--audio-format=opus", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "video metadata off writes no dates",
			in:   Options{EmbedMetadata: new(false)},
			want: []string{"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-chapters"},
		},
		{
			name: "audio embeds off",
			in:   Options{AudioOnly: true, EmbedThumbnail: new(false), EmbedMetadata: new(false), EmbedChapters: new(false)},
			want: []string{"-x", "--audio-format=mp3", "--no-embed-chapters"},
		},
		{
			name: "audio best keeps codec",
			in:   Options{AudioOnly: true, AudioFormat: "best"},
			want: []string{"-x", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "mp3 quality 0",
			in:   Options{AudioOnly: true, AudioQuality: new(0)},
			want: []string{"-x", "--audio-format=mp3", "--audio-quality=0", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "wav defaults thumbnail off",
			in:   Options{AudioOnly: true, AudioFormat: "wav"},
			want: []string{"-x", "--audio-format=wav", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "audio ignores video fields",
			in:   Options{AudioOnly: true, VideoQuality: "720", VideoContainer: "webm", Subtitles: true, SubtitleLangs: "all"},
			want: []string{"-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "audio sponsorblock cut",
			in:   Options{AudioOnly: true, SponsorblockMode: "cut"},
			want: []string{"-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters", "--sponsorblock-remove=sponsor,selfpromo"},
		},
		{
			name: "default video",
			in:   Options{},
			want: []string{"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video 1080 mp4",
			in:   Options{VideoQuality: "1080"},
			want: []string{"--format-sort=res:1080,vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video 720 mkv",
			in:   Options{VideoQuality: "720", VideoContainer: "mkv"},
			want: []string{"--format-sort=res:720", "--merge-output-format=mkv", "--remux-video=mkv", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video best mkv has no sort",
			in:   Options{VideoContainer: "mkv"},
			want: []string{"--merge-output-format=mkv", "--remux-video=mkv", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video 2160 webm",
			in:   Options{VideoQuality: "2160", VideoContainer: "webm"},
			want: []string{"--format-sort=res:2160,ext:webm:webm", "--merge-output-format=webm", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video ignores audio fields",
			in:   Options{AudioFormat: "flac", AudioQuality: new(5)},
			want: []string{"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video subtitles",
			in:   Options{Subtitles: true, SubtitleLangs: "en,pt-BR"},
			want: []string{"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters", "--embed-subs", "--sub-langs=en,pt-BR"},
		},
		{
			name: "video all subtitles",
			in:   Options{Subtitles: true, SubtitleLangs: "all"},
			want: []string{"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters", "--embed-subs", "--sub-langs=all,-live_chat"},
		},
		{
			name: "video sponsorblock mark",
			in:   Options{SponsorblockMode: "mark", SponsorblockCategories: []string{"intro", "outro", "hook"}},
			want: []string{"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters", "--sponsorblock-mark=intro,outro,hook"},
		},
		{
			name: "sponsorblock off ignores categories",
			in:   Options{AudioOnly: true, SponsorblockCategories: []string{"intro"}},
			want: []string{"-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "cookies",
			cfg:  func(c *ArgvConfig) { c.CookiesFile = "/data/cookies/JOB.txt" },
			in:   Options{AudioOnly: true, UseCookies: true},
			want: []string{"-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters", "--cookies=/data/cookies/JOB.txt"},
		},
		{
			name: "no cookies file, no flag",
			in:   Options{AudioOnly: true, UseCookies: true},
			want: []string{"-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "video cookies after sponsorblock",
			cfg:  func(c *ArgvConfig) { c.CookiesFile = "/data/cookies/JOB.txt" },
			in:   Options{UseCookies: true, SponsorblockMode: "cut"},
			want: []string{"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters", "--sponsorblock-remove=sponsor,selfpromo", "--cookies=/data/cookies/JOB.txt"},
		},
		{
			name: "max filesize alone",
			cfg:  func(c *ArgvConfig) { c.MaxFilesize = "2G" },
			in:   Options{},
			want: []string{"--max-filesize=2G", "--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4", "--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video 480 webm without thumbnail",
			in:   Options{VideoQuality: "480", VideoContainer: "webm"},
			want: []string{"--format-sort=res:480,ext:webm:webm", "--merge-output-format=webm", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video best webm",
			in:   Options{VideoContainer: "webm"},
			want: []string{"--format-sort=ext:webm:webm", "--merge-output-format=webm", "--embed-metadata", parseDate, "--embed-chapters"},
		},
		{
			name: "video 1440 mkv chapters off",
			in:   Options{VideoQuality: "1440", VideoContainer: "mkv", EmbedChapters: new(false)},
			want: []string{"--format-sort=res:1440", "--merge-output-format=mkv", "--remux-video=mkv", "--embed-thumbnail", "--embed-metadata", parseDate, "--no-embed-chapters"},
		},
		{
			name: "video every advanced option",
			cfg:  func(c *ArgvConfig) { c.CookiesFile = "/data/cookies/JOB.txt" },
			in: Options{
				VideoQuality: "720", Subtitles: true, SubtitleLangs: "all", EmbedChapters: new(false),
				SponsorblockMode: "mark", SponsorblockCategories: []string{"sponsor", "music_offtopic"}, UseCookies: true,
			},
			want: []string{
				"--format-sort=res:720,vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4",
				"--embed-thumbnail", "--embed-metadata", parseDate, "--no-embed-chapters",
				"--embed-subs", "--sub-langs=all,-live_chat", "--sponsorblock-mark=sponsor,music_offtopic",
				"--cookies=/data/cookies/JOB.txt",
			},
		},
		{
			name: "m4a ignores subtitles",
			in:   Options{AudioOnly: true, AudioFormat: "m4a", AudioQuality: new(2), Subtitles: true},
			want: []string{"-x", "--audio-format=m4a", "--audio-quality=2", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "flac",
			in:   Options{AudioOnly: true, AudioFormat: "flac"},
			want: []string{"-x", "--audio-format=flac", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters"},
		},
		{
			name: "audio sponsorblock mark",
			in:   Options{AudioOnly: true, SponsorblockMode: "mark"},
			want: []string{"-x", "--audio-format=mp3", "--embed-thumbnail", "--embed-metadata", parseDate, parseAlbum, "--embed-chapters", "--sponsorblock-mark=sponsor,selfpromo"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testArgvConfig()
			if tc.cfg != nil {
				tc.cfg(&c)
			}
			o := tc.in
			o.ApplyDefaults(Env{AudioDir: true, VideoDir: true})
			got := BuildArgv(c, o, testURL)
			var head []string
			head = append(head, commonHead...)
			var rest []string
			for _, a := range tc.want {
				if a == "--restrict-filenames" || strings.HasPrefix(a, "--max-filesize=") {
					head = append(head, a)
				} else {
					rest = append(rest, a)
				}
			}
			want := joinArgv(head, commonTail, rest, []string{"--", testURL})
			assertArgv(t, got, want)
		})
	}
}

func TestArgvGoldenDefaultVideo(t *testing.T) {
	o := Options{}
	o.ApplyDefaults(Env{VideoDir: true})
	got := BuildArgv(testArgvConfig(), o, testURL)
	want := joinArgv(commonHead, commonTail, []string{
		"--format-sort=vcodec:h264,ext:mp4:m4a", "--merge-output-format=mp4", "--remux-video=mp4",
		"--embed-thumbnail", "--embed-metadata", parseDate, "--embed-chapters",
		"--", testURL,
	})
	assertArgv(t, got, want)
}

func TestArgvWithoutDefaultsApplied(t *testing.T) {
	got := BuildArgv(testArgvConfig(), Options{AudioOnly: true}, testURL)
	o := Options{AudioOnly: true}
	o.ApplyDefaults(Env{})
	assertArgv(t, got, BuildArgv(testArgvConfig(), o, testURL))
}

func TestArgvInjection(t *testing.T) {
	cases := []struct {
		name string
		cfg  func(*ArgvConfig)
		in   Options
		url  string
	}{
		{name: "url starting with dash", url: "--exec=touch /tmp/pwned"},
		{name: "url that is a short flag", url: "-x"},
		{name: "template starting with dash", cfg: func(c *ArgvConfig) { c.Template = "--exec=touch x" }},
		{name: "template is a lone dash", cfg: func(c *ArgvConfig) { c.Template = "-" }},
		{name: "staging dir starting with dash", cfg: func(c *ArgvConfig) { c.StagingDir = "--batch-file=/etc/passwd" }},
		{name: "categories carrying flags", in: Options{SponsorblockMode: "cut", SponsorblockCategories: []string{"--exec=x"}}},
		{name: "subtitle langs carrying flags", in: Options{Subtitles: true, SubtitleLangs: "en --exec=x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testArgvConfig()
			if tc.cfg != nil {
				tc.cfg(&c)
			}
			url := tc.url
			if url == "" {
				url = testURL
			}
			o := tc.in
			o.ApplyDefaults(Env{})
			got := BuildArgv(c, o, url)
			n := len(got)
			require.GreaterOrEqual(t, n, 2)
			require.Equal(t, []string{"--", url}, got[n-2:])
			require.Equal(t, n-2, slices.Index(got, "--"), "%q", got)
			for _, a := range got[:n-2] {
				require.True(t, strings.HasPrefix(a, "-"), "%q", a)
			}
			assertNoForbidden(t, got)
		})
	}
}

var forbiddenFlags = []string{
	"--exec", "--batch-file", "--load-info-json", "--netrc-cmd", "--cookies-from-browser",
	"--config-locations", "--ppa", "--postprocessor-args", "--downloader-args", "--use-postprocessor",
	"-a", "--write-subs", "--proxy", "--enable-file-urls", "--no-check-certificates", "--legacy-server-connect",
	"--write-info-json", "--write-description", "--write-thumbnail", "--write-all-thumbnails", "-j", "-J", "--dump-json",
}

func assertNoForbidden(t *testing.T, argv []string) {
	t.Helper()
	end := slices.Index(argv, "--")
	if end < 0 {
		end = len(argv)
	}
	for _, a := range argv[:end] {
		name, _, _ := strings.Cut(a, "=")
		assert.NotContains(t, forbiddenFlags, name)
		assert.False(t, strings.HasPrefix(name, "--write-"), "%s writes a sidecar file", name)
	}
}

func TestArgvNeverForbidden(t *testing.T) {
	bools := []bool{false, true}
	c := testArgvConfig()
	c.RestrictFilenames = true
	c.MaxFilesize = "1G"
	c.CookiesFile = "/data/cookies/JOB.txt"
	c.Network.Proxied = true
	c.Network.SOCKS = true
	for _, audioOnly := range bools {
		for _, q := range videoQualities {
			for _, vc := range videoContainers {
				for _, af := range audioFormats {
					for _, mode := range sponsorblockModes {
						for _, b := range bools {
							o := Options{
								AudioOnly: audioOnly, VideoQuality: q, VideoContainer: vc, AudioFormat: af,
								AudioQuality: new(5), EmbedThumbnail: new(b), EmbedMetadata: new(b), EmbedChapters: new(b),
								Subtitles: b, SubtitleLangs: "all", SponsorblockMode: mode,
								SponsorblockCategories: sponsorblockCategories, UseCookies: b,
							}
							o.ApplyDefaults(Env{})
							got := BuildArgv(c, o, testURL)
							assertNoForbidden(t, got)
							require.Equal(t, "--", got[len(got)-2], "%q", got)
						}
					}
				}
			}
		}
	}
}

func assertArgv(t *testing.T, got, want []string) {
	t.Helper()
	require.Equal(t, want, got)
}
