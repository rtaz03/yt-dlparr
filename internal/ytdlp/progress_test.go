package ytdlp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProgressPercent(t *testing.T) {
	tests := []struct {
		name string
		in   ProgressEvent
		want *float64
	}{
		{"from total", ProgressEvent{Downloaded: new(1048576.0), Total: new(2490368.0), Estimate: new(9e9)}, new(42.1)},
		{"from estimate", ProgressEvent{Downloaded: new(50.0), Estimate: new(200.0)}, new(25.0)},
		{"from fragments", ProgressEvent{Downloaded: new(50.0), Frag: new(3), Frags: new(12)}, new(25.0)},
		{"fragments without bytes", ProgressEvent{Frag: new(1), Frags: new(3)}, new(33.3)},
		{"nothing known", ProgressEvent{Downloaded: new(50.0)}, nil},
		{"nothing at all", ProgressEvent{}, nil},
		{"zero total falls through", ProgressEvent{Downloaded: new(5.0), Total: new(0.0), Estimate: new(10.0)}, new(50.0)},
		{"zero fragment count", ProgressEvent{Frag: new(1), Frags: new(0)}, nil},
		{"clamped at 100", ProgressEvent{Downloaded: new(300.0), Total: new(200.0)}, new(100.0)},
		{"finished", ProgressEvent{Status: "finished", Downloaded: new(200.0), Total: new(200.0)}, new(100.0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tr ProgressTracker
			got := tr.Update(tt.in).Percent
			require.Equal(t, fmtPtr(tt.want), fmtPtr(got))
		})
	}
}

func fmtPtr(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestProgressFields(t *testing.T) {
	var tr ProgressTracker
	got := tr.Update(ProgressEvent{
		Status:     "downloading",
		Downloaded: new(1048576.0),
		Total:      new(2490368.0),
		Speed:      new(524288.4),
		ETA:        new(3.0),
		Format:     "251",
	})
	b, err := json.Marshal(got)
	require.NoError(t, err)
	want := `{"jobId":"","phase":"downloading","percent":42.1,"downloadedBytes":1048576,"totalBytes":2490368,"speed":524288,"eta":3,"pass":1,"retry":null,"step":"download","stepPercent":42.1,"doneSteps":[],"doneBytes":0}`
	require.Equal(t, want, string(b))
}

func TestProgressNullFields(t *testing.T) {
	var tr ProgressTracker
	got := tr.Update(ProgressEvent{Status: "downloading"})
	b, err := json.Marshal(got)
	require.NoError(t, err)
	want := `{"jobId":"","phase":"downloading","percent":null,"downloadedBytes":null,"totalBytes":null,"speed":null,"eta":null,"pass":1,"retry":null,"step":"download","stepPercent":null,"doneSteps":[],"doneBytes":0}`
	require.Equal(t, want, string(b))
}

func TestProgressTotalFallsBackToEstimate(t *testing.T) {
	var tr ProgressTracker
	got := tr.Update(ProgressEvent{Downloaded: new(10.0), Estimate: new(400.7)})
	require.NotNil(t, got.TotalBytes)
	require.EqualValues(t, 401, *got.TotalBytes)
}

func TestProgressPass(t *testing.T) {
	var tr ProgressTracker
	steps := []struct {
		format string
		want   int
	}{
		{"", 1},
		{"137", 1},
		{"137", 1},
		{"", 1},
		{"251", 2},
		{"251", 2},
		{"137", 3},
	}
	for i, s := range steps {
		got := tr.Update(ProgressEvent{Format: s.format}).Pass
		require.Equal(t, s.want, got, "step %d", i)
	}
}

func TestSponsorBlockBeforeTheDownloadKeepsThePhase(t *testing.T) {
	var tr ProgressTracker
	p, _ := tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: "SponsorBlock"})
	require.Equal(t, StepSponsorblock, p.Step)
	require.Equal(t, PhaseDownloading, p.Phase)
	p, _ = tr.Postprocess(PostprocessEvent{Status: "finished", Postprocessor: "SponsorBlock"})
	require.Equal(t, PhaseDownloading, p.Phase)
	require.NotContains(t, p.DoneSteps, StepSponsorblock)

	p = tr.Update(ProgressEvent{Status: "downloading", Downloaded: new(1.0), Total: new(2.0)})
	require.Equal(t, PhaseDownloading, p.Phase)
	require.Equal(t, StepDownload, p.Step)

	p, _ = tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: "ModifyChapters"})
	require.Equal(t, PhasePostprocessing, p.Phase)
	p, _ = tr.Postprocess(PostprocessEvent{Status: "finished", Postprocessor: "ModifyChapters"})
	require.Contains(t, p.DoneSteps, StepSponsorblock)
}

func TestPostprocessorsWithoutADownloadLineStayOnDownloading(t *testing.T) {
	var tr ProgressTracker
	for _, pp := range []string{"FFmpegMetadata", "ModifyChapters", "EmbedThumbnail"} {
		p, shown := tr.Postprocess(PostprocessEvent{Status: "started", Postprocessor: pp})
		require.True(t, shown, pp)
		assert.Equal(t, PhaseDownloading, p.Phase, pp)
		p, _ = tr.Postprocess(PostprocessEvent{Status: "finished", Postprocessor: pp})
		assert.Equal(t, PhaseDownloading, p.Phase, pp)
		assert.Empty(t, p.DoneSteps, pp)
	}
	assert.Equal(t, PhaseSaving, tr.Save(0, 1).Phase)
}
