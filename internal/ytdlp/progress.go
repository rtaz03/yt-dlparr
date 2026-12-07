package ytdlp

import "math"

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
}

type Retry struct {
	Attempt int `json:"attempt"`
	Max     int `json:"max"`
}

type ProgressTracker struct {
	pass   int
	format string
}

func (t *ProgressTracker) Start() Progress {
	if t.pass == 0 {
		t.pass = 1
	}
	return Progress{Phase: PhaseDownloading, Pass: t.pass}
}

func (t *ProgressTracker) Update(e ProgressEvent) Progress {
	if t.pass == 0 {
		t.pass = 1
	}
	if e.Format != "" {
		if t.format != "" && e.Format != t.format {
			t.pass++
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

	return Progress{
		Phase:           PhaseDownloading,
		Percent:         percent,
		DownloadedBytes: round(e.Downloaded),
		TotalBytes:      round(total),
		Speed:           round(e.Speed),
		ETA:             round(e.ETA),
		Pass:            t.pass,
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
