package ytdlp

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Options struct { //nolint:recvcheck // ApplyDefaults fills the receiver in place; Validate and Kind work on a copy
	AudioOnly              bool     `json:"audioOnly"`
	VideoQuality           string   `json:"videoQuality"`
	VideoContainer         string   `json:"videoContainer"`
	AudioFormat            string   `json:"audioFormat"`
	AudioQuality           *int     `json:"audioQuality"`
	EmbedThumbnail         *bool    `json:"embedThumbnail"`
	EmbedMetadata          *bool    `json:"embedMetadata"`
	EmbedChapters          *bool    `json:"embedChapters"`
	Subtitles              bool     `json:"subtitles"`
	SubtitleLangs          string   `json:"subtitleLangs"`
	SponsorblockMode       string   `json:"sponsorblockMode"`
	SponsorblockCategories []string `json:"sponsorblockCategories"`
	UseCookies             bool     `json:"useCookies"`
	SaveToServer           *bool    `json:"saveToServer"`
	DownloadToBrowser      *bool    `json:"downloadToBrowser"`
}

type Kind string

const (
	KindVideo Kind = "video"
	KindAudio Kind = "audio"
)

type Env struct {
	VideoDir, AudioDir bool
	CookiesAvailable   bool
}

type FieldErrors map[string]string

