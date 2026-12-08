package jobs_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

var (
	owner = jobs.Viewer{User: "owner"}
	other = jobs.Viewer{User: "other"}
)

func (h *harness) createAs(t *testing.T, v jobs.Viewer, o ytdlp.Options) jobs.Job {
	t.Helper()
	j, err := h.m.Create(t.Context(), v, testURL, o, "")
	require.NoError(t, err)
	return j
}

func (h *harness) subscribeAs(t *testing.T, v jobs.Viewer) <-chan jobs.Event {
	t.Helper()
	ch, stop := h.m.Subscribe(v)
	t.Cleanup(stop)
	return ch
}

func gated(gate <-chan struct{}) runnerFunc {
	inner := succeed()
	return func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		select {
		case <-gate:
		case <-ctx.Done():
			return ytdlp.Result{ExitCode: -1, Err: ctx.Err()}
		}
		return inner(ctx, argv, on)
	}
}

func TestViewerSees(t *testing.T) {
	cases := []struct {
		name  string
		v     jobs.Viewer
		owner string
		want  bool
	}{
		{"anyone sees an owned job", jobs.Anyone, "owner", true},
		{"anyone sees an ownerless job", jobs.Anyone, "", true},
		{"the zero viewer sees no owned job", jobs.Viewer{}, "owner", false},
		{"the zero viewer sees no ownerless job", jobs.Viewer{}, "", false},
		{"the owner sees their job", owner, "owner", true},
		{"another user sees nothing", other, "owner", false},
		{"a user sees no ownerless job", owner, "", false},
		{"names compare exactly", jobs.Viewer{User: "Owner"}, "owner", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, c.v.Sees(c.owner))
		})
	}
}

func TestCreateRecordsTheViewerAsOwner(t *testing.T) {
	h := newHarness(t, succeed())
	mine := h.createAs(t, owner, audioOptions())
	anyone := h.createAs(t, jobs.Anyone, audioOptions())
	assert.Equal(t, "owner", mine.Owner)
	assert.Empty(t, anyone.Owner)
	h.waitTerminal(t, mine.ID)
	h.waitTerminal(t, anyone.ID)

	require.NoError(t, h.m.Shutdown(t.Context()))
	stored, err := h.store.Get(t.Context(), mine.ID)
	require.NoError(t, err)
	assert.Equal(t, "owner", stored.Owner, "every write keeps the owner")
}

func TestAnotherUsersJobIsNotFound(t *testing.T) {
	gate := make(chan struct{})
	h := newHarness(t, gated(gate))
	ctx := t.Context()
	j := h.createAs(t, owner, browserOnlyOptions())
	h.wait(t, j.ID, inState(jobs.StateRunning))

	for _, v := range []jobs.Viewer{other, {}} {
		_, err := h.m.Get(ctx, v, j.ID)
		require.ErrorIs(t, err, jobs.ErrNotFound)
		_, err = h.m.Cancel(ctx, v, j.ID)
		require.ErrorIs(t, err, jobs.ErrNotFound, "cancel of a running job")
	}
	running, err := h.m.Get(ctx, owner, j.ID)
	require.NoError(t, err)
	assert.Equal(t, jobs.StateRunning, running.State, "another user's cancel leaves the job running")

	close(gate)
	done := h.wait(t, j.ID, inState(jobs.StateCompleted))
	require.Len(t, done.Files, 1)
	fileID := done.Files[0].ID
	require.NoError(t, os.Remove(filepath.Join(h.stagingDir, j.ID, done.Files[0].StagedPath)))

	_, err = h.m.FilePath(ctx, owner, j.ID, fileID)
	require.ErrorIs(t, err, jobs.ErrMissing, "the owner learns the file is gone")
	_, err = h.m.Cancel(ctx, owner, j.ID)
	require.ErrorIs(t, err, jobs.ErrConflict)

	for _, v := range []jobs.Viewer{other, {}} {
		_, err = h.m.FilePath(ctx, v, j.ID, fileID)
		require.ErrorIs(t, err, jobs.ErrNotFound, "visibility comes before the missing file")
		_, err = h.m.Cancel(ctx, v, j.ID)
		require.ErrorIs(t, err, jobs.ErrNotFound, "cancel of a finished job is not a conflict")
		require.ErrorIs(t, h.m.Delete(ctx, v, j.ID), jobs.ErrNotFound)
	}

	_, err = h.m.Get(ctx, owner, j.ID)
	require.NoError(t, err, "another user's delete leaves the job")
	assert.DirExists(t, filepath.Join(h.stagingDir, j.ID), "another user's delete leaves the staging folder")
	assert.NotContains(t, h.stager.removedIDs(), j.ID)
	_, err = h.store.Get(ctx, j.ID)
	require.NoError(t, err)

	require.NoError(t, h.m.Delete(ctx, owner, j.ID))
	_, err = h.m.Get(ctx, jobs.Anyone, j.ID)
	require.ErrorIs(t, err, jobs.ErrNotFound)
}

