package httpapi

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type JobService interface {
	Create(ctx context.Context, url string, o ytdlp.Options) (jobs.Job, error)
	List(ctx context.Context) []jobs.Job
	Get(ctx context.Context, id string) (jobs.Job, error)
	FilePath(ctx context.Context, jobID, fileID string) (string, error)
}

type Info struct {
	Version, Commit, GoVersion string
	YtDlp, Ffmpeg, Deno        string
	VideoDir, AudioDir         string
}

type ReadyCheck struct {
	Name  string
	Check func(ctx context.Context) error
}

type ReadyChecks []ReadyCheck

type Deps struct {
	Jobs         JobService
	Info         Info
	UI           fs.FS
	AllowedHosts []string
	FileRoots    []string
	DataDir      string
	Ready        ReadyChecks
	Logger       *slog.Logger
}

type server struct {
	api.ServerInterface
	jobs    JobService
	roots   []string
	dataDir string
	hooks   errorHooks
}

func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = discardLogger()
	}
	hooks := errorHooks{log: d.Logger}
	mux := newMux(d, hooks)
	return crossOrigin(policyMiddleware(mux, d.AllowedHosts, d.Ready))
}

func newMux(d Deps, hooks errorHooks) *http.ServeMux {
	strict := api.NewStrictHandlerWithOptions(&strictServer{d: d}, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  hooks.requestError,
		ResponseErrorHandlerFunc: hooks.responseError,
	})
	s := &server{ServerInterface: strict, jobs: d.Jobs, roots: d.FileRoots, dataDir: d.DataDir, hooks: hooks}
	mux := http.NewServeMux()
	api.HandlerWithOptions(s, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: hooks.paramError})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusNotFound, errNoEndpoint)
	})
	mux.Handle("/", staticUI(d.UI))
	return mux
}

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
