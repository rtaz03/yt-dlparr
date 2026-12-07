package ytdlp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseRetry(t *testing.T) {
	tests := []struct {
		line string
		want RetryEvent
		ok   bool
	}{
		{line: "[download] Got error: 15002 bytes read, 30006 more expected. Retrying (1/3)...", want: RetryEvent{Attempt: 1, Max: 3}, ok: true},
		{line: "[download] Got error: HTTPConnectionPool(host='h', port=8765): Read timed out.. Retrying (2/10)...", want: RetryEvent{Attempt: 2, Max: 10}, ok: true},
		{line: "[download] Got error: HTTP Error 503: Service Unavailable. Retrying fragment 12 (3/10)...", want: RetryEvent{Attempt: 3, Max: 10}, ok: true},
		{line: "WARNING: [youtube] abc: Unable to download API page: timed out. Retrying (1/3)...", want: RetryEvent{Attempt: 1, Max: 3}, ok: true},
		{line: "[download] Unable to open file: busy. Retrying (1/3)...\r", want: RetryEvent{Attempt: 1, Max: 3}, ok: true},
		{line: "Sleeping 1.00 seconds ..."},
		{line: "ERROR: unable to download video data: HTTP Error 503. Giving up after 10 retries"},
		{line: "[download] Destination: /s/Retrying (1/3)....mp4"},
		{line: "[download] Got error: x. Retrying (12345/3)..."},
		{line: "[download] Got error: x. Retrying (0/3)..."},
		{line: "Retrying (1/3)..."},
		{line: ""},
	}
	for _, tt := range tests {
		got, ok := ParseRetry(tt.line)
		assert.Equal(t, tt.ok, ok, tt.line)
		assert.Equal(t, tt.want, got, tt.line)
	}
}

func TestIsChatter(t *testing.T) {
	for _, line := range []string{
		"[generic] Extracting URL: http://host/video.mp4",
		"[generic] video: Downloading webpage",
		"[youtube:tab] abc: Downloading webpage",
		"[info] video: Downloading 1 format(s): mp4",
		"[download] Destination: /data/staging/video [video].mp4",
		"[download] Got error: 15002 bytes read. Retrying (1/3)...",
		"[download] Live does not pass filter (!is_live), skipping ..",
		"[Merger] Merging formats into \"/s/a.mp4\"",
		"[ExtractAudio] Destination: /s/a.mp3",
		"[info] Maximum number of downloads reached, stopping due to --max-downloads",
		"Sleeping 1.00 seconds ...",
		"Aborting remaining downloads",
		"Deleting original file /s/a.f140.m4a (pass -k to keep)",
		"Deleting existing file /s/a.mp4",
	} {
		assert.True(t, IsChatter(line), line)
	}
	for _, line := range []string{
		"ERROR: [youtube] abc: Video unavailable",
		"WARNING: [youtube] abc: Retrying (1/3)...",
		"Usage: yt-dlp [OPTIONS] URL [URL...]",
		"yt-dlp: error: no such option: --bogus",
		"Traceback (most recent call last):",
		"untagged 3",
		"[not a tag",
		"[] empty",
		"[two words] x",
		"",
	} {
		assert.False(t, IsChatter(line), line)
	}
}

func TestIsLiveSkip(t *testing.T) {
	assert.True(t, IsLiveSkip("[download] Some Live Show does not pass filter (!is_live), skipping .."))
	assert.True(t, IsLiveSkip("[download] Some Live Show does not pass filter (!is_live), skipping ..\r"))
	assert.False(t, IsLiveSkip("[download] Some Show does not pass filter (duration < 60), skipping .."))
	assert.False(t, IsLiveSkip("ERROR: x does not pass filter (!is_live), skipping .."))
	assert.False(t, IsLiveSkip("[download] Destination: /s/a.mp4"))
}
