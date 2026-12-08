package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	lookupNetwork  = "ip"
	staleRefreshes = 10
)

var errNoAddresses = errors.New("httpapi: the name resolved to no usable addresses")

type LookupNetIP func(ctx context.Context, network, host string) ([]netip.Addr, error)

type TrustedProxies struct {
	names   []string
	fixed   []netip.Addr
	lookup  LookupNetIP
	timeout time.Duration
	log     *slog.Logger

	mu       sync.RWMutex
	resolved map[string][]netip.Addr
	failures map[string]int
	trusted  map[netip.Addr]bool
}

func NewTrustedProxies(entries []string, lookup LookupNetIP, timeout time.Duration, log *slog.Logger) *TrustedProxies {
	if log == nil {
		log = discardLogger()
	}
	t := &TrustedProxies{lookup: lookup, timeout: timeout, log: log, resolved: map[string][]netip.Addr{}, failures: map[string]int{}}
	for _, e := range entries {
		if a, err := netip.ParseAddr(e); err == nil {
			t.fixed = append(t.fixed, a.Unmap())
			continue
		}
		t.names = append(t.names, e)
	}
	t.rebuildLocked()
	return t
}

func (t *TrustedProxies) Contains(a netip.Addr) bool {
	if t == nil || !a.IsValid() {
		return false
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.trusted[a]
}

func (t *TrustedProxies) Refresh(ctx context.Context) {
	if t == nil || len(t.names) == 0 || t.lookup == nil {
		return
	}
	for _, name := range t.names {
		addrs, err := t.resolve(ctx, name)
		if ctx.Err() != nil {
			return
		}
		t.record(ctx, name, addrs, err)
	}
}

func (t *TrustedProxies) resolve(ctx context.Context, name string) ([]netip.Addr, error) {
	if t.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, t.timeout)
		defer cancel()
	}
	found, err := t.lookup(ctx, lookupNetwork, rooted(name))
	if err != nil {
		return nil, err
	}
	addrs := make([]netip.Addr, 0, len(found))
	for _, a := range found {
		if a = a.Unmap(); usableProxyAddr(a) {
			addrs = append(addrs, a)
		}
	}
	if len(addrs) == 0 {
		return nil, errNoAddresses
	}
	return addrs, nil
}

func rooted(name string) string {
	if strings.HasSuffix(name, ".") {
		return name
	}
	return name + "."
}

func usableProxyAddr(a netip.Addr) bool {
	return a.IsValid() && !a.IsLoopback() && !a.IsUnspecified() && !a.IsMulticast() &&
		!a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast()
}

func (t *TrustedProxies) record(ctx context.Context, name string, addrs []netip.Addr, err error) {
	t.mu.Lock()
	failures := t.failures[name]
	dropped := false
	if err == nil {
		t.resolved[name] = addrs
		t.failures[name] = 0
		t.rebuildLocked()
	} else {
		t.failures[name] = failures + 1
		if _, held := t.resolved[name]; held && failures+1 >= staleRefreshes {
			delete(t.resolved, name)
			t.rebuildLocked()
			dropped = true
		}
	}
	t.mu.Unlock()

	host := slog.String(logattr.Host, name)
	switch {
	case err != nil && failures == 0:
		t.log.WarnContext(ctx, "trusted proxy lookup failed", host, slog.Any(logattr.Err, err))
	case err == nil && failures > 0:
		t.log.InfoContext(ctx, "trusted proxy lookup recovered", host)
	}
	if dropped {
		t.log.WarnContext(ctx, "trusted proxy addresses dropped", host)
	}
}

func (t *TrustedProxies) rebuildLocked() {
	trusted := make(map[netip.Addr]bool, len(t.fixed))
	for _, a := range t.fixed {
		trusted[a] = true
	}
	for _, addrs := range t.resolved {
		for _, a := range addrs {
			trusted[a] = true
		}
	}
	t.trusted = trusted
}
