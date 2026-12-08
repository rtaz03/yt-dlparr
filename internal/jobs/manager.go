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
	"sync/atomic"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/cookies"
	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/pathsafe"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

var (
	ErrMissing      = errors.New("file is missing")
	ErrShuttingDown = errors.New("shutting down")
	ErrQueueFull    = errors.New("queue is full")
	ErrTooManyJobs  = errors.New("every held job is active")
	ErrLowDisk      = errors.New("not enough free space")
	ErrConflict     = errors.New("not allowed in the job's state")
	errNoCookieJar  = errors.New("no cookie jar configured")

	errPendingAtRelease = errors.New("jobs: store writes pending at a plain unlock")
	errNoExpiryInterval = errors.New("jobs: Deps.ExpiryInterval must be more than zero")
	errNoCrashAttempts  = errors.New("jobs: Deps.CrashAttempts must be at least 1")
	errNoStagingDir     = errors.New("jobs: Deps.StagingDir must be set")
)

type ValidationError struct {
	Fields ytdlp.FieldErrors
}

func (e *ValidationError) Error() string {
	return "invalid job: " + strings.Join(slices.Sorted(maps.Keys(e.Fields)), ", ")
}

type Deps struct {
	Runner       Runner
	Stager       Stager
	Publisher    Publisher
	Store        Store
	Cookies      CookieJar
	FreeSpace    func(path string) (uint64, error)
	StagingSizes func(dir string) (map[string]int64, error)

	DataDir                      string
	StagingDir                   string
	VideoDir, AudioDir           string
	VideoTemplate, AudioTemplate string
	RestrictFilenames            bool
	DenoPath                     string
	MaxConcurrent                int
	MaxQueued                    int
	MaxJobs                      int
	JobTimeout                   time.Duration
	StallTimeout                 time.Duration
	StagingTTL                   time.Duration
	MinFreeSpace                 uint64
	MaxFilesize                  string
	Network                      ytdlp.Network
	ProgressThrottle             time.Duration
	SizeSample                   time.Duration
	ExpiryInterval               time.Duration
	CrashAttempts                int

	Now       func() time.Time
	NewID     func() string
	AfterFunc func(d time.Duration, f func()) (stop func() bool)
	Tick      func(d time.Duration) (ticks <-chan time.Time, stop func())
	Logger    *slog.Logger
}

type entry struct {
	rec          Record
	requestID    string
	publish      string
	progress     *ytdlp.Progress
	tracker      ytdlp.ProgressTracker
	lastProgress time.Time
	cancelRun    context.CancelFunc
	cancelAsked  bool
	timedOut     bool
	stalled      bool
	staged       uint64

	writeMu sync.Mutex
	written uint64
}

type write struct {
	e   *entry
	seq uint64
	rec Record
	del bool
}

type Manager struct {
	d      Deps
	log    *slog.Logger
	ctx    context.Context //nolint:containedctx // the manager's lifetime, cancelled by Shutdown and parent of every run
	cancel context.CancelFunc
	wg     sync.WaitGroup
	events broadcaster

	mu      sync.Mutex
	jobs    map[string]*entry
	queue   []string
	running int
	pending []write
	closed  bool

	loggedQueue, loggedRunning int
	storeFailing               atomic.Bool
}

