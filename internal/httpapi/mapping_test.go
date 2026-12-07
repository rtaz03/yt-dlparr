package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func everyOptionSet() api.Options {
	return api.Options{
		AudioOnly:              new(true),
		VideoQuality:           new(api.VideoQualityN1080),
		VideoContainer:         new(api.Mkv),
		AudioFormat:            new(api.AudioFormatOpus),
		AudioQuality:           new(3),
		EmbedThumbnail:         new(false),
		EmbedMetadata:          new(false),
		EmbedChapters:          new(false),
		Subtitles:              new(true),
		SubtitleLangs:          new("en,de"),
		SponsorblockMode:       new(api.Mark),
		SponsorblockCategories: &[]api.SponsorblockCategory{api.Intro, api.Outro},
		UseCookies:             new(true),
		SaveToServer:           new(false),
		DownloadToBrowser:      new(false),
	}
}

func requireNoZeroFields(t *testing.T, v any, path string) {
	t.Helper()
	requireMapped(t, reflect.ValueOf(v), path)
}

func requireMapped(t *testing.T, v reflect.Value, path string) {
	t.Helper()
	switch {
	case v.Kind() == reflect.Pointer:
		require.False(t, v.IsNil(), "%s is not mapped", path)
		if v.Elem().Kind() == reflect.Struct {
			requireMapped(t, v.Elem(), path)
		}
	case v.Type() == reflect.TypeFor[time.Time]():
		assert.False(t, v.IsZero(), "%s is not mapped", path)
	case v.Kind() == reflect.Struct:
		for i := range v.NumField() {
			requireMapped(t, v.Field(i), path+"."+v.Type().Field(i).Name)
		}
	case v.Kind() == reflect.Slice:
		require.Positive(t, v.Len(), "%s is not mapped", path)
		requireMapped(t, v.Index(0), path+"[0]")
	default:
		assert.False(t, v.IsZero(), "%s is not mapped", path)
	}
}

func TestEveryOptionIsMappedBothWays(t *testing.T) {
	in := everyOptionSet()
	requireNoZeroFields(t, in, "api.Options")
	assert.Equal(t, in, fromOptions(toOptions(&in)))
}

func TestOptionsFieldsMatchByJSONName(t *testing.T) {
	names := func(typ reflect.Type) []string {
		var out []string
		for f := range typ.Fields() {
			out = append(out, jsonName(f))
		}
		return out
	}
	assert.ElementsMatch(t, names(reflect.TypeFor[api.Options]()), names(reflect.TypeFor[ytdlp.Options]()))
}

func TestNilOptionsMapToZero(t *testing.T) {
	assert.Equal(t, ytdlp.Options{}, toOptions(nil))
	assert.Equal(t, ytdlp.Options{}, toOptions(&api.Options{}))
}

func TestEveryJobFieldIsMapped(t *testing.T) {
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	saved := "Music/Title [id].mp3"
	o := toOptions(new(everyOptionSet()))
	j := jobs.Job{
		ID: jobID, URL: "https://fixtures.invalid/audio", Kind: ytdlp.KindAudio, Options: o,
		State: jobs.StateRunning, Phase: new(jobs.PhaseDownloading),
		Error: "ERROR: gone", ErrorCode: jobs.ErrorCodeYtdlp,
		ErrorMessage: ytdlp.UserError{Code: ytdlp.CodeYtdlpExitCode, Params: ytdlp.Params{"exitCode": ytdlp.Number(2)}},
		CreatedAt:    at, StartedAt: &at, FinishedAt: &at, ExpiresAt: &at,
		Files:    []jobs.File{{ID: fileID, Name: "Title [id].mp3", Size: 42, SavedPath: &saved, StagedPath: "x", Role: jobs.FileRoleMain}},
		Attempts: 1,
		Meta: ytdlp.Meta{
			Title: "Title", Uploader: "Artist", DurationSeconds: new(754), Site: "YouTube",
			PlaylistTitle: "Mix", PlaylistCount: new(12),
		},
		Progress: &ytdlp.Progress{
			JobID: jobID, Phase: "downloading", Percent: new(42.1), DownloadedBytes: new(int64(1)),
			TotalBytes: new(int64(2)), Speed: new(int64(3)), ETA: new(int64(4)), Pass: 1,
			Retry: &ytdlp.Retry{Attempt: 2, Max: 3},
			Step:  ytdlp.StepMerge, StepPercent: new(37.5),
			DoneSteps: []ytdlp.Step{ytdlp.StepDownloadVideo, ytdlp.StepDownloadAudio}, DoneBytes: 7000,
		},
	}
	got, err := toJob(j)
	require.NoError(t, err)
	requireNoZeroFields(t, got, "api.Job")
	assert.Equal(t, fromOptions(o), got.Options)
	assert.Equal(t, api.ErrorCodeYtdlp, *got.ErrorCode)
	raw, err := json.Marshal(got.ErrorMessage)
	require.NoError(t, err)
	assert.JSONEq(t, `{"code":"ytdlp_exit_code","params":{"exitCode":2},"detail":"yt-dlp exited with code 2."}`, string(raw))
	assert.InDelta(t, 3.0, *got.Progress.Speed, 0)
	assert.Equal(t, 4, *got.Progress.Eta)
	assert.Equal(t, &api.ProgressRetry{Attempt: 2, Max: 3}, got.Progress.Retry)
	assert.Equal(t, api.Merge, got.Progress.Step)
	assert.Equal(t, []api.ProgressStep{api.DownloadVideo, api.DownloadAudio}, got.Progress.DoneSteps)
	assert.Equal(t, &api.JobMeta{
		Title: new("Title"), Uploader: new("Artist"), DurationSeconds: new(754), Site: new("YouTube"),
		PlaylistTitle: new("Mix"), PlaylistCount: new(12),
	}, got.Meta)
}

