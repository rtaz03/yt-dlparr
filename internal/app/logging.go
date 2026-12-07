package app

import (
	"context"
	"log/slog"
	"sync"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	componentApp   = "app"
	componentHTTP  = "http"
	componentJobs  = "jobs"
	componentYtdlp = "ytdlp"
)

func withComponent(log *slog.Logger, name string) *slog.Logger {
	return log.With(slog.String(logattr.Component, name))
}

func watchReady(name string, check func(context.Context) error, log *slog.Logger) func(context.Context) error {
	var mu sync.Mutex
	last := ""
	return func(ctx context.Context) error {
		err := check(ctx)
		reason := ""
		if err != nil {
			reason = err.Error()
		}
		mu.Lock()
		defer mu.Unlock()
		if reason == last {
			return err
		}
		last = reason
		if err != nil {
			log.WarnContext(ctx, "readiness changed", slog.String(logattr.Check, name), slog.Bool(logattr.Ready, false), slog.Any(logattr.Err, err))
		} else {
			log.InfoContext(ctx, "readiness changed", slog.String(logattr.Check, name), slog.Bool(logattr.Ready, true))
		}
		return err
	}
}
