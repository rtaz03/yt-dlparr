package fixture

import (
	"context"
	"log/slog"
)

const (
	keyJob   = "job"
	keyJobID = "job_id"
)

func logs(ctx context.Context, log *slog.Logger, settings []string) {
	log.InfoContext(ctx, "job started", slog.String(keyJob, "j1"), slog.String(keyJobID, "j1"))
	log.InfoContext(ctx, "request", slog.Int("statusCode", 200), slog.Attr{Key: "Path", Value: slog.StringValue("/")})
	for _, s := range settings {
		log.InfoContext(ctx, "setting", slog.String(s, "dynamic keys come from a fixed table"))
	}
}
