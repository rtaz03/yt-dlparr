package logattr

import (
	"context"
	"log/slog"
)

const (
	Addr          = "addr"
	Attempt       = "attempt"
	Bytes         = "bytes"
	Check         = "check"
	Command       = "command"
	Commit        = "commit"
	Component     = "component"
	Config        = "config"
	Detail        = "detail"
	CorruptCopy   = "corrupt_copy"
	DenoVersion   = "deno_version"
	DurationMS    = "duration_ms"
	Err           = "err"
	ErrorCode     = "error_code"
	ExitCode      = "exit_code"
	FfmpegVersion = "ffmpeg_version"
	Files         = "files"
	GoVersion     = "go_version"
	Host          = "host"
	JobID         = "job_id"
	Kind          = "kind"
	Line          = "line"
	Lines         = "lines"
	MaxAttempts   = "max_attempts"
	Method        = "method"
	Peer          = "peer"
	Phase         = "phase"
	PID           = "pid"
	Publish       = "publish"
	Queued        = "queued"
	Ready         = "ready"
	Reason        = "reason"
	Removed       = "removed"
	RequestID     = "request_id"
	Route         = "route"
	Running       = "running"
	Setting       = "setting"
	Stack         = "stack"
	State         = "state"
	Status        = "status"
	Step          = "step"
	Streams       = "streams"
	URL           = "url"
	URLHost       = "url_host"
	UseCookies    = "use_cookies"
	User          = "user"
	Version       = "version"
	YtDlpVersion  = "ytdlp_version"
)

type requestIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type userKey struct{}

func WithUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, userKey{}, user)
}

func UserFrom(ctx context.Context) string {
	user, _ := ctx.Value(userKey{}).(string)
	return user
}

type ContextHandler struct {
	slog.Handler
}

func (h ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestIDFrom(ctx); id != "" && !hasAttr(r, RequestID) {
		r.AddAttrs(slog.String(RequestID, id))
	}
	if user := UserFrom(ctx); user != "" && !hasAttr(r, User) {
		r.AddAttrs(slog.String(User, user))
	}
	return h.Handler.Handle(ctx, r)
}

func (h ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return ContextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h ContextHandler) WithGroup(name string) slog.Handler {
	return ContextHandler{Handler: h.Handler.WithGroup(name)}
}

func hasAttr(r slog.Record, key string) bool {
	found := false
	r.Attrs(func(a slog.Attr) bool {
		found = a.Key == key
		return !found
	})
	return found
}
