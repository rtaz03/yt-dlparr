package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/config"
	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/httpapi"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
	"github.com/rtaz03/yt-dlparr/web"
)

const (
	logKeyErr     = "err"
	logKeySetting = "setting"
	logKeyAddr    = "addr"
	logKeyVersion = "version"
	logKeyLines   = "lines"
	logKeyCopy    = "copy"
)

var errSweep = errors.New("startup sweep failed")

const maxHeaderBytes = 64 << 10

var childEnvKeys = []string{"PATH", "HOME", "XDG_CACHE_HOME", "DENO_DIR", "LANG", "TMPDIR"}

type Env struct {
	Args        []string
	Getenv      func(string) string
	Stdout      io.Writer
	Log         *slog.Logger
	LogLevel    *slog.LevelVar
	LookPath    func(string) (string, error)
	ToolVersion func(ctx context.Context, bin string, args ...string) (string, error)
	Listen      func(ctx context.Context, address string) (net.Listener, error)
	DeviceID    func(path string) (uint64, error)
	HTTP        httpDoer
	Version     string
	Commit      string
}

type multiError interface {
	error
	Unwrap() []error
}

func Run(ctx context.Context, e Env) int {
	if e.Listen == nil {
		e.Listen = listenTCP
	}
	if e.DeviceID == nil {
		e.DeviceID = files.DeviceID
	}
	if isHealthcheck(e.Args) {
		return runHealthcheck(ctx, e)
	}
	if len(e.Args) == 1 && (e.Args[0] == "--version" || e.Args[0] == "-version") {
		_, _ = fmt.Fprintf(e.Stdout, "yt-dlparr %s\n", e.Version)
		return 0
	}
	cfg, err := config.Load(e.Args, e.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(e.Stdout, "Usage: yt-dlparr [flags]")
		config.Usage(e.Stdout)
		return 0
	}
	if err != nil {
		for _, err := range each(err) {
			e.Log.ErrorContext(ctx, "invalid setting", slog.Any(logKeyErr, err))
		}
		return 2
	}
	if e.LogLevel != nil {
		e.LogLevel.Set(cfg.LogLevel)
	}
	tools, err := config.Check(ctx, cfg, e.LookPath, e.ToolVersion)
	if err != nil {
		for _, err := range each(err) {
			e.Log.ErrorContext(ctx, "startup check failed", slog.Any(logKeyErr, err))
		}
		return 1
	}
	warnSplitMounts(ctx, e.Log, cfg, e.DeviceID)
	store, err := openStore(ctx, e.Log, cfg)
	if err != nil {
		e.Log.ErrorContext(ctx, "job store failed", slog.Any(logKeyErr, err))
		return 1
	}
	code := serve(ctx, e, cfg, tools, store)
	if err := store.Close(); err != nil {
		e.Log.ErrorContext(ctx, "job store did not close cleanly", slog.Any(logKeyErr, err))
		code = 1
	}
	return code
}

func openStore(ctx context.Context, log *slog.Logger, cfg config.Config) (*jobstore.JSONL, error) {
	store, err := jobstore.Open(filepath.Join(cfg.DataDir, "jobs.jsonl"))
	if err != nil {
		return nil, err
	}
	if report := store.LoadReport(); len(report.SkippedLines) > 0 {
		log.WarnContext(ctx, "job store lines skipped", slog.Any(logKeyLines, report.SkippedLines), slog.String(logKeyCopy, report.CorruptCopy))
	}
	recs, err := store.List(ctx)
	if err != nil {
		return nil, errors.Join(err, store.Close())
	}
	owned := make(map[string]bool, len(recs))
	for _, r := range recs {
		owned[r.ID] = true
	}
	var errs []error
	if err := jarFor(cfg).Sweep(); err != nil {
		errs = append(errs, err)
	}
	if err := files.Sweep(cfg.StagingDir, owned, cfg.VideoDir, cfg.AudioDir); err != nil {
		errs = append(errs, each(err)...)
	}
	if len(errs) > 0 {
		for _, err := range errs {
			log.ErrorContext(ctx, "startup sweep failed", slog.Any(logKeyErr, err))
		}
		return nil, errors.Join(errSweep, store.Close())
	}
	return store, nil
}

func jarFor(cfg config.Config) cookies.Jar {
	return cookies.Jar{Dir: filepath.Join(cfg.DataDir, "cookies")}
}

