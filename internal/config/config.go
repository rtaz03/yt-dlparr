package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"net/textproto"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	errNotBool          = errors.New("is not true or false")
	errUnexpectedArg    = errors.New("flags: unexpected argument")
	errNotWholeNumber   = errors.New("is not a whole number")
	errOutside          = errors.New("is outside")
	errEmpty            = errors.New("must not be empty")
	errNotBracketedIPv6 = errors.New("is not a bracketed IPv6 address")
	errNotHostPort      = errors.New("is not a host with an optional port")
	errNotHostPortIPv6  = errors.New("is not a host with an optional port (IPv6 needs brackets)")
	errNoHostName       = errors.New("has no host name")
	errInvalidChar      = errors.New("has invalid character")
	errNotDuration      = errors.New("is not a duration such as 90m or 6h")
	errNotPositive      = errors.New("must be more than zero")
	errNotSize          = errors.New("is not a size such as 0, 500MB or 1GiB")
	errSizeTooBig       = errors.New("is too large")
	errNotMaxFilesize   = errors.New("is not a whole number with an optional K, M or G suffix")
	errStarNotAlone     = errors.New("* accepts any host, so it must be the only entry")
	errNotLogLevel      = errors.New("is not debug, info, warn or error")
	errNotLogFormat     = errors.New("is not text or json")
	errNotUmask         = errors.New("is not three octal digits starting with 0, such as 022, or four with a leading 0")
	errBelowActive      = errors.New("is below YTDLPARR_MAX_QUEUED + YTDLPARR_MAX_CONCURRENT")
	errSetButEmpty      = errors.New("is set but names nothing; unset it instead")
	errProxyRange       = errors.New("is an address range; name the proxy or give its single address")
	errProxyMapped      = errors.New("is an IPv4-mapped IPv6 address; give the IPv4 address")
	errProxyNotUnicast  = errors.New("is not a single unicast address")
	errProxyLinkLocal   = errors.New("is a link-local address; name the proxy or give an address on its network")
	errProxyZone        = errors.New("has a zone; give the address without one")
	errNotProxyName     = errors.New("is not a host name or a single IP address")
	errHeaderUnderscore = errors.New("has an underscore, which proxies such as nginx drop")
	errHeaderReserved   = errors.New("is a header HTTP itself uses")
	errNotHeaderName    = errors.New("is not an HTTP header name")
	errHeaderNoProxies  = errors.New("needs YTDLPARR_TRUSTED_PROXIES")
)

type UserError string

func (e UserError) Error() string { return string(e) }

const errAllowedHostsRequired UserError = "Set YTDLPARR_ALLOWED_HOSTS to the host names browsers use to reach yt-dlparr, such as nas.local:8080, or to * to accept any host."

const (
	anyHostEntry    = "*"
	stallTimeoutEnv = "YTDLPARR_STALL_TIMEOUT"
	stagingDirEnv   = "YTDLPARR_STAGING_DIR"
	stagingFolder   = "staging"
	defaultUserHdr  = "Remote-User"
)

var reservedHeaders = []string{"Host", "Cookie", "Authorization", "Connection", "Content-Length", "Content-Type", "Transfer-Encoding"}

var logFormats = []string{"text", "json"}

var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

type Config struct {
	Port              int
	DataDir           string
	StagingDir        string
	VideoDir          string
	AudioDir          string
	VideoTemplate     string
	AudioTemplate     string
	RestrictFilenames bool
	MaxConcurrent     int
	AllowedHosts      []string
	MaxQueued         int
	MaxJobs           int
	Timings           Timings
	MinFreeSpace      uint64
	MaxFilesize       string
	LimitRate         string
	Proxy             Secret
	LogLevel          slog.Level
	LogFormat         string
	Umask             fs.FileMode
	TrustedProxies    []string
	UserHeader        string
}

const envPrefix = "YTDLPARR_"

const (
	defaultVideoTemplate = "%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s"
	defaultAudioTemplate = "%(uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s"
)

type setting struct {
	env     string
	def     string
	usage   string
	bool    bool
	noEmpty bool
	apply   func(c *Config, v string) error
	show    func(c Config) any
}

