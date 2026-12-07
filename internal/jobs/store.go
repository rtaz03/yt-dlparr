package jobs

import (
	"context"
	"errors"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

var ErrNotFound = errors.New("not found")

type Store interface {
	Put(ctx context.Context, r Record) error
	Get(ctx context.Context, id string) (Record, error)
	List(ctx context.Context) ([]Record, error)
	Delete(ctx context.Context, id string) error
}

type Runner interface {
	Run(ctx context.Context, argv []string, on func(ytdlp.Event)) ytdlp.Result
}

type Stager interface {
	Create(jobID string) (string, error)
	Remove(jobID string) error
	RemoveStray(path string, maxFolders int, exts []string) error
}

type CookieJar interface {
	Path(jobID string) (string, error)
	Write(jobID, text string) error
	Remove(jobID string) error
	Sweep() error
}

type Publisher interface {
	Publish(ctx context.Context, staged, stagingDir, saveDir string, progress func(copied, total int64)) (string, error)
	PublishSidecar(ctx context.Context, staged, stagingDir, saveDir, mainSaved string) (string, error)
}