func serve(ctx context.Context, e Env, cfg config.Config, tools config.Tools, store *jobstore.JSONL) int {
	var started, stopping atomic.Bool
	staging := cfg.StagingDir
	t := cfg.Timings
	manager, err := jobs.New(ctx, jobs.Deps{
		Runner:            runner(tools.YtDlp, childEnv(e.Getenv), cfg, e.Log),
		Stager:            files.Staging{Root: staging},
		Publisher:         files.Publisher{DataDir: cfg.DataDir},
		Store:             store,
		Cookies:           jarFor(cfg),
		FreeSpace:         files.FreeSpace,
		DataDir:           cfg.DataDir,
		StagingDir:        staging,
		VideoDir:          cfg.VideoDir,
		AudioDir:          cfg.AudioDir,
		VideoTemplate:     cfg.VideoTemplate,
		AudioTemplate:     cfg.AudioTemplate,
		RestrictFilenames: cfg.RestrictFilenames,
		DenoPath:          tools.Deno,
		MaxConcurrent:     cfg.MaxConcurrent,
		MaxQueued:         cfg.MaxQueued,
		MaxJobs:           cfg.MaxJobs,
		JobTimeout:        t.JobTimeout,
		StallTimeout:      t.StallTimeout,
		StagingTTL:        t.StagingTTL,
		MinFreeSpace:      cfg.MinFreeSpace,
		MaxFilesize:       cfg.MaxFilesize,
		Network:           network(cfg),
		ProgressThrottle:  t.ProgressThrottle,
		SizeSample:        t.SizeSample,
		ExpiryInterval:    t.ExpiryInterval,
		CrashAttempts:     t.CrashAttempts,
		Now:               time.Now,
		NewID:             newUUID,
		Logger:            e.Log,
	})
	if err != nil {
		e.Log.ErrorContext(ctx, "job recovery failed", slog.Any(logKeyErr, err))
		return 1
	}
	folders := &folderCheck{
		folders: []folder{
			{"YTDLPARR_DATA_DIR", cfg.DataDir},
			{"YTDLPARR_STAGING_DIR", staging},
			{"YTDLPARR_VIDEO_DIR", cfg.VideoDir},
			{"YTDLPARR_AUDIO_DIR", cfg.AudioDir},
		},
		probe: config.CheckFolder,
		now:   time.Now,
		every: t.FolderCheck,
		log:   e.Log,
	}
	handler := httpapi.New(httpapi.Deps{
		Jobs: manager,
		Info: httpapi.Info{
			Version: e.Version, Commit: commitOf(e.Commit), GoVersion: runtime.Version(),
			YtDlp: tools.YtDlpVersion, Ffmpeg: tools.FfmpegVersion, Deno: tools.DenoVersion,
			VideoDir: cfg.VideoDir, AudioDir: cfg.AudioDir,
			MaxQueued: cfg.MaxQueued, MaxFilesize: cfg.MaxFilesize,
			EventsRetry: t.EventsRetry,
		},
		UI:           web.FS(),
		AllowedHosts: cfg.AllowedHosts,
		StagingDir:   staging,
		FileRoots:    []string{cfg.VideoDir, cfg.AudioDir},
		DataDir:      cfg.DataDir,
		Ready: httpapi.ReadyChecks{
			{Name: "startup", Check: func(context.Context) error { return unless(started.Load(), errStarting) }},
			{Name: "shutdown", Check: func(context.Context) error { return unless(!stopping.Load(), errShuttingDown) }},
			{Name: "folders", Check: folders.check},
			{Name: "job-store", Check: store.CheckWrites},
		},
		Logger:     e.Log,
		Now:        time.Now,
		NewNonce:   newNonce,
		NewID:      newUUID,
		Ping:       t.Ping,
		RetryAfter: t.RetryAfter,

		FileWriteWindow: t.WriteTimeout,
	})

	srv := newHTTPServer(ctx, handler, e.Log, t)
	ln, err := e.Listen(ctx, ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		e.Log.ErrorContext(ctx, "listen failed", slog.Any(logKeyErr, err))
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), t.Shutdown)
		defer cancel()
		if err := manager.Shutdown(shutdownCtx); err != nil {
			e.Log.ErrorContext(shutdownCtx, "jobs did not stop in time", slog.Any(logKeyErr, err))
		}
		return 1
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	started.Store(true)
	e.Log.InfoContext(ctx, "listening", slog.String(logKeyAddr, ln.Addr().String()), slog.String(logKeyVersion, e.Version))

	code := 0
	select {
	case <-ctx.Done():
		e.Log.InfoContext(ctx, "shutting down")
	case err := <-served:
		e.Log.ErrorContext(ctx, "server stopped", slog.Any(logKeyErr, err))
		code = 1
	}
	stopping.Store(true)

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), t.Shutdown)
	defer cancel()
	if err := manager.Shutdown(shutdownCtx); err != nil {
		e.Log.ErrorContext(shutdownCtx, "jobs did not stop in time", slog.Any(logKeyErr, err))
		code = 1
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		e.Log.ErrorContext(shutdownCtx, "http server did not stop in time", slog.Any(logKeyErr, err))
		code = 1
	}
	e.Log.InfoContext(shutdownCtx, "stopped")
	return code
}

func listenTCP(ctx context.Context, address string) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(ctx, "tcp", address)
}

func newHTTPServer(ctx context.Context, handler http.Handler, log *slog.Logger, t config.Timings) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: t.ReadHeaderTimeout,
		ReadTimeout:       t.ReadTimeout,
		WriteTimeout:      t.WriteTimeout,
		IdleTimeout:       t.IdleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
}

func network(cfg config.Config) ytdlp.Network {
	t := cfg.Timings
	return ytdlp.Network{
		SocketTimeout:       t.SocketTimeout,
		Retries:             t.Retries,
		ExtractorRetries:    t.ExtractorRetries,
		FileAccessRetries:   t.FileAccessRetries,
		RetrySleepStart:     t.RetrySleepStart,
		RetrySleepMax:       t.RetrySleepMax,
		ConcurrentFragments: t.ConcurrentFragments,
		LimitRate:           cfg.LimitRate,
		Proxied:             cfg.Proxy.Reveal() != "",
		SOCKS:               cfg.SOCKSProxy(),
	}
}

func runner(binary string, env []string, cfg config.Config, log *slog.Logger) ytdlp.Runner {
	return ytdlp.Runner{Binary: binary, Env: env, Proxy: cfg.Proxy.Reveal(), KillGrace: cfg.Timings.KillGrace, Log: log}
}

func unless(ok bool, err error) error {
	if ok {
		return nil
	}
	return err
}

func each(err error) []error {
	if m, ok := errors.AsType[multiError](err); ok {
		return m.Unwrap()
	}
	return []error{err}
}

func childEnv(getenv func(string) string) []string {
	var env []string
	for _, k := range childEnvKeys {
		if v := getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func commitOf(linked string) string {
	if linked != "" {
		return linked
	}
	return vcsRevision()
}

func vcsRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	return ""
}
