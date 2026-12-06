package jobs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

var (
	ErrMissing      = errors.New("file is missing")
	ErrShuttingDown = errors.New("shutting down")
)

type ValidationError struct {
	Fields ytdlp.FieldErrors
}

func (e *ValidationError) Error() string {
	return "invalid job: " + strings.Join(slices.Sorted(maps.Keys(e.Fields)), ", ")
}

type Deps struct {
	Runner    Runner
	Stager    Stager
	Publisher Publisher
	Store     Store

	DataDir                      string
	VideoDir, AudioDir           string
	VideoTemplate, AudioTemplate string
	RestrictFilenames            bool
	DenoPath                     string
	MaxConcurrent                int

	Now    func() time.Time
	NewID  func() string
	Logger *slog.Logger
}

type entry struct {
	rec      Record
	progress *ytdlp.Progress
	tracker  ytdlp.ProgressTracker
	staged   uint64

	writeMu sync.Mutex
	written uint64
}

type write struct {
	e   *entry
	seq uint64
	rec Record
}

type Manager struct {
	d      Deps
	log    *slog.Logger
	ctx    context.Context //nolint:containedctx // the manager's lifetime, cancelled by Shutdown and parent of every run
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	jobs    map[string]*entry
	queue   []string
	running int
	pending []write
	closed  bool
}

func New(ctx context.Context, d Deps) *Manager {
	if d.MaxConcurrent < 1 {
		d.MaxConcurrent = 1
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	return &Manager{d: d, log: log, ctx: ctx, cancel: cancel, jobs: map[string]*entry{}}
}

func (m *Manager) Create(_ context.Context, rawURL string, o ytdlp.Options) (Job, error) {
	env := ytdlp.Env{VideoDir: m.d.VideoDir != "", AudioDir: m.d.AudioDir != ""}
	fields := o.Validate(env)
	url, err := ytdlp.ValidateURL(rawURL)
	if err != nil {
		if fields == nil {
			fields = ytdlp.FieldErrors{}
		}
		fields["url"] = err.Error()
	}
	if fields != nil {
		return Job{}, &ValidationError{Fields: fields}
	}
	o.ApplyDefaults(env)

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Job{}, ErrShuttingDown
	}
	m.wg.Add(1)
	defer m.wg.Done()
	e := &entry{rec: Record{
		ID:        m.d.NewID(),
		URL:       url,
		Kind:      o.Kind(),
		Options:   o,
		State:     StateQueued,
		CreatedAt: m.d.Now(),
		Files:     []File{},
	}}
	m.jobs[e.rec.ID] = e
	m.put(e)
	job := e.job()
	m.queue = append(m.queue, e.rec.ID)
	m.dispatch() //nolint:contextcheck // runs derive from the manager's lifetime context, not the request's
	m.unlock()   //nolint:contextcheck // store writes use the manager's lifetime context, not the request's
	return job, nil
}

func (m *Manager) List(_ context.Context) []Job {
	m.mu.Lock()
	es := slices.Collect(maps.Values(m.jobs))
	slices.SortFunc(es, func(a, b *entry) int {
		return cmp.Or(b.rec.CreatedAt.Compare(a.rec.CreatedAt), cmp.Compare(b.rec.ID, a.rec.ID))
	})
	out := make([]Job, len(es))
	for i, e := range es {
		out[i] = e.job()
	}
	m.mu.Unlock()
	return out
}

func (m *Manager) Get(_ context.Context, id string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	return e.job(), nil
}

func (m *Manager) FilePath(_ context.Context, jobID, fileID string) (string, error) {
	m.mu.Lock()
	e, ok := m.jobs[jobID]
	var f File
	var kind ytdlp.Kind
	if ok {
		kind = e.rec.Kind
		i := slices.IndexFunc(e.rec.Files, func(f File) bool { return f.ID == fileID })
		ok = i >= 0
		if ok {
			f = e.rec.Files[i]
			f.SavedPath = clonePtr(f.SavedPath)
		}
	}
	m.mu.Unlock()
	if !ok {
		return "", ErrNotFound
	}

	root, rel := m.stagingDir(jobID), f.StagedPath
	if f.SavedPath != nil {
		root, rel = m.saveDir(kind), *f.SavedPath
	}
	if root == "" || rel == "" {
		return "", ErrMissing
	}
	p, err := files.Contained(root, filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		if errors.Is(err, files.ErrNotContained) || errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%w: %w", ErrMissing, err)
		}
		return "", err
	}
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrMissing
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: not a regular file", ErrMissing)
	}
	return p, nil
}

func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.cancel()

	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) dispatch() {
	for !m.closed && m.running < m.d.MaxConcurrent && len(m.queue) > 0 {
		id := m.queue[0]
		m.queue = m.queue[1:]
		e := m.jobs[id]
		if e == nil || e.rec.State != StateQueued {
			continue
		}
		now := m.d.Now()
		e.rec.State = StateRunning
		e.rec.StartedAt = &now
		e.rec.Phase = new(PhaseDownloading)
		e.tracker = ytdlp.ProgressTracker{}
		m.put(e)
		m.running++
		m.wg.Go(func() { m.run(id) })
	}
}

func (m *Manager) put(e *entry) {
	e.staged++
	m.pending = append(m.pending, write{e: e, seq: e.staged, rec: e.rec.Clone()})
}

func (m *Manager) unlock() {
	ws := m.pending
	m.pending = nil
	m.mu.Unlock()
	for _, w := range ws {
		m.write(w)
	}
}

func (m *Manager) write(w write) {
	w.e.writeMu.Lock()
	defer w.e.writeMu.Unlock()
	if w.seq <= w.e.written {
		return
	}
	w.e.written = w.seq
	if err := m.d.Store.Put(context.WithoutCancel(m.ctx), w.rec); err != nil {
		m.log.ErrorContext(m.ctx, "job store put failed", slog.String(logKeyJob, w.rec.ID), slog.Any(logKeyErr, err))
	}
}

func (e *entry) job() Job {
	return Job{Record: e.rec.Clone(), Progress: cloneProgress(e.progress)}
}

func (m *Manager) stagingDir(jobID string) string {
	return filepath.Join(m.d.DataDir, "staging", jobID)
}

func (m *Manager) saveDir(k ytdlp.Kind) string {
	if k == ytdlp.KindAudio {
		return m.d.AudioDir
	}
	return m.d.VideoDir
}

func (m *Manager) template(k ytdlp.Kind) string {
	if k == ytdlp.KindAudio {
		return m.d.AudioTemplate
	}
	return m.d.VideoTemplate
}

const (
	logKeyJob  = "job"
	logKeyErr  = "err"
	logKeyExit = "exit"
)
