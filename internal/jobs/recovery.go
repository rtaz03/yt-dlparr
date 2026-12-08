package jobs

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

var (
	errInterruptedSaving  = ytdlp.UserError{Code: ytdlp.CodeInterruptedSaving}
	errInterruptedTooMany = ytdlp.UserError{Code: ytdlp.CodeInterruptedTooMany}
	errCookiesLost        = ytdlp.UserError{Code: ytdlp.CodeCookiesLost}
	errCookiesInvalid     = ytdlp.UserError{Code: ytdlp.CodeCookiesInvalid}
	errStoredInvalid      = ytdlp.UserError{Code: ytdlp.CodeStoredInvalid}
)

func (m *Manager) recover(ctx context.Context) error {
	recs, err := m.d.Store.List(ctx)
	if err != nil {
		return fmt.Errorf("load jobs: %w", err)
	}
	slices.SortFunc(recs, func(a, b Record) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	now := m.d.Now()

	var expired []Record
	var clean []string
	m.mu.Lock()
	for _, r := range recs {
		if r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
			expired = append(expired, r)
			continue
		}
		e := &entry{rec: r.Clone()}
		if e.rec.State == StateFailed && e.rec.ErrorMessage.IsZero() {
			e.rec.ErrorMessage = legacyMessage(e.rec.Error)
		}
		m.jobs[r.ID] = e
		if !r.State.Terminal() {
			m.log.InfoContext(ctx, "job recovered", m.jobAttrs(e, slog.String(logattr.State, string(r.State)), slog.Int(logattr.Attempt, r.Attempts+1))...)
		}
		if m.recoverLocked(e) {
			clean = append(clean, r.ID)
		}
	}
	m.unlock(ctx)

	for _, r := range expired {
		m.log.InfoContext(ctx, "job expired", ownedAttrs(r.ID, r.Owner)...)
		if err := m.d.Store.Delete(ctx, r.ID); err != nil {
			m.log.ErrorContext(ctx, "job store delete failed", slog.String(logattr.JobID, r.ID), slog.Any(logattr.Err, err))
		}
		m.removeStaging(r.ID)
	}
	for _, id := range clean {
		m.removeStaging(id)
	}
	return nil
}

func (m *Manager) recoverLocked(e *entry) bool {
	if !e.rec.State.Terminal() && !m.validStored(e.rec) {
		m.finishLocked(e, StateFailed, failure{code: ErrorCodeInterrupted, msg: errStoredInvalid})
		return true
	}
	crashed := e.rec.State == StateRunning
	if crashed {
		if e.rec.Phase != nil && *e.rec.Phase == PhaseSaving {
			m.finishLocked(e, StateFailed, failure{code: ErrorCodeInterrupted, msg: errInterruptedSaving})
			return false
		}
		e.rec.Attempts++
		if e.rec.Attempts >= m.d.CrashAttempts {
			m.finishLocked(e, StateFailed, failure{code: ErrorCodeInterrupted, msg: errInterruptedTooMany})
			return true
		}
		e.rec.State = StateQueued
		e.rec.Phase = nil
		e.rec.StartedAt = nil
		m.putLocked(e)
	}
	if e.rec.State != StateQueued {
		return false
	}
	if e.rec.Options.UseCookies {
		m.finishLocked(e, StateFailed, failure{code: ErrorCodeCookiesLost, msg: errCookiesLost})
		return true
	}
	m.queue = append(m.queue, e.rec.ID)
	return crashed
}

func legacyMessage(text string) ytdlp.UserError {
	for _, c := range ytdlp.Codes() {
		msg := ytdlp.UserError{Code: c}
		if d := msg.Detail(); d == text && !strings.Contains(d, "{") {
			return msg
		}
	}
	return ytdlp.UserError{Code: ytdlp.CodeYtdlpError}
}

func (m *Manager) validStored(r Record) bool {
	env := ytdlp.Env{VideoDir: m.d.VideoDir != "", AudioDir: m.d.AudioDir != "", CookiesAvailable: r.Options.UseCookies}
	url, err := ytdlp.ValidateURL(r.URL)
	return err == nil && url == r.URL && r.Options.Validate(env) == nil && r.Kind == r.Options.Kind()
}

func (m *Manager) expireLoop(ctx context.Context, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			m.expire(ctx)
		}
	}
}

func (m *Manager) expire(ctx context.Context) {
	now := m.d.Now()
	type gone struct {
		id         string
		owner      string
		useCookies bool
	}
	var removed []gone
	m.mu.Lock()
	for _, id := range slices.Sorted(maps.Keys(m.jobs)) {
		e := m.jobs[id]
		if e.rec.State.Terminal() && e.rec.ExpiresAt != nil && !now.Before(*e.rec.ExpiresAt) {
			removed = append(removed, gone{id: id, owner: e.rec.Owner, useCookies: e.rec.Options.UseCookies})
			m.removeLocked(e)
		}
	}
	m.unlock(ctx)
	for _, g := range removed {
		m.log.InfoContext(ctx, "job expired", ownedAttrs(g.id, g.owner)...)
		m.removeStaging(g.id)
		m.removeCookies(g.id, g.useCookies)
	}
}