var settings = []setting{
	{
		env: "YTDLPARR_PORT", show: func(c Config) any { return c.Port }, def: "8080", usage: "HTTP port, on all interfaces",
		apply: func(c *Config, v string) (err error) {
			c.Port, err = parsePositive(v, 65535)
			return err
		},
	},
	{
		env: "YTDLPARR_DATA_DIR", show: func(c Config) any { return c.DataDir }, def: "/data", usage: "folder for staging and caches",
		apply: func(c *Config, v string) (err error) {
			c.DataDir, err = parseDir(v, true)
			return err
		},
	},
	{
		env: stagingDirEnv, show: func(c Config) any { return c.StagingDir }, usage: "folder yt-dlp downloads into before saving; on the save folders' mount, saves are instant hard links; empty means the data folder's staging",
		apply: func(c *Config, v string) (err error) {
			c.StagingDir, err = parseDir(v, false)
			return err
		},
	},
	{
		env: "YTDLPARR_VIDEO_DIR", show: func(c Config) any { return c.VideoDir }, usage: "save folder for video; empty disables saving video",
		apply: func(c *Config, v string) (err error) {
			c.VideoDir, err = parseDir(v, false)
			return err
		},
	},
	{
		env: "YTDLPARR_AUDIO_DIR", show: func(c Config) any { return c.AudioDir }, usage: "save folder for audio; empty disables saving audio",
		apply: func(c *Config, v string) (err error) {
			c.AudioDir, err = parseDir(v, false)
			return err
		},
	},
	{
		env: "YTDLPARR_VIDEO_TEMPLATE", show: func(c Config) any { return c.VideoTemplate }, def: defaultVideoTemplate, usage: "yt-dlp output template for video",
		apply: func(c *Config, v string) error {
			c.VideoTemplate = v
			return ValidateTemplate(v)
		},
	},
	{
		env: "YTDLPARR_AUDIO_TEMPLATE", show: func(c Config) any { return c.AudioTemplate }, def: defaultAudioTemplate, usage: "yt-dlp output template for audio",
		apply: func(c *Config, v string) error {
			c.AudioTemplate = v
			return ValidateTemplate(v)
		},
	},
	{
		env: "YTDLPARR_RESTRICT_FILENAMES", show: func(c Config) any { return c.RestrictFilenames }, def: "false", bool: true, usage: "pass --restrict-filenames to yt-dlp",
		apply: func(c *Config, v string) (err error) {
			c.RestrictFilenames, err = strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("%q %w", v, errNotBool)
			}
			return nil
		},
	},
	{
		env: "YTDLPARR_MAX_CONCURRENT", show: func(c Config) any { return c.MaxConcurrent }, def: "2", usage: "jobs running at once",
		apply: func(c *Config, v string) (err error) {
			c.MaxConcurrent, err = parsePositive(v, 1000)
			return err
		},
	},
	{
		env: "YTDLPARR_ALLOWED_HOSTS", show: func(c Config) any { return strings.Join(c.AllowedHosts, ",") }, usage: "comma-separated Host values accepted, or * for any; required",
		apply: func(c *Config, v string) (err error) {
			c.AllowedHosts, err = parseAllowedHosts(v)
			return err
		},
	},
	{
		env: "YTDLPARR_MAX_QUEUED", show: func(c Config) any { return c.MaxQueued }, def: "50", usage: "queued jobs before new ones are refused with 429",
		apply: func(c *Config, v string) (err error) {
			c.MaxQueued, err = parsePositive(v, 100000)
			return err
		},
	},
	{
		env: "YTDLPARR_MAX_JOBS", show: func(c Config) any { return c.MaxJobs }, usage: "jobs held, finished ones included, before the oldest finished job is dropped early; empty means 10 times the max queued",
		apply: func(c *Config, v string) (err error) {
			if v == "" {
				return nil
			}
			c.MaxJobs, err = parsePositive(v, maxJobs)
			return err
		},
	},
	{
		env: "YTDLPARR_JOB_TIMEOUT", show: func(c Config) any { return c.Timings.JobTimeout }, def: durationText(DefaultJobTimeout), usage: "running time after which a job is killed",
		apply: func(c *Config, v string) (err error) {
			c.Timings.JobTimeout, err = parseDuration(v)
			return err
		},
	},
	{
		env: stallTimeoutEnv, show: func(c Config) any { return c.Timings.StallTimeout }, def: durationText(DefaultStallTimeout),
		usage: "time without any yt-dlp output after which a job is killed (1m to the job timeout; unset with a job timeout of 10m or less turns it off)",
		apply: func(c *Config, v string) (err error) {
			c.Timings.StallTimeout, err = parseDurationIn(v, minStallTimeout, 0)
			return err
		},
	},
	{
		env: "YTDLPARR_TRUSTED_PROXIES", show: func(c Config) any { return strings.Join(c.TrustedProxies, ",") }, noEmpty: true,
		usage: "comma-separated host names or single IP addresses of the sign-in proxies whose user header is trusted; empty turns per-user jobs off",
		apply: func(c *Config, v string) (err error) {
			c.TrustedProxies, err = parseTrustedProxies(v)
			return err
		},
	},
	{
		env: "YTDLPARR_USER_HEADER", show: func(c Config) any { return c.UserHeader }, noEmpty: true,
		usage: "header the trusted proxies send the signed-in user's name in; empty means Remote-User when YTDLPARR_TRUSTED_PROXIES is set",
		apply: func(c *Config, v string) (err error) {
			c.UserHeader, err = parseUserHeader(v)
			return err
		},
	},
	{
		env: "YTDLPARR_UMASK", show: func(c Config) any { return fmt.Sprintf("%03o", c.Umask) }, def: "022",
		usage: "umask for saved files and the folders created for them, three octal digits starting with 0, such as 022 or 002, or four with a leading 0",
		apply: func(c *Config, v string) (err error) {
			c.Umask, err = parseUmask(v)
			return err
		},
	},
	{
		env: "YTDLPARR_SOCKET_TIMEOUT", show: func(c Config) any { return c.Timings.SocketTimeout }, def: durationText(DefaultSocketTimeout),
		usage: "passed to yt-dlp as --socket-timeout (1s to 10m)",
		apply: func(c *Config, v string) (err error) {
			c.Timings.SocketTimeout, err = parseDurationIn(v, minSocketTimeout, maxSocketTimeout)
			return err
		},
	},
	{
		env: "YTDLPARR_RETRIES", show: func(c Config) any { return c.Timings.Retries }, def: strconv.Itoa(DefaultRetries),
		usage: "passed to yt-dlp as --retries and --fragment-retries (0 to 100)",
		apply: func(c *Config, v string) (err error) {
			c.Timings.Retries, err = parseIntIn(v, 0, maxRetries)
			return err
		},
	},
	{
		env: "YTDLPARR_STAGING_TTL", show: func(c Config) any { return c.Timings.StagingTTL }, def: durationText(DefaultStagingTTL), usage: "how long a finished job and its unsaved file stay on the server",
		apply: func(c *Config, v string) (err error) {
			c.Timings.StagingTTL, err = parseDuration(v)
			return err
		},
	},
	{
		env: "YTDLPARR_MIN_FREE_SPACE", show: func(c Config) any { return c.MinFreeSpace }, def: "1GiB",
		usage: "free space below which new jobs are refused with 507 (B, KB, MB, GB, TB, KiB, MiB, GiB, TiB; 0 disables)",
		apply: func(c *Config, v string) (err error) {
			c.MinFreeSpace, err = parseSize(v)
			return err
		},
	},
	{
		env: "YTDLPARR_MAX_FILESIZE", show: func(c Config) any { return c.MaxFilesize }, usage: "passed to yt-dlp as --max-filesize, such as 500M or 2G; empty sets no limit",
		apply: func(c *Config, v string) error {
			if v != "" && !maxFilesizeRE.MatchString(v) {
				return fmt.Errorf("%q %w", v, errNotMaxFilesize)
			}
			c.MaxFilesize = v
			return nil
		},
	},
	{
		env: "YTDLPARR_LIMIT_RATE", show: func(c Config) any { return c.LimitRate }, usage: "passed to yt-dlp as --limit-rate in bytes per second, such as 500K or 5M; empty sets no limit",
		apply: func(c *Config, v string) error {
			if v != "" && !maxFilesizeRE.MatchString(v) {
				return fmt.Errorf("%q %w", v, errNotMaxFilesize)
			}
			c.LimitRate = v
			return nil
		},
	},
	{
		env: "YTDLPARR_PROXY", show: func(c Config) any { return c.Proxy }, usage: "proxy for yt-dlp's traffic, passed in its environment, such as socks5://host:1080; never logged; empty uses none",
		apply: func(c *Config, v string) (err error) {
			c.Proxy, err = parseProxy(v)
			return err
		},
	},
	{
		env: "YTDLPARR_LOG_LEVEL", show: func(c Config) any { return c.LogLevel }, def: "info", usage: "log level: debug, info, warn or error; debug adds yt-dlp's output",
		apply: func(c *Config, v string) error {
			l, ok := logLevels[strings.ToLower(strings.TrimSpace(v))]
			if !ok {
				return fmt.Errorf("%q %w", v, errNotLogLevel)
			}
			c.LogLevel = l
			return nil
		},
	},
	{
		env: "YTDLPARR_LOG_FORMAT", show: func(c Config) any { return c.LogFormat }, def: "text", usage: "log format: text, or json for log collectors",
		apply: func(c *Config, v string) error {
			f := strings.ToLower(strings.TrimSpace(v))
			if !slices.Contains(logFormats, f) {
				return fmt.Errorf("%q %w", v, errNotLogFormat)
			}
			c.LogFormat = f
			return nil
		},
	},
}

