package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	DefaultJobTimeout          = 6 * time.Hour
	DefaultStagingTTL          = 24 * time.Hour
	DefaultStallTimeout        = 10 * time.Minute
	DefaultSocketTimeout       = 20 * time.Second
	DefaultRetries             = 10
	DefaultExtractorRetries    = 3
	DefaultFileAccessRetries   = 3
	DefaultRetrySleepStart     = time.Second
	DefaultRetrySleepMax       = 30 * time.Second
	DefaultConcurrentFragments = 1
	DefaultCrashAttempts       = 3
	DefaultKillGrace           = 5 * time.Second
	DefaultShutdown            = 9 * time.Second
	DefaultReadHeaderTimeout   = 10 * time.Second
	DefaultReadTimeout         = 30 * time.Second
	DefaultWriteTimeout        = 60 * time.Second
	DefaultIdleTimeout         = 120 * time.Second
	DefaultPing                = 15 * time.Second
	DefaultRetryAfter          = 5 * time.Second
	DefaultEventsRetry         = 3 * time.Second
	DefaultProgressThrottle    = 500 * time.Millisecond
	DefaultSizeSample          = time.Second
	DefaultExpiryInterval      = time.Minute
	DefaultFolderCheck         = 30 * time.Second
	DefaultHealthcheck         = 3 * time.Second
	DefaultVersionCheck        = 30 * time.Second
	DefaultProxyResolve        = 30 * time.Second
	DefaultProxyLookup         = 5 * time.Second

	minSocketTimeout = time.Second
	maxSocketTimeout = 10 * time.Minute
	minStallTimeout  = time.Minute
	maxRetries       = 100
)

type Timings struct {
	JobTimeout          time.Duration
	StagingTTL          time.Duration
	StallTimeout        time.Duration
	SocketTimeout       time.Duration
	Retries             int
	ExtractorRetries    int
	FileAccessRetries   int
	RetrySleepStart     time.Duration
	RetrySleepMax       time.Duration
	ConcurrentFragments int
	CrashAttempts       int
	KillGrace           time.Duration
	Shutdown            time.Duration
	ReadHeaderTimeout   time.Duration
	ReadTimeout         time.Duration
	WriteTimeout        time.Duration
	IdleTimeout         time.Duration
	Ping                time.Duration
	RetryAfter          time.Duration
	EventsRetry         time.Duration
	ProgressThrottle    time.Duration
	SizeSample          time.Duration
	ExpiryInterval      time.Duration
	FolderCheck         time.Duration
	Healthcheck         time.Duration
	VersionCheck        time.Duration
	ProxyResolve        time.Duration
	ProxyLookup         time.Duration
}

func DefaultTimings() Timings {
	return Timings{
		JobTimeout:          DefaultJobTimeout,
		StagingTTL:          DefaultStagingTTL,
		StallTimeout:        DefaultStallTimeout,
		SocketTimeout:       DefaultSocketTimeout,
		Retries:             DefaultRetries,
		ExtractorRetries:    DefaultExtractorRetries,
		FileAccessRetries:   DefaultFileAccessRetries,
		RetrySleepStart:     DefaultRetrySleepStart,
		RetrySleepMax:       DefaultRetrySleepMax,
		ConcurrentFragments: DefaultConcurrentFragments,
		CrashAttempts:       DefaultCrashAttempts,
		KillGrace:           DefaultKillGrace,
		Shutdown:            DefaultShutdown,
		ReadHeaderTimeout:   DefaultReadHeaderTimeout,
		ReadTimeout:         DefaultReadTimeout,
		WriteTimeout:        DefaultWriteTimeout,
		IdleTimeout:         DefaultIdleTimeout,
		Ping:                DefaultPing,
		RetryAfter:          DefaultRetryAfter,
		EventsRetry:         DefaultEventsRetry,
		ProgressThrottle:    DefaultProgressThrottle,
		SizeSample:          DefaultSizeSample,
		ExpiryInterval:      DefaultExpiryInterval,
		FolderCheck:         DefaultFolderCheck,
		Healthcheck:         DefaultHealthcheck,
		VersionCheck:        DefaultVersionCheck,
		ProxyResolve:        DefaultProxyResolve,
		ProxyLookup:         DefaultProxyLookup,
	}
}

type Secret string

const redacted = "<redacted>"

func (s Secret) Reveal() string { return string(s) }

func (s Secret) String() string {
	if s == "" {
		return ""
	}
	return redacted
}

func (s Secret) GoString() string { return strconv.Quote(s.String()) }

func (s Secret) LogValue() slog.Value { return slog.StringValue(s.String()) }

var (
	errNotProxy      = errors.New("is not a proxy URL such as http://host:3128 or socks5://user:password@host:1080 (the value is not shown, as it may hold a password)")
	errStallTooShort = errors.New("must be more than")
	errTooShort      = errors.New("must be at least")
	errStallOverJob  = errors.New("must not be longer than YTDLPARR_JOB_TIMEOUT")
)

var proxySchemes = map[string]bool{"http": true, "https": true, "socks4": true, "socks4a": true, "socks5": true, "socks5h": true}

var socksSchemes = map[string]bool{"socks4": true, "socks4a": true, "socks5": true, "socks5h": true}

func (c Config) SOCKSProxy() bool {
	if c.Proxy == "" {
		return false
	}
	u, err := url.Parse(c.Proxy.Reveal())
	return err == nil && socksSchemes[u.Scheme]
}

func parseProxy(v string) (Secret, error) {
	if v == "" {
		return "", nil
	}
	if strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", errNotProxy
	}
	u, err := url.Parse(v)
	if err != nil || !proxySchemes[u.Scheme] || u.Opaque != "" || u.Hostname() == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", errNotProxy
	}
	return Secret(v), nil
}

func parseDurationIn(v string, lo, hi time.Duration) (time.Duration, error) {
	d, err := parseDuration(v)
	if err != nil {
		return 0, err
	}
	switch {
	case hi > 0 && (d < lo || d > hi):
		return 0, fmt.Errorf("%s %w %s to %s", durationText(d), errOutside, durationText(lo), durationText(hi))
	case d < lo:
		return 0, fmt.Errorf("%s %w %s", durationText(d), errTooShort, durationText(lo))
	}
	return d, nil
}

func parseIntIn(v string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("%q %w", v, errNotWholeNumber)
	}
	if n < lo || n > hi {
		return 0, fmt.Errorf("%d %w %d to %d", n, errOutside, lo, hi)
	}
	return n, nil
}

func (t Timings) retryBudget() time.Duration {
	return time.Duration(t.Retries+1) * (t.SocketTimeout + t.RetrySleepMax)
}

func (t Timings) validate() error {
	var errs []error
	if t.StallTimeout > t.JobTimeout {
		errs = append(errs, fmt.Errorf("YTDLPARR_STALL_TIMEOUT: %s %w (%s)", t.StallTimeout, errStallOverJob, t.JobTimeout))
	}
	if budget := t.retryBudget(); t.StallTimeout <= budget {
		errs = append(errs, fmt.Errorf(
			"YTDLPARR_STALL_TIMEOUT: %s %w %s, which is (YTDLPARR_RETRIES + 1) × (YTDLPARR_SOCKET_TIMEOUT + %s retry sleep), so yt-dlp can finish its own retries",
			t.StallTimeout, errStallTooShort, budget, t.RetrySleepMax))
	}
	return errors.Join(errs...)
}

func durationText(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
