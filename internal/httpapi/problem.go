package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const (
	typeBlank   = "about:blank"
	typeMissing = "/problems/missing"
)

var (
	errInvalidFields    = ytdlp.UserError{Code: ytdlp.CodeInvalidFields}
	errNotObject        = ytdlp.UserError{Code: ytdlp.CodeRequestNotObject}
	errTooLarge         = ytdlp.UserError{Code: ytdlp.CodeRequestTooLarge}
	errContentType      = ytdlp.UserError{Code: ytdlp.CodeRequestNotJSON}
	errCrossOrigin      = ytdlp.UserError{Code: ytdlp.CodeCrossOrigin}
	errHostNotAllowed   = ytdlp.UserError{Code: ytdlp.CodeHostNotAllowed}
	errSignInRequired   = ytdlp.UserError{Code: ytdlp.CodeSignInRequired}
	errNotReady         = ytdlp.UserError{Code: ytdlp.CodeNotReady}
	errTooManyStreams   = ytdlp.UserError{Code: ytdlp.CodeTooManyStreams}
	errTooManyDownloads = ytdlp.UserError{Code: ytdlp.CodeTooManyDownloads}
	errNoEndpoint       = ytdlp.UserError{Code: ytdlp.CodeNoEndpoint}
	errNoJob            = ytdlp.UserError{Code: ytdlp.CodeNoJob}
	errNoFile           = ytdlp.UserError{Code: ytdlp.CodeNoFile}
	errFileMissing      = ytdlp.UserError{Code: ytdlp.CodeSavedFileMissing}
	errInternal         = ytdlp.UserError{Code: ytdlp.CodeInternalError}
)

func writeProblem(w http.ResponseWriter, r *http.Request, status int, detail ytdlp.UserError) {
	writeJSONProblem(w, status, problem(r.Context(), status, detail))
}

func writeUnavailable(w http.ResponseWriter, r *http.Request, retryAfter time.Duration, detail ytdlp.UserError) {
	w.Header().Set("Retry-After", strconv.Itoa(seconds(retryAfter)))
	writeProblem(w, r, http.StatusServiceUnavailable, detail)
}

func requestUUID(ctx context.Context) *uuid.UUID {
	id, err := uuid.Parse(logattr.RequestIDFrom(ctx))
	if err != nil {
		return nil
	}
	return &id
}

func seconds(d time.Duration) int {
	return int(math.Ceil(d.Seconds()))
}

func writeJSONProblem(w http.ResponseWriter, status int, body any) {
	b, err := json.Marshal(body)
	if err != nil {
		http.Error(w, errInternal.Detail(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func problem(ctx context.Context, status int, msg ytdlp.UserError) api.Problem {
	m := userMessage(msg)
	return api.Problem{
		Type: typeBlank, Title: http.StatusText(status), Status: status,
		Code: m.Code, Params: m.Params, Detail: m.Detail, RequestId: requestUUID(ctx),
	}
}

func userMessage(msg ytdlp.UserError) api.UserMessage {
	params := make(map[string]api.MessageParam, len(msg.Params))
	for name, p := range msg.Params {
		var v api.MessageParam
		if n, ok := p.Number(); ok {
			_ = v.FromMessageParam1(n)
		} else {
			_ = v.FromMessageParam0(p.String())
		}
		params[name] = v
	}
	return api.UserMessage{Code: api.MessageCode(msg.Code), Params: params, Detail: msg.Detail()}
}

func validationProblem(ctx context.Context, fields ytdlp.FieldErrors) api.ValidationProblem {
	msg := errInvalidFields
	if len(fields) == 0 {
		msg = errNotObject
	}
	m := userMessage(msg)
	p := api.ValidationProblem{
		Type: typeBlank, Title: http.StatusText(http.StatusBadRequest), Status: http.StatusBadRequest,
		Code: m.Code, Params: m.Params, Detail: m.Detail, RequestId: requestUUID(ctx),
	}
	if len(fields) > 0 {
		details := fields.Details()
		messages := make(map[string]api.UserMessage, len(fields))
		for name, f := range fields {
			messages[name] = userMessage(f)
		}
		p.Fields, p.FieldMessages = &details, &messages
	}
	return p
}

type errorHooks struct {
	log *slog.Logger
}

func (h errorHooks) requestError(w http.ResponseWriter, r *http.Request, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeProblem(w, r, http.StatusRequestEntityTooLarge, errTooLarge)
		return
	}
	writeJSONProblem(w, http.StatusBadRequest, validationProblem(r.Context(), nil))
}

func (h errorHooks) responseError(w http.ResponseWriter, r *http.Request, err error) {
	h.log.ErrorContext(r.Context(), "request failed", slog.String(logattr.Route, r.Pattern), slog.Any(logattr.Err, err))
	writeProblem(w, r, http.StatusInternalServerError, errInternal)
}

func (h errorHooks) paramError(w http.ResponseWriter, r *http.Request, _ error) {
	writeProblem(w, r, http.StatusNotFound, errNoJob)
}
