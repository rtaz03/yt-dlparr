package ytdlp

import (
	"math"
	"slices"
)

const PhaseDownloading = "downloading"

type Progress struct {
	JobID           string   `json:"jobId"`
	Phase           string   `json:"phase"`
	Percent         *float64 `json:"percent"`
	DownloadedBytes *int64   `json:"downloadedBytes"`
	TotalBytes      *int64   `json:"totalBytes"`
	Speed           *int64   `json:"speed"`
	ETA             *int64   `json:"eta"`
	Pass            int      `json:"pass"`
	Retry           *Retry   `json:"retry"`
	Step            Step     `json:"step"`
	StepPercent     *float64 `json:"stepPercent"`
	DoneSteps       []Step   `json:"doneSteps"`
	DoneBytes       int64    `json:"doneBytes"`
}

type Retry struct {
	Attempt int `json:"attempt"`
	Max     int `json:"max"`
}

func (p Progress) Clone() Progress {
	p.Percent = clonePtr(p.Percent)
	p.DownloadedBytes = clonePtr(p.DownloadedBytes)
	p.TotalBytes = clonePtr(p.TotalBytes)
	p.Speed = clonePtr(p.Speed)
	p.ETA = clonePtr(p.ETA)
	p.Retry = clonePtr(p.Retry)
	p.StepPercent = clonePtr(p.StepPercent)
	p.DoneSteps = append([]Step{}, p.DoneSteps...)
	return p
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	c := *p
	return &c
}

type ProgressTracker struct {
	pass     int
	format   string
	cur      Progress
	ppActive bool
	finished map[int]bool
	started  bool
	dlSeen   bool
}

func (t *ProgressTracker) init() {
	if t.started {
		return
	}
	t.started = true
	t.pass = 1
	t.cur = Progress{Phase: PhaseDownloading, Pass: 1, Step: StepDownload, DoneSteps: []Step{}}
	t.finished = map[int]bool{}
}

func (t *ProgressTracker) snapshot() Progress {
	t.cur.Phase = phaseOf(t.cur.Step)
	if !t.dlSeen && t.cur.Step != StepSave {
		t.cur.Phase = PhaseDownloading
	}
	return t.cur.Clone()
}

func (t *ProgressTracker) Start() Progress {
	t.init()
	return t.snapshot()
}

func (t *ProgressTracker) Update(e ProgressEvent) Progress {
	t.init()
	t.dlSeen = true
	newPass := false
	if e.Format != "" {
		if t.format != "" && e.Format != t.format {
			t.pass++
			newPass = true
		}
		t.format = e.Format
	}

	total := e.Total
	if !positive(total) {
		total = e.Estimate
	}
	if !positive(total) {
		total = nil
	}

	var percent *float64
	switch {
	case e.Downloaded != nil && total != nil:
		percent = pct(*e.Downloaded / *total)
	case e.Frag != nil && e.Frags != nil && *e.Frags > 0:
		percent = pct(float64(*e.Frag) / float64(*e.Frags))
	}

	t.cur.Percent = percent
	t.cur.DownloadedBytes = round(e.Downloaded)
	t.cur.TotalBytes = round(total)
	t.cur.Speed = round(e.Speed)
	t.cur.ETA = round(e.ETA)
	t.cur.Pass = t.pass
	t.cur.Retry = nil

	step := downloadStep(e.VCodec, e.ACodec)
	if newPass || !t.ppActive {
		t.ppActive = false
		t.cur.Step = step
		t.cur.StepPercent = clonePtr(percent)
	}
	if e.Status == "finished" && !t.finished[t.pass] {
		t.finished[t.pass] = true
		t.markDone(step)
		if n := round(e.Downloaded); n != nil && *n > 0 {
			t.cur.DoneBytes += *n
		} else if total != nil {
			t.cur.DoneBytes += *round(total)
		}
	}
	return t.snapshot()
}

func (t *ProgressTracker) Retry(r RetryEvent) Progress {
	t.init()
	t.cur.Retry = &Retry{Attempt: r.Attempt, Max: r.Max}
	return t.snapshot()
}

func (t *ProgressTracker) Postprocess(e PostprocessEvent) (Progress, bool) {
	t.init()
	step, shown := PostprocessStep(e.Postprocessor)
	if !shown {
		return t.snapshot(), false
	}
	switch e.Status {
	case "started":
		t.ppActive = true
		t.cur.Step = step
		t.cur.StepPercent = nil
		t.cur.Retry = nil
		return t.snapshot(), true
	case "finished":
		if t.cur.Step == step {
			t.ppActive = false
			t.cur.StepPercent = new(100.0)
		}
		if step != StepOther && t.dlSeen {
			t.markDone(step)
		}
		return t.snapshot(), true
	}
	return t.snapshot(), false
}

func (t *ProgressTracker) Estimate(s Step, percent float64) (Progress, bool) {
	t.init()
	if !t.ppActive || t.cur.Step != s {
		return Progress{}, false
	}
	t.cur.StepPercent = &percent
	return t.snapshot(), true
}

func (t *ProgressTracker) Save(done, total int64) Progress {
	t.init()
	t.ppActive = false
	t.cur.Step = StepSave
	t.cur.Retry = nil
	t.cur.StepPercent = nil
	if total > 0 {
		t.cur.StepPercent = pct(float64(done) / float64(total))
	}
	return t.snapshot()
}

func (t *ProgressTracker) markDone(s Step) {
	if !slices.Contains(t.cur.DoneSteps, s) {
		t.cur.DoneSteps = append(t.cur.DoneSteps, s)
	}
}

func positive(f *float64) bool {
	return f != nil && *f > 0 && !math.IsInf(*f, 0)
}

func pct(ratio float64) *float64 {
	if math.IsNaN(ratio) || ratio < 0 {
		return nil
	}
	p := math.Round(math.Min(ratio, 1)*1000) / 10
	return &p
}

func round(f *float64) *int64 {
	if f == nil || math.IsNaN(*f) || math.IsInf(*f, 0) || math.Abs(*f) > math.MaxInt64/2 {
		return nil
	}
	n := int64(math.Round(*f))
	return &n
}
