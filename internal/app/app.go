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
	"net/netip"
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
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
	"github.com/rtaz03/yt-dlparr/web"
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
	LogFormat   *LogFormat
	LookPath    func(string) (string, error)
	ToolVersion func(ctx context.Context, bin string, args ...string) (string, error)
	Listen      func(ctx context.Context, address string) (net.Listener, error)
	DeviceID    func(path string) (uint64, error)
	HTTP        httpDoer
	LookupNetIP func(ctx context.Context, network, host string) ([]netip.Addr, error)
	NewTicker   func(d time.Duration) (<-chan time.Time, func())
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
	if e.LookupNetIP == nil {
		e.LookupNetIP = net.DefaultResolver.LookupNetIP
	}
	if e.NewTicker == nil {
		e.NewTicker = newTicker
	}
	root := slog.New(logattr.ContextHandler{Handler: e.Log.Handler()})
	e.Log = withComponent(root, componentApp)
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
			e.Log.ErrorContext(ctx, "invalid setting", slog.Any(logattr.Err, err))
		}
		return 2
	}
	if e.LogLevel != nil {
		e.LogLevel.Set(cfg.LogLevel)
	}
	if e.LogFormat != nil {
		e.LogFormat.SetJSON(cfg.LogFormat == logFormatJSON)
	}
	tools, err := config.Check(ctx, cfg, e.LookPath, e.ToolVersion)
	if stoppedDuringStartup(ctx, e.Log, "checks") {
		return 0
	}
	if err != nil {
		for _, err := range each(err) {
			e.Log.ErrorContext(ctx, "startup check failed", slog.Any(logattr.Err, err))
		}
		return 1
	}
	e.Log.InfoContext(ctx, "starting",
		slog.String(logattr.Version, e.Version), slog.String(logattr.Commit, commitOf(e.Commit)), slog.String(logattr.GoVersion, runtime.Version()),
		slog.String(logattr.YtDlpVersion, tools.YtDlpVersion), slog.String(logattr.FfmpegVersion, tools.FfmpegVersion),
		slog.String(logattr.DenoVersion, tools.DenoVersion), slog.Any(logattr.Config, cfg))
	warnSplitMounts(ctx, e.Log, cfg, e.DeviceID)
	store, err := openStore(ctx, e.Log, cfg)
	if stoppedDuringStartup(ctx, e.Log, "store") {
		if store != nil && shutdownStep(ctx, e.Log, "store", store.Close) != nil {
			return 1
		}
		return 0
	}
	if err != nil {
		e.Log.ErrorContext(ctx, "job store failed", slog.Any(logattr.Err, err))
		return 1
	}
	code, shutdownCtx := serve(ctx, e, root, cfg, tools, store)
	if err := shutdownStep(shutdownCtx, e.Log, "store", store.Close); err != nil {
		code = 1
	}
	e.Log.InfoContext(shutdownCtx, "stopped", slog.Int(logattr.ExitCode, code))
	return code
}

func shutdownStep(ctx context.Context, log *slog.Logger, step string, run func() error) error {
	began := time.Now()
	err := run()
	attrs := []any{slog.String(logattr.Step, step), slog.Int64(logattr.DurationMS, time.Since(began).Milliseconds())}
	if err != nil {
		log.ErrorContext(ctx, "shutdown step cut short", append(attrs, slog.Any(logattr.Err, err))...)
		return err
	}
	log.InfoContext(ctx, "shutdown step", attrs...)
	return nil
}

func stoppedDuringStartup(ctx context.Context, log *slog.Logger, step string) bool {
	if ctx.Err() == nil {
		return false
	}
	log.InfoContext(ctx, "stopped during startup", slog.String(logattr.Step, step))
	return true
}

