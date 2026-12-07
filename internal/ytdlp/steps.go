package ytdlp

import "strings"

type Step string

const (
	StepDownloadVideo  Step = "download-video"
	StepDownloadAudio  Step = "download-audio"
	StepDownload       Step = "download"
	StepMerge          Step = "merge"
	StepExtractAudio   Step = "extract-audio"
	StepEmbedThumbnail Step = "embed-thumbnail"
	StepEmbedMetadata  Step = "embed-metadata"
	StepSponsorblock   Step = "sponsorblock"
	StepEmbedSubtitles Step = "embed-subtitles"
	StepConvert        Step = "convert"
	StepSave           Step = "save"
	StepOther          Step = "other"
)

const (
	PhasePostprocessing = "postprocessing"
	PhaseSaving         = "saving"
)

var postprocessSteps = map[string]Step{
	"Merger":         StepMerge,
	"ExtractAudio":   StepExtractAudio,
	"EmbedThumbnail": StepEmbedThumbnail,
	"Metadata":       StepEmbedMetadata,
	"SponsorBlock":   StepSponsorblock,
	"ModifyChapters": StepSponsorblock,
	"EmbedSubtitle":  StepEmbedSubtitles,
	"VideoRemuxer":   StepConvert,
	"VideoConvertor": StepConvert,
}

var bookkeeping = map[string]bool{
	"MoveFiles":              true,
	"MoveFilesAfterDownload": true,
	"MetadataParser":         true,
	"MetadataFromField":      true,
	"MetadataFromTitle":      true,
}

var sizeEstimated = map[string]bool{
	"Merger":         true,
	"EmbedThumbnail": true,
	"Metadata":       true,
	"ModifyChapters": true,
	"EmbedSubtitle":  true,
	"VideoRemuxer":   true,
}

func ppKey(pp string) string {
	return strings.TrimPrefix(pp, "FFmpeg")
}

func PostprocessStep(pp string) (Step, bool) {
	key := ppKey(pp)
	if bookkeeping[key] {
		return "", false
	}
	if s, ok := postprocessSteps[key]; ok {
		return s, true
	}
	return StepOther, true
}

func EstimatesSize(pp string) bool {
	return sizeEstimated[ppKey(pp)]
}

func downloadStep(vcodec, acodec string) Step {
	hasVideo := vcodec != "" && vcodec != "none"
	hasAudio := acodec != "" && acodec != "none"
	switch {
	case hasVideo && acodec == "none":
		return StepDownloadVideo
	case hasAudio && vcodec == "none":
		return StepDownloadAudio
	default:
		return StepDownload
	}
}

func isDownload(s Step) bool {
	return s == StepDownloadVideo || s == StepDownloadAudio || s == StepDownload
}

func phaseOf(s Step) string {
	switch {
	case isDownload(s):
		return PhaseDownloading
	case s == StepSave:
		return PhaseSaving
	default:
		return PhasePostprocessing
	}
}
