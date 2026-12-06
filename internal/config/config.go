package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"strings"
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
)

type Config struct {
	Port              int
	DataDir           string
	VideoDir          string
	AudioDir          string
	VideoTemplate     string
	AudioTemplate     string
	RestrictFilenames bool
	MaxConcurrent     int
	AllowedHosts      []string
}

const envPrefix = "YTDLPARR_"

const defaultTemplate = "%(title)s [%(id)s].%(ext)s"

type setting struct {
	env   string
	def   string
	usage string
	bool  bool
	apply func(c *Config, v string) error
}

var settings = []setting{
	{
		env: "YTDLPARR_PORT", def: "8080", usage: "HTTP port, on all interfaces",
		apply: func(c *Config, v string) (err error) {
			c.Port, err = parseInt(v, 1, 65535)
			return err
		},
	},
	{
		env: "YTDLPARR_DATA_DIR", def: "/data", usage: "folder for staging and caches",
		apply: func(c *Config, v string) (err error) {
			c.DataDir, err = parseDir(v, true)
			return err
		},
	},
	{
		env: "YTDLPARR_VIDEO_DIR", usage: "save folder for video; empty disables saving video",
		apply: func(c *Config, v string) (err error) {
			c.VideoDir, err = parseDir(v, false)
			return err
		},
	},
	{
		env: "YTDLPARR_AUDIO_DIR", usage: "save folder for audio; empty disables saving audio",
		apply: func(c *Config, v string) (err error) {
			c.AudioDir, err = parseDir(v, false)
			return err
		},
	},
	{
		env: "YTDLPARR_VIDEO_TEMPLATE", def: defaultTemplate, usage: "yt-dlp output template for video",
		apply: func(c *Config, v string) error {
			c.VideoTemplate = v
			return ValidateTemplate(v)
		},
	},
	{
		env: "YTDLPARR_AUDIO_TEMPLATE", def: defaultTemplate, usage: "yt-dlp output template for audio",
		apply: func(c *Config, v string) error {
			c.AudioTemplate = v
			return ValidateTemplate(v)
		},
	},
	{
		env: "YTDLPARR_RESTRICT_FILENAMES", def: "false", bool: true, usage: "pass --restrict-filenames to yt-dlp",
		apply: func(c *Config, v string) (err error) {
			c.RestrictFilenames, err = strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("%q %w", v, errNotBool)
			}
			return nil
		},
	},
	{
		env: "YTDLPARR_MAX_CONCURRENT", def: "2", usage: "jobs running at once",
		apply: func(c *Config, v string) (err error) {
			c.MaxConcurrent, err = parseInt(v, 1, 1000)
			return err
		},
	},
	{
		env: "YTDLPARR_ALLOWED_HOSTS", usage: "comma-separated Host values accepted; empty accepts any",
		apply: func(c *Config, v string) (err error) {
			c.AllowedHosts, err = parseAllowedHosts(v)
			return err
		},
	},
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

	var c Config
	var errs []error
	for i, s := range settings {
		v := s.def
		switch {
		case vals[i].set:
			v = vals[i].s
		case getenv(s.env) != "":
			v = getenv(s.env)
		}
		if err := s.apply(&c, v); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s.env, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return c, nil
}

func parseInt(v string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("%q %w", v, errNotWholeNumber)
	}
	if n < lo || n > hi {
		return 0, fmt.Errorf("%d %w %d to %d", n, errOutside, lo, hi)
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
		if err := validHost(h); err != nil {
			return nil, fmt.Errorf("%q: %w", h, err)
		}
		hosts = append(hosts, h)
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
	if _, err := parseInt(p, 1, 65535); err != nil {
		return fmt.Errorf("port %w", err)
	}
	return nil
}
