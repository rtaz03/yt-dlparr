package jobs_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func testMeta() ytdlp.Meta {
	return ytdlp.Meta{Title: "Song", Uploader: "Band", DurationSeconds: new(754), Site: "YouTube"}
}

func TestMetaIsPublishedAndStoredOncePerJob(t *testing.T) {
	h := newHarness(t, runnerFunc(func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(ytdlp.MetaEvent{Meta: ytdlp.Meta{}})
		on(ytdlp.MetaEvent{Meta: testMeta()})
		on(ytdlp.MetaEvent{Meta: ytdlp.Meta{Title: "Second item"}})
		return succeed()(ctx, argv, on)
	}))
	events := h.subscribe(t)
	id := h.create(t, audioOptions()).ID
	j := h.waitTerminal(t, id)
	assert.Equal(t, testMeta(), j.Meta)

	var withMeta []jobs.Job
	for {
		ev := nextEvent(t, events)
		if ev.Kind != jobs.EventJob || ev.Job.ID != id {
			continue
		}
		if !ev.Job.Meta.IsZero() && len(withMeta) == 0 {
			withMeta = append(withMeta, *ev.Job)
		}
		if ev.Job.State.Terminal() {
			break
		}
	}
	require.Len(t, withMeta, 1)
	assert.Equal(t, jobs.StateRunning, withMeta[0].State)
	assert.Equal(t, testMeta(), withMeta[0].Meta)

	stored, err := h.store.Get(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, testMeta(), stored.Meta)
}

func TestMetaEventCountsOnce(t *testing.T) {
	h := newHarness(t, runnerFunc(func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(ytdlp.MetaEvent{Meta: testMeta()})
		on(ytdlp.MetaEvent{Meta: ytdlp.Meta{Title: "Second item"}})
		return succeed()(ctx, argv, on)
	}))
	id := h.create(t, audioOptions()).ID
	h.waitTerminal(t, id)
	assert.Equal(t,
		[]string{"queued", "running/downloading", "running/downloading", "running/postprocessing", "running/saving", "completed"},
		h.flushedPuts(t, id), "one write for meta, the second running/downloading")
}

func TestJobWithoutMetaKeepsItNil(t *testing.T) {
	h := newHarness(t, succeed())
	id := h.create(t, audioOptions()).ID
	assert.True(t, h.waitTerminal(t, id).Meta.IsZero())
}

func TestMetaIsCopiedOut(t *testing.T) {
	h := newHarness(t, runnerFunc(func(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result {
		on(ytdlp.MetaEvent{Meta: testMeta()})
		return succeed()(ctx, argv, on)
	}))
	id := h.create(t, audioOptions()).ID
	j := h.waitTerminal(t, id)
	*j.Meta.DurationSeconds = 1
	again, err := h.m.Get(t.Context(), jobs.Anyone, id)
	require.NoError(t, err)
	assert.Equal(t, 754, *again.Meta.DurationSeconds)
}
