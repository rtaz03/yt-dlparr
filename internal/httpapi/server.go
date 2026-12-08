package httpapi

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type JobService interface {
	Create(ctx context.Context, v jobs.Viewer, url string, o ytdlp.Options, cookies string) (jobs.Job, error)
	List(ctx context.Context, v jobs.Viewer) []jobs.Job
	Get(ctx context.Context, v jobs.Viewer, id string) (jobs.Job, error)
	FilePath(ctx context.Context, v jobs.Viewer, jobID, fileID string) (string, error)
	Cancel(ctx context.Context, v jobs.Viewer, id string) (jobs.Job, error)
	Delete(ctx context.Context, v jobs.Viewer, id string) error
	Subscribe(v jobs.Viewer) (<-chan jobs.Event, func())
}

type Info struct {
	Version, Commit, GoVersion string
	YtDlp, Ffmpeg, Deno        string
	VideoDir, AudioDir         string
	MaxQueued                  int
	MaxFilesize                string
	EventsRetry                time.Duration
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
	StagingDir   string
	FileRoots    []string
	DataDir      string
	Ready        ReadyChecks
	Logger       *slog.Logger
	NewTicker    func(d time.Duration) (<-chan time.Time, func())
	Now          func() time.Time
	Ping         time.Duration
	RetryAfter   time.Duration
	NewNonce     func() string
	NewID        func() string

	FileWriteWindow time.Duration

	UserHeader     string
	TrustedProxies *TrustedProxies
}

var (
	errNoClock  = errors.New("httpapi: Deps.Now is required")
	errNoPing   = errors.New("httpapi: Deps.Ping must be positive")
	errNoViewer = errors.New("httpapi: the request has no viewer")
)

type server struct {
	api.ServerInterface
	jobs       JobService
	staging    string
	roots      []string
	dataDir    string
	hooks      errorHooks
	ticker     func(d time.Duration) (<-chan time.Time, func())
	now        func() time.Time
	ping       time.Duration
	retryAfter time.Duration
	streams    chan struct{}
	downloads  chan struct{}
	fileWindow time.Duration
	log        *slog.Logger
}

func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = discardLogger()
	}
	if d.NewTicker == nil {
		d.NewTicker = realTicker
	}
	if d.Now == nil {
		panic(errNoClock)
	}
	if d.Ping <= 0 {
		panic(errNoPing)
	}
	hooks := errorHooks{log: d.Logger}
	mux := newMux(d, hooks)
	id := identity{header: d.UserHeader, proxies: d.TrustedProxies}
	inner := secure(crossOrigin(policyMiddleware(mux, d.AllowedHosts, id, d.Ready, d.RetryAfter, d.Logger), d.Logger))
	return observe(inner, mux, d.NewID, d.Now, d.Logger)
}

func newMux(d Deps, hooks errorHooks) *http.ServeMux {
	strict := api.NewStrictHandlerWithOptions(&strictServer{d: d}, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  hooks.requestError,
		ResponseErrorHandlerFunc: hooks.responseError,
	})
	s := &server{
		ServerInterface: strict, jobs: d.Jobs, staging: d.StagingDir, roots: d.FileRoots, dataDir: d.DataDir, hooks: hooks,
		ticker: d.NewTicker, now: d.Now, ping: d.Ping, retryAfter: d.RetryAfter, streams: make(chan struct{}, maxEventStreams), log: d.Logger,
		downloads: make(chan struct{}, maxFileDownloads), fileWindow: d.FileWriteWindow,
	}
	mux := http.NewServeMux()
	api.HandlerWithOptions(s, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: hooks.paramError})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, r, http.StatusNotFound, errNoEndpoint)
	})
	mux.Handle("/", staticUI(d.UI, d.NewNonce))
	return mux
}

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
