package jobs

import (
	"sync"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

type EventKind string

const (
	EventJob      EventKind = "job"
	EventProgress EventKind = "progress"
	EventRemoved  EventKind = "job-removed"
)

type Event struct {
	Kind      EventKind
	Job       *Job
	Progress  *ytdlp.Progress
	RemovedID string
	Owner     string
}

const subscriberBuffer = 64

type subscriber struct {
	ch     chan Event
	viewer Viewer
}

type broadcaster struct {
	mu     sync.Mutex
	subs   map[*subscriber]struct{}
	closed bool
}

func (b *broadcaster) subscribe(v Viewer) (<-chan Event, func()) {
	s := &subscriber{ch: make(chan Event, subscriberBuffer), viewer: v}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		close(s.ch)
		return s.ch, func() {}
	}
	if b.subs == nil {
		b.subs = map[*subscriber]struct{}{}
	}
	b.subs[s] = struct{}{}
	return s.ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.dropLocked(s)
	}
}

func (b *broadcaster) publish(ev Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs {
		if !s.viewer.Sees(ev.Owner) {
			continue
		}
		select {
		case s.ch <- ev:
		default:
			b.dropLocked(s)
		}
	}
}

func (b *broadcaster) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for s := range b.subs {
		b.dropLocked(s)
	}
}

func (b *broadcaster) dropLocked(s *subscriber) {
	if _, ok := b.subs[s]; ok {
		delete(b.subs, s)
		close(s.ch)
	}
}
