package main

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/rtaz03/yt-dlparr/internal/app"
	"github.com/rtaz03/yt-dlparr/internal/config"
)

var (
	version = "dev"
	commit  = ""
)

func main() {
	os.Exit(mainCode())
}

func mainCode() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	var level slog.LevelVar
	var format app.LogFormat
	return app.Run(ctx, app.Env{
		Args:        os.Args[1:],
		Getenv:      os.Getenv,
		Stdout:      os.Stdout,
		Log:         slog.New(app.NewLogHandler(os.Stderr, &level, &format)),
		LogLevel:    &level,
		LogFormat:   &format,
		LookPath:    exec.LookPath,
		ToolVersion: config.RunVersion,
		Version:     version,
		Commit:      commit,
	})
}
