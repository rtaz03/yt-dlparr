package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

var (
	errUnknownField   = ytdlp.UserError{Code: ytdlp.CodeUnknownField}
	errMustBeString   = ytdlp.UserError{Code: ytdlp.CodeMustBeString}
	errMustBeBool     = ytdlp.UserError{Code: ytdlp.CodeMustBeBool}
	errMustBeWhole    = ytdlp.UserError{Code: ytdlp.CodeMustBeWhole}
	errMustBeList     = ytdlp.UserError{Code: ytdlp.CodeMustBeList}
	errMustBeObject   = ytdlp.UserError{Code: ytdlp.CodeMustBeObject}
	errQueueFull      = ytdlp.UserError{Code: ytdlp.CodeQueueFull}
	errTooManyJobs    = ytdlp.UserError{Code: ytdlp.CodeTooManyJobs}
	errLowDisk        = ytdlp.UserError{Code: ytdlp.CodeLowDisk}
	errNotCancellable = ytdlp.UserError{Code: ytdlp.CodeNotCancellable}
	errNotDeletable   = ytdlp.UserError{Code: ytdlp.CodeNotDeletable}
)

var errNotServedByStrict = errors.New("httpapi: served by a plain (w, r) method on server")

type strictServer struct {
	d Deps
}

var _ api.StrictServerInterface = (*strictServer)(nil)

func (s *strictServer) GetInfo(ctx context.Context, _ api.GetInfoRequestObject) (api.GetInfoResponseObject, error) {
	v, err := viewerFrom(ctx)
	if err != nil {
		return nil, err
	}
	i := s.d.Info
	return api.GetInfo200JSONResponse{
		Version:   orUnknown(i.Version),
		Commit:    orUnknown(i.Commit),
		GoVersion: orUnknown(i.GoVersion),
		Tools: api.Tools{
			YtDlp:  orUnknown(i.YtDlp),
			Ffmpeg: orUnknown(i.Ffmpeg),
			Deno:   orUnknown(i.Deno),
		},
		SaveFolders:   api.SaveFolders{Video: orNull(i.VideoDir), Audio: orNull(i.AudioDir)},
		Limits:        api.Limits{MaxFilesize: orNull(i.MaxFilesize), MaxQueued: i.MaxQueued},
		EventsRetryMs: int(i.EventsRetry.Milliseconds()),
		User:          orNull(v.User),
	}, nil
}

func (s *strictServer) ListJobs(ctx context.Context, _ api.ListJobsRequestObject) (api.ListJobsResponseObject, error) {
	v, err := viewerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := toJobs(s.d.Jobs.List(ctx, v))
	if err != nil {
		return nil, err
	}
	return api.ListJobs200JSONResponse(out), nil
}

func (s *strictServer) CreateJob(ctx context.Context, req api.CreateJobRequestObject) (api.CreateJobResponseObject, error) {
	v, err := viewerFrom(ctx)
	if err != nil {
		return nil, err
	}
	o := toOptions(req.Body.Options)
	cookieText := deref(req.Body.Cookies)
	if err := validateCookies(cookieText); err != nil {
		return invalid(ctx, s.cookieFields(req.Body.Url, o, err)), nil
	}
	j, err := s.d.Jobs.Create(ctx, v, req.Body.Url, o, cookieText)
	switch {
	case err == nil:
	case errors.Is(err, jobs.ErrShuttingDown):
		return api.CreateJob503ApplicationProblemPlusJSONResponse{
			Body:    problem(ctx, http.StatusServiceUnavailable, errNotReady),
			Headers: api.NotReadyProblemResponseHeaders{RetryAfter: new(seconds(s.d.RetryAfter))},
		}, nil
	case errors.Is(err, jobs.ErrQueueFull):
		return api.CreateJob429ApplicationProblemPlusJSONResponse(problem(ctx, http.StatusTooManyRequests, errQueueFull)), nil
	case errors.Is(err, jobs.ErrTooManyJobs):
		return api.CreateJob429ApplicationProblemPlusJSONResponse(problem(ctx, http.StatusTooManyRequests, errTooManyJobs)), nil
	case errors.Is(err, jobs.ErrLowDisk):
		return api.CreateJob507ApplicationProblemPlusJSONResponse(problem(ctx, http.StatusInsufficientStorage, errLowDisk)), nil
	default:
		if verr, ok := errors.AsType[*jobs.ValidationError](err); ok {
			return invalid(ctx, verr.Fields), nil
		}
		return nil, err
	}
	out, err := toJob(j)
	if err != nil {
		return nil, err
	}
	return api.CreateJob201JSONResponse(out), nil
}

func (s *strictServer) cookieFields(url string, o ytdlp.Options, cookieErr error) ytdlp.FieldErrors {
	env := ytdlp.Env{VideoDir: s.d.Info.VideoDir != "", AudioDir: s.d.Info.AudioDir != "", CookiesAvailable: true}
	fields := o.Validate(env)
	if fields == nil {
		fields = ytdlp.FieldErrors{}
	}
	if _, err := ytdlp.ValidateURL(url); err != nil {
		if ue, ok := errors.AsType[ytdlp.UserError](err); ok {
			fields["url"] = ue
		}
	}
	fields["cookies"] = jobs.CookieMessage(cookieErr)
	return fields
}