func settingKey(env string) string {
	return strings.ToLower(strings.TrimPrefix(env, envPrefix))
}

func (c Config) LogValue() slog.Value {
	attrs := make([]slog.Attr, 0, len(settings))
	for _, s := range settings {
		attrs = append(attrs, slog.Any(settingKey(s.env), s.show(c))) //nolint:sloglint // keys come from the fixed settings table
	}
	return slog.GroupValue(attrs...)
}

var umaskRE = regexp.MustCompile(`^0?0[0-7]{2}$`)

var maxFilesizeRE = regexp.MustCompile(`^\d+[KMG]?$`)

var sizeRE = regexp.MustCompile(`^(\d+)(B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)?$`)

var sizeUnits = map[string]uint64{
	"": 1, "B": 1,
	"KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12,
	"KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40,
}

func parseSize(v string) (uint64, error) {
	m := sizeRE.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return 0, fmt.Errorf("%q %w", v, errNotSize)
	}
	n, err := strconv.ParseUint(m[1], 10, 64)
	unit := sizeUnits[m[2]]
	if err != nil || n > math.MaxUint64/unit {
		return 0, fmt.Errorf("%q %w", v, errSizeTooBig)
	}
	return n * unit, nil
}

func parseUmask(v string) (fs.FileMode, error) {
	if !umaskRE.MatchString(v) {
		return 0, fmt.Errorf("%q %w", v, errNotUmask)
	}
	n, err := strconv.ParseUint(v, 8, 9)
	if err != nil {
		return 0, fmt.Errorf("%q %w", v, errNotUmask)
	}
	return fs.FileMode(n), nil
}

