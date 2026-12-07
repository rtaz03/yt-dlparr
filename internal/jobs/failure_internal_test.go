package jobs

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func TestFailureTextTreatsOnlyAnEmptyCleanRunAsNothingDownloaded(t *testing.T) {
	for name, tc := range map[string]struct {
		res  ytdlp.Result
		want string
	}{
		"clean exit, no files":       {ytdlp.Result{}, string(errNoFile)},
		"exit 101, no files":         {ytdlp.Result{ExitCode: 101}, string(errNoFile)},
		"exit 1, no files":           {ytdlp.Result{ExitCode: 1}, "yt-dlp exited with code 1."},
		"could not run, no files":    {ytdlp.Result{Err: errors.New("exec")}, string(errCouldntRun)},
		"yt-dlp named the error":     {ytdlp.Result{ExitCode: 1, ErrorText: "Video unavailable."}, "Video unavailable."},
		"no file error from the run": {ytdlp.Result{Err: ytdlp.ErrNoFile}, string(errNoFile)},
	} {
		assert.Equal(t, tc.want, failureText(tc.res, ""), name)
	}
}

func TestFailureTextNamesTheSizeLimitWhenNothingWasDownloaded(t *testing.T) {
	assert.Contains(t, failureText(ytdlp.Result{}, "500M"), "(500M)")
	assert.Equal(t, string(errLiveSOCKS), failureText(ytdlp.Result{LiveSkipped: true}, "500M"))
}

func TestSaveSettingNamesTheFolderSettingOfTheKind(t *testing.T) {
	assert.Equal(t, "YTDLPARR_AUDIO_DIR", saveSetting(ytdlp.KindAudio))
	assert.Equal(t, "YTDLPARR_VIDEO_DIR", saveSetting(ytdlp.KindVideo))
}

func TestFinishedAtFallsBackToCreation(t *testing.T) {
	early := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	assert.Equal(t, late, finishedAt(Record{CreatedAt: late}))
	assert.Equal(t, late, finishedAt(Record{CreatedAt: early, FinishedAt: &late}))
	assert.True(t, finishedBefore(Record{ID: "b", CreatedAt: early}, Record{ID: "a", CreatedAt: early, FinishedAt: &late}))
}
