package jobs

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rtaz03/yt-dlparr/internal/files"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const stagingPlaceholder = "<staging>"

const (
	errStorage       ytdlp.UserError = "Couldn't save the file. Check the server log for details."
	errOutsideStage  ytdlp.UserError = "yt-dlp reported a file outside its staging folder."
	errFileMissing   ytdlp.UserError = "yt-dlp's file is missing."
	errMultipleFiles ytdlp.UserError = "yt-dlp reported more than one file."
	errCouldntRun    ytdlp.UserError = "yt-dlp couldn't run."
	errNoFile        ytdlp.UserError = "yt-dlp finished without reporting a file."
)

func (m *Manager) run(id string) {
	defer func() {
		m.mu.Lock()
		m.running--
		m.dispatch()
		m.unlock()
	}()

	m.mu.Lock()
	rec := m.jobs[id].rec.Clone()
	m.mu.Unlock()

	dir, err := m.d.Stager.Create(id)
	if err != nil {
		m.log.ErrorContext(m.ctx, "create staging folder", slog.String(logKeyJob, id), slog.Any(logKeyErr, err))
		m.fail(id, ErrorCodeStorage, string(errStorage))
		return
	}

	argv := ytdlp.BuildArgv(ytdlp.ArgvConfig{
		StagingDir:        dir,
		CacheDir:          filepath.Join(m.d.DataDir, "cache", "yt-dlp"),
		DenoPath:          m.d.DenoPath,
		Template:          m.template(rec.Kind),
		RestrictFilenames: m.d.RestrictFilenames,
	}, rec.Options, rec.URL)
	res := m.d.Runner.Run(m.ctx, argv, func(ev ytdlp.Event) { m.onEvent(id, ev) })

	if !res.Succeeded() {
		msg := hideStaging(failureText(res), dir)
		m.removeStaging(id)
		if m.ctx.Err() != nil {
			m.requeue(id)
			return
		}
		if res.Err != nil {
			m.log.WarnContext(m.ctx, "yt-dlp run failed", slog.String(logKeyJob, id), slog.Int(logKeyExit, res.ExitCode), slog.Any(logKeyErr, res.Err))
		}
		m.fail(id, ErrorCodeYtdlp, msg)
		return
	}

	f, code, msg := m.collect(id, rec, dir, res.Files[0])
	if msg != "" {
		m.fail(id, code, string(msg))
		return
	}
	m.complete(id, f)
}

func (m *Manager) collect(id string, rec Record, dir, staged string) (File, ErrorCode, ytdlp.UserError) {
	realDir, err := files.Contained(dir, dir)
	if err != nil {
		m.log.ErrorContext(m.ctx, "resolve staging folder", slog.String(logKeyJob, id), slog.Any(logKeyErr, err))
		return File{}, ErrorCodeStorage, errStorage
	}
	p, err := files.Contained(dir, staged)
	if err != nil {
		m.log.ErrorContext(m.ctx, "reported file", slog.String(logKeyJob, id), slog.Any(logKeyErr, err))
		return File{}, ErrorCodeYtdlp, errOutsideStage
	}
	rel, err := filepath.Rel(realDir, p)
	info, statErr := os.Lstat(p)
	if err != nil || rel == "." || statErr != nil || !info.Mode().IsRegular() {
		m.log.ErrorContext(m.ctx, "reported file", slog.String(logKeyJob, id), slog.Any(logKeyErr, errors.Join(err, statErr)))
		return File{}, ErrorCodeYtdlp, errFileMissing
	}

	if rec.Options.SaveToServer == nil || !*rec.Options.SaveToServer {
		return File{Name: filepath.Base(rel), Size: info.Size(), StagedPath: filepath.ToSlash(rel)}, "", ""
	}
	m.setPhase(id, PhaseSaving)
	saved, err := m.d.Publisher.Publish(staged, dir, m.saveDir(rec.Kind))
	if err != nil {
		m.log.ErrorContext(m.ctx, "publish", slog.String(logKeyJob, id), slog.Any(logKeyErr, err))
		return File{}, ErrorCodeStorage, errStorage
	}
	m.removeStaging(id)
	saved = filepath.ToSlash(saved)
	return File{Name: filepath.Base(filepath.FromSlash(saved)), Size: info.Size(), SavedPath: &saved}, "", ""
}

