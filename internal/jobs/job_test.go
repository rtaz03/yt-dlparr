package jobs

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func TestRecordCloneSharesNothing(t *testing.T) {
	q := 3
	yes := true
	phase := PhaseDownloading
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	saved := "a.mp3"
	r := Record{
		ID: "a",
		Options: ytdlp.Options{
			AudioQuality: &q, EmbedThumbnail: &yes, EmbedMetadata: &yes, EmbedChapters: &yes,
			SponsorblockCategories: []string{"sponsor"}, SaveToServer: &yes, DownloadToBrowser: &yes,
		},
		Phase: &phase, StartedAt: &now, FinishedAt: &now, ExpiresAt: &now,
		Files:        []File{{ID: "f", SavedPath: &saved}},
		ErrorMessage: ytdlp.UserError{Code: ytdlp.CodeYtdlpExitCode, Params: ytdlp.Params{"exitCode": ytdlp.Number(1)}},
	}
	c := r.Clone()
	assert.Equal(t, r, c)
	assertNoSharing(t, "Record", reflect.ValueOf(r), reflect.ValueOf(c))
}

func TestRecordCloneKeepsNil(t *testing.T) {
	assert.Equal(t, Record{}, Record{}.Clone())
}

func assertNoSharing(t *testing.T, path string, a, b reflect.Value) {
	t.Helper()
	if a.Kind() == reflect.Pointer {
		if a.IsNil() {
			return
		}
		assert.NotEqual(t, a.Pointer(), b.Pointer(), "%s is shared", path)
		assertNoSharing(t, path, a.Elem(), b.Elem())
		return
	}
	if a.Kind() == reflect.Slice {
		if a.IsNil() || a.Len() == 0 {
			return
		}
		assert.NotEqual(t, a.Pointer(), b.Pointer(), "%s is shared", path)
		for i := range a.Len() {
			assertNoSharing(t, path+"[]", a.Index(i), b.Index(i))
		}
		return
	}
	if a.Kind() == reflect.Struct {
		if a.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range a.NumField() {
			assertNoSharing(t, path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i))
		}
		return
	}
	if a.Kind() == reflect.Map {
		if a.IsNil() || a.Len() == 0 {
			return
		}
		assert.NotEqual(t, a.Pointer(), b.Pointer(), "%s is shared", path)
		for _, k := range a.MapKeys() {
			assertNoSharing(t, path+"[]", a.MapIndex(k), b.MapIndex(k))
		}
	}
}