func openStore(ctx context.Context, log *slog.Logger, cfg config.Config) (*jobstore.JSONL, error) {
	store, err := jobstore.Open(filepath.Join(cfg.DataDir, "jobs.jsonl"))
	if err != nil {
		return nil, err
	}
	if report := store.LoadReport(); len(report.SkippedLines) > 0 {
		log.WarnContext(ctx, "job store lines skipped", slog.Any(logattr.Lines, report.SkippedLines), slog.String(logattr.CorruptCopy, report.CorruptCopy))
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
	removed, err := files.Sweep(cfg.StagingDir, owned, cfg.VideoDir, cfg.AudioDir)
	if err != nil {
		errs = append(errs, each(err)...)
	}
	if len(errs) > 0 {
		for _, err := range errs {
			log.ErrorContext(ctx, "startup sweep failed", slog.Any(logattr.Err, err))
		}
		return nil, errors.Join(errSweep, store.Close())
	}
	log.InfoContext(ctx, "startup sweep", slog.Int(logattr.Removed, removed))
	return store, nil
}

func jarFor(cfg config.Config) cookies.Jar {
	return cookies.Jar{Dir: filepath.Join(cfg.DataDir, "cookies")}
}

func serve(ctx context.Context, e Env, root *slog.Logger, cfg config.Config, tools config.Tools, store *jobstore.JSONL) (int, context.Context) {
	var started, stopping atomic.Bool
	staging := cfg.StagingDir
	t := cfg.Timings
	manager, err := jobs.New(ctx, jobs.Deps{
		Runner:            runner(tools.YtDlp, childEnv(e.Getenv), cfg, withComponent(root, componentYtdlp)),
		Stager:            files.Staging{Root: staging},
		Publisher:         files.Publisher{DataDir: cfg.DataDir, Modes: files.ModesFor(cfg.Umask)},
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
		Logger:            withComponent(root, componentJobs),
	})
	if err != nil {
		e.Log.ErrorContext(ctx, "job recovery failed", slog.Any(logattr.Err, err))
		return 1, ctx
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
	httpLog := withComponent(root, componentHTTP)
	proxies := trustedProxies(ctx, e, cfg, httpLog)
	defer refreshProxies(ctx, proxies, e.NewTicker, t.ProxyResolve)()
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
		Ready:        readyChecks(&started, &stopping, folders, store.CheckWrites, e.Log),
		Logger:       httpLog,
		Now:          time.Now,
		NewNonce:     newNonce,
		NewID:        newUUID,
		Ping:         t.Ping,
		RetryAfter:   t.RetryAfter,

		FileWriteWindow: t.WriteTimeout,
		UserHeader:      cfg.UserHeader,
		TrustedProxies:  proxies,
	})

	srv := newHTTPServer(ctx, handler, httpLog, t)
	ln, err := e.Listen(ctx, ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		e.Log.ErrorContext(ctx, "listen failed", slog.Any(logattr.Err, err))
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), t.Shutdown)
		defer cancel()
		_ = shutdownStep(shutdownCtx, e.Log, "jobs", func() error { return manager.Shutdown(shutdownCtx) })
		return 1, context.WithoutCancel(ctx)
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	started.Store(true)
	e.Log.InfoContext(ctx, "listening", slog.String(logattr.Addr, ln.Addr().String()))

	code := 0
	select {
	case <-ctx.Done():
		e.Log.InfoContext(ctx, "shutting down")
	case err := <-served:
		e.Log.ErrorContext(ctx, "server stopped", slog.Any(logattr.Err, err))
		code = 1
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), t.Shutdown)
	defer cancel()
	_ = shutdownStep(shutdownCtx, e.Log, "readiness", func() error {
		stopping.Store(true)
		return nil
	})
	if shutdownStep(shutdownCtx, e.Log, "jobs", func() error { return manager.Shutdown(shutdownCtx) }) != nil {
		code = 1
	}
	if shutdownStep(shutdownCtx, e.Log, "http", func() error { return srv.Shutdown(shutdownCtx) }) != nil {
		code = 1
	}
	return code, context.WithoutCancel(shutdownCtx)
}

func trustedProxies(ctx context.Context, e Env, cfg config.Config, log *slog.Logger) *httpapi.TrustedProxies {
	if len(cfg.TrustedProxies) == 0 {
		return nil
	}
	proxies := httpapi.NewTrustedProxies(cfg.TrustedProxies, e.LookupNetIP, cfg.Timings.ProxyLookup, log)
	proxies.Refresh(ctx)
	return proxies
}

func refreshProxies(ctx context.Context, proxies *httpapi.TrustedProxies, ticker func(time.Duration) (<-chan time.Time, func()), every time.Duration) func() {
	if proxies == nil {
		return func() {}
	}
	ticks, stopTicker := ticker(every)
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticks:
				proxies.Refresh(ctx)
			}
		}
	}()
	return func() {
		close(done)
		<-finished
		stopTicker()
	}
}

func newTicker(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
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

func readyChecks(started, stopping *atomic.Bool, folders *folderCheck, storeWrites func(context.Context) error, log *slog.Logger) httpapi.ReadyChecks {
	return httpapi.ReadyChecks{
		{Name: "startup", Check: watchReady("startup", func(context.Context) error { return unless(started.Load(), errStarting) }, log)},
		{Name: "shutdown", Check: watchReady("shutdown", func(context.Context) error { return unless(!stopping.Load(), errShuttingDown) }, log)},
		{Name: "folders", Check: folders.check},
		{Name: "job-store", Check: watchReady("job-store", storeWrites, log)},
	}
}
