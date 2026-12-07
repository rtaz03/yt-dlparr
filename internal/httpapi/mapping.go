package httpapi

import (
	"reflect"
	"strings"

	"github.com/google/uuid"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

func toOptions(in *api.Options) ytdlp.Options {
	if in == nil {
		return ytdlp.Options{}
	}
	o := ytdlp.Options{
		AudioOnly:         deref(in.AudioOnly),
		VideoQuality:      string(deref(in.VideoQuality)),
		VideoContainer:    string(deref(in.VideoContainer)),
		AudioFormat:       string(deref(in.AudioFormat)),
		AudioQuality:      clone(in.AudioQuality),
		EmbedThumbnail:    clone(in.EmbedThumbnail),
		EmbedMetadata:     clone(in.EmbedMetadata),
		EmbedChapters:     clone(in.EmbedChapters),
		Subtitles:         deref(in.Subtitles),
		SubtitleLangs:     deref(in.SubtitleLangs),
		SponsorblockMode:  string(deref(in.SponsorblockMode)),
		UseCookies:        deref(in.UseCookies),
		SaveToServer:      clone(in.SaveToServer),
		DownloadToBrowser: clone(in.DownloadToBrowser),
	}
	if in.SponsorblockCategories != nil {
		o.SponsorblockCategories = make([]string, len(*in.SponsorblockCategories))
		for i, c := range *in.SponsorblockCategories {
			o.SponsorblockCategories[i] = string(c)
		}
	}
	return o
}

func fromOptions(o ytdlp.Options) api.Options {
	out := api.Options{
		AudioOnly:         new(o.AudioOnly),
		VideoQuality:      new(api.VideoQuality(o.VideoQuality)),
		VideoContainer:    new(api.VideoContainer(o.VideoContainer)),
		AudioFormat:       new(api.AudioFormat(o.AudioFormat)),
		AudioQuality:      clone(o.AudioQuality),
		EmbedThumbnail:    clone(o.EmbedThumbnail),
		EmbedMetadata:     clone(o.EmbedMetadata),
		EmbedChapters:     clone(o.EmbedChapters),
		Subtitles:         new(o.Subtitles),
		SubtitleLangs:     new(o.SubtitleLangs),
		SponsorblockMode:  new(api.SponsorblockMode(o.SponsorblockMode)),
		UseCookies:        new(o.UseCookies),
		SaveToServer:      clone(o.SaveToServer),
		DownloadToBrowser: clone(o.DownloadToBrowser),
	}
	if o.SponsorblockCategories != nil {
		cats := make([]api.SponsorblockCategory, len(o.SponsorblockCategories))
		for i, c := range o.SponsorblockCategories {
			cats[i] = api.SponsorblockCategory(c)
		}
		out.SponsorblockCategories = &cats
	}
	return out
}

func toJob(j jobs.Job) (api.Job, error) {
	id, err := uuid.Parse(j.ID)
	if err != nil {
		return api.Job{}, err
	}
	out := api.Job{
		Id:         id,
		Url:        j.URL,
		Kind:       api.JobKind(j.Kind),
		Options:    fromOptions(j.Options),
		State:      api.JobState(j.State),
		CreatedAt:  j.CreatedAt,
		StartedAt:  clone(j.StartedAt),
		FinishedAt: clone(j.FinishedAt),
		ExpiresAt:  clone(j.ExpiresAt),
		Files:      make([]api.JobFile, 0, len(j.Files)),
	}
	if j.Phase != nil {
		out.Phase = new(api.JobPhase(*j.Phase))
	}
	if j.Error != "" {
		out.Error = new(j.Error)
	}
	if j.ErrorCode != "" {
		out.ErrorCode = new(api.ErrorCode(j.ErrorCode))
	}
	if !j.ErrorMessage.IsZero() {
		out.ErrorMessage = new(userMessage(j.ErrorMessage))
	}
	if !j.Meta.IsZero() {
		out.Meta = toMeta(j.Meta)
	}
	if j.Progress != nil {
		p, err := toProgress(*j.Progress)
		if err != nil {
			return api.Job{}, err
		}
		out.Progress = &p
	}
	for _, f := range j.Files {
		fid, err := uuid.Parse(f.ID)
		if err != nil {
			return api.Job{}, err
		}
		out.Files = append(out.Files, api.JobFile{Id: fid, Name: f.Name, Size: f.Size, SavedPath: clone(f.SavedPath), Role: fileRole(f.Role)})
	}
	return out, nil
}

func fileRole(r jobs.FileRole) api.FileRole {
	if r == "" {
		return api.Main
	}
	return api.FileRole(r)
}

func toMeta(m ytdlp.Meta) *api.JobMeta {
	return &api.JobMeta{
		Title:           nonEmpty(m.Title),
		Uploader:        nonEmpty(m.Uploader),
		DurationSeconds: clone(m.DurationSeconds),
		Site:            nonEmpty(m.Site),
		PlaylistTitle:   nonEmpty(m.PlaylistTitle),
		PlaylistCount:   clone(m.PlaylistCount),
	}
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toProgress(p ytdlp.Progress) (api.Progress, error) {
	id, err := uuid.Parse(p.JobID)
	if err != nil {
		return api.Progress{}, err
	}
	out := api.Progress{
		JobId:           id,
		Phase:           api.JobPhase(p.Phase),
		Percent:         clone(p.Percent),
		DownloadedBytes: clone(p.DownloadedBytes),
		TotalBytes:      clone(p.TotalBytes),
		Pass:            p.Pass,
		Step:            api.ProgressStep(p.Step),
		StepPercent:     clone(p.StepPercent),
		DoneSteps:       make([]api.ProgressStep, 0, len(p.DoneSteps)),
		DoneBytes:       p.DoneBytes,
	}
	for _, s := range p.DoneSteps {
		out.DoneSteps = append(out.DoneSteps, api.ProgressStep(s))
	}
	if p.Speed != nil {
		out.Speed = new(float64(*p.Speed))
	}
	if p.ETA != nil {
		out.Eta = new(int(*p.ETA))
	}
	if p.Retry != nil {
		out.Retry = &api.ProgressRetry{Attempt: p.Retry.Attempt, Max: p.Retry.Max}
	}
	return out, nil
}

func toJobs(js []jobs.Job) ([]api.Job, error) {
	out := make([]api.Job, 0, len(js))
	for _, j := range js {
		a, err := toJob(j)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func clone[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}
