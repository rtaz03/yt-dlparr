package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const maxCookiesBytes = 200 << 10

const (
	errUnknownField    ytdlp.UserError = "Unknown field."
	errMustBeString    ytdlp.UserError = "Must be a string."
	errMustBeBool      ytdlp.UserError = "Must be true or false."
	errMustBeWhole     ytdlp.UserError = "Must be a whole number."
	errMustBeList      ytdlp.UserError = "Must be a list."
	errMustBeObject    ytdlp.UserError = "Must be an object."
	errCookiesTooLarge ytdlp.UserError = "Cookies must be at most 200 KiB."
	errNotSupportedYet ytdlp.UserError = "Not supported yet."
)

var errNotServedByStrict = errors.New("httpapi: GetJobFile is served by server.GetJobFile")

type strictServer struct {
	d Deps
}

var _ api.StrictServerInterface = (*strictServer)(nil)

func (s *strictServer) GetInfo(context.Context, api.GetInfoRequestObject) (api.GetInfoResponseObject, error) {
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
		SaveFolders: api.SaveFolders{Video: orNull(i.VideoDir), Audio: orNull(i.AudioDir)},
	}, nil
}

func (s *strictServer) ListJobs(ctx context.Context, _ api.ListJobsRequestObject) (api.ListJobsResponseObject, error) {
	out, err := toJobs(s.d.Jobs.List(ctx))
	if err != nil {
		return nil, err
	}
	return api.ListJobs200JSONResponse(out), nil
}

func (s *strictServer) CreateJob(ctx context.Context, req api.CreateJobRequestObject) (api.CreateJobResponseObject, error) {
	o := toOptions(req.Body.Options)
	if req.Body.Cookies != nil {
		return invalid(s.cookieFields(req.Body.Url, *req.Body.Cookies, o)), nil
	}
	j, err := s.d.Jobs.Create(ctx, req.Body.Url, o)
	if verr, ok := errors.AsType[*jobs.ValidationError](err); ok {
		return invalid(verr.Fields), nil
	}
	if errors.Is(err, jobs.ErrShuttingDown) {
		return api.CreateJob503ApplicationProblemPlusJSONResponse{
			Body:    problem(http.StatusServiceUnavailable, errNotReady),
			Headers: api.NotReadyProblemResponseHeaders{RetryAfter: new(retryAfterSeconds)},
		}, nil
	}
	if err != nil {
		return nil, err
	}
	out, err := toJob(j)
	if err != nil {
		return nil, err
	}
	return api.CreateJob201JSONResponse(out), nil
}

func (s *strictServer) cookieFields(url, cookies string, o ytdlp.Options) ytdlp.FieldErrors {
	env := ytdlp.Env{VideoDir: s.d.Info.VideoDir != "", AudioDir: s.d.Info.AudioDir != "", CookiesAvailable: true}
	fields := o.Validate(env)
	if fields == nil {
		fields = ytdlp.FieldErrors{}
	}
	if _, err := ytdlp.ValidateURL(url); err != nil {
		fields["url"] = err.Error()
	}
	if len(cookies) > maxCookiesBytes {
		fields["cookies"] = string(errCookiesTooLarge)
	}
	if len(fields) == 0 {
		fields["useCookies"] = string(errNotSupportedYet)
	}
	return fields
}

func invalid(fields ytdlp.FieldErrors) api.CreateJob400ApplicationProblemPlusJSONResponse {
	return api.CreateJob400ApplicationProblemPlusJSONResponse{
		ValidationProblemApplicationProblemPlusJSONResponse: api.ValidationProblemApplicationProblemPlusJSONResponse(
			validationProblem(fields),
		),
	}
}

func (s *strictServer) GetJob(ctx context.Context, req api.GetJobRequestObject) (api.GetJobResponseObject, error) {
	j, err := s.d.Jobs.Get(ctx, req.JobId.String())
	if errors.Is(err, jobs.ErrNotFound) {
		return api.GetJob404ApplicationProblemPlusJSONResponse(problem(http.StatusNotFound, errNoJob)), nil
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
		writeJSONProblem(w, http.StatusBadRequest, validationProblem(fields))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	s.ServerInterface.CreateJob(w, r)
}

func checkBody(raw []byte, t reflect.Type) (map[string]string, bool) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil || members == nil {
		return nil, false
	}
	fields := map[string]string{}
	checkMembers(members, t, fields)
	return fields, true
}

func checkMembers(members map[string]json.RawMessage, t reflect.Type, fields map[string]string) {
	byName := map[string]reflect.Type{}
	for f := range t.Fields() {
		byName[jsonName(f)] = f.Type
	}
	for name, raw := range members {
		ft, ok := byName[name]
		if !ok {
			fields[name] = string(errUnknownField)
			continue
		}
		elem := ft
		for elem.Kind() == reflect.Pointer {
			elem = elem.Elem()
		}
		if elem.Kind() == reflect.Struct {
			var nested map[string]json.RawMessage
			if err := json.Unmarshal(raw, &nested); err != nil || nested == nil {
				fields[name] = string(errMustBeObject)
				continue
			}
			checkMembers(nested, elem, fields)
			continue
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, reflect.New(ft).Interface()) != nil {
			fields[name] = string(typeMessage(elem))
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
