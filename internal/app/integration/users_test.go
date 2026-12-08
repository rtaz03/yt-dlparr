package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/app"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const (
	trustedProxiesEnv = "YTDLPARR_TRUSTED_PROXIES"
	userHeader        = "Remote-User"
)

var errLookupDown = errors.New("lookup down")

type resolver struct {
	mu          sync.Mutex
	addrs       []netip.Addr
	err         error
	hosts       []string
	noDeadlines int
}

func (r *resolver) answer(addrs []netip.Addr, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addrs, r.err = addrs, err
}

func (r *resolver) lookup(ctx context.Context, _, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hosts = append(r.hosts, host)
	if _, ok := ctx.Deadline(); !ok {
		r.noDeadlines++
	}
	if host != "proxy.test." {
		return nil, errLookupDown
	}
	return r.addrs, r.err
}

func (r *resolver) seen() ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.hosts...), r.noDeadlines
}

type manualTicker struct {
	mu        sync.Mutex
	ticks     chan time.Time
	intervals []time.Duration
	stopped   bool
}

func (m *manualTicker) start(d time.Duration) (<-chan time.Time, func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.intervals = append(m.intervals, d)
	return m.ticks, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.stopped = true
	}
}

func (m *manualTicker) state() ([]time.Duration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]time.Duration(nil), m.intervals...), m.stopped
}

func TestTrustedProxyNamesAreResolvedAgainOnTheTicker(t *testing.T) {
	res := &resolver{}
	res.answer(nil, errLookupDown)
	tick := &manualTicker{ticks: make(chan time.Time)}
	in := start(t, newFolders(t), map[string]string{trustedProxiesEnv: "proxy.test"}, func(e *app.Env) {
		e.LookupNetIP = res.lookup
		e.NewTicker = tick.start
	})
	in.header = map[string]string{userHeader: "alice"}

	r, err := in.get(t, "/api/jobs")
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, r.status, "a name never resolved trusts nothing")
	failed := in.logs.Find("trusted proxy lookup failed")
	require.Len(t, failed, 1)
	assert.Equal(t, "proxy.test", failed[0].Attrs[logattr.Host])

	res.answer([]netip.Addr{netip.MustParseAddr("192.0.2.10")}, nil)
	tick.ticks <- time.Time{}
	require.Eventually(t, func() bool { return len(in.logs.Find("trusted proxy lookup recovered")) == 1 }, 10*time.Second, 20*time.Millisecond)

	res.answer([]netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	tick.ticks <- time.Time{}
	tick.ticks <- time.Time{}
	require.Eventually(t, func() bool { return len(in.logs.Find("trusted proxy lookup failed")) == 2 }, 10*time.Second, 20*time.Millisecond,
		"a loopback answer is not a usable proxy address")
	r, err = in.get(t, "/api/jobs")
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, r.status)

	in.shutdown(t)
	intervals, stopped := tick.state()
	assert.Contains(t, intervals, 30*time.Second)
	assert.True(t, stopped)
	hosts, noDeadlines := res.seen()
	assert.Equal(t, []string{"proxy.test.", "proxy.test.", "proxy.test.", "proxy.test."}, hosts, "lookups are rooted, so no search domain is tried")
	assert.Zero(t, noDeadlines, "every lookup has a deadline")
}

func TestUsersOwnTheirJobsThroughTheApp(t *testing.T) {
	f := newFolders(t)
	in := start(t, f, map[string]string{trustedProxiesEnv: "127.0.0.1", "YTDLPARR_LOG_LEVEL": "debug"})
	in.header = map[string]string{userHeader: "alice"}
	j := in.create(t, "https://fixtures.invalid/audio", false)
	in.waitState(t, j.ID, "completed")

	r, err := in.get(t, "/api/info")
	require.NoError(t, err)
	var info struct {
		User *string `json:"user"`
	}
	require.NoError(t, json.Unmarshal(r.body, &info))
	require.NotNil(t, info.User)
	assert.Equal(t, "alice", *info.User)

	in.header = map[string]string{userHeader: "bob"}
	r, err = in.get(t, "/api/jobs/"+j.ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, r.status)
	in.header = nil
	r, err = in.get(t, "/api/jobs")
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, r.status)
	in.shutdown(t)

	starting := in.logs.Find("starting")
	require.Len(t, starting, 1)
	assert.Equal(t, "127.0.0.1", starting[0].Attrs["config.trusted_proxies"])
	assert.Equal(t, userHeader, starting[0].Attrs["config.user_header"])
	for _, msg := range []string{"job created", "job started", "yt-dlp argv", "job completed"} {
		recs := in.logs.FindWith(msg, logattr.JobID, j.ID)
		require.Len(t, recs, 1, msg)
		assert.Equal(t, "alice", recs[0].Attrs[logattr.User], msg)
	}
	assert.NotEmpty(t, in.logs.FindWith("request", logattr.User, "alice"))
	refused := in.logs.FindWith("request refused", logattr.Reason, "user")
	require.Len(t, refused, 1)
	assert.Equal(t, "missing", refused[0].Attrs[logattr.Detail])
	assert.Equal(t, "127.0.0.1", refused[0].Attrs[logattr.Peer])

	stored := storedJobs(t, f)
	assert.Equal(t, "alice", stored[j.ID].Owner, "the owner is stored")
}

func TestWithUsersOffNothingNamesAUser(t *testing.T) {
	in := start(t, newFolders(t), nil)
	in.header = map[string]string{userHeader: "alice"}
	j := in.create(t, "https://fixtures.invalid/audio", false)
	in.waitState(t, j.ID, "completed")
	r, err := in.get(t, "/api/info")
	require.NoError(t, err)
	assert.Contains(t, string(r.body), `"user":null`)
	in.header = map[string]string{userHeader: "bob"}
	r, err = in.get(t, "/api/jobs/"+j.ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, r.status)
	in.shutdown(t)

	for _, rec := range in.logs.Records() {
		assert.NotContains(t, rec.Attrs, logattr.User, rec.String())
	}
	starting := in.logs.Find("starting")
	require.Len(t, starting, 1)
	assert.Empty(t, starting[0].Attrs["config.trusted_proxies"])
	assert.Empty(t, starting[0].Attrs["config.user_header"])
}
