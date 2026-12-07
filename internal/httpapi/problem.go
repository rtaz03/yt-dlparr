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

const (
	errInvalidFields    ytdlp.UserError = "Some fields are invalid."
	errNotObject        ytdlp.UserError = "Send the request as a JSON object."
	errTooLarge         ytdlp.UserError = "The request is too large."
	errContentType      ytdlp.UserError = "Send the request as application/json."
	errCrossOrigin      ytdlp.UserError = "Requests from other sites aren't allowed."
	errHostNotAllowed   ytdlp.UserError = "This host name isn't allowed. Check YTDLPARR_ALLOWED_HOSTS."
	errNotReady         ytdlp.UserError = "The server isn't ready. Try again in a few seconds."
	errTooManyStreams   ytdlp.UserError = "Too many event streams are open. Close another tab and try again."
	errTooManyDownloads ytdlp.UserError = "Too many downloads are in progress. Try again when one has finished."
	errNoEndpoint       ytdlp.UserError = "There is no such API endpoint."
	errNoJob            ytdlp.UserError = "There is no such job. It may have expired."
	errNoFile           ytdlp.UserError = "There is no such file. Its job may have expired."
	errFileMissing      ytdlp.UserError = "The saved file was moved or deleted."
	errInternal         ytdlp.UserError = "Something went wrong on the server. Check its log."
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
		http.Error(w, string(errInternal), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func problem(ctx context.Context, status int, detail ytdlp.UserError) api.Problem {
	return api.Problem{Type: typeBlank, Title: http.StatusText(status), Status: status, Detail: string(detail), RequestId: requestUUID(ctx)}
}

func validationProblem(ctx context.Context, fields map[string]string) api.ValidationProblem {
	p := api.ValidationProblem{
		Type: typeBlank, Title: http.StatusText(http.StatusBadRequest), Status: http.StatusBadRequest,
		Detail: string(errInvalidFields), RequestId: requestUUID(ctx),
	}
	if len(fields) > 0 {
		p.Fields = &fields
	} else {
		p.Detail = string(errNotObject)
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
