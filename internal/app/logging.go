package app

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	componentApp   = "app"
	componentHTTP  = "http"
	componentJobs  = "jobs"
	componentYtdlp = "ytdlp"
	logFormatJSON  = "json"
)

type LogFormat struct {
	json atomic.Bool
}

func (f *LogFormat) SetJSON(on bool) { f.json.Store(on) }

type formatHandler struct {
	format     *LogFormat
	text, json slog.Handler
}

func NewLogHandler(w io.Writer, level slog.Leveler, format *LogFormat) slog.Handler {
	opts := &slog.HandlerOptions{Level: level}
	return formatHandler{format: format, text: slog.NewTextHandler(w, opts), json: slog.NewJSONHandler(w, opts)}
}

func (h formatHandler) current() slog.Handler {
	if h.format.json.Load() {
		return h.json
	}
	return h.text
}

func (h formatHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.current().Enabled(ctx, l)
}

func (h formatHandler) Handle(ctx context.Context, r slog.Record) error {
	return h.current().Handle(ctx, r)
}

func (h formatHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return formatHandler{format: h.format, text: h.text.WithAttrs(attrs), json: h.json.WithAttrs(attrs)}
}

func (h formatHandler) WithGroup(name string) slog.Handler {
	return formatHandler{format: h.format, text: h.text.WithGroup(name), json: h.json.WithGroup(name)}
}

func withComponent(log *slog.Logger, name string) *slog.Logger {
	return log.With(slog.String(logattr.Component, name))
}

func watchReady(name string, check func(context.Context) error, log *slog.Logger) func(context.Context) error {
	turn := make(chan struct{}, 1)
	last := ""
	return func(ctx context.Context) error {
		select {
		case turn <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		defer func() { <-turn }()
		err := check(ctx)
		reason := ""
		if err != nil {
			reason = err.Error()
		}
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
