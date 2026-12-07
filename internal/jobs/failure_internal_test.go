package jobs

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func TestFailureTreatsOnlyAnEmptyCleanRunAsNothingDownloaded(t *testing.T) {
	for name, tc := range map[string]struct {
		res      ytdlp.Result
		wantCode ytdlp.Code
		want     string
	}{
		"clean exit, no files":       {ytdlp.Result{}, ytdlp.CodeYtdlpNoFile, "yt-dlp finished without a file."},
		"exit 101, no files":         {ytdlp.Result{ExitCode: 101}, ytdlp.CodeYtdlpNoFile, "yt-dlp finished without a file."},
		"exit 1, no files":           {ytdlp.Result{ExitCode: 1}, ytdlp.CodeYtdlpExitCode, "yt-dlp exited with code 1."},
		"could not run, no files":    {ytdlp.Result{Err: errors.New("exec")}, ytdlp.CodeYtdlpCouldntRun, "yt-dlp couldn't run."},
		"yt-dlp named the error":     {ytdlp.Result{ExitCode: 1, ErrorText: "Video unavailable."}, ytdlp.CodeYtdlpError, "Video unavailable."},
		"no file error from the run": {ytdlp.Result{Err: ytdlp.ErrNoFile}, ytdlp.CodeYtdlpNoFile, "yt-dlp finished without a file."},
		"two files":                  {ytdlp.Result{Err: ytdlp.ErrMultipleFiles}, ytdlp.CodeYtdlpMultipleFiles, "yt-dlp reported more than one file."},
	} {
		f := runFailure(tc.res, "")
		assert.Equal(t, ErrorCodeYtdlp, f.code, name)
		assert.Equal(t, tc.wantCode, f.msg.Code, name)
		assert.Equal(t, tc.want, f.errorText(), name)
	}
}

func TestFailureKeepsTheExitCodeAsAParam(t *testing.T) {
	f := runFailure(ytdlp.Result{ExitCode: 2}, "")
	assert.Equal(t, ytdlp.Params{"exitCode": ytdlp.Number(2)}, f.msg.Params)
}

func TestFailureNamesTheSizeLimitWhenNothingWasDownloaded(t *testing.T) {
	f := runFailure(ytdlp.Result{}, "500M")
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeFileTooLarge, Params: ytdlp.Params{"limit": ytdlp.Text("500M")}}, f.msg)
	assert.Contains(t, f.errorText(), "(500M)")
	assert.Equal(t, ytdlp.CodeLiveSOCKS, runFailure(ytdlp.Result{LiveSkipped: true}, "500M").msg.Code)
}

func TestCookieMessageGivesEachReasonItsCode(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want ytdlp.UserError
	}{
		{&cookies.InvalidError{Reason: cookies.ReasonTooLarge}, ytdlp.UserError{Code: ytdlp.CodeCookiesTooLarge}},
		{&cookies.InvalidError{Reason: cookies.ReasonNotText}, ytdlp.UserError{Code: ytdlp.CodeCookiesNotText}},
		{&cookies.InvalidError{Reason: cookies.ReasonNoEntries}, ytdlp.UserError{Code: ytdlp.CodeCookiesEmpty}},
		{&cookies.InvalidError{Reason: cookies.ReasonBadLine, Line: 4}, ytdlp.UserError{Code: ytdlp.CodeCookiesBadLine, Params: ytdlp.Params{"line": ytdlp.Number(4)}}},
		{errors.New("other"), ytdlp.UserError{Code: ytdlp.CodeCookiesInvalid}},
	} {
		assert.Equal(t, tc.want, CookieMessage(tc.err), tc.err.Error())
	}
}

func TestLegacyMessageMatchesAFixedTemplateOrIsYtdlpText(t *testing.T) {
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeInterruptedTooMany}, legacyMessage("Interrupted too many times."))
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeYtdlpError}, legacyMessage("ERROR: gone"))
	assert.Equal(t, ytdlp.UserError{Code: ytdlp.CodeYtdlpError}, legacyMessage("yt-dlp exited with code 1."))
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