func TestListShowsOnlyTheViewersJobsNewestFirst(t *testing.T) {
	h := newHarness(t, returning(ytdlp.Result{ExitCode: 1}))
	a := h.createAs(t, owner, audioOptions()).ID
	b := h.createAs(t, other, audioOptions()).ID
	c := h.createAs(t, owner, audioOptions()).ID
	d := h.createAs(t, jobs.Anyone, audioOptions()).ID

	ids := func(v jobs.Viewer) []string {
		var out []string
		for _, j := range h.m.List(t.Context(), v) {
			out = append(out, j.ID)
		}
		return out
	}
	assert.Equal(t, []string{c, a}, ids(owner))
	assert.Equal(t, []string{b}, ids(other))
	assert.Empty(t, ids(jobs.Viewer{}))
	assert.Equal(t, []string{d, c, b, a}, ids(jobs.Anyone))
}

func TestEventsReachOnlyViewersWhoSeeTheJob(t *testing.T) {
	h := newHarness(t, succeed())
	mine := h.subscribeAs(t, owner)
	theirs := h.subscribeAs(t, other)
	all := h.subscribeAs(t, jobs.Anyone)
	nobody := h.subscribeAs(t, jobs.Viewer{})

	id := h.createAs(t, owner, audioOptions()).ID
	h.waitTerminal(t, id)
	require.NoError(t, h.m.Delete(t.Context(), owner, id))

	for _, ch := range []<-chan jobs.Event{mine, all} {
		kinds := map[jobs.EventKind]int{}
		for {
			ev := nextEvent(t, ch)
			assert.Equal(t, "owner", ev.Owner)
			kinds[ev.Kind]++
			if ev.Kind == jobs.EventRemoved {
				break
			}
		}
		assert.Positive(t, kinds[jobs.EventJob])
		assert.Positive(t, kinds[jobs.EventProgress])
		assert.Equal(t, 1, kinds[jobs.EventRemoved])
	}

	theirID := h.createAs(t, other, audioOptions()).ID
	ev := nextEvent(t, theirs)
	require.Equal(t, jobs.EventJob, ev.Kind, "the first event another user sees is their own job")
	assert.Equal(t, theirID, ev.Job.ID)
	assert.Equal(t, "other", ev.Owner)
	h.waitTerminal(t, theirID)
	select {
	case ev, ok := <-nobody:
		assert.False(t, ok, "the zero viewer got %+v", ev)
	default:
	}
}

func TestAStreamIsNotDroppedForEventsItCannotSee(t *testing.T) {
	h := newHarness(t, returning(ytdlp.Result{ExitCode: 1}))
	theirs := h.subscribeAs(t, other)
	var last string
	for range 80 {
		last = h.createAs(t, owner, audioOptions()).ID
		h.waitTerminal(t, last)
	}

	theirID := h.createAs(t, other, audioOptions()).ID
	ev := nextEvent(t, theirs)
	require.Equal(t, jobs.EventJob, ev.Kind)
	assert.Equal(t, theirID, ev.Job.ID)
}

func TestRecoveryKeepsTheOwner(t *testing.T) {
	base := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	queued := seed("queued", base, jobs.StateQueued)
	queued.Owner = "owner"
	crashed := seed("crashed", base.Add(time.Minute), jobs.StateRunning)
	crashed.Owner = "owner"
	mem := jobstore.NewMemory()
	for _, r := range []jobs.Record{queued, crashed} {
		require.NoError(t, mem.Put(t.Context(), r))
	}
	gate := make(chan struct{})
	h := newHarness(t, gated(gate), func(d *jobs.Deps) { d.Store = mem })

	for _, id := range []string{"queued", "crashed"} {
		j, err := h.m.Get(t.Context(), owner, id)
		require.NoError(t, err)
		assert.Equal(t, "owner", j.Owner)
		_, err = h.m.Get(t.Context(), other, id)
		require.ErrorIs(t, err, jobs.ErrNotFound)
	}
	close(gate)
	h.waitTerminal(t, "crashed")
	h.waitTerminal(t, "queued")
	require.NoError(t, h.m.Shutdown(t.Context()))
	for _, id := range []string{"queued", "crashed"} {
		stored, err := mem.Get(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "owner", stored.Owner)
	}
}

func TestAnOwnerlessRecordExpiresThroughTheTTL(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	rec := finished(seed("ownerless", now.Add(-time.Hour), jobs.StateCompleted), now, time.Hour)
	mem := jobstore.NewMemory()
	require.NoError(t, mem.Put(t.Context(), rec))
	h := newHarness(t, succeed(), func(d *jobs.Deps) { d.Store = mem })

	_, err := h.m.Get(t.Context(), owner, rec.ID)
	require.ErrorIs(t, err, jobs.ErrNotFound, "no user sees an ownerless job")
	all := h.subscribeAs(t, jobs.Anyone)
	h.clock.Advance(2 * time.Hour)
	h.ticks <- time.Time{}

	assert.Equal(t, jobs.Event{Kind: jobs.EventRemoved, RemovedID: rec.ID}, nextEvent(t, all))
	require.NoError(t, h.m.Shutdown(t.Context()))
	_, err = mem.Get(t.Context(), rec.ID)
	require.ErrorIs(t, err, jobs.ErrNotFound)
}
