package app

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rtaz03/yt-dlparr/internal/config"
)

func TestSplitMountWarning(t *testing.T) {
	const (
		staging = "/srv/private-staging-path"
		video   = "/srv/private-video-path"
		audio   = "/srv/private-audio-path"
	)
	tests := []struct {
		name    string
		devices map[string]uint64
		audio   string
		want    []string
	}{
		{"one mount", map[string]uint64{staging: 1, video: 1, audio: 1}, audio, nil},
		{"video elsewhere", map[string]uint64{staging: 1, video: 2, audio: 1}, audio, []string{"YTDLPARR_VIDEO_DIR"}},
		{"both elsewhere", map[string]uint64{staging: 1, video: 2, audio: 3}, audio, []string{"YTDLPARR_VIDEO_DIR", "YTDLPARR_AUDIO_DIR"}},
		{"audio unset", map[string]uint64{staging: 1, video: 1}, "", nil},
		{"stat fails", map[string]uint64{video: 2, audio: 3}, audio, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			log := slog.New(slog.NewTextHandler(&logs, nil))
			cfg := config.Config{StagingDir: staging, VideoDir: video, AudioDir: tt.audio}
			deviceID := func(p string) (uint64, error) {
				d, ok := tt.devices[p]
				if !ok {
					return 0, errors.New("stat " + p + ": no such file")
				}
				return d, nil
			}

			warnSplitMounts(t.Context(), log, cfg, deviceID)

			lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
			if tt.want == nil {
				assert.Empty(t, logs.String())
				return
			}
			assert.Len(t, lines, len(tt.want))
			for i, setting := range tt.want {
				kind := map[string]string{"YTDLPARR_VIDEO_DIR": "video", "YTDLPARR_AUDIO_DIR": "audio"}[setting]
				assert.Contains(t, lines[i], "level=WARN")
				assert.Contains(t, lines[i], `msg="Saving to the `+kind+` folder will copy files. Put YTDLPARR_STAGING_DIR on the same mount for instant saves."`)
				assert.Contains(t, lines[i], "setting="+setting)
			}
			for _, p := range []string{staging, video, audio} {
				assert.NotContains(t, logs.String(), p)
			}
		})
	}
}
