package ytdlp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostprocessStep(t *testing.T) {
	tests := []struct {
		pp    string
		want  Step
		shown bool
	}{
		{"Merger", StepMerge, true},
		{"FFmpegMerger", StepMerge, true},
		{"ExtractAudio", StepExtractAudio, true},
		{"FFmpegExtractAudio", StepExtractAudio, true},
		{"EmbedThumbnail", StepEmbedThumbnail, true},
		{"Metadata", StepEmbedMetadata, true},
		{"FFmpegMetadata", StepEmbedMetadata, true},
		{"SponsorBlock", StepSponsorblock, true},
		{"ModifyChapters", StepSponsorblock, true},
		{"EmbedSubtitle", StepEmbedSubtitles, true},
		{"FFmpegEmbedSubtitle", StepEmbedSubtitles, true},
		{"VideoRemuxer", StepConvert, true},
		{"FFmpegVideoRemuxer", StepConvert, true},
		{"VideoConvertor", StepConvert, true},
		{"FixupM3u8", StepOther, true},
		{"<script>alert(1)</script>", StepOther, true},
		{"", StepOther, true},
		{"MoveFiles", "", false},
		{"MoveFilesAfterDownload", "", false},
		{"MetadataParser", "", false},
		{"MetadataFromField", "", false},
	}
	for _, tt := range tests {
		got, shown := PostprocessStep(tt.pp)
		assert.Equal(t, tt.want, got, tt.pp)
		assert.Equal(t, tt.shown, shown, tt.pp)
	}
}

func TestEstimatesSize(t *testing.T) {
	for _, pp := range []string{"Merger", "EmbedThumbnail", "Metadata", "FFmpegMetadata", "ModifyChapters", "VideoRemuxer", "EmbedSubtitle"} {
		assert.True(t, EstimatesSize(pp), pp)
	}
	for _, pp := range []string{"ExtractAudio", "VideoConvertor", "SponsorBlock", "FixupM3u8", "MoveFiles", "MetadataParser", ""} {
		assert.False(t, EstimatesSize(pp), pp)
	}
}

func TestDownloadStepFromCodecs(t *testing.T) {
	tests := []struct {
		vcodec, acodec string
		want           Step
	}{
		{"avc1.64002A", "none", StepDownloadVideo},
		{"none", "mp4a.40.2", StepDownloadAudio},
		{"none", "opus", StepDownloadAudio},
		{"avc1", "mp4a", StepDownload},
		{"", "", StepDownload},
		{"none", "none", StepDownload},
		{"vp9", "", StepDownload},
	}
	for _, tt := range tests {
		var tr ProgressTracker
		got := tr.Update(ProgressEvent{Status: "downloading", VCodec: tt.vcodec, ACodec: tt.acodec})
		assert.Equal(t, tt.want, got.Step, "%s/%s", tt.vcodec, tt.acodec)
		assert.Equal(t, "downloading", got.Phase)
	}
}

func video(status string, done float64) ProgressEvent {
	return ProgressEvent{Status: status, Downloaded: new(done), Total: new(400.0), Format: "299", VCodec: "avc1", ACodec: "none"}
}

func audio(status string, done float64) ProgressEvent {
	return ProgressEvent{Status: status, Downloaded: new(done), Total: new(100.0), Format: "140", VCodec: "none", ACodec: "mp4a"}
}