var (
	videoQualities         = []string{"best", "2160", "1440", "1080", "720", "480"}
	videoContainers        = []string{"mp4", "mkv", "webm"}
	audioFormats           = []string{"mp3", "m4a", "opus", "flac", "wav", "best"}
	audioQualityFormats    = []string{"mp3", "m4a", "opus"}
	sponsorblockModes      = []string{"off", "cut", "mark"}
	sponsorblockCategories = []string{"sponsor", "intro", "outro", "selfpromo", "preview", "filler", "interaction", "music_offtopic", "hook"}
	defaultCategories      = []string{"sponsor", "selfpromo"}
	subtitleLangRe         = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

const (
	maxSubtitleLangs             = 10
	errNotSupportedYet UserError = "Not supported yet."
)

func (o Options) Kind() Kind {
	if o.AudioOnly {
		return KindAudio
	}
	return KindVideo
}

func (o *Options) ApplyDefaults(env Env) {
	if o.VideoQuality == "" {
		o.VideoQuality = "best"
	}
	if o.VideoContainer == "" {
		o.VideoContainer = "mp4"
	}
	if o.AudioFormat == "" {
		o.AudioFormat = "mp3"
	}
	if o.EmbedThumbnail == nil {
		o.EmbedThumbnail = new(o.thumbnailSupported())
	}
	if o.EmbedMetadata == nil {
		o.EmbedMetadata = new(true)
	}
	if o.EmbedChapters == nil {
		o.EmbedChapters = new(true)
	}
	if o.SubtitleLangs == "" {
		o.SubtitleLangs = "en"
	}
	if o.SponsorblockMode == "" {
		o.SponsorblockMode = "off"
	}
	if o.SponsorblockCategories == nil {
		o.SponsorblockCategories = slices.Clone(defaultCategories)
	}
	if o.SaveToServer == nil {
		o.SaveToServer = new(env.hasFolder(o.Kind()))
	}
	if o.DownloadToBrowser == nil {
		o.DownloadToBrowser = new(true)
	}
}

func (o Options) Validate(env Env) FieldErrors {
	o.ApplyDefaults(env)
	errs := FieldErrors{}
	o.validateRules(env, errs)
	o.validatePhase1(errs)
	if len(errs) == 0 {
		return nil
	}
	return errs
}

func (o Options) validateRules(env Env, errs FieldErrors) {
	if !slices.Contains(videoQualities, o.VideoQuality) {
		errs.set("videoQuality", oneOf(videoQualities))
	}
	if !slices.Contains(videoContainers, o.VideoContainer) {
		errs.set("videoContainer", oneOf(videoContainers))
	}
	if !slices.Contains(audioFormats, o.AudioFormat) {
		errs.set("audioFormat", oneOf(audioFormats))
	}
	if q := o.AudioQuality; q != nil {
		switch {
		case *q < 0 || *q > 10:
			errs.set("audioQuality", "Must be a whole number from 0 to 10.")
		case o.AudioOnly && !slices.Contains(audioQualityFormats, o.AudioFormat):
			errs.set("audioQuality", "Only applies to mp3, m4a and opus.")
		}
	}
	if *o.EmbedThumbnail && !o.thumbnailSupported() {
		errs.set("embedThumbnail", "Can't embed a thumbnail in "+UserError(o.container())+".")
	}
	if !validSubtitleLangs(o.SubtitleLangs) {
		errs.set("subtitleLangs", "Use all, or up to 10 comma-separated language codes such as en or pt-BR.")
	}
	if !slices.Contains(sponsorblockModes, o.SponsorblockMode) {
		errs.set("sponsorblockMode", oneOf(sponsorblockModes))
	}
	if msg := validateCategories(o.SponsorblockCategories, o.SponsorblockMode); msg != "" {
		errs.set("sponsorblockCategories", msg)
	}
	switch {
	case o.UseCookies && !env.CookiesAvailable:
		errs.set("useCookies", "No cookies were sent with this job.")
	case !o.UseCookies && env.CookiesAvailable:
		errs.set("useCookies", "Cookies were sent but useCookies is off.")
	}
	if *o.SaveToServer && !env.hasFolder(o.Kind()) {
		errs.set("saveToServer", UserError(fmt.Sprintf("No save folder is configured for %s.", o.Kind())))
	}
	if !*o.SaveToServer && !*o.DownloadToBrowser {
		errs.set("downloadToBrowser", "Turn on Save to server or Download to browser.")
	}
}

func (o Options) validatePhase1(errs FieldErrors) {
	unsupported := map[string]bool{
		"audioOnly":              !o.AudioOnly,
		"videoQuality":           o.VideoQuality != "best",
		"videoContainer":         o.VideoContainer != "mp4",
		"audioFormat":            o.AudioFormat != "mp3",
		"audioQuality":           o.AudioQuality != nil,
		"subtitles":              o.Subtitles,
		"subtitleLangs":          o.SubtitleLangs != "en",
		"sponsorblockMode":       o.SponsorblockMode != "off",
		"sponsorblockCategories": !slices.Equal(o.SponsorblockCategories, defaultCategories),
		"useCookies":             o.UseCookies,
	}
	for field, bad := range unsupported {
		if _, ok := errs[field]; bad && !ok {
			errs.set(field, errNotSupportedYet)
		}
	}
}

func (o Options) thumbnailSupported() bool {
	c := o.container()
	return c != "wav" && c != "webm"
}

func (o Options) container() string {
	if o.AudioOnly {
		return o.AudioFormat
	}
	return o.VideoContainer
}

func (e Env) hasFolder(k Kind) bool {
	if k == KindAudio {
		return e.AudioDir
	}
	return e.VideoDir
}

func validSubtitleLangs(s string) bool {
	if s == "all" {
		return true
	}
	langs := strings.Split(s, ",")
	if len(langs) > maxSubtitleLangs {
		return false
	}
	for _, l := range langs {
		if !subtitleLangRe.MatchString(l) {
			return false
		}
	}
	return true
}

func validateCategories(cats []string, mode string) UserError {
	for i, c := range cats {
		if !slices.Contains(sponsorblockCategories, c) {
			return UserError(fmt.Sprintf("Unknown category %q.", c))
		}
		if slices.Contains(cats[:i], c) {
			return UserError(fmt.Sprintf("Category %q is listed twice.", c))
		}
	}
	if len(cats) == 0 && (mode == "cut" || mode == "mark") {
		return "Pick at least one category."
	}
	return ""
}

func oneOf(values []string) UserError {
	return "Must be one of " + UserError(strings.Join(values, ", ")) + "."
}
