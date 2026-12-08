package jobstoretest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
)

type Store interface {
	Put(ctx context.Context, r jobs.Record) error
	Get(ctx context.Context, id string) (jobs.Record, error)
	List(ctx context.Context) ([]jobs.Record, error)
	Delete(ctx context.Context, id string) error
}

const (
	idA = "00000000-0000-4000-8000-00000000000a"
	idB = "00000000-0000-4000-8000-00000000000b"
	idC = "00000000-0000-4000-8000-00000000000c"
)

func Run(t *testing.T, newStore func(t *testing.T) Store) {
	t.Helper()
	ctx := t.Context()
	base := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	t.Run("get returns what was put", func(t *testing.T) {
		s := newStore(t)
		r := FullRecord(idA, base)
		require.NoError(t, s.Put(ctx, r))
		got, err := s.Get(ctx, idA)
		require.NoError(t, err)
		assert.Equal(t, r, got)
	})

	t.Run("a record without meta keeps it nil", func(t *testing.T) {
		s := newStore(t)
		r := FullRecord(idA, base)
		r.Meta = jobs.Record{}.Meta
		require.NoError(t, s.Put(ctx, r))
		got, err := s.Get(ctx, idA)
		require.NoError(t, err)
		assert.True(t, got.Meta.IsZero())
		assert.Equal(t, r, got)
	})

	t.Run("a record without an owner keeps it empty", func(t *testing.T) {
		s := newStore(t)
		r := FullRecord(idA, base)
		r.Owner = ""
		require.NoError(t, s.Put(ctx, r))
		got, err := s.Get(ctx, idA)
		require.NoError(t, err)
		assert.Equal(t, r, got)
	})

	t.Run("get unknown is ErrNotFound", func(t *testing.T) {
		s := newStore(t)
		_, err := s.Get(ctx, "00000000-0000-4000-8000-0000000000ff")
		assert.ErrorIs(t, err, jobs.ErrNotFound)
	})

	t.Run("empty list", func(t *testing.T) {
		s := newStore(t)
		got, err := s.List(ctx)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("list is newest first", func(t *testing.T) {
		s := newStore(t)
		require.NoError(t, s.Put(ctx, FullRecord(idB, base.Add(time.Minute))))
		require.NoError(t, s.Put(ctx, FullRecord(idA, base)))
		require.NoError(t, s.Put(ctx, FullRecord(idC, base.Add(2*time.Minute))))
		got, err := s.List(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{idC, idB, idA}, ids(got))
	})

	t.Run("list breaks createdAt ties by ID, highest first", func(t *testing.T) {
		s := newStore(t)
		for _, id := range []string{idB, idC, idA} {
			require.NoError(t, s.Put(ctx, FullRecord(id, base)))
		}
		got, err := s.List(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{idC, idB, idA}, ids(got))
	})

	t.Run("put replaces by ID", func(t *testing.T) {
		s := newStore(t)
		r := FullRecord(idA, base)
		require.NoError(t, s.Put(ctx, r))
		r.State = jobs.StateFailed
		r.Phase = nil
		r.Error = "ERROR: gone"
		r.Files = []jobs.File{}
		require.NoError(t, s.Put(ctx, r))
		got, err := s.Get(ctx, idA)
		require.NoError(t, err)
		assert.Equal(t, r, got)
		all, err := s.List(ctx)
		require.NoError(t, err)
		assert.Len(t, all, 1)
	})

	t.Run("delete removes and is idempotent", func(t *testing.T) {
		s := newStore(t)
		require.NoError(t, s.Put(ctx, FullRecord(idA, base)))
		require.NoError(t, s.Put(ctx, FullRecord(idB, base)))
		require.NoError(t, s.Delete(ctx, idA))
		require.NoError(t, s.Delete(ctx, idA))
		require.NoError(t, s.Delete(ctx, "00000000-0000-4000-8000-0000000000fe"))
		_, err := s.Get(ctx, idA)
		require.ErrorIs(t, err, jobs.ErrNotFound)
		all, err := s.List(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{idB}, ids(all))
	})

	t.Run("records are copies", func(t *testing.T) {
		s := newStore(t)
		r := FullRecord(idA, base)
		want := FullRecord(idA, base)
		require.NoError(t, s.Put(ctx, r))
		mutate(&r)

		got, err := s.Get(ctx, idA)
		require.NoError(t, err)
		assert.Equal(t, want, got, "changing a record after Put changed the store")

		mutate(&got)
		listed, err := s.List(ctx)
		require.NoError(t, err)
		mutate(&listed[0])
		again, err := s.Get(ctx, idA)
		require.NoError(t, err)
		assert.Equal(t, want, again, "changing a returned record changed the store")
	})

	t.Run("concurrent use", func(t *testing.T) {
		s := newStore(t)
		var wg sync.WaitGroup
		for i := range 16 {
			wg.Go(func() {
				id := fmt.Sprintf("00000000-0000-4000-8000-%012x", i)
				r := FullRecord(id, base.Add(time.Duration(i)*time.Second))
				assert.NoError(t, s.Put(ctx, r))
				r.State = jobs.StateCompleted
				assert.NoError(t, s.Put(ctx, r))
				_, getErr := s.Get(ctx, id)
				_, listErr := s.List(ctx)
				if err := errors.Join(getErr, listErr); err != nil {
					assert.Failf(t, "read failed", "%v", err)
				}
				if i%2 == 0 {
					assert.NoError(t, s.Delete(ctx, id))
				}
			})
		}
		wg.Wait()
		all, err := s.List(ctx)
		require.NoError(t, err)
		assert.Len(t, all, 8)
		for _, r := range all {
			assert.Equal(t, jobs.StateCompleted, r.State)
		}
	})
}

func FullRecord(id string, createdAt time.Time) jobs.Record {
	quality := 2
	yes, no := true, false
	phase := jobs.PhasePostprocessing
	started := createdAt.Add(time.Second)
	finished := createdAt.Add(time.Minute)
	expires := createdAt.Add(time.Hour)
	saved := "Artist/Title [x].mp3"
	r := jobs.Record{
		ID:         id,
		URL:        "https://fixtures.invalid/audio",
		Kind:       "audio",
		State:      jobs.StateRunning,
		Phase:      &phase,
		Error:      "",
		CreatedAt:  createdAt,
		StartedAt:  &started,
		FinishedAt: &finished,
		ExpiresAt:  &expires,
		Files: []jobs.File{{
			ID: "file-" + id, Name: "Title [x].mp3", Size: 5242880,
			SavedPath: &saved, StagedPath: "Title [x].mp3",
		}},
		Attempts: 1,
		Owner:    "owner",
	}
	m := &r.Meta
	m.Title = "Title"
	m.Uploader = "Artist"
	m.DurationSeconds = new(754)
	m.Site = "YouTube"
	m.PlaylistTitle = "Mix"
	m.PlaylistCount = new(12)
	o := &r.Options
	o.AudioOnly = true
	o.VideoQuality = "best"
	o.VideoContainer = "mp4"
	o.AudioFormat = "mp3"
	o.AudioQuality = &quality
	o.EmbedThumbnail = &yes
	o.EmbedMetadata = &yes
	o.EmbedChapters = &no
	o.SubtitleLangs = "en"
	o.SponsorblockMode = "off"
	o.SponsorblockCategories = []string{"sponsor", "selfpromo"}
	o.SaveToServer = &yes
	o.DownloadToBrowser = &no
	return r
}

func mutate(r *jobs.Record) {
	*r.Options.AudioQuality = 9
	*r.Options.EmbedThumbnail = !*r.Options.EmbedThumbnail
	*r.Options.EmbedMetadata = !*r.Options.EmbedMetadata
	*r.Options.EmbedChapters = !*r.Options.EmbedChapters
	*r.Options.SaveToServer = !*r.Options.SaveToServer
	*r.Options.DownloadToBrowser = !*r.Options.DownloadToBrowser
	r.Options.SponsorblockCategories[0] = "hook"
	*r.Phase = jobs.PhaseSaving
	*r.StartedAt = r.StartedAt.Add(time.Hour)
	*r.FinishedAt = r.FinishedAt.Add(time.Hour)
	*r.ExpiresAt = r.ExpiresAt.Add(time.Hour)
	*r.Files[0].SavedPath = "changed"
	r.Files[0].Name = "changed"
	r.Meta.Title = "changed"
	*r.Meta.DurationSeconds = 1
	*r.Meta.PlaylistCount = 1
}

func ids(rs []jobs.Record) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return out
}
