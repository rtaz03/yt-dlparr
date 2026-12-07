package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/config"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	healthcheckFlag = "--healthcheck"
	defaultPort     = "8080"
	portSetting     = "YTDLPARR_PORT"
	portFlag        = "port"
	maxPort         = 65535
)

var (
	errBadPort     = errors.New("the port is not a whole number from 1 to 65535")
	errPortNoValue = errors.New("the port flag needs a value")
	errUnhealthy   = errors.New("readyz answered")
)

type httpDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

func runHealthcheck(ctx context.Context, e Env) int {
	client := e.HTTP
	if client == nil {
		client = &http.Client{}
	}
	port, err := healthcheckPort(e.Args, e.Getenv)
	if err == nil {
		err = healthcheck(ctx, client, port, config.DefaultHealthcheck)
	}
	if err != nil {
		e.Log.ErrorContext(ctx, "unhealthy", slog.Any(logattr.Err, err))
		return 1
	}
	return 0
}

func isHealthcheck(args []string) bool {
	return slices.Contains(args, healthcheckFlag)
}

func healthcheckPort(args []string, getenv func(string) string) (string, error) {
	port, source, err := findPort(args, getenv)
	if err != nil {
		return "", err
	}
	if !validHealthcheckPort(port) {
		return "", fmt.Errorf("%s: %w: %q", source, errBadPort, port)
	}
	return port, nil
}

func findPort(args []string, getenv func(string) string) (port, source string, err error) {
	for i, arg := range slices.Backward(args) {
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if name != portFlag || !strings.HasPrefix(arg, "-") {
			continue
		}
		source = "--" + portFlag
		switch {
		case hasValue:
			return value, source, nil
		case i+1 < len(args):
			return args[i+1], source, nil
		default:
			return "", source, errPortNoValue
		}
	}
	if port := getenv(portSetting); port != "" {
		return port, portSetting, nil
	}
	return defaultPort, "default", nil
}

func validHealthcheckPort(port string) bool {
	if port == "" || len(port) > len(strconv.Itoa(maxPort)) || strings.Trim(port, "0123456789") != "" {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= maxPort
}

func healthcheck(ctx context.Context, client httpDoer, port string, timeout time.Duration) error {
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
