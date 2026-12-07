package httpapi

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
)

type specOperation struct {
	pattern     string
	path        string
	hasBody     bool
	responses   map[string]bool
	contentType []string
}

func specOperations(t *testing.T) []specOperation {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.yaml"))
	require.NoError(t, err)
	var spec struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &spec))

	var ops []specOperation
	for path, item := range spec.Paths {
		for method, node := range item {
			if method == "parameters" {
				continue
			}
			var op struct {
				RequestBody *struct {
					Content map[string]any `yaml:"content"`
				} `yaml:"requestBody"`
				Responses map[string]any `yaml:"responses"`
			}
			require.NoError(t, node.Decode(&op))
			o := specOperation{
				pattern:   strings.ToUpper(method) + " " + path,
				path:      path,
				hasBody:   op.RequestBody != nil,
				responses: map[string]bool{},
			}
			for code := range op.Responses {
				o.responses[code] = true
			}
			if op.RequestBody != nil {
				for ct := range op.RequestBody.Content {
					o.contentType = append(o.contentType, ct)
				}
			}
			ops = append(ops, o)
		}
	}
	require.NotEmpty(t, ops)
	return ops
}

func samplePath(path string) string {
	r := strings.NewReplacer("{jobId}", jobID, "{fileId}", fileID, "{check}", "startup")
	return r.Replace(path)
}

func TestEverySpecOperationHasARouteAndAPolicy(t *testing.T) {
	mux := newMux(newHarness(t).deps, errorHooks{log: discardLogger()})
	ops := specOperations(t)
	assert.Len(t, api.Policies, len(ops))
	for _, op := range ops {
		t.Run(op.pattern, func(t *testing.T) {
			method, _, _ := strings.Cut(op.pattern, " ")
			r := httptest.NewRequestWithContext(t.Context(), method, samplePath(op.path), nil)
			_, pattern := mux.Handler(r)
			assert.Equal(t, op.pattern, pattern)

			p, ok := api.Policies[op.pattern]
			require.True(t, ok, "no policy entry")
			assert.ElementsMatch(t, op.contentType, p.ContentTypes)
			if op.hasBody {
				assert.True(t, op.responses["413"], "takes a body but declares no 413")
				assert.True(t, op.responses["415"], "takes a body but declares no 415")
			}
			if p.RequiresReady {
				assert.True(t, op.responses["503"], "requiresReady but declares no 503")
			}
			if !p.Probe && !strings.HasPrefix(op.path, "/readyz") && op.path != "/livez" {
				assert.True(t, op.responses["403"], "Host-checked but declares no 403")
			}
		})
	}
}

func TestPhaseTwoOperationsDeclareTheirStatusesAndPolicies(t *testing.T) {
	byPattern := map[string]specOperation{}
	for _, op := range specOperations(t) {
		byPattern[op.pattern] = op
	}
	want := map[string][]string{
		"POST /api/jobs":                {"201", "400", "429", "503", "507"},
		"POST /api/jobs/{jobId}/cancel": {"200", "404", "409"},
		"DELETE /api/jobs/{jobId}":      {"204", "404", "409"},
		"GET /api/events":               {"200"},
	}
	for pattern, codes := range want {
		op, ok := byPattern[pattern]
		require.True(t, ok, "spec lacks %s", pattern)
		for _, code := range codes {
			assert.True(t, op.responses[code], "%s declares no %s", pattern, code)
		}
	}
	assert.True(t, api.Policies["GET /api/events"].Streaming)
}

func TestUnknownRoutesTakeTheDefaultPolicy(t *testing.T) {
	assert.Equal(t, api.DefaultPolicy, policyFor(""))
	assert.Equal(t, api.DefaultPolicy, policyFor("/api/"))
	assert.Equal(t, api.Policies["POST /api/jobs"], policyFor("POST /api/jobs"))
}