func New(ctx context.Context, d Deps) (*Manager, error) {
	if d.ExpiryInterval <= 0 {
		return nil, errNoExpiryInterval
	}
	if d.CrashAttempts < 1 {
		return nil, errNoCrashAttempts
	}
	if d.StagingDir == "" {
		return nil, errNoStagingDir
	}
	if d.MaxConcurrent < 1 {
		d.MaxConcurrent = 1
	}
	if d.AfterFunc == nil {
		d.AfterFunc = func(dur time.Duration, f func()) func() bool { return time.AfterFunc(dur, f).Stop }
	}
	if d.StagingSizes == nil {
		d.StagingSizes = files.Sizes
	}
	if d.Tick == nil {
		d.Tick = func(dur time.Duration) (<-chan time.Time, func()) {
			t := time.NewTicker(dur)
			return t.C, t.Stop
		}
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	m := &Manager{d: d, log: log, ctx: ctx, cancel: cancel, jobs: map[string]*entry{}, loggedQueue: -1, loggedRunning: -1}
	if err := m.recover(ctx); err != nil {
		cancel()
		return nil, err
	}
	m.mu.Lock()
	m.dispatchLocked() //nolint:contextcheck // runs derive from the manager's lifetime context
	m.unlock(ctx)
	ticks, stop := d.Tick(d.ExpiryInterval)
	m.wg.Go(func() {
		defer stop()
		m.expireLoop(ctx, ticks)
	})
	return m, nil
}

func (m *Manager) Create(ctx context.Context, v Viewer, rawURL string, o ytdlp.Options, cookieText string) (Job, error) {
	env := ytdlp.Env{VideoDir: m.d.VideoDir != "", AudioDir: m.d.AudioDir != "", CookiesAvailable: cookieText != ""}
	fields := o.Validate(env)
	url, err := ytdlp.ValidateURL(rawURL)
	if err != nil {
		fields = setField(fields, "url", urlMessage(err))
	}
	if cookieText != "" {
		if err := cookies.Validate(cookieText); err != nil {
			fields = setField(fields, "cookies", CookieMessage(err))
		}
	}
	if fields != nil {
		return Job{}, &ValidationError{Fields: fields}
	}
	o.ApplyDefaults(env)

	m.mu.Lock()
	err = m.admitLocked()
	if err == nil {
		m.wg.Add(1)
	}
	m.release()
	if err != nil {
		return Job{}, err
	}
	defer m.wg.Done()
	if err := m.checkFreeSpace(ctx, o); err != nil {
		return Job{}, err
	}
	id := m.d.NewID()
	if o.UseCookies {
		if m.d.Cookies == nil {
			return Job{}, errNoCookieJar
		}
		if err := m.d.Cookies.Write(id, cookieText); err != nil {
			return Job{}, fmt.Errorf("save cookies for job %s: %w", id, err)
		}
	}

	m.mu.Lock()
	if err := m.admitLocked(); err != nil {
		m.release()
		m.removeCookies(jobRef{id: id, owner: v.User}, o.UseCookies)
		return Job{}, err
	}
	evicted, didEvict := m.evictLocked()
	e := &entry{rec: Record{
		ID:        id,
		URL:       url,
		Kind:      o.Kind(),
		Options:   o,
		State:     StateQueued,
		CreatedAt: m.d.Now(),
		Files:     []File{},
		Owner:     v.User,
	}, requestID: logattr.RequestIDFrom(ctx)}
	m.jobs[e.rec.ID] = e
	m.logCreated(e)
	m.putLocked(e)
	job := e.job()
	m.queue = append(m.queue, e.rec.ID)
	m.dispatchLocked() //nolint:contextcheck // runs derive from the manager's lifetime context, not the request's
	m.unlock(ctx)
	if didEvict {
		m.log.InfoContext(ctx, "job evicted", ownedAttrs(evicted.ID, evicted.Owner)...)
		m.removeStaging(evicted.ref())
		m.removeCookies(evicted.ref(), evicted.Options.UseCookies)
	}
	return job, nil
}

func setField(fields ytdlp.FieldErrors, name string, msg ytdlp.UserError) ytdlp.FieldErrors {
	if fields == nil {
		fields = ytdlp.FieldErrors{}
	}
	fields[name] = msg
	return fields
}

func urlMessage(err error) ytdlp.UserError {
	if ue, ok := errors.AsType[ytdlp.UserError](err); ok {
		return ue
	}
	return ytdlp.UserError{Code: ytdlp.CodeURLNotHTTP}
}

func CookieMessage(err error) ytdlp.UserError {
	ie, ok := errors.AsType[*cookies.InvalidError](err)
	if !ok {
		return errCookiesInvalid
	}
	switch ie.Reason {
	case cookies.ReasonTooLarge:
		return ytdlp.UserError{Code: ytdlp.CodeCookiesTooLarge}
	case cookies.ReasonNotText:
		return ytdlp.UserError{Code: ytdlp.CodeCookiesNotText}
	case cookies.ReasonNoEntries:
		return ytdlp.UserError{Code: ytdlp.CodeCookiesEmpty}
	case cookies.ReasonBadLine:
		return ytdlp.UserError{Code: ytdlp.CodeCookiesBadLine, Params: ytdlp.Params{"line": ytdlp.Number(ie.Line)}}
	default:
		return errCookiesInvalid
	}
}

func (m *Manager) admitLocked() error {
	if m.closed {
		return ErrShuttingDown
	}
	if m.d.MaxQueued > 0 && len(m.queue) >= m.d.MaxQueued {
		return ErrQueueFull
	}
	if m.full() && m.oldestFinishedLocked() == nil {
		return ErrTooManyJobs
	}
	return nil
}

func (m *Manager) full() bool {
	return m.d.MaxJobs > 0 && len(m.jobs) >= m.d.MaxJobs
}

func (m *Manager) evictLocked() (Record, bool) {
	if !m.full() {
		return Record{}, false
	}
	oldest := m.oldestFinishedLocked()
	if oldest == nil {
		return Record{}, false
	}
	rec := oldest.rec.Clone()
	m.removeLocked(oldest)
	return rec, true
}

func (m *Manager) oldestFinishedLocked() *entry {
	var oldest *entry
	for _, e := range m.jobs {
		if !e.rec.State.Terminal() {
			continue
		}
		if oldest == nil || finishedBefore(e.rec, oldest.rec) {
			oldest = e
		}
	}
	return oldest
}

func finishedBefore(a, b Record) bool {
	return cmp.Or(finishedAt(a).Compare(finishedAt(b)), cmp.Compare(a.ID, b.ID)) < 0
}

func finishedAt(r Record) time.Time {
	if r.FinishedAt != nil {
		return *r.FinishedAt
	}
	return r.CreatedAt
}

func (m *Manager) checkFreeSpace(ctx context.Context, o ytdlp.Options) error {
	if m.d.FreeSpace == nil {
		return nil
	}
	dirs := [][2]string{{"YTDLPARR_DATA_DIR", m.d.DataDir}, {"YTDLPARR_STAGING_DIR", m.d.StagingDir}}
	if o.SaveToServer != nil && *o.SaveToServer {
		dirs = append(dirs, [2]string{saveSetting(o.Kind()), m.saveDir(o.Kind())})
	}
	for _, dir := range dirs {
		free, err := m.d.FreeSpace(dir[1])
		if err != nil {
			return fmt.Errorf("check free space: %w", err)
		}
		if free < m.d.MinFreeSpace {
			m.log.WarnContext(ctx, "free space below minimum", slog.String(logattr.Setting, dir[0]), slog.Uint64(logattr.Bytes, free))
			return ErrLowDisk
		}
	}
	return nil
}

func saveSetting(k ytdlp.Kind) string {
	if k == ytdlp.KindAudio {
		return "YTDLPARR_AUDIO_DIR"
	}
	return "YTDLPARR_VIDEO_DIR"
}

func (m *Manager) Cancel(ctx context.Context, v Viewer, id string) (Job, error) {
	m.mu.Lock()
	e, ok := m.visibleLocked(v, id)
	if !ok {
		m.release()
		return Job{}, ErrNotFound
	}
	if !m.closed {
		m.wg.Add(1)
		defer m.wg.Done()
	}
	switch e.rec.State {
	case StateQueued:
		if e.cancelAsked {
			job := e.job()
			m.release()
			return job, nil
		}
		e.cancelAsked = true
		m.queue = slices.DeleteFunc(m.queue, func(q string) bool { return q == id })
		m.queueChangedLocked()
		useCookies, ref := e.rec.Options.UseCookies, e.rec.ref()
		m.release()
		m.removeCookies(ref, useCookies)
		m.mu.Lock()
		m.finishLocked(e, StateCancelled, failure{})
		job := e.job()
		m.unlock(ctx)
		return job, nil
	case StateRunning:
		m.log.InfoContext(ctx, "job cancel requested", m.jobAttrs(e)...)
		e.cancelAsked = true
		if e.cancelRun != nil {
			e.cancelRun()
		}
		job := e.job()
		m.release()
		return job, nil
	case StateCompleted, StateFailed, StateCancelled:
	}
	m.release()
	return Job{}, ErrConflict
}

func (m *Manager) Delete(ctx context.Context, v Viewer, id string) error {
	m.mu.Lock()
	e, ok := m.visibleLocked(v, id)
	if !ok {
		m.release()
		return ErrNotFound
	}
	if !e.rec.State.Terminal() {
		m.release()
		return ErrConflict
	}
	if !m.closed {
		m.wg.Add(1)
		defer m.wg.Done()
	}
	useCookies, ref := e.rec.Options.UseCookies, e.rec.ref()
	m.log.InfoContext(ctx, "job deleted", m.jobAttrs(e)...)
	m.removeLocked(e)
	m.unlock(ctx)
	m.removeStaging(ref)
	m.removeCookies(ref, useCookies)
	return nil
}

func (m *Manager) Subscribe(v Viewer) (<-chan Event, func()) {
	return m.events.subscribe(v)
}

func (m *Manager) List(_ context.Context, v Viewer) []Job {
	m.mu.Lock()
	var es []*entry
	for _, e := range m.jobs {
		if v.Sees(e.rec.Owner) {
			es = append(es, e)
		}
	}
	slices.SortFunc(es, func(a, b *entry) int {
		return cmp.Or(b.rec.CreatedAt.Compare(a.rec.CreatedAt), cmp.Compare(b.rec.ID, a.rec.ID))
	})
	out := make([]Job, len(es))
	for i, e := range es {
		out[i] = e.job()
	}
	m.release()
	return out
}

func (m *Manager) Get(_ context.Context, v Viewer, id string) (Job, error) {
	m.mu.Lock()
	defer m.release()
	e, ok := m.visibleLocked(v, id)
	if !ok {
		return Job{}, ErrNotFound
	}
	return e.job(), nil
}

func (m *Manager) visibleLocked(v Viewer, id string) (*entry, bool) {
	e, ok := m.jobs[id]
	if !ok || !v.Sees(e.rec.Owner) {
		return nil, false
	}
	return e, true
}

func (m *Manager) FilePath(_ context.Context, v Viewer, jobID, fileID string) (string, error) {
	m.mu.Lock()
	e, ok := m.visibleLocked(v, jobID)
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
	m.release()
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
	var withCookies []jobRef
	for _, id := range m.queue {
		if e := m.jobs[id]; e != nil && e.rec.Options.UseCookies {
			withCookies = append(withCookies, e.rec.ref())
		}
	}
	m.release()
	m.cancel()
	for _, ref := range withCookies {
		m.removeCookies(ref, true)
	}

	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	defer m.events.close()
	defer m.sweepCookies(ctx)
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) sweepCookies(ctx context.Context) {
	if m.d.Cookies == nil {
		return
	}
	if err := m.d.Cookies.Sweep(); err != nil {
		m.log.ErrorContext(ctx, "remove cookies folder", slog.Any(logattr.Err, err))
	}
}

func (m *Manager) dispatchLocked() {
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
		e.lastProgress = time.Time{}
		e.cancelAsked, e.timedOut, e.stalled = false, false, false
		runYtdlp, cancel := m.newRun(id, e.requestID, e.rec.Owner)
		e.cancelRun = cancel
		m.putLocked(e)
		m.log.InfoContext(m.ctx, "job started", m.jobAttrs(e, slog.Int(logattr.Attempt, e.rec.Attempts+1))...)
		m.running++
		m.wg.Go(func() {
			defer cancel()
			m.run(e, runYtdlp)
		})
	}
	m.queueChangedLocked()
}

