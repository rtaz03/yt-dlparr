package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/config"
	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/httpapi"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
	"github.com/rtaz03/yt-dlparr/web"
)

var version = "dev"

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 60 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 9 * time.Second
	folderCheckEvery  = 30 * time.Second

	logKeyErr     = "err"
	logKeySetting = "setting"
	logKeyAddr    = "addr"
	logKeyVersion = "version"
)

var childEnvKeys = []string{"PATH", "HOME", "XDG_CACHE_HOME", "DENO_DIR", "LANG", "TMPDIR"}

type runEnv struct {
	args     []string
	getenv   func(string) string
	stdout   io.Writer
	log      *slog.Logger
	lookPath func(string) (string, error)
	version  func(ctx context.Context, bin string, args ...string) (string, error)
}

type multiError interface {
	error
	Unwrap() []error
}

func main() {
	os.Exit(mainCode())
}

func mainCode() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	return run(ctx, runEnv{
		args:     os.Args[1:],
		getenv:   os.Getenv,
		stdout:   os.Stdout,
		log:      slog.New(slog.NewTextHandler(os.Stderr, nil)),
		lookPath: exec.LookPath,
		version:  config.RunVersion,
	})
}

func run(ctx context.Context, e runEnv) int {
	if len(e.args) == 1 && (e.args[0] == "--version" || e.args[0] == "-version") {
		_, _ = fmt.Fprintf(e.stdout, "yt-dlparr %s\n", version)
		return 0
	}
	cfg, err := config.Load(e.args, e.getenv)
	if errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(e.stdout, "Usage: yt-dlparr [flags]")
		config.Usage(e.stdout)
		return 0
	}
	if err != nil {
		for _, err := range each(err) {
			e.log.ErrorContext(ctx, "invalid setting", slog.Any(logKeyErr, err))
		}
		return 2
	}
	tools, err := config.Check(ctx, cfg, e.lookPath, e.version)
	if err != nil {
		for _, err := range each(err) {
			e.log.ErrorContext(ctx, "startup check failed", slog.Any(logKeyErr, err))
		}
		return 1
	}
	if err := files.Sweep(cfg.DataDir, cfg.VideoDir, cfg.AudioDir); err != nil {
		for _, err := range each(err) {
			e.log.ErrorContext(ctx, "startup sweep failed", slog.Any(logKeyErr, err))
		}
		return 1
	}
	return serve(ctx, e, cfg, tools)
}

func serve(ctx context.Context, e runEnv, cfg config.Config, tools config.Tools) int {
	var started, stopping atomic.Bool
	staging := filepath.Join(cfg.DataDir, "staging")
	manager := jobs.New(ctx, jobs.Deps{
		Runner:            ytdlp.Runner{Binary: tools.YtDlp, Env: childEnv(e.getenv)},
		Stager:            files.Staging{Root: staging},
		Publisher:         files.Publisher{DataDir: cfg.DataDir},
		Store:             jobstore.NewMemory(),
		DataDir:           cfg.DataDir,
		VideoDir:          cfg.VideoDir,
		AudioDir:          cfg.AudioDir,
		VideoTemplate:     cfg.VideoTemplate,
		AudioTemplate:     cfg.AudioTemplate,
		RestrictFilenames: cfg.RestrictFilenames,
		DenoPath:          tools.Deno,
		MaxConcurrent:     cfg.MaxConcurrent,
		Now:               time.Now,
		NewID:             newUUID,
		Logger:            e.log,
	})
	folders := &folderCheck{
		folders: []folder{
			{"YTDLPARR_DATA_DIR", cfg.DataDir},
			{"YTDLPARR_VIDEO_DIR", cfg.VideoDir},
			{"YTDLPARR_AUDIO_DIR", cfg.AudioDir},
		},
		probe: config.CheckFolder,
		now:   time.Now,
		every: folderCheckEvery,
		log:   e.log,
	}
	handler := httpapi.New(httpapi.Deps{
		Jobs: manager,
		Info: httpapi.Info{
			Version: version, Commit: vcsRevision(), GoVersion: runtime.Version(),
			YtDlp: tools.YtDlpVersion, Ffmpeg: tools.FfmpegVersion, Deno: tools.DenoVersion,
			VideoDir: cfg.VideoDir, AudioDir: cfg.AudioDir,
		},
		UI:           web.FS(),
		AllowedHosts: cfg.AllowedHosts,
		FileRoots:    []string{staging, cfg.VideoDir, cfg.AudioDir},
		DataDir:      cfg.DataDir,
		Ready: httpapi.ReadyChecks{
			{Name: "startup", Check: func(context.Context) error { return unless(started.Load(), errStarting) }},
			{Name: "shutdown", Check: func(context.Context) error { return unless(!stopping.Load(), errShuttingDown) }},
			{Name: "folders", Check: folders.check},
		},
		Logger: e.log,
	})

	srv := newHTTPServer(ctx, handler, e.log)
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		e.log.ErrorContext(ctx, "listen failed", slog.Any(logKeyErr, err))
		return 1
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	started.Store(true)
	e.log.InfoContext(ctx, "listening", slog.String(logKeyAddr, ln.Addr().String()), slog.String(logKeyVersion, version))

	code := 0
	select {
	case <-ctx.Done():
		e.log.InfoContext(ctx, "shutting down")
	case err := <-served:
		e.log.ErrorContext(ctx, "server stopped", slog.Any(logKeyErr, err))
		code = 1
	}
	stopping.Store(true)

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := manager.Shutdown(shutdownCtx); err != nil {
		e.log.ErrorContext(shutdownCtx, "jobs did not stop in time", slog.Any(logKeyErr, err))
		code = 1
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		e.log.ErrorContext(shutdownCtx, "http server did not stop in time", slog.Any(logKeyErr, err))
		code = 1
	}
	e.log.InfoContext(shutdownCtx, "stopped")
	return code
}

func newHTTPServer(ctx context.Context, handler http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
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
