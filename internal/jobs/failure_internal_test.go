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
		"clean exit with a file":     {ytdlp.Result{Files: []string{"a.mp3"}}, "yt-dlp exited with code 0."},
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

func TestFinishedBeforeOrdersByFinishTimeThenCreationThenID(t *testing.T) {
	early := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	a := Record{ID: "a", CreatedAt: early, FinishedAt: &early}
	b := Record{ID: "b", CreatedAt: early, FinishedAt: &early}
	finishedLate := Record{ID: "c", CreatedAt: early, FinishedAt: &late}
	unfinishedLate := Record{ID: "d", CreatedAt: late}

	assert.True(t, finishedBefore(a, b), "equal times fall back to the ID")
	assert.False(t, finishedBefore(b, a))
	assert.False(t, finishedBefore(a, a))
	assert.True(t, finishedBefore(a, finishedLate))
	assert.False(t, finishedBefore(finishedLate, a))
	assert.True(t, finishedBefore(a, unfinishedLate), "a record without FinishedAt counts from CreatedAt")
	assert.Equal(t, late, finishedAt(unfinishedLate))
	assert.Equal(t, late, finishedAt(finishedLate))
}
