package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	name := strings.TrimSuffix(host, ".")
	if err := f.errs[name]; err != nil {
		return nil, err
	}
	return f.answers[name], nil
}

func newFakeResolver() *fakeResolver {
	return &fakeResolver{answers: map[string][]netip.Addr{}, errs: map[string]error{}}
}

const testLookupTimeout = 5 * time.Second

func addr(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestTrustedProxiesLiteralsNeedNoLookup(t *testing.T) {
	res := newFakeResolver()
	p := NewTrustedProxies([]string{"192.0.2.1", "2001:db8::1"}, res.lookup, testLookupTimeout, nil)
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
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, testLookupTimeout, nil)
	assert.False(t, p.Contains(addr("172.18.0.5")), "before the first refresh")
	p.Refresh(t.Context())
	assert.False(t, p.Contains(addr("172.18.0.5")))
	assert.False(t, p.Contains(netip.Addr{}))
}

func TestTrustedProxiesRefreshPicksUpANewAddress(t *testing.T) {
	res := newFakeResolver()
	res.set("caddy", "172.18.0.5")
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, testLookupTimeout, nil)
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
	assert.Equal(t, []string{"ip caddy."}, res.calls)

	res.set("caddy", "172.18.0.9")
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.9")))
	assert.False(t, p.Contains(addr("172.18.0.5")), "the recreated container's old address is no longer trusted")
}

func TestTrustedProxiesUnmapsResolvedAddresses(t *testing.T) {
	res := newFakeResolver()
	res.set("caddy", "::ffff:172.18.0.5")
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, testLookupTimeout, nil)
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
}

func TestTrustedProxiesFailedLookupKeepsTheLastAddresses(t *testing.T) {
	logs := &testutil.LogCapture{}
	res := newFakeResolver()
	res.set("caddy", "172.18.0.5")
	res.set("auth", "172.18.0.6")
	p := NewTrustedProxies([]string{"caddy", "auth"}, res.lookup, testLookupTimeout, slog.New(logs))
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
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, testLookupTimeout, nil)
	p.Refresh(t.Context())
	res.set("caddy")
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
}

func TestTrustedProxiesNilTrustsNothing(t *testing.T) {
	var p *TrustedProxies
	assert.False(t, p.Contains(addr("127.0.0.1")))
}

func TestTrustedProxiesLookupsAreRooted(t *testing.T) {
	res := newFakeResolver()
	p := NewTrustedProxies([]string{"caddy", "auth.lan."}, res.lookup, testLookupTimeout, nil)
	p.Refresh(t.Context())
	assert.Equal(t, []string{"ip caddy.", "ip auth.lan."}, res.calls, "no search domain is tried")
}

func TestTrustedProxiesDropUnusableAnswers(t *testing.T) {
	unusable := []string{"127.0.0.1", "::1", "::ffff:127.0.0.1", "0.0.0.0", "::", "224.0.0.1", "ff05::1", "169.254.1.1", "fe80::1", "ff02::2"}
	res := newFakeResolver()
	res.set("caddy", append([]string{"172.18.0.5"}, unusable...)...)
	logs := &testutil.LogCapture{}
	p := NewTrustedProxies([]string{"caddy"}, res.lookup, testLookupTimeout, slog.New(logs))
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")))
	for _, a := range unusable {
		assert.False(t, p.Contains(addr(a).Unmap()), a)
	}
	assert.Empty(t, logs.Find("trusted proxy lookup failed"))

	res.set("caddy", unusable...)
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.5")), "an answer left empty is a failed lookup")
	require.Len(t, logs.Find("trusted proxy lookup failed"), 1)
}

func TestTrustedProxiesDropStaleAddresses(t *testing.T) {
	logs := &testutil.LogCapture{}
	res := newFakeResolver()
	res.set("caddy", "172.18.0.5")
	res.set("auth", "172.18.0.6")
	p := NewTrustedProxies([]string{"caddy", "auth", "192.0.2.1"}, res.lookup, testLookupTimeout, slog.New(logs))
	p.Refresh(t.Context())

	res.fail("caddy")
	for range staleRefreshes - 1 {
		p.Refresh(t.Context())
	}
	assert.True(t, p.Contains(addr("172.18.0.5")), "kept until the last allowed failure")
	assert.Empty(t, logs.Find("trusted proxy addresses dropped"))

	p.Refresh(t.Context())
	p.Refresh(t.Context())
	assert.False(t, p.Contains(addr("172.18.0.5")))
	assert.True(t, p.Contains(addr("172.18.0.6")), "other names keep their addresses")
	assert.True(t, p.Contains(addr("192.0.2.1")))
	dropped := logs.Find("trusted proxy addresses dropped")
	require.Len(t, dropped, 1)
	assert.Equal(t, slog.LevelWarn, dropped[0].Level)
	assert.Equal(t, "caddy", dropped[0].Attrs[logattr.Host])
	assert.Len(t, logs.Find("trusted proxy lookup failed"), 1)

	res.set("caddy", "172.18.0.7")
	p.Refresh(t.Context())
	assert.True(t, p.Contains(addr("172.18.0.7")))
	assert.Len(t, logs.Find("trusted proxy lookup recovered"), 1)

	res.fail("caddy")
	for range staleRefreshes - 1 {
		p.Refresh(t.Context())
	}
	assert.True(t, p.Contains(addr("172.18.0.7")), "a success resets the count")
}

func TestTrustedProxiesNeverResolvedNameLogsNoDrop(t *testing.T) {
	logs := &testutil.LogCapture{}
	res := newFakeResolver()
	res.fail("auth")
	p := NewTrustedProxies([]string{"auth"}, res.lookup, testLookupTimeout, slog.New(logs))
	for range staleRefreshes + 1 {
		p.Refresh(t.Context())
	}
	assert.Empty(t, logs.Find("trusted proxy addresses dropped"))
}

func TestTrustedProxiesLookupTimesOut(t *testing.T) {
	logs := &testutil.LogCapture{}
	blocking := func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	p := NewTrustedProxies([]string{"caddy"}, blocking, time.Millisecond, slog.New(logs))
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Refresh(t.Context())
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Refresh did not return after the lookup timed out")
	}
	failed := logs.Find("trusted proxy lookup failed")
	require.Len(t, failed, 1)
	assert.Equal(t, "caddy", failed[0].Attrs[logattr.Host])
}

func TestTrustedProxiesRefreshAndContainsRace(t *testing.T) {
	var n atomic.Int64
	answers := [][]netip.Addr{{addr("172.18.0.5")}, {addr("172.18.0.9")}}
	alternating := func(context.Context, string, string) ([]netip.Addr, error) {
		return answers[n.Add(1)%2], nil
	}
	p := NewTrustedProxies([]string{"caddy", "192.0.2.1"}, alternating, testLookupTimeout, nil)
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 200 {
			p.Refresh(t.Context())
		}
	})
	wg.Go(func() {
		for range 200 {
			p.Contains(addr("172.18.0.5"))
			assert.True(t, p.Contains(addr("192.0.2.1")))
		}
	})
	wg.Wait()
}
