package jobs

import (
	"slices"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type State string

const (
	StateQueued    State = "queued"
	StateRunning   State = "running"
	StateCompleted State = "completed"
	StateFailed    State = "failed"
	StateCancelled State = "cancelled"
)

func (s State) Valid() bool {
	return s == StateQueued || s == StateRunning || s.Terminal()
}

func (s State) Terminal() bool {
	return s == StateCompleted || s == StateFailed || s == StateCancelled
}

type Phase string

const (
	PhaseDownloading    Phase = "downloading"
	PhasePostprocessing Phase = "postprocessing"
	PhaseSaving         Phase = "saving"
)

type ErrorCode string

const (
	ErrorCodeYtdlp       ErrorCode = "ytdlp"
	ErrorCodeTimeout     ErrorCode = "timeout"
	ErrorCodeStorage     ErrorCode = "storage"
	ErrorCodeInterrupted ErrorCode = "interrupted"
	ErrorCodeCookiesLost ErrorCode = "cookies-lost"
	ErrorCodeStalled     ErrorCode = "stalled"
)

type FileRole string

const (
	FileRoleMain FileRole = "main"
	FileRoleNFO  FileRole = "nfo"
)

type File struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Size       int64    `json:"size"`
	SavedPath  *string  `json:"savedPath"`
	StagedPath string   `json:"stagedPath,omitempty"`
	Role       FileRole `json:"role,omitempty"`
}

type Record struct {
	ID           string          `json:"id"`
	URL          string          `json:"url"`
	Kind         ytdlp.Kind      `json:"kind"`
	Options      ytdlp.Options   `json:"options"`
	State        State           `json:"state"`
	Phase        *Phase          `json:"phase"`
	Error        string          `json:"error"`
	ErrorCode    ErrorCode       `json:"errorCode"`
	ErrorMessage ytdlp.UserError `json:"errorMessage,omitzero"`
	CreatedAt    time.Time       `json:"createdAt"`
	StartedAt    *time.Time      `json:"startedAt"`
	FinishedAt   *time.Time      `json:"finishedAt"`
	ExpiresAt    *time.Time      `json:"expiresAt"`
	Files        []File          `json:"files"`
	Attempts     int             `json:"attempts"`
	Meta         ytdlp.Meta      `json:"meta,omitzero"`
	Owner        string          `json:"owner,omitempty"`
}

type Job struct {
	Record
	Progress *ytdlp.Progress
}

func (r Record) Clone() Record {
	c := r
	c.Options = cloneOptions(r.Options)
	c.Phase = clonePtr(r.Phase)
	c.StartedAt = clonePtr(r.StartedAt)
	c.FinishedAt = clonePtr(r.FinishedAt)
	c.ExpiresAt = clonePtr(r.ExpiresAt)
	c.Meta = r.Meta.Clone()
	c.ErrorMessage = r.ErrorMessage.Clone()
	if r.Files != nil {
		c.Files = make([]File, len(r.Files))
		for i, f := range r.Files {
			f.SavedPath = clonePtr(f.SavedPath)
			c.Files[i] = f
		}
	}
	return c
}

func cloneOptions(o ytdlp.Options) ytdlp.Options {
	o.AudioQuality = clonePtr(o.AudioQuality)
	o.EmbedThumbnail = clonePtr(o.EmbedThumbnail)
	o.EmbedMetadata = clonePtr(o.EmbedMetadata)
	o.EmbedChapters = clonePtr(o.EmbedChapters)
	o.SponsorblockCategories = slices.Clone(o.SponsorblockCategories)
	o.SaveToServer = clonePtr(o.SaveToServer)
	o.DownloadToBrowser = clonePtr(o.DownloadToBrowser)
	return o
}

func cloneProgress(p *ytdlp.Progress) *ytdlp.Progress {
	if p == nil {
		return nil
	}
	c := p.Clone()
	return &c
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}
