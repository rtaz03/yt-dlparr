package integration_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

const notSupportedYet = "Not supported yet."

const currentPhase = 1

type requestCase struct {
	Name    string         `yaml:"name"`
	Valid   bool           `yaml:"valid"`
	Field   string         `yaml:"field"`
	Since   int            `yaml:"since"`
	Fill    map[string]int `yaml:"fill"`
	Request map[string]any `yaml:"request"`
}

func (c requestCase) body(t *testing.T) string {
	t.Helper()
	b := maps.Clone(c.Request)
	for k, n := range c.Fill {
		s, _ := b[k].(string)
		b[k] = s + strings.Repeat("a", n-len(s))
	}
	raw, err := json.Marshal(b)
	require.NoError(t, err)
	return string(raw)
}

func loadCases(t *testing.T) []requestCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "api", "testdata", "requests.yaml"))
	require.NoError(t, err)
	var cases []requestCase
	require.NoError(t, yaml.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)
	return cases
}

func TestServerAgreesWithTheRequestCases(t *testing.T) {
	e := startServer(t)
	for _, c := range loadCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			r := e.do(t, http.MethodPost, "/api/jobs", c.body(t), nil)
			if c.Valid && c.Since <= currentPhase {
				assert.Equal(t, http.StatusCreated, r.status, string(r.body))
				return
			}
			require.Equal(t, http.StatusBadRequest, r.status, string(r.body))
			assert.Equal(t, "application/problem+json", r.header.Get("Content-Type"))
			var p struct {
				Fields map[string]string `json:"fields"`
			}
			require.NoError(t, json.Unmarshal(r.body, &p))
			require.NotEmpty(t, p.Fields)

			if c.Valid {
				for field, msg := range p.Fields {
					assert.Equal(t, notSupportedYet, msg, "%s is refused for another reason before phase %d", field, c.Since)
				}
				return
			}
			require.Contains(t, p.Fields, c.Field)
			assert.NotEqual(t, notSupportedYet, p.Fields[c.Field])
			for field, msg := range p.Fields {
				if field != c.Field {
					assert.Equal(t, notSupportedYet, msg, "unexpected invalid field %s", field)
				}
			}
		})
	}
}
