package e2e

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestE2ELayer(t *testing.T) {
	_ = httptest.NewServer(http.NotFoundHandler())
}