func (m *Manager) newRun(id, requestID, owner string) (func(argv []string, on func(ytdlp.Event)) ytdlp.Result, context.CancelFunc) {
	ctx, cancel := context.WithCancel(logattr.WithUser(logattr.WithRequestID(ytdlp.WithJobID(m.ctx, id), requestID), owner))
	return func(argv []string, on func(ytdlp.Event)) ytdlp.Result {
		return m.d.Runner.Run(ctx, argv, on)
	}, cancel
}

func (m *Manager) putLocked(e *entry) {
	e.staged++
	m.pending = append(m.pending, write{e: e, seq: e.staged, rec: e.rec.Clone()})
	job := e.job()
	m.events.publish(Event{Kind: EventJob, Job: &job, Owner: e.rec.Owner})
}

func (m *Manager) removeLocked(e *entry) {
	delete(m.jobs, e.rec.ID)
	e.staged++
	m.pending = append(m.pending, write{e: e, seq: e.staged, rec: Record{ID: e.rec.ID, Owner: e.rec.Owner}, del: true})
	m.events.publish(Event{Kind: EventRemoved, RemovedID: e.rec.ID, Owner: e.rec.Owner})
}

func (m *Manager) release() {
	pending := len(m.pending)
	m.mu.Unlock()
	if pending > 0 {
		panic(errPendingAtRelease)
	}
}

