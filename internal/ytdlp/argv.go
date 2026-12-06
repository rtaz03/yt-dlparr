package ytdlp

import (
	"strconv"
	"strings"
)

type ArgvConfig struct {
	StagingDir        string
	CacheDir          string
	DenoPath          string
	Template          string
	RestrictFilenames bool
	MaxFilesize       string
	CookiesFile       string
}

const (
	argDownloadTemplate    = `download:YTDLPARR_P {"status":%(progress.status|null)j,"downloaded":%(progress.downloaded_bytes|null)j,"total":%(progress.total_bytes|null)j,"estimate":%(progress.total_bytes_estimate|null)j,"speed":%(progress.speed|null)j,"eta":%(progress.eta|null)j,"frag":%(progress.fragment_index|null)j,"frags":%(progress.fragment_count|null)j,"format":%(info.format_id|null)j}`
	argPostprocessTemplate = `postprocess:YTDLPARR_PP {"status":%(progress.status|null)j,"pp":%(progress.postprocessor|null)j}`
	argFilePrint           = "after_move:YTDLPARR_F %(filepath)j"
)

func BuildArgv(c ArgvConfig, o Options, url string) []string {
	o.ApplyDefaults(Env{})
	a := []string{
		"--ignore-config", "--no-plugin-dirs", "--no-exec",
		"--no-playlist", "--max-downloads=1",
		"--no-mtime", "--progress", "--newline", "--color=no_color",
		"--cache-dir=" + c.CacheDir,
		"--js-runtimes=deno:" + c.DenoPath,
		"--paths=" + c.StagingDir,
		"--output=" + c.Template,
	}
	if c.RestrictFilenames {
		a = append(a, "--restrict-filenames")
	}
	if c.MaxFilesize != "" {
		a = append(a, "--max-filesize="+c.MaxFilesize)
	}
	a = append(a,
		"--progress-template="+argDownloadTemplate,
		"--progress-template="+argPostprocessTemplate,
		"--print="+argFilePrint,
	)
	a = append(a, optionFlags(o)...)
	if c.CookiesFile != "" {
		a = append(a, "--cookies="+c.CookiesFile)
	}
	return append(a, "--", url)
}

func optionFlags(o Options) []string {
	var a []string
	if o.AudioOnly {
		a = append(a, "-x")
		if o.AudioFormat != "best" {
			a = append(a, "--audio-format="+o.AudioFormat)
		}
		if o.AudioQuality != nil {
			a = append(a, "--audio-quality="+strconv.Itoa(*o.AudioQuality))
		}
	} else {
		var sort []string
		if o.VideoQuality != "best" {
			sort = append(sort, "res:"+o.VideoQuality)
		}
		switch o.VideoContainer {
		case "mp4":
			sort = append(sort, "vcodec:h264", "ext:mp4:m4a")
		case "webm":
			sort = append(sort, "ext:webm:webm")
		}
		if len(sort) > 0 {
			a = append(a, "--format-sort="+strings.Join(sort, ","))
		}
		a = append(a, "--merge-output-format="+o.VideoContainer)
		if o.VideoContainer != "webm" {
			a = append(a, "--remux-video="+o.VideoContainer)
		}
	}
	if *o.EmbedThumbnail {
		a = append(a, "--embed-thumbnail")
	}
	if *o.EmbedMetadata {
		a = append(a, "--embed-metadata")
	}
	if *o.EmbedChapters {
		a = append(a, "--embed-chapters")
	} else {
		a = append(a, "--no-embed-chapters")
	}
	if o.Subtitles && !o.AudioOnly {
		langs := o.SubtitleLangs
		if langs == "all" {
			langs = "all,-live_chat"
		}
		a = append(a, "--embed-subs", "--sub-langs="+langs)
	}
	switch csv := strings.Join(o.SponsorblockCategories, ","); o.SponsorblockMode {
	case "cut":
		a = append(a, "--sponsorblock-remove="+csv)
	case "mark":
		a = append(a, "--sponsorblock-mark="+csv)
	}
	return a
}
