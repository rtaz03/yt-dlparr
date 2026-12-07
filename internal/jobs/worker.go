package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/nfo"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const (
	nfoExt             = ".nfo"
	stagingPlaceholder = "<staging>"
	cookiesPlaceholder = "<cookies>"
)

const (
	errStorage       ytdlp.UserError = "Couldn't save the file. Check the server log for details."
	errOutsideStage  ytdlp.UserError = "The file landed outside its download folder and was deleted. Check the server's filename templates."
	errFileMissing   ytdlp.UserError = "yt-dlp's file is missing."
	errMultipleFiles ytdlp.UserError = "yt-dlp reported more than one file."
	errCouldntRun    ytdlp.UserError = "yt-dlp couldn't run."
	errNoFile        ytdlp.UserError = "yt-dlp finished without a file."
	errLiveSOCKS     ytdlp.UserError = "Live streams can't go through a SOCKS proxy."
	errTimedOut      ytdlp.UserError = "The download timed out."
	errStalled       ytdlp.UserError = "The download stopped making progress."
	errSaveShutdown  ytdlp.UserError = "Shutdown interrupted saving the file. Retry the download."
)

func (m *Manager) run(e *entry, runYtdlp func(argv []string, on func(ytdlp.Event)) ytdlp.Result) {
	defer func() {
		m.mu.Lock()
		m.running--
		m.dispatchLocked()
		m.unlock(m.ctx)
	}()

	m.mu.Lock()
	rec := e.rec.Clone()
	m.release()
	id, useCookies := rec.ID, rec.Options.UseCookies
	defer m.removeCookies(id, useCookies)

	var cookiesFile string
	if useCookies && m.d.Cookies != nil {
		p, err := m.d.Cookies.Path(id)
		if err != nil {
			m.log.ErrorContext(m.ctx, "cookies file path", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
			m.fail(id, ErrorCodeStorage, string(errStorage))
			return
		}
		cookiesFile = p
	}

	dir, err := m.d.Stager.Create(id)
	if err != nil {
		m.log.ErrorContext(m.ctx, "create staging folder", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
		m.fail(id, ErrorCodeStorage, string(errStorage))
		return
	}

	cfg := ytdlp.ArgvConfig{
		StagingDir:        dir,
		CacheDir:          filepath.Join(m.d.DataDir, "cache", "yt-dlp"),
		DenoPath:          m.d.DenoPath,
		Template:          m.template(rec.Kind),
		RestrictFilenames: m.d.RestrictFilenames,
		MaxFilesize:       m.d.MaxFilesize,
		CookiesFile:       cookiesFile,
		Network:           m.d.Network,
	}
	stop := func() bool { return false }
	if m.d.JobTimeout > 0 {
		stop = m.d.AfterFunc(m.d.JobTimeout, func() { m.timeout(e) })
	}
	home := ytdlp.OutputDir(dir, cfg.Template)
	stall := startStallTimer(m.d.AfterFunc, m.d.StallTimeout, func() { m.stalled(e) })
	sizes := m.newSizeEstimator(id, dir)
	var meta *ytdlp.MetaEvent
	res := runYtdlp(ytdlp.BuildArgv(cfg, rec.Options, rec.URL), func(ev ytdlp.Event) {
		if me, ok := ev.(ytdlp.MetaEvent); ok && meta == nil {
			meta = &me
		}
		stall.observe(ev)
		sizes.observe(ev)
		m.onEvent(id, ev)
	})
	sizes.stop()
	stall.end()
	stop()
	m.removeCookies(id, useCookies)

	m.mu.Lock()
	killed := errors.Is(res.Err, context.Canceled)
	cancelled, timedOut, stalled := e.cancelAsked, e.timedOut && killed, e.stalled && killed
	m.release()
	switch {
	case res.Succeeded():
	case cancelled:
		m.removeStaging(id)
		m.finish(id, StateCancelled, "", "")
		return
	case m.ctx.Err() != nil:
		m.removeStaging(id)
		m.requeue(id)
		return
	case timedOut:
		m.removeStaging(id)
		m.fail(id, ErrorCodeTimeout, string(errTimedOut))
		return
	case stalled:
		m.removeStaging(id)
		m.fail(id, ErrorCodeStalled, string(errStalled))
		return
	default:
		msg := hidePaths(failureText(res, m.d.MaxFilesize), map[string]string{home: stagingPlaceholder, dir: stagingPlaceholder, cfg.CookiesFile: cookiesPlaceholder})
		m.removeStaging(id)
		if res.Err != nil {
			m.log.WarnContext(m.ctx, "yt-dlp run failed", slog.String(logattr.JobID, id), slog.Int(logattr.ExitCode, res.ExitCode), slog.Any(logattr.Err, res.Err))
		}
		m.fail(id, ErrorCodeYtdlp, msg, slog.Int(logattr.ExitCode, res.ExitCode))
		return
	}

	out := m.collect(id, rec, dir, home, res.Files[0], meta)
	if out.cancelled || !m.settle(id, out) {
		m.removeStaging(id)
		m.finish(id, StateCancelled, "", "")
	}
}

func (m *Manager) timeout(e *entry) {
	m.mu.Lock()
	defer m.release()
	if m.closed || e.rec.State != StateRunning {
		return
	}
	e.timedOut = true
	m.log.WarnContext(m.ctx, "job timed out", m.jobAttrs(e)...)
	if e.cancelRun != nil {
		e.cancelRun()
	}
}

func (m *Manager) stalled(e *entry) {
	m.mu.Lock()
	defer m.release()
	if m.closed || e.rec.State != StateRunning {
		return
	}
	e.stalled = true
	m.log.WarnContext(m.ctx, "job stalled", m.jobAttrs(e)...)
	if e.cancelRun != nil {
		e.cancelRun()
	}
}

type outcome struct {
	files     []File
	code      ErrorCode
	msg       ytdlp.UserError
	cancelled bool
	publish   string
}

func failed(code ErrorCode, msg ytdlp.UserError) outcome {
	return outcome{code: code, msg: msg}
}

func (m *Manager) collect(id string, rec Record, dir, home, staged string, meta *ytdlp.MetaEvent) outcome {
	realDir, err := files.Contained(dir, dir)
	if err != nil {
		m.log.ErrorContext(m.ctx, "resolve staging folder", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
		return failed(ErrorCodeStorage, errStorage)
	}
	p, err := files.Contained(home, staged)
	if err != nil {
		m.log.ErrorContext(m.ctx, "reported file outside its folder", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
		m.removeStray(id, dir, staged, strings.Count(m.template(rec.Kind), "/"), rec.Options.FileExts())
		return failed(ErrorCodeYtdlp, errOutsideStage)
	}
	rel, err := filepath.Rel(realDir, p)
	info, statErr := os.Lstat(p)
	if err != nil || rel == "." || statErr != nil || !info.Mode().IsRegular() {
		m.log.ErrorContext(m.ctx, "reported file", slog.String(logattr.JobID, id), slog.Any(logattr.Err, errors.Join(err, statErr)))
		return failed(ErrorCodeYtdlp, errFileMissing)
	}

	if rec.Options.SaveToServer == nil || !*rec.Options.SaveToServer {
		sidecar := m.writeNFO(id, rec, p, meta)
		fs := []File{{Name: filepath.Base(rel), Size: info.Size(), StagedPath: filepath.ToSlash(rel), Role: FileRoleMain}}
		if sidecar.path != "" {
			nfoRel := filepath.Join(filepath.Dir(rel), filepath.Base(sidecar.path))
			fs = append(fs, File{Name: filepath.Base(nfoRel), Size: sidecar.size, StagedPath: filepath.ToSlash(nfoRel), Role: FileRoleNFO})
		}
		return outcome{files: fs, publish: publishNone}
	}
	if !m.enterSaving(id) {
		return outcome{cancelled: true}
	}
	var copied atomic.Bool
	saved, err := m.d.Publisher.Publish(m.ctx, staged, home, m.saveDir(rec.Kind), func(done, total int64) {
		copied.Store(true)
		m.saved(id, done, total)
	})
	if err != nil && m.ctx.Err() != nil && errors.Is(err, context.Canceled) {
		m.log.WarnContext(m.ctx, "publish stopped by shutdown", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
		return failed(ErrorCodeInterrupted, errSaveShutdown)
	}
	if err != nil {
		m.log.ErrorContext(m.ctx, "publish", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
		return failed(ErrorCodeStorage, errStorage)
	}
	mode := publishLink
	if copied.Load() {
		mode = publishCopy
	}
	fs := []File{savedFile(saved, info.Size(), FileRoleMain)}
	if sidecar := m.writeNFO(id, rec, p, meta); sidecar.path != "" {
		if f, ok := m.publishNFO(id, rec, home, sidecar, saved); ok {
			fs = append(fs, f)
		}
	}
	m.removeStaging(id)
	return outcome{files: fs, publish: mode}
}

func savedFile(saved string, size int64, role FileRole) File {
	slashed := filepath.ToSlash(saved)
	return File{Name: filepath.Base(saved), Size: size, SavedPath: &slashed, Role: role}
}

type stagedNFO struct {
	path string
	size int64
}

func (m *Manager) writeNFO(id string, rec Record, mainPath string, meta *ytdlp.MetaEvent) stagedNFO {
	if meta == nil || rec.Kind != ytdlp.KindVideo || rec.Options.EmbedMetadata == nil || !*rec.Options.EmbedMetadata {
		return stagedNFO{}
	}
	body, err := nfo.Render(nfo.Meta{
		Title:     meta.Meta.Title,
		Plot:      meta.Details.Description,
		Premiered: meta.Details.UploadDate,
		Studio:    meta.Meta.Uploader,
		Site:      meta.Details.ExtractorKey,
		ID:        meta.Details.ID,
	})
	if err == nil {
		var path string
		if path, err = files.WriteBeside(mainPath, nfoExt, body); err == nil {
			return stagedNFO{path: path, size: int64(len(body))}
		}
	}
	m.log.WarnContext(m.ctx, "nfo not written", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
	return stagedNFO{}
}

func (m *Manager) publishNFO(id string, rec Record, home string, sidecar stagedNFO, mainSaved string) (File, bool) {
	saved, err := m.d.Publisher.PublishSidecar(m.ctx, sidecar.path, home, m.saveDir(rec.Kind), mainSaved)
	switch {
	case errors.Is(err, files.ErrSidecarExists):
		m.log.WarnContext(m.ctx, "nfo skipped", slog.String(logattr.JobID, id), slog.String(logattr.Reason, "exists"))
		return File{}, false
	case err != nil:
		m.log.WarnContext(m.ctx, "nfo not published", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
		return File{}, false
	}
	return savedFile(saved, sidecar.size, FileRoleNFO), true
}

func (m *Manager) enterSaving(id string) bool {
	m.mu.Lock()
	e := m.jobs[id]
	if e.cancelAsked {
		m.release()
		return false
	}
	m.showProgressLocked(e, e.tracker.Save(0, 0))
	m.unlock(m.ctx)
	return true
}

func (m *Manager) onEvent(id string, ev ytdlp.Event) {
	m.mu.Lock()
	defer m.unlock(m.ctx)
	e := m.jobs[id]
	if e.rec.State != StateRunning {
		return
	}
	switch ev := ev.(type) {
	case ytdlp.ProgressEvent:
		m.showProgressLocked(e, e.tracker.Update(ev))
	case ytdlp.RetryEvent:
		m.log.DebugContext(m.ctx, "job retry", m.jobAttrs(e, slog.Int(logattr.Attempt, ev.Attempt), slog.Int(logattr.MaxAttempts, ev.Max))...)
		m.showProgressLocked(e, e.tracker.Retry(ev))
	case ytdlp.MetaEvent:
		if e.rec.Meta.IsZero() && !ev.Meta.IsZero() {
			e.rec.Meta = ev.Meta.Clone()
			m.putLocked(e)
		}
	case ytdlp.PostprocessEvent:
		if p, changed := e.tracker.Postprocess(ev); changed {
			m.showProgressLocked(e, p)
		}
	}
}

func (m *Manager) estimate(id string, step ytdlp.Step, percent float64) {
	m.mu.Lock()
	defer m.unlock(m.ctx)
	e := m.jobs[id]
	if e == nil || e.rec.State != StateRunning {
		return
	}
	if p, ok := e.tracker.Estimate(step, percent); ok {
		m.showProgressLocked(e, p)
	}
}

func (m *Manager) saved(id string, copied, total int64) {
	m.mu.Lock()
	defer m.unlock(m.ctx)
	e := m.jobs[id]
	if e == nil || e.rec.State != StateRunning {
		return
	}
	m.showProgressLocked(e, e.tracker.Save(copied, total))
}

func (m *Manager) showProgressLocked(e *entry, p ytdlp.Progress) {
	p.JobID = e.rec.ID
	stepChanged := e.progress == nil || e.progress.Step != p.Step
	retryChanged := e.progress != nil && p.Retry != nil && (e.progress.Retry == nil || *e.progress.Retry != *p.Retry)
	if stepChanged && p.Step != "" {
		m.log.DebugContext(m.ctx, "job step", m.jobAttrs(e, slog.String(logattr.Step, string(p.Step)))...)
	}
	e.progress = &p
	m.setPhaseLocked(e, Phase(p.Phase))
	now := m.d.Now()
	if !stepChanged && !retryChanged && !e.lastProgress.IsZero() && now.Sub(e.lastProgress) < m.d.ProgressThrottle {
		return
	}
	e.lastProgress = now
	m.events.publish(Event{Kind: EventProgress, Progress: cloneProgress(e.progress)})
}

func (m *Manager) setPhaseLocked(e *entry, p Phase) {
	if e.rec.Phase != nil && *e.rec.Phase == p {
		return
	}
	e.rec.Phase = new(p)
	m.log.InfoContext(m.ctx, "job phase", m.jobAttrs(e, slog.String(logattr.Phase, string(p)))...)
	if e.progress != nil {
		e.progress.Phase = string(p)
	}
	m.putLocked(e)
}

func (m *Manager) settle(id string, out outcome) bool {
	m.mu.Lock()
	defer m.unlock(m.ctx)
	e := m.jobs[id]
	saving := e.rec.Phase != nil && *e.rec.Phase == PhaseSaving
	if e.cancelAsked && !saving {
		return false
	}
	if out.msg != "" {
		m.finishLocked(e, StateFailed, out.code, string(out.msg))
		return true
	}
	for i := range out.files {
		out.files[i].ID = m.d.NewID()
	}
	e.rec.Files = out.files
	e.publish = out.publish
	m.finishLocked(e, StateCompleted, "", "")
	return true
}

func (m *Manager) fail(id string, code ErrorCode, msg string, attrs ...any) {
	m.finish(id, StateFailed, code, msg, attrs...)
}

func (m *Manager) finish(id string, s State, code ErrorCode, msg string, attrs ...any) {
	m.mu.Lock()
	defer m.unlock(m.ctx)
	m.finishLocked(m.jobs[id], s, code, msg, attrs...)
}

func (m *Manager) finishLocked(e *entry, s State, code ErrorCode, msg string, attrs ...any) {
	now := m.d.Now()
	expires := now.Add(m.d.StagingTTL)
	e.rec.State = s
	e.rec.ErrorCode = code
	e.rec.Error = msg
	e.rec.Phase = nil
	e.rec.FinishedAt = &now
	e.rec.ExpiresAt = &expires
	e.progress = nil
	m.logFinished(e, attrs...)
	m.putLocked(e)
}

func (m *Manager) logFinished(e *entry, attrs ...any) {
	took := slog.Int64(logattr.DurationMS, elapsedMS(e.rec.StartedAt, *e.rec.FinishedAt))
	switch e.rec.State {
	case StateCompleted:
		var size int64
		for _, f := range e.rec.Files {
			size += f.Size
		}
		done := []any{took, slog.Int64(logattr.Bytes, size), slog.Int(logattr.Files, len(e.rec.Files)), slog.String(logattr.Publish, e.publish)}
		m.log.InfoContext(m.ctx, "job completed", m.jobAttrs(e, append(done, attrs...)...)...)
	case StateFailed:
		m.log.WarnContext(m.ctx, "job failed", m.jobAttrs(e, append([]any{took, slog.String(logattr.ErrorCode, string(e.rec.ErrorCode))}, attrs...)...)...)
	case StateCancelled:
		m.log.InfoContext(m.ctx, "job cancelled", m.jobAttrs(e, append([]any{took}, attrs...)...)...)
	case StateQueued, StateRunning:
	}
}

func (m *Manager) requeue(id string) {
	m.mu.Lock()
	defer m.unlock(m.ctx)
	e := m.jobs[id]
	e.rec.State = StateQueued
	e.rec.Phase = nil
	e.rec.StartedAt = nil
	e.progress = nil
	e.cancelRun = nil
	m.log.InfoContext(m.ctx, "job requeued", m.jobAttrs(e)...)
	m.putLocked(e)
}

func (m *Manager) removeStray(id, dir, staged string, maxFolders int, exts []string) {
	if _, err := files.Contained(dir, staged); err != nil {
		if err := m.d.Stager.RemoveStray(staged, maxFolders, exts); err != nil {
			m.log.ErrorContext(m.ctx, "remove stray file", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
		} else {
			m.log.WarnContext(m.ctx, "stray file removed", slog.String(logattr.JobID, id))
		}
	}
	m.removeStaging(id)
}

func (m *Manager) removeStaging(id string) {
	if err := m.d.Stager.Remove(id); err != nil {
		m.log.ErrorContext(m.ctx, "remove staging folder", slog.String(logattr.JobID, id), slog.Any(logattr.Err, err))
	}
}

func hidePaths(text string, placeholders map[string]string) string {
	type swap struct{ path, with string }
	var swaps []swap
	for p, with := range placeholders {
		if p == "" {
			continue
		}
		swaps = append(swaps, swap{p, with})
		if resolved, err := resolveDir(p); err == nil && resolved != p {
			swaps = append(swaps, swap{resolved, with})
		}
	}
	slices.SortFunc(swaps, func(a, b swap) int { return len(b.path) - len(a.path) })
	for _, s := range swaps {
		text = strings.ReplaceAll(text, s.path, s.with)
	}
	return text
}

func resolveDir(p string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved, nil
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(p)), nil
}

func failureText(res ytdlp.Result, maxFilesize string) string {
	noFile := errors.Is(res.Err, ytdlp.ErrNoFile) ||
		(res.Err == nil && len(res.Files) == 0 && (res.ExitCode == 0 || res.ExitCode == 101))
	switch {
	case errors.Is(res.Err, ytdlp.ErrMultipleFiles):
		return string(errMultipleFiles)
	case noFile && res.LiveSkipped:
		return string(errLiveSOCKS)
	case noFile && maxFilesize != "":
		return string(ytdlp.UserError(fmt.Sprintf("Nothing was downloaded. The file is probably larger than the server's limit (%s).", maxFilesize)))
	case noFile:
		return string(errNoFile)
	case res.ErrorText != "":
		return res.ErrorText
	case res.Err != nil:
		return string(errCouldntRun)
	default:
		return string(ytdlp.UserError(fmt.Sprintf("yt-dlp exited with code %d.", res.ExitCode)))
	}
}