func (m *Manager) unlock(ctx context.Context) {
	ws := m.pending
	m.pending = nil
	m.mu.Unlock()
	for _, w := range ws {
		m.write(ctx, w)
	}
}

func (m *Manager) write(ctx context.Context, w write) {
	w.e.writeMu.Lock()
	defer w.e.writeMu.Unlock()
	if w.seq <= w.e.written {
		return
	}
	w.e.written = w.seq
	ctx = context.WithoutCancel(ctx)
	if w.del {
		if err := m.d.Store.Delete(ctx, w.rec.ID); err != nil {
			m.storeFailing.Store(true)
			m.log.ErrorContext(ctx, "job store delete failed", w.rec.ref().attrs(slog.Any(logattr.Err, err))...)
			return
		}
		m.storeRecovered(ctx)
		return
	}
	if err := m.d.Store.Put(ctx, w.rec); err != nil {
		m.storeFailing.Store(true)
		m.log.ErrorContext(ctx, "job store put failed", w.rec.ref().attrs(slog.Any(logattr.Err, err))...)
		return
	}
	m.storeRecovered(ctx)
}

func (m *Manager) storeRecovered(ctx context.Context) {
	if m.storeFailing.Swap(false) {
		m.log.InfoContext(ctx, "job store writes recovered")
	}
}