func TestJobMetaFieldsMatchByJSONName(t *testing.T) {
	names := func(typ reflect.Type) []string {
		var out []string
		for f := range typ.Fields() {
			out = append(out, jsonName(f))
		}
		return out
	}
	assert.ElementsMatch(t, names(reflect.TypeFor[api.JobMeta]()), names(reflect.TypeFor[ytdlp.Meta]()))
}

func TestJobMetaLeavesOutMissingParts(t *testing.T) {
	j := sampleJob()
	j.Meta = ytdlp.Meta{Title: "Title"}
	got, err := toJob(j)
	require.NoError(t, err)
	assert.Equal(t, &api.JobMeta{Title: new("Title")}, got.Meta)
	raw, err := json.Marshal(got.Meta)
	require.NoError(t, err)
	assert.JSONEq(t, `{"title":"Title"}`, string(raw))
}

func TestFileRolesAreMapped(t *testing.T) {
	j := sampleJob()
	j.Files = []jobs.File{
		{ID: fileID, Name: "Title.mp4", Role: jobs.FileRoleMain},
		{ID: fileID, Name: "Title.nfo", Role: jobs.FileRoleNFO},
		{ID: fileID, Name: "Older.mp4"},
	}
	got, err := toJob(j)
	require.NoError(t, err)
	require.Len(t, got.Files, 3)
	assert.Equal(t, api.Main, got.Files[0].Role)
	assert.Equal(t, api.Nfo, got.Files[1].Role)
	assert.Equal(t, api.Main, got.Files[2].Role, "a record from before roles holds its main file")
}

func TestEveryFileRoleIsInTheSpec(t *testing.T) {
	for _, r := range []jobs.FileRole{jobs.FileRoleMain, jobs.FileRoleNFO} {
		assert.True(t, api.FileRole(r).Valid(), "%s", r)
	}
}

func TestJobNullsAndEmptyFiles(t *testing.T) {
	got, err := toJob(sampleJob())
	require.NoError(t, err)
	assert.Nil(t, got.Error)
	assert.Nil(t, got.ErrorCode)
	assert.Nil(t, got.ErrorMessage)
	assert.Nil(t, got.Phase)
	assert.Nil(t, got.Progress)
	assert.Nil(t, got.Meta)
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), `"meta"`)
	assert.NotNil(t, got.Files)
	assert.Empty(t, got.Files)
}

func TestJobWithABadIDIsAnError(t *testing.T) {
	j := sampleJob()
	j.ID = "nope"
	_, err := toJob(j)
	require.Error(t, err)
}

func TestEveryJobErrorCodeIsInTheSpec(t *testing.T) {
	for _, c := range []jobs.ErrorCode{
		jobs.ErrorCodeYtdlp, jobs.ErrorCodeTimeout, jobs.ErrorCodeStorage,
		jobs.ErrorCodeInterrupted, jobs.ErrorCodeCookiesLost, jobs.ErrorCodeStalled,
	} {
		assert.True(t, api.ErrorCode(c).Valid(), "%s", c)
	}
}

func TestValidationProblemWithoutFieldsSaysTheBodyIsNotAnObject(t *testing.T) {
	p := validationProblem(t.Context(), nil)

	assert.Nil(t, p.Fields)
	assert.Nil(t, p.FieldMessages)
	assert.Equal(t, errNotObject.Detail(), p.Detail)
	assert.Equal(t, api.MessageCodeRequestNotObject, p.Code)
	named := validationProblem(t.Context(), ytdlp.FieldErrors{"url": {Code: ytdlp.CodeURLEmpty}})
	assert.Equal(t, map[string]string{"url": "Enter a video URL."}, *named.Fields)
	assert.Equal(t, map[string]api.UserMessage{"url": {Code: api.MessageCodeUrlEmpty, Params: map[string]api.MessageParam{}, Detail: "Enter a video URL."}}, *named.FieldMessages)
	assert.Equal(t, errInvalidFields.Detail(), named.Detail)
	assert.Equal(t, api.MessageCodeInvalidFields, named.Code)
}

func TestProblemCarriesTheCodeAndParams(t *testing.T) {
	p := problem(t.Context(), http.StatusNotFound, errNoJob)
	raw, err := json.Marshal(p)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"about:blank","title":"Not Found","status":404,"code":"no_job","params":{},"detail":"There is no such job. It may have expired."}`, string(raw))
}

func TestUserMessageKeepsTextAndNumberParams(t *testing.T) {
	m := userMessage(ytdlp.UserError{Code: ytdlp.CodeCookiesBadLine, Params: ytdlp.Params{"line": ytdlp.Number(3), "x": ytdlp.Text("y")}})
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	assert.JSONEq(t, `{"code":"cookies_bad_line","params":{"line":3,"x":"y"},"detail":"Line 3 isn't a cookies.txt entry. Export the file again in Netscape format."}`, string(raw))
}

func TestEveryMessageCodeIsInTheSpec(t *testing.T) {
	for _, c := range ytdlp.Codes() {
		assert.True(t, api.MessageCode(c).Valid(), "%s", c)
	}
}