func TestTrackerWalksThroughEveryStep(t *testing.T) {
	var tr ProgressTracker

	p := tr.Update(video("downloading", 100))
	assert.Equal(t, StepDownloadVideo, p.Step)
	assert.Equal(t, new(25.0), p.StepPercent, "a download's step percent is its own percent")
	assert.Empty(t, p.DoneSteps)
	assert.NotNil(t, p.DoneSteps, "an empty list, never null")

	p = tr.Update(video("finished", 400))
	assert.Equal(t, []Step{StepDownloadVideo}, p.DoneSteps)
	assert.Equal(t, int64(400), p.DoneBytes)

	p = tr.Update(audio("downloading", 50))
	assert.Equal(t, StepDownloadAudio, p.Step)
	assert.Equal(t, 2, p.Pass)
	p = tr.Update(audio("finished", 100))
	p = tr.Update(audio("finished", 100))
	assert.Equal(t, []Step{StepDownloadVideo, StepDownloadAudio}, p.DoneSteps, "a repeated finished line counts once")
	assert.Equal(t, int64(500), p.DoneBytes)

	p, changed := tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: "Merger"})
	require.True(t, changed)
	assert.Equal(t, StepMerge, p.Step)
	assert.Equal(t, "postprocessing", p.Phase)
	assert.Nil(t, p.StepPercent)

	p, ok := tr.Estimate(StepMerge, 42.5)
	require.True(t, ok)
	assert.Equal(t, new(42.5), p.StepPercent)
	_, ok = tr.Estimate(StepEmbedThumbnail, 10)
	assert.False(t, ok, "an estimate for another step is stale")

	p = tr.Update(audio("finished", 100))
	assert.Equal(t, StepMerge, p.Step, "a late progress line of the same pass keeps the step")
	assert.Equal(t, "postprocessing", p.Phase)
	assert.Equal(t, new(42.5), p.StepPercent)

	p, changed = tr.Postprocess(PostprocessEvent{Status: "finished", Postprocessor: "Merger"})
	require.True(t, changed)
	assert.Equal(t, []Step{StepDownloadVideo, StepDownloadAudio, StepMerge}, p.DoneSteps)
	assert.Equal(t, new(100.0), p.StepPercent, "a finished step is complete")
	_, ok = tr.Estimate(StepMerge, 50)
	assert.False(t, ok, "no estimate after the step finished")

	_, changed = tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: "MoveFiles"})
	assert.False(t, changed, "bookkeeping post-processors are not steps")

	p, _ = tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: "FixupM3u8"})
	assert.Equal(t, StepOther, p.Step)
	p, _ = tr.Postprocess(PostprocessEvent{Status: "finished", Postprocessor: "FixupM3u8"})
	assert.NotContains(t, p.DoneSteps, StepOther, "an unknown step isn't listed as done")

	p = tr.Save(0, 0)
	assert.Equal(t, StepSave, p.Step)
	assert.Equal(t, "saving", p.Phase)
	assert.Nil(t, p.StepPercent)
	p = tr.Save(250, 1000)
	assert.Equal(t, new(25.0), p.StepPercent)
	p = tr.Save(1000, 1000)
	assert.Equal(t, new(100.0), p.StepPercent)
}

func TestTrackerNewPassLeavesPostprocessing(t *testing.T) {
	var tr ProgressTracker
	tr.Update(video("finished", 400))
	tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: "ExtractAudio"})
	p := tr.Update(audio("downloading", 10))
	assert.Equal(t, StepDownloadAudio, p.Step)
	assert.Equal(t, "downloading", p.Phase)
}

func TestTrackerPreDownloadPostprocessorKeepsDownloading(t *testing.T) {
	var tr ProgressTracker
	_, changed := tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: "MetadataParser"})
	assert.False(t, changed)
	tr.Postprocess(PostprocessEvent{Status: "finished", Postprocessor: "MetadataParser"})
	p := tr.Update(audio("downloading", 10))
	assert.Equal(t, "downloading", p.Phase, "--parse-metadata runs before the download")
}

func TestTrackerRetryClearedByProgress(t *testing.T) {
	var tr ProgressTracker
	p := tr.Retry(RetryEvent{Attempt: 1, Max: 3})
	assert.Equal(t, &Retry{Attempt: 1, Max: 3}, p.Retry)
	assert.Equal(t, StepDownload, p.Step)
	assert.Equal(t, "downloading", p.Phase)
	p = tr.Update(audio("downloading", 10))
	assert.Nil(t, p.Retry)
}

func TestTrackerReturnsCopies(t *testing.T) {
	var tr ProgressTracker
	p := tr.Update(video("finished", 400))
	p.DoneSteps[0] = StepOther
	*p.StepPercent = 1
	q := tr.Retry(RetryEvent{Attempt: 1, Max: 2})
	assert.Equal(t, []Step{StepDownloadVideo}, q.DoneSteps)
	assert.Equal(t, new(100.0), q.StepPercent)
}
