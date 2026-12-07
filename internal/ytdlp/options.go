package ytdlp

import (
	"regexp"
	"slices"
	"strconv"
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

type FieldErrors map[string]UserError

var (
	videoQualities         = []string{"best", "2160", "1440", "1080", "720", "480"}
	videoContainers        = []string{"mp4", "mkv", "webm"}
	audioFormats           = []string{"mp3", "m4a", "opus", "flac", "wav", "best"}
	audioQualityFormats    = []string{"mp3", "m4a"}
	sponsorblockModes      = []string{"off", "cut", "mark"}
	sponsorblockCategories = []string{"sponsor", "intro", "outro", "selfpromo", "preview", "filler", "interaction", "music_offtopic", "hook"}
	defaultCategories      = []string{"sponsor", "selfpromo"}
	subtitleLangRe         = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

const maxSubtitleLangs = 10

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
			errs.set("audioQuality", UserError{Code: CodeAudioQualityRange})
		case o.AudioOnly && !slices.Contains(audioQualityFormats, o.AudioFormat):
			errs.set("audioQuality", UserError{Code: CodeAudioQualityFormat})
		}
	}
	if *o.EmbedThumbnail && !o.thumbnailSupported() {
		errs.set("embedThumbnail", UserError{Code: CodeThumbnailUnsupported, Params: Params{"container": Text(o.container())}})
	}
	if !validSubtitleLangs(o.SubtitleLangs) {
		errs.set("subtitleLangs", UserError{Code: CodeSubtitleLangsInvalid})
	}
	if !slices.Contains(sponsorblockModes, o.SponsorblockMode) {
		errs.set("sponsorblockMode", oneOf(sponsorblockModes))
	}
	if msg := validateCategories(o.SponsorblockCategories, o.SponsorblockMode); !msg.IsZero() {
		errs.set("sponsorblockCategories", msg)
	}
	switch {
	case o.UseCookies && !env.CookiesAvailable:
		errs.set("useCookies", UserError{Code: CodeCookiesNotSent})
	case !o.UseCookies && env.CookiesAvailable:
		errs.set("useCookies", UserError{Code: CodeCookiesNotEnabled})
	}
	if *o.SaveToServer && !env.hasFolder(o.Kind()) {
		errs.set("saveToServer", UserError{Code: CodeSaveFolderMissing, Params: Params{"kind": Text(string(o.Kind()))}})
	}
	if !*o.SaveToServer && !*o.DownloadToBrowser {
		errs.set("downloadToBrowser", UserError{Code: CodeDeliveryMissing})
	}
}

var bestAudioExts = []string{".m4a", ".opus", ".ogg", ".mp3", ".flac", ".wav"}

func (o Options) FileExts() []string {
	if c := o.container(); c != "best" {
		return []string{"." + c}
	}
	return slices.Clone(bestAudioExts)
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

const maxEchoedRunes = 64

func echoed(s string) Param {
	r := []rune(s)
	if len(r) > maxEchoedRunes {
		r = r[:maxEchoedRunes]
	}
	return Text(strconv.Quote(string(r)))
}

func validateCategories(cats []string, mode string) UserError {
	for i, c := range cats {
		if !slices.Contains(sponsorblockCategories, c) {
			return UserError{Code: CodeCategoryUnknown, Params: Params{"category": echoed(c)}}
		}
		if slices.Contains(cats[:i], c) {
			return UserError{Code: CodeCategoryRepeated, Params: Params{"category": echoed(c)}}
		}
	}
	if len(cats) == 0 && (mode == "cut" || mode == "mark") {
		return UserError{Code: CodeCategoriesEmpty}
	}
	return UserError{}
}

func oneOf(values []string) UserError {
	return UserError{Code: CodeMustBeOneOf, Params: Params{"values": Text(strings.Join(values, ", "))}}
}