func (m *Manager) onEvent(id string, ev ytdlp.Event) {
	m.mu.Lock()
	defer m.unlock()
	e := m.jobs[id]
	if e.rec.State != StateRunning {
		return
	}
	switch ev := ev.(type) {
	case ytdlp.ProgressEvent:
		prevPass := 1
		if e.progress != nil {
			prevPass = e.progress.Pass
		}
		p := e.tracker.Update(ev)
		p.JobID = id
		phase := PhaseDownloading
		if e.rec.Phase != nil && *e.rec.Phase == PhasePostprocessing && p.Pass == prevPass {
			phase = PhasePostprocessing
		}
		p.Phase = string(phase)
		e.progress = &p
		m.setPhaseLocked(e, phase)
	case ytdlp.PostprocessEvent:
		m.setPhaseLocked(e, PhasePostprocessing)
		if e.progress != nil {
			e.progress.Phase = string(PhasePostprocessing)
		}
	}
}

func (m *Manager) setPhase(id string, p Phase) {
	m.mu.Lock()
	defer m.unlock()
	m.setPhaseLocked(m.jobs[id], p)
}

func (m *Manager) setPhaseLocked(e *entry, p Phase) {
	if e.rec.Phase != nil && *e.rec.Phase == p {
		return
	}
	e.rec.Phase = new(p)
	if e.progress != nil {
		e.progress.Phase = string(p)
	}
	m.put(e)
}

func (m *Manager) complete(id string, f File) {
	m.mu.Lock()
	defer m.unlock()
	e := m.jobs[id]
	f.ID = m.d.NewID()
	e.rec.Files = []File{f}
	m.finishLocked(e, StateCompleted, "", "")
}

func (m *Manager) fail(id string, code ErrorCode, msg string) {
	m.mu.Lock()
	defer m.unlock()
	m.finishLocked(m.jobs[id], StateFailed, code, msg)
}

func (m *Manager) finishLocked(e *entry, s State, code ErrorCode, msg string) {
	now := m.d.Now()
	e.rec.State = s
	e.rec.ErrorCode = code
	e.rec.Error = msg
	e.rec.Phase = nil
	e.rec.FinishedAt = &now
	e.progress = nil
	m.put(e)
}

func (m *Manager) requeue(id string) {
	m.mu.Lock()
	defer m.unlock()
	e := m.jobs[id]
	e.rec.State = StateQueued
	e.rec.Phase = nil
	e.rec.StartedAt = nil
	e.progress = nil
	m.put(e)
}

func (m *Manager) removeStaging(id string) {
	if err := m.d.Stager.Remove(id); err != nil {
		m.log.ErrorContext(m.ctx, "remove staging folder", slog.String(logKeyJob, id), slog.Any(logKeyErr, err))
	}
}

func hideStaging(text, dir string) string {
	dirs := []string{dir}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != dir {
		dirs = append(dirs, resolved)
	}
	slices.SortFunc(dirs, func(a, b string) int { return len(b) - len(a) })
	for _, d := range dirs {
		text = strings.ReplaceAll(text, d, stagingPlaceholder)
	}
	return text
}

func failureText(res ytdlp.Result) string {
	switch {
	case errors.Is(res.Err, ytdlp.ErrMultipleFiles):
		return string(errMultipleFiles)
	case res.ErrorText != "":
		return res.ErrorText
	case res.Err != nil:
		return string(errCouldntRun)
	case res.ExitCode == 0 || res.ExitCode == 101:
		return string(errNoFile)
	default:
		return string(ytdlp.UserError(fmt.Sprintf("yt-dlp exited with code %d.", res.ExitCode)))
	}
}