func invalid(ctx context.Context, fields ytdlp.FieldErrors) api.CreateJob400ApplicationProblemPlusJSONResponse {
	return api.CreateJob400ApplicationProblemPlusJSONResponse{
		ValidationProblemApplicationProblemPlusJSONResponse: api.ValidationProblemApplicationProblemPlusJSONResponse(
			validationProblem(ctx, fields),
		),
	}
}

func (s *strictServer) GetJob(ctx context.Context, req api.GetJobRequestObject) (api.GetJobResponseObject, error) {
	v, err := viewerFrom(ctx)
	if err != nil {
		return nil, err
	}
	j, err := s.d.Jobs.Get(ctx, v, req.JobId.String())
	if errors.Is(err, jobs.ErrNotFound) {
		return api.GetJob404ApplicationProblemPlusJSONResponse(problem(ctx, http.StatusNotFound, errNoJob)), nil
	}
	if err != nil {
		return nil, err
	}
	out, err := toJob(j)
	if err != nil {
		return nil, err
	}
	return api.GetJob200JSONResponse(out), nil
}

func (s *strictServer) GetJobFile(context.Context, api.GetJobFileRequestObject) (api.GetJobFileResponseObject, error) {
	return nil, errNotServedByStrict
}

func (s *strictServer) CancelJob(ctx context.Context, req api.CancelJobRequestObject) (api.CancelJobResponseObject, error) {
	v, err := viewerFrom(ctx)
	if err != nil {
		return nil, err
	}
	j, err := s.d.Jobs.Cancel(ctx, v, req.JobId.String())
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		return api.CancelJob404ApplicationProblemPlusJSONResponse(problem(ctx, http.StatusNotFound, errNoJob)), nil
	case errors.Is(err, jobs.ErrConflict):
		return api.CancelJob409ApplicationProblemPlusJSONResponse(problem(ctx, http.StatusConflict, errNotCancellable)), nil
	case err != nil:
		return nil, err
	}
	out, err := toJob(j)
	if err != nil {
		return nil, err
	}
	return api.CancelJob200JSONResponse(out), nil
}

func (s *strictServer) DeleteJob(ctx context.Context, req api.DeleteJobRequestObject) (api.DeleteJobResponseObject, error) {
	v, err := viewerFrom(ctx)
	if err != nil {
		return nil, err
	}
	err = s.d.Jobs.Delete(ctx, v, req.JobId.String())
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		return api.DeleteJob204Response{}, nil
	case errors.Is(err, jobs.ErrConflict):
		return api.DeleteJob409ApplicationProblemPlusJSONResponse(problem(ctx, http.StatusConflict, errNotDeletable)), nil
	case err != nil:
		return nil, err
	}
	return api.DeleteJob204Response{}, nil
}

func (s *strictServer) StreamEvents(context.Context, api.StreamEventsRequestObject) (api.StreamEventsResponseObject, error) {
	return nil, errNotServedByStrict
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *server) CreateJob(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.hooks.requestError(w, r, err)
		return
	}
	if fields, ok := checkBody(body, reflect.TypeFor[api.CreateJobRequest]()); !ok || len(fields) > 0 {
		writeJSONProblem(w, http.StatusBadRequest, validationProblem(r.Context(), fields))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	s.ServerInterface.CreateJob(w, r)
}

func checkBody(raw []byte, t reflect.Type) (ytdlp.FieldErrors, bool) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil || members == nil {
		return nil, false
	}
	fields := ytdlp.FieldErrors{}
	checkMembers(members, t, fields)
	return fields, true
}

func checkMembers(members map[string]json.RawMessage, t reflect.Type, fields ytdlp.FieldErrors) {
	byName := map[string]reflect.Type{}
	for f := range t.Fields() {
		byName[jsonName(f)] = f.Type
	}
	for name, raw := range members {
		ft, ok := byName[name]
		if !ok {
			fields[name] = errUnknownField
			continue
		}
		elem := ft
		for elem.Kind() == reflect.Pointer {
			elem = elem.Elem()
		}
		if elem.Kind() == reflect.Struct {
			var nested map[string]json.RawMessage
			if err := json.Unmarshal(raw, &nested); err != nil || nested == nil {
				fields[name] = errMustBeObject
				continue
			}
			checkMembers(nested, elem, fields)
			continue
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, reflect.New(ft).Interface()) != nil {
			fields[name] = typeMessage(elem)
		}
	}
}

var typeMessages = map[reflect.Kind]ytdlp.UserError{
	reflect.Bool:   errMustBeBool,
	reflect.Int:    errMustBeWhole,
	reflect.Int64:  errMustBeWhole,
	reflect.Slice:  errMustBeList,
	reflect.Map:    errMustBeObject,
	reflect.Struct: errMustBeObject,
}

func typeMessage(t reflect.Type) ytdlp.UserError {
	if m, ok := typeMessages[t.Kind()]; ok {
		return m
	}
	return errMustBeString
}

func validateCookies(text string) error {
	if text == "" {
		return nil
	}
	return cookies.Validate(text)
}
