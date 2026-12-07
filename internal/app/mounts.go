package app

import (
	"context"
	"log/slog"

	"github.com/rtaz03/yt-dlparr/internal/config"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	videoCopiesWarning = "Saving to the video folder will copy files. Put YTDLPARR_STAGING_DIR on the same mount for instant saves."
	audioCopiesWarning = "Saving to the audio folder will copy files. Put YTDLPARR_STAGING_DIR on the same mount for instant saves."
)

func warnSplitMounts(ctx context.Context, log *slog.Logger, cfg config.Config, deviceID func(string) (uint64, error)) {
	staging, err := deviceID(cfg.StagingDir)
	if err != nil {
		return
	}
	elsewhere := func(dir string) bool {
		if dir == "" {
			return false
		}
		dev, err := deviceID(dir)
		return err == nil && dev != staging
	}
	if elsewhere(cfg.VideoDir) {
		log.WarnContext(ctx, videoCopiesWarning, slog.String(logattr.Setting, "YTDLPARR_VIDEO_DIR"))
	}
	if elsewhere(cfg.AudioDir) {
		log.WarnContext(ctx, audioCopiesWarning, slog.String(logattr.Setting, "YTDLPARR_AUDIO_DIR"))
	}
}
