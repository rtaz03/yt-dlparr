package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	maxEventStreams = 64
	framePings      = 2
)

const (
	eventJob      = "job"
	eventProgress = "progress"
	eventRemoved  = "job-removed"
)

var (
	errEmptyEvent   = errors.New("httpapi: event without its payload")
	errUnknownEvent = errors.New("httpapi: unknown event kind")
)

var pingFrame = []byte(": ping\n\n")

func realTicker(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
}

func (s *server) StreamEvents(w http.ResponseWriter, r *http.Request) {
	v, err := viewerFrom(r.Context())
	if err != nil {
		s.hooks.responseError(w, r, err)
		return
	}
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		writeUnavailable(w, r, s.retryAfter, errTooManyStreams)
		return
	}
	ctx := r.Context()
	opened := s.now()
	s.log.DebugContext(ctx, "event stream opened", slog.Int(logattr.Streams, len(s.streams)))
	defer func() {
		s.log.DebugContext(ctx, "event stream closed", slog.Int(logattr.Streams, len(s.streams)-1), slog.Int64(logattr.DurationMS, s.now().Sub(opened).Milliseconds()))
	}()
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Time{}); err != nil {
		s.log.WarnContext(ctx, "event stream read deadline not cleared", slog.Any(logattr.Err, err))
	}
	events, unsubscribe := s.jobs.Subscribe(v)
	defer unsubscribe()
	ticks, stop := s.ticker(s.ping)
	defer stop()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if !s.send(ctx, w, rc, nil) {
		return
	}
	for {
		var frame []byte
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			frame = pingFrame
		case ev, ok := <-events:
			if !ok {
				return
			}
			f, err := eventFrame(ev)
			if err != nil {
				s.log.ErrorContext(ctx, "event not sent", slog.Any(logattr.Err, err))
				continue
			}
			frame = f
		}
		if !s.send(ctx, w, rc, frame) {
			return
		}
	}
}

func (s *server) send(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, frame []byte) bool {
	if err := rc.SetWriteDeadline(s.now().Add(framePings * s.ping)); err != nil {
		s.log.WarnContext(ctx, "event stream ended", slog.Any(logattr.Err, err))
		return false
	}
	if len(frame) > 0 {
		if _, err := w.Write(frame); err != nil {
			return false
		}
	}
	return rc.Flush() == nil
}

func eventFrame(ev jobs.Event) ([]byte, error) {
	name, data, err := eventData(ev)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("event: ")
	buf.WriteString(name)
	buf.WriteString("\ndata: ")
	buf.Write(b)
	buf.WriteString("\n\n")
	return buf.Bytes(), nil
}

func eventData(ev jobs.Event) (string, any, error) {
	switch ev.Kind {
	case jobs.EventJob:
		if ev.Job == nil {
			return "", nil, errEmptyEvent
		}
		j, err := toJob(*ev.Job)
		return eventJob, j, err
	case jobs.EventProgress:
		if ev.Progress == nil {
			return "", nil, errEmptyEvent
		}
		p, err := toProgress(*ev.Progress)
		return eventProgress, p, err
	case jobs.EventRemoved:
		id, err := uuid.Parse(ev.RemovedID)
		return eventRemoved, api.JobRemoved{Id: id}, err
	default:
		return "", nil, errUnknownEvent
	}
}
