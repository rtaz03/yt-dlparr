package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const requestIDHeader = "X-Request-ID"

type recorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

type userHolder struct {
	user string
}

type userHolderKey struct{}

func userHolderFrom(ctx context.Context) *userHolder {
	h, _ := ctx.Value(userHolderKey{}).(*userHolder)
	return h
}

func observe(next http.Handler, mux *http.ServeMux, newID func() string, now func() time.Time, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := now()
		_, route := mux.Handler(r)
		if newID != nil {
			id := newID()
			w.Header().Set(requestIDHeader, id)
			r = r.WithContext(logattr.WithRequestID(r.Context(), id))
		}
		holder := &userHolder{}
		r = r.WithContext(context.WithValue(r.Context(), userHolderKey{}, holder))
		rec := &recorder{ResponseWriter: w}
		defer finishRequest(log, r, route, rec, func() time.Duration { return now().Sub(start) })
		next.ServeHTTP(rec, r)
	})
}

func finishRequest(log *slog.Logger, r *http.Request, route string, rec *recorder, took func() time.Duration) {
	p := recover()
	abort := isAbort(p)
	if p != nil && !abort {
		log.ErrorContext(r.Context(), "handler panicked", slog.Any(logattr.Err, p), slog.String(logattr.Stack, string(debug.Stack())))
		if rec.status == 0 {
			writeProblem(rec, r, http.StatusInternalServerError, errInternal)
		}
	}
	logAccess(log, r, route, rec, took())
	if abort {
		panic(p)
	}
}

func isAbort(p any) bool {
	err, ok := p.(error)
	return ok && errors.Is(err, http.ErrAbortHandler)
}

func logAccess(log *slog.Logger, r *http.Request, route string, rec *recorder, took time.Duration) {
	status := rec.status
	if status == 0 {
		status = http.StatusOK
	}
	level := slog.LevelDebug
	if status >= http.StatusBadRequest || !readOnly(r.Method) {
		level = slog.LevelInfo
	}
	attrs := []slog.Attr{
		slog.String(logattr.Method, r.Method),
		slog.String(logattr.Route, route),
		slog.Int(logattr.Status, status),
		slog.Int64(logattr.Bytes, rec.bytes),
		slog.Int64(logattr.DurationMS, took.Milliseconds()),
	}
	if holder := userHolderFrom(r.Context()); holder != nil {
		if holder.user != "" {
			attrs = append(attrs, slog.String(logattr.User, holder.user))
		}
	}
	log.LogAttrs(r.Context(), level, "request", attrs...)
}

func readOnly(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}
