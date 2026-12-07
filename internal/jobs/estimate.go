package jobs

import (
	"math"
	"path/filepath"
	"strings"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp"
)

const (
	maxEstimate = 99
	tempMarker  = ".temp."
)

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true}

type sizeEstimator struct {
	m      *Manager
	id     string
	dir    string
	halt   chan struct{}
	done   chan struct{}
	active bool
}

func (m *Manager) newSizeEstimator(id, dir string) *sizeEstimator {
	return &sizeEstimator{m: m, id: id, dir: dir}
}

func (s *sizeEstimator) observe(ev ytdlp.Event) {
	pp, ok := ev.(ytdlp.PostprocessEvent)
	if !ok {
		return
	}
	switch pp.Status {
	case "started":
		s.stop()
		if s.m.d.SizeSample > 0 && ytdlp.EstimatesSize(pp.Postprocessor) {
			step, _ := ytdlp.PostprocessStep(pp.Postprocessor)
			s.start(step)
		}
	case "finished":
		s.stop()
	}
}

func (s *sizeEstimator) start(step ytdlp.Step) {
	inputs, err := s.m.d.StagingSizes(s.dir)
	if err != nil {
		return
	}
	var total int64
	for name, n := range inputs {
		if isOutput(name) || isImage(name) {
			delete(inputs, name)
			continue
		}
		total += n
	}
	if total <= 0 {
		return
	}
	ticks, stopTicks := s.m.d.Tick(s.m.d.SizeSample)
	s.halt, s.done, s.active = make(chan struct{}), make(chan struct{}), true
	halt, done := s.halt, s.done
	go func() {
		defer close(done)
		defer stopTicks()
		for {
			select {
			case <-halt:
				return
			case <-ticks:
				if p, ok := s.sample(inputs, total); ok {
					s.m.estimate(s.id, step, p)
				}
			}
		}
	}()
}

func (s *sizeEstimator) sample(inputs map[string]int64, total int64) (float64, bool) {
	now, err := s.m.d.StagingSizes(s.dir)
	if err != nil {
		return 0, false
	}
	var out int64
	for name, n := range now {
		if _, input := inputs[name]; input || isImage(name) {
			continue
		}
		out += n
	}
	if out <= 0 {
		return 0, false
	}
	p := math.Round(float64(out)/float64(total)*1000) / 10
	return math.Min(p, maxEstimate), true
}

func isImage(name string) bool {
	return imageExts[strings.ToLower(filepath.Ext(name))]
}

func isOutput(name string) bool {
	return strings.Contains(filepath.Base(name), tempMarker)
}

func (s *sizeEstimator) stop() {
	if !s.active {
		return
	}
	s.active = false
	close(s.halt)
	<-s.done
}
