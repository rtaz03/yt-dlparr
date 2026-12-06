package placement

import (
	"net/http"
	"net/http/httptest"
	run "os/exec"
	"testing"

	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest"
)

func TestUnitLayer(t *testing.T) {
	_ = ytdlptest.BuildFake(t)
	_ = run.CommandContext(t.Context(), "true")
	_ = httptest.NewServer(http.NotFoundHandler())
	_ = httptest.NewRecorder()
}
