package integration

import (
	"os/exec"
	"testing"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

func TestIntegrationLayer(t *testing.T) {
	_ = ytdlptest.BuildFake(t)
	_ = exec.CommandContext(t.Context(), "true")
}
