package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"
)

const (
	healthcheckFlag    = "--healthcheck"
	healthcheckTimeout = 3 * time.Second
	defaultPort        = "8080"
	portSetting        = "YTDLPARR_PORT"
)

var (
	errBadPort   = errors.New("YTDLPARR_PORT is not a port")
	errUnhealthy = errors.New("readyz answered")
)

type httpDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

func runHealthcheck(ctx context.Context, e Env) int {
	client := e.HTTP
	if client == nil {
		client = &http.Client{}
	}
	port := e.Getenv(portSetting)
	if port == "" {
		port = defaultPort
	}
	if err := healthcheck(ctx, client, port, healthcheckTimeout); err != nil {
		e.Log.ErrorContext(ctx, "unhealthy", slog.Any(logKeyErr, err))
		return 1
	}
	return 0
}

func healthcheck(ctx context.Context, client httpDoer, port string, timeout time.Duration) error {
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("%w: %q", errBadPort, port)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	url := "http://" + net.JoinHostPort("127.0.0.1", port) + "/readyz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w %d", errUnhealthy, resp.StatusCode)
	}
	return nil
}
