package httpapi

import (
	"context"
	"strings"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

var errNoSuchCheck = ytdlp.UserError{Code: ytdlp.CodeNoSuchCheck}

type checkResult struct {
	name string
	err  error
}

func (r checkResult) failed() bool { return r.err != nil }

func (r checkResult) line() string {
	if r.failed() {
		return "[-]" + r.name + " failed: " + r.err.Error() + "\n"
	}
	return "[+]" + r.name + " ok\n"
}

func (c ReadyChecks) run(ctx context.Context) ([]checkResult, bool) {
	results := make([]checkResult, len(c))
	ok := true
	for i, rc := range c {
		results[i] = checkResult{name: rc.Name, err: rc.Check(ctx)}
		ok = ok && results[i].err == nil
	}
	return results, ok
}

func (s *strictServer) Livez(context.Context, api.LivezRequestObject) (api.LivezResponseObject, error) {
	return api.Livez200TextResponse("ok"), nil
}

func (s *strictServer) Readyz(ctx context.Context, req api.ReadyzRequestObject) (api.ReadyzResponseObject, error) {
	results, ok := s.d.Ready.run(ctx)
	var b strings.Builder
	for _, r := range results {
		b.WriteString(r.line())
	}
	if !ok {
		b.WriteString("readyz check failed\n")
		return api.Readyz503TextResponse{ProbeNotReadyTextResponse: s.notReady(b.String())}, nil
	}
	if req.Params.Verbose == nil {
		return api.Readyz200TextResponse("ok"), nil
	}
	b.WriteString("readyz check passed\n")
	return api.Readyz200TextResponse(b.String()), nil
}

func (s *strictServer) ReadyzCheck(ctx context.Context, req api.ReadyzCheckRequestObject) (api.ReadyzCheckResponseObject, error) {
	for _, rc := range s.d.Ready {
		if rc.Name != req.Check {
			continue
		}
		r := checkResult{name: rc.Name, err: rc.Check(ctx)}
		switch {
		case r.failed():
			return api.ReadyzCheck503TextResponse{ProbeNotReadyTextResponse: s.notReady(r.line())}, nil
		case req.Params.Verbose != nil:
			return api.ReadyzCheck200TextResponse(r.line()), nil
		default:
			return api.ReadyzCheck200TextResponse("ok"), nil
		}
	}
	return api.ReadyzCheck404TextResponse(errNoSuchCheck.Detail()), nil
}

func (s *strictServer) notReady(body string) api.ProbeNotReadyTextResponse {
	return api.ProbeNotReadyTextResponse{Body: body, Headers: api.ProbeNotReadyResponseHeaders{RetryAfter: new(seconds(s.d.RetryAfter))}}
}
