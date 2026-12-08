package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	trustedProxiesEnv = "YTDLPARR_TRUSTED_PROXIES"
	userHeaderEnv     = "YTDLPARR_USER_HEADER"
)

func TestLoadTrustedProxiesAccepted(t *testing.T) {
	for v, want := range map[string][]string{
		"caddy":                         {"caddy"},
		"Caddy, auth.lan":               {"caddy", "auth.lan"},
		"caddy,,authelia_proxy":         {"caddy", "authelia_proxy"},
		"172.18.0.5":                    {"172.18.0.5"},
		"fd00::5":                       {"fd00::5"},
		"FD00:0:0::5":                   {"fd00::5"},
		"caddy, 10.0.0.2, 2001:db8::10": {"caddy", "10.0.0.2", "2001:db8::10"},
	} {
		t.Run(v, func(t *testing.T) {
			c, err := Load(nil, anyHost(map[string]string{trustedProxiesEnv: v}))
			require.NoError(t, err)
			assert.Equal(t, want, c.TrustedProxies)
			assert.Equal(t, "Remote-User", c.UserHeader, "the default header applies once the proxies are set")
		})
	}
}

func TestLoadTrustedProxiesRefused(t *testing.T) {
	for _, tt := range []struct{ name, env, flag string }{
		{"an IPv4 range", "172.18.0.0/16", ""},
		{"an IPv6 range", "fd00::/8", ""},
		{"a single-address range", "10.0.0.2/32", ""},
		{"an IPv4-mapped IPv6 address", "::ffff:10.0.0.2", ""},
		{"unspecified IPv4", "0.0.0.0", ""},
		{"unspecified IPv6", "::", ""},
		{"multicast IPv4", "224.0.0.1", ""},
		{"multicast IPv6", "ff02::1", ""},
		{"a zone", "fe80::1%eth0", ""},
		{"link-local IPv4", "169.254.10.1", ""},
		{"link-local IPv6", "fe80::1", ""},
		{"link-local IPv6 at the range's end", "febf::1", ""},
		{"a port", "caddy:443", ""},
		{"a URL", "http://caddy", ""},
		{"a space inside", "my proxy", ""},
		{"a wildcard", "*", ""},
		{"only commas", " , ,", ""},
		{"only spaces", "   ", ""},
		{"an empty flag", "", "--trusted-proxies="},
		{"one bad entry among good ones", "caddy, 10.0.0.0/8", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{}
			if tt.env != "" {
				env[trustedProxiesEnv] = tt.env
			}
			var args []string
			if tt.flag != "" {
				args = []string{tt.flag}
			}
			_, err := Load(args, anyHost(env))
			require.Error(t, err)
			assert.ErrorContains(t, err, trustedProxiesEnv)
		})
	}
}

func TestLoadTrustedProxiesNamesALinkLocalRefusal(t *testing.T) {
	_, err := Load(nil, anyHost(map[string]string{trustedProxiesEnv: "169.254.10.1"}))
	assert.ErrorContains(t, err, `"169.254.10.1" is a link-local address`)
}

func TestLoadUserHeader(t *testing.T) {
	for v, want := range map[string]string{
		"Remote-User":          "Remote-User",
		"x-authentik-username": "X-Authentik-Username",
		"X-Forwarded-User":     "X-Forwarded-User",
		"X-Auth-Request-User":  "X-Auth-Request-User",
	} {
		t.Run(v, func(t *testing.T) {
			c, err := Load(nil, anyHost(map[string]string{trustedProxiesEnv: "caddy", userHeaderEnv: v}))
			require.NoError(t, err)
			assert.Equal(t, want, c.UserHeader)
		})
	}
}

func TestLoadUserHeaderRefused(t *testing.T) {
	for _, tt := range []struct{ name, env, flag string }{
		{"an underscore", "Remote_User", ""},
		{"Host", "Host", ""},
		{"Cookie", "cookie", ""},
		{"Authorization", "AUTHORIZATION", ""},
		{"Connection", "Connection", ""},
		{"Content-Length", "content-length", ""},
		{"Content-Type", "Content-Type", ""},
		{"Transfer-Encoding", "Transfer-Encoding", ""},
		{"a space", "Remote User", ""},
		{"a colon", "Remote-User:", ""},
		{"non-ASCII", "Remote-Üser", ""},
		{"an empty flag", "", "--user-header="},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{trustedProxiesEnv: "caddy"}
			if tt.env != "" {
				env[userHeaderEnv] = tt.env
			}
			var args []string
			if tt.flag != "" {
				args = []string{tt.flag}
			}
			_, err := Load(args, anyHost(env))
			require.Error(t, err)
			assert.ErrorContains(t, err, userHeaderEnv)
		})
	}
}

func TestLoadUserHeaderNeedsTrustedProxies(t *testing.T) {
	_, err := Load(nil, anyHost(map[string]string{userHeaderEnv: "Remote-User"}))
	require.ErrorContains(t, err, userHeaderEnv)
	require.ErrorContains(t, err, trustedProxiesEnv)

	_, err = Load([]string{"--user-header=X-Forwarded-User"}, anyHost(nil))
	require.ErrorContains(t, err, userHeaderEnv)
}

func TestLoadIdentityOffByDefault(t *testing.T) {
	c, err := Load(nil, anyHost(nil))
	require.NoError(t, err)
	assert.Empty(t, c.TrustedProxies)
	assert.Empty(t, c.UserHeader)
}

func TestLoadIdentityFromFlags(t *testing.T) {
	c, err := Load([]string{"--trusted-proxies=caddy", "--user-header=X-Forwarded-User"}, anyHost(nil))
	require.NoError(t, err)
	assert.Equal(t, []string{"caddy"}, c.TrustedProxies)
	assert.Equal(t, "X-Forwarded-User", c.UserHeader)
}

func TestIdentitySettingsAreLogged(t *testing.T) {
	c, err := Load(nil, anyHost(map[string]string{trustedProxiesEnv: "caddy,10.0.0.2"}))
	require.NoError(t, err)
	var b strings.Builder
	slog.New(slog.NewTextHandler(&b, nil)).InfoContext(t.Context(), "starting", slog.Any(logKeyConfig, c))
	assert.Contains(t, b.String(), "cfg.trusted_proxies=caddy,10.0.0.2")
	assert.Contains(t, b.String(), "cfg.user_header=Remote-User")
}

func TestUsageListsIdentitySettings(t *testing.T) {
	var b strings.Builder
	Usage(&b)
	assert.Contains(t, b.String(), trustedProxiesEnv)
	assert.Contains(t, b.String(), userHeaderEnv)
}

func TestProxyResolveTiming(t *testing.T) {
	assert.Equal(t, 30*time.Second, DefaultTimings().ProxyResolve)
}

func TestProxyLookupEndsBeforeTheNextRefresh(t *testing.T) {
	d := DefaultTimings()
	assert.Positive(t, d.ProxyLookup)
	assert.Less(t, d.ProxyLookup, d.ProxyResolve)
}
