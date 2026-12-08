package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

var errNoSuchHost = errors.New("no such host")

type fakeResolver struct {
	mu      sync.Mutex
	answers map[string][]netip.Addr
	errs    map[string]error
	calls   []string
}

func (f *fakeResolver) set(name string, addrs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[name] = nil
	delete(f.errs, name)
	for _, a := range addrs {
		f.answers[name] = append(f.answers[name], netip.MustParseAddr(a))
	}
}

func (f *fakeResolver) fail(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errs[name] = errNoSuchHost
}

func (f *fakeResolver) lookup(_ context.Context, network, host string) ([]netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, network+" "+host)
	if err := f.errs[host]; err != nil {
		return nil, err
	}
	return f.answers[host], nil
}

func newFakeResolver() *fakeResolver {
	return &fakeResolver{answers: map[string][]netip.Addr{}, errs: map[string]error{}}
}

func addr(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestTrustedProxiesLiteralsNeedNoLookup(t *testing.T) {
	res := newFakeResolver()
	p := NewTrustedProxies([]string{"192.0.2.1", "2001:db8::1"}, res.lookup, nil)
	assert.True(t, p.Contains(addr("192.0.2.1")))
	assert.True(t, p.Contains(addr("2001:db8::1")))
	assert.False(t, p.Contains(addr("192.0.2.2")))
	p.Refresh(t.Context())
	assert.Empty(t, res.calls)
	assert.True(t, p.Contains(addr("192.0.2.1")))
}

func TestTrustedProxiesNameNeverResolvedTrustsNothing(t *testing.T) {
	res := newFakeResolver()
	res.fail("caddy")
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, nil)
	assert.False(t, p.Contains(addr("172.18.0.5")), "before the first refresh")
	p.Refresh(t.Context())
	assert.False(t, p.Contains(addr("172.18.0.5")))
	assert.False(t, p.Contains(netip.Addr{}))
}

func TestTrustedProxiesRefreshPicksUpANewAddress(t *testing.T) {
	res := newFakeResolver()
	res.set("caddy", "172.18.0.5")
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, nil)
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
	assert.Equal(t, []string{"ip caddy"}, res.calls)

	res.set("caddy", "172.18.0.9")
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.9")))
	assert.False(t, p.Contains(addr("172.18.0.5")), "the recreated container's old address is no longer trusted")
}

func TestTrustedProxiesUnmapsResolvedAddresses(t *testing.T) {
	res := newFakeResolver()
	res.set("caddy", "::ffff:172.18.0.5")
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, nil)
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
}

func TestTrustedProxiesFailedLookupKeepsTheLastAddresses(t *testing.T) {
	logs := &testutil.LogCapture{}
	res := newFakeResolver()
	res.set("caddy", "172.18.0.5")
	res.set("auth", "172.18.0.6")
	p := NewTrustedProxies([]string{"caddy", "auth"}, res.lookup, slog.New(logs))
	p.Refresh(t.Context())

	res.fail("caddy")
	p.Refresh(t.Context())
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
	assert.True(t, p.Contains(addr("172.18.0.6")))

	failed := logs.Find("trusted proxy lookup failed")
	require.Len(t, failed, 1, "once per change, not per refresh")
	assert.Equal(t, slog.LevelWarn, failed[0].Level)
	assert.Equal(t, "caddy", failed[0].Attrs[logattr.Host])
	assert.Contains(t, failed[0].Attrs, logattr.Err)

	res.set("caddy", "172.18.0.7")
	p.Refresh(t.Context())
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.7")))
	assert.False(t, p.Contains(addr("172.18.0.5")))
	recovered := logs.Find("trusted proxy lookup recovered")
	require.Len(t, recovered, 1)
	assert.Equal(t, slog.LevelInfo, recovered[0].Level)
	assert.Equal(t, "caddy", recovered[0].Attrs[logattr.Host])

	res.fail("caddy")
	p.Refresh(t.Context())
	assert.Len(t, logs.Find("trusted proxy lookup failed"), 2, "a new failure after a recovery logs again")
}

func TestTrustedProxiesEmptyAnswerKeepsTheLastAddresses(t *testing.T) {
	res := newFakeResolver()
	res.set("caddy", "172.18.0.5")
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, nil)
	p.Refresh(t.Context())
	res.set("caddy")
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
}

func TestTrustedProxiesNilTrustsNothing(t *testing.T) {
	var p *TrustedProxies
	assert.False(t, p.Contains(addr("127.0.0.1")))
}