func (m *Manager) removeCookies(ref jobRef, used bool) {
	if !used || m.d.Cookies == nil {
		return
	}
	if err := m.d.Cookies.Remove(ref.id); err != nil {
		m.log.ErrorContext(m.ctx, "remove cookies file", ref.attrs(slog.Any(logattr.Err, err))...)
	}
}

func (e *entry) job() Job {
	return Job{Record: e.rec.Clone(), Progress: cloneProgress(e.progress)}
}

func (m *Manager) stagingDir(jobID string) string {
	dir, err := pathsafe.Join(m.d.StagingDir, jobID)
	if err != nil {
		return ""
	}
	return dir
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
	publishLink = "link"
	publishCopy = "copy"
	publishNone = "none"
)

func (m *Manager) jobAttrs(e *entry, attrs ...any) []any {
	out := []any{slog.String(logattr.JobID, e.rec.ID)}
	if e.requestID != "" {
		out = append(out, slog.String(logattr.RequestID, e.requestID))
	}
	if e.rec.Owner != "" {
		out = append(out, slog.String(logattr.User, e.rec.Owner))
	}
	return append(out, attrs...)
}

func ownedAttrs(id, owner string, attrs ...any) []any {
	out := []any{slog.String(logattr.JobID, id)}
	if owner != "" {
		out = append(out, slog.String(logattr.User, owner))
	}
	return append(out, attrs...)
}

type jobRef struct {
	id    string
	owner string
}

func (r Record) ref() jobRef { return jobRef{id: r.ID, owner: r.Owner} }

func (r jobRef) attrs(extra ...any) []any { return ownedAttrs(r.id, r.owner, extra...) }

func (m *Manager) logCreated(e *entry) {
	attrs := []any{
		slog.String(logattr.Kind, string(e.rec.Kind)),
		slog.String(logattr.URLHost, ytdlp.URLHost(e.rec.URL)),
		slog.Bool(logattr.UseCookies, e.rec.Options.UseCookies),
	}
	if m.log.Enabled(m.ctx, slog.LevelDebug) {
		attrs = append(attrs, slog.String(logattr.URL, ytdlp.RedactURL(e.rec.URL)))
	}
	m.log.InfoContext(m.ctx, "job created", m.jobAttrs(e, attrs...)...)
}

func (m *Manager) queueChangedLocked() {
	if len(m.queue) == m.loggedQueue && m.running == m.loggedRunning {
		return
	}
	m.loggedQueue, m.loggedRunning = len(m.queue), m.running
	m.log.DebugContext(m.ctx, "queue changed", slog.Int(logattr.Queued, m.loggedQueue), slog.Int(logattr.Running, m.loggedRunning))
}

func elapsedMS(from *time.Time, to time.Time) int64 {
	if from == nil {
		return 0
	}
	return to.Sub(*from).Milliseconds()
}
