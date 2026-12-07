package jobs

import (
	"sync"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type stallTimer struct {
	after   func(d time.Duration, f func()) (stop func() bool)
	timeout time.Duration
	fire    func()

	mu     sync.Mutex
	gen    uint64
	stop   func() bool
	paused bool
	ended  bool
}

func startStallTimer(after func(time.Duration, func()) func() bool, timeout time.Duration, fire func()) *stallTimer {
	s := &stallTimer{after: after, timeout: timeout, fire: fire}
	if timeout > 0 {
		s.mu.Lock()
		s.armLocked()
		s.mu.Unlock()
	}
	return s
}

func (s *stallTimer) observe(ev ytdlp.Event) {
	if s.timeout <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	if pp, ok := ev.(ytdlp.PostprocessEvent); ok {
		switch pp.Status {
		case "started":
			s.paused = true
		case "finished":
			s.paused = false
		}
	}
	s.disarmLocked()
	if !s.paused {
		s.armLocked()
	}
}

func (s *stallTimer) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended = true
	s.disarmLocked()
}

func (s *stallTimer) armLocked() {
	s.gen++
	gen := s.gen
	s.stop = s.after(s.timeout, func() {
		s.mu.Lock()
		current := gen == s.gen && !s.paused && !s.ended
		s.mu.Unlock()
		if current {
			s.fire()
		}
	})
}

func (s *stallTimer) disarmLocked() {
	s.gen++
	if s.stop != nil {
		s.stop()
		s.stop = nil
	}
}