func parseDuration(v string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("%q %w", v, errNotDuration)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%q %w", v, errNotPositive)
	}
	return d, nil
}

func flagName(env string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(env, envPrefix)), "_", "-")
}

type value struct {
	s      string
	set    bool
	isBool bool
}

func (v *value) String() string   { return v.s }
func (v *value) IsBoolFlag() bool { return v.isBool }
func (v *value) Set(s string) error {
	v.s, v.set = s, true
	return nil
}

func newFlagSet() (*flag.FlagSet, []*value) {
	fs := flag.NewFlagSet("yt-dlparr", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	vals := make([]*value, len(settings))
	for i, s := range settings {
		vals[i] = &value{isBool: s.bool}
		usage := fmt.Sprintf("%s (env %s", s.usage, s.env)
		if s.def != "" {
			usage += fmt.Sprintf(", default %q", s.def)
		}
		fs.Var(vals[i], flagName(s.env), usage+")")
	}
	return fs, vals
}

func Usage(w io.Writer) {
	fs, _ := newFlagSet()
	fs.SetOutput(w)
	fs.PrintDefaults()
}

func Load(args []string, getenv func(string) string) (Config, error) {
	fs, vals := newFlagSet()
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return Config{}, err
		}
		return Config{}, fmt.Errorf("flags: %w", err)
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("%w %q", errUnexpectedArg, fs.Arg(0))
	}

	c := Config{Timings: DefaultTimings()}
	var errs []error
	stallSet := false
	for i, s := range settings {
		v, set := s.def, true
		switch {
		case vals[i].set:
			v = vals[i].s
		case getenv(s.env) != "":
			v = getenv(s.env)
		default:
			set = false
		}
		if s.env == stallTimeoutEnv {
			stallSet = set
		}
		if set && s.noEmpty && strings.TrimSpace(v) == "" {
			errs = append(errs, fmt.Errorf("%s: %w", s.env, errSetButEmpty))
			continue
		}
		if err := s.apply(&c, v); err != nil {
			if _, ok := errors.AsType[UserError](err); !ok {
				err = fmt.Errorf("%s: %w", s.env, err)
			}
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	if c.StagingDir == "" {
		c.StagingDir = filepath.Join(c.DataDir, stagingFolder)
	}
	if err := applyMaxJobs(&c); err != nil {
		return Config{}, err
	}
	if err := applyUserHeader(&c); err != nil {
		return Config{}, err
	}
	if !stallSet && c.Timings.JobTimeout <= c.Timings.StallTimeout {
		c.Timings.StallTimeout = 0
		return c, nil
	}
	if err := c.Timings.validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

const (
	maxJobs           = 10_000_000
	jobsPerQueuedSlot = 10
)

func applyMaxJobs(c *Config) error {
	floor := c.MaxQueued + c.MaxConcurrent
	if c.MaxJobs == 0 {
		c.MaxJobs = max(jobsPerQueuedSlot*c.MaxQueued, floor)
		return nil
	}
	if c.MaxJobs < floor {
		return fmt.Errorf("YTDLPARR_MAX_JOBS: %d %w (%d)", c.MaxJobs, errBelowActive, floor)
	}
	return nil
}

func parsePositive(v string, hi int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("%q %w", v, errNotWholeNumber)
	}
	if n < 1 || n > hi {
		return 0, fmt.Errorf("%d %w %d to %d", n, errOutside, 1, hi)
	}
	return n, nil
}

func parseDir(v string, required bool) (string, error) {
	if v == "" {
		if required {
			return "", errEmpty
		}
		return "", nil
	}
	return filepath.Clean(v), nil
}

func parseAllowedHosts(v string) ([]string, error) {
	var hosts []string
	for raw := range strings.SplitSeq(v, ",") {
		h := strings.ToLower(strings.TrimSpace(raw))
		if h == "" {
			continue
		}
		if h != anyHostEntry {
			if err := validHost(h); err != nil {
				return nil, fmt.Errorf("%q: %w", h, err)
			}
		}
		hosts = append(hosts, h)
	}
	if len(hosts) == 0 {
		return nil, errAllowedHostsRequired
	}
	if len(hosts) > 1 && slices.Contains(hosts, anyHostEntry) {
		return nil, errStarNotAlone
	}
	return hosts, nil
}

func validHost(h string) error {
	if strings.HasPrefix(h, "[") {
		end := strings.Index(h, "]")
		if end < 0 || net.ParseIP(h[1:end]) == nil || strings.Contains(h[1:end], "%") {
			return errNotBracketedIPv6
		}
		rest := h[end+1:]
		if rest == "" {
			return nil
		}
		if !strings.HasPrefix(rest, ":") {
			return errNotHostPort
		}
		return validPort(rest[1:])
	}
	name := h
	if strings.Contains(h, ":") {
		host, port, err := net.SplitHostPort(h)
		if err != nil {
			return errNotHostPortIPv6
		}
		if err := validPort(port); err != nil {
			return err
		}
		name = host
	}
	if name == "" {
		return errNoHostName
	}
	for _, r := range name {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_'
		if !ok {
			return fmt.Errorf("%w %q", errInvalidChar, r)
		}
	}
	return nil
}

func validPort(p string) error {
	if _, err := parsePositive(p, 65535); err != nil {
		return fmt.Errorf("port %w", err)
	}
	return nil
}

func applyUserHeader(c *Config) error {
	if len(c.TrustedProxies) == 0 {
		if c.UserHeader != "" {
			return fmt.Errorf("YTDLPARR_USER_HEADER: %w", errHeaderNoProxies)
		}
		return nil
	}
	if c.UserHeader == "" {
		c.UserHeader = defaultUserHdr
	}
	return nil
}

func parseTrustedProxies(v string) ([]string, error) {
	if v == "" {
		return nil, nil
	}
	var out []string
	for raw := range strings.SplitSeq(v, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		p, err := parseTrustedProxy(entry)
		if err != nil {
			return nil, fmt.Errorf("%q %w", entry, err)
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, errSetButEmpty
	}
	return out, nil
}

func parseTrustedProxy(entry string) (string, error) {
	if strings.Contains(entry, "/") {
		if _, err := netip.ParsePrefix(entry); err == nil {
			return "", errProxyRange
		}
		return "", errNotProxyName
	}
	if strings.Contains(entry, "%") {
		return "", errProxyZone
	}
	if a, err := netip.ParseAddr(entry); err == nil {
		switch {
		case a.Is4In6():
			return "", errProxyMapped
		case a.IsUnspecified(), a.IsMulticast():
			return "", errProxyNotUnicast
		case a.IsLinkLocalUnicast():
			return "", errProxyLinkLocal
		}
		return a.String(), nil
	}
	name := strings.ToLower(entry)
	for _, r := range name {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_'
		if !ok {
			return "", errNotProxyName
		}
	}
	return name, nil
}

func parseUserHeader(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if strings.Contains(v, "_") {
		return "", fmt.Errorf("%q %w", v, errHeaderUnderscore)
	}
	for _, r := range v {
		if !isTokenChar(r) {
			return "", fmt.Errorf("%q %w", v, errNotHeaderName)
		}
	}
	name := textproto.CanonicalMIMEHeaderKey(v)
	if slices.Contains(reservedHeaders, name) {
		return "", fmt.Errorf("%q %w", v, errHeaderReserved)
	}
	return name, nil
}

func isTokenChar(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^`|~", r)
}
