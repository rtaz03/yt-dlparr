package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

var (
	_ func(StrictServerInterface, []StrictMiddlewareFunc, StrictHTTPServerOptions) ServerInterface = NewStrictHandlerWithOptions
	_ func(ServerInterface, ServeMux) http.Handler                                                 = HandlerFromMux
)

func TestPoliciesCoverThePhase1Operations(t *testing.T) {
	for _, pattern := range []string{
		"GET /api/info",
		"GET /api/jobs",
		"POST /api/jobs",
		"GET /api/jobs/{jobId}",
		"GET /api/jobs/{jobId}/files/{fileId}",
		"GET /livez",
		"GET /readyz",
		"GET /readyz/{check}",
	} {
		assert.Contains(t, Policies, pattern)
	}
	assert.Equal(t, int64(262144), Policies["POST /api/jobs"].MaxBodyBytes)
	assert.Equal(t, int64(16384), DefaultPolicy.MaxBodyBytes)
}
