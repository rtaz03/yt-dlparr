package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const lookupNetwork = "ip"

var errNoAddresses = errors.New("httpapi: the name resolved to no addresses")

type LookupNetIP func(ctx context.Context, network, host string) ([]netip.Addr, error)

type TrustedProxies struct {
	names  []string
	fixed  []netip.Addr
	lookup LookupNetIP
	log    *slog.Logger

	mu       sync.RWMutex
	resolved map[string][]netip.Addr
	failing  map[string]bool
	trusted  map[netip.Addr]bool
}

func NewTrustedProxies(entries []string, lookup LookupNetIP, log *slog.Logger) *TrustedProxies {
	if log == nil {
		log = discardLogger()
	}
	t := &TrustedProxies{lookup: lookup, log: log, resolved: map[string][]netip.Addr{}, failing: map[string]bool{}}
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
	found, err := t.lookup(ctx, lookupNetwork, name)
	if err != nil {
		return nil, err
	}
	addrs := make([]netip.Addr, 0, len(found))
	for _, a := range found {
		if a.IsValid() {
			addrs = append(addrs, a.Unmap())
		}
	}
	if len(addrs) == 0 {
		return nil, errNoAddresses
	}
	return addrs, nil
}

func (t *TrustedProxies) record(ctx context.Context, name string, addrs []netip.Addr, err error) {
	t.mu.Lock()
	wasFailing := t.failing[name]
	if err == nil {
		t.resolved[name] = addrs
		t.failing[name] = false
		t.rebuildLocked()
	} else {
		t.failing[name] = true
	}
	t.mu.Unlock()

	switch {
	case err != nil && !wasFailing:
		t.log.WarnContext(ctx, "trusted proxy lookup failed", slog.String(logattr.Host, name), slog.Any(logattr.Err, err))
	case err == nil && wasFailing:
		t.log.InfoContext(ctx, "trusted proxy lookup recovered", slog.String(logattr.Host, name))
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
