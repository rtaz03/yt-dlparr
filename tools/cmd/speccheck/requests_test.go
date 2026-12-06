package speccheck

import (
	"errors"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

const repoRoot = "../../.."

type requestCase struct {
	Name    string         `yaml:"name"`
	Valid   bool           `yaml:"valid"`
	Field   string         `yaml:"field"`
	Schema  *bool          `yaml:"schema"`
	Zod     *bool          `yaml:"zod"`
	Fill    map[string]int `yaml:"fill"`
	Request map[string]any `yaml:"request"`
}

func (c requestCase) schemaCheckable() bool { return c.Schema == nil || *c.Schema }

func (c requestCase) body() map[string]any {
	b := maps.Clone(c.Request)
	for k, n := range c.Fill {
		s, _ := b[k].(string)
		b[k] = s + strings.Repeat("a", n-len(s))
	}
	return b
}

func loadCases(t *testing.T) []requestCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "api", "testdata", "requests.yaml"))
	require.NoError(t, err)
	var cases []requestCase
	require.NoError(t, yaml.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)
	return cases
}

func loadRequestSchema(t *testing.T) *openapi3.Schema {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile(filepath.Join(repoRoot, "api", "openapi.yaml"))
	require.NoError(t, err)
	require.NoError(t, doc.Validate(t.Context()))
	ref := doc.Components.Schemas["CreateJobRequest"]
	require.NotNil(t, ref)
	return ref.Value
}

var uriFormat = openapi3.NewCallbackValidator(func(s string) error {
	u, err := url.Parse(s)
	if err != nil {
		return err
	}
	if !u.IsAbs() {
		return errors.New("not an absolute URI")
	}
	return nil
})

var unsupportedProperty = regexp.MustCompile(`propert(?:y|ies) "?'?([A-Za-z]+)`)

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	var fields []string
	var walk func(error)
	walk = func(err error) {
		if multi, ok := errors.AsType[openapi3.MultiError](err); ok {
			for _, e := range multi {
				walk(e)
			}
			return
		}
		var se *openapi3.SchemaError
		require.ErrorAs(t, err, &se)
		fields = append(fields, fieldOf(se))
	}
	walk(err)
	slices.Sort(fields)
	return slices.Compact(fields)
}

func fieldOf(se *openapi3.SchemaError) string {
	if m := unsupportedProperty.FindStringSubmatch(se.Reason); m != nil {
		return m[1]
	}
	for _, p := range slices.Backward(se.JSONPointer()) {
		if _, err := strconv.Atoi(p); err != nil {
			return p
		}
	}
	return "(root: " + se.Reason + ")"
}

func TestRequestCasesAgreeWithTheSpec(t *testing.T) {
	schema := loadRequestSchema(t)
	for _, c := range loadCases(t) {
		if !c.schemaCheckable() {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			err := schema.VisitJSON(c.body(),
				openapi3.MultiErrors(),
				openapi3.VisitAsRequest(),
				openapi3.EnableJSONSchema2020(),
				openapi3.WithStringFormatValidator("uri", uriFormat),
			)
			if c.Valid {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Equal(t, []string{c.Field}, fieldsOf(t, err), "error: %v", err)
		})
	}
}

func TestRequestCasesAreWellFormed(t *testing.T) {
	names := map[string]bool{}
	var valid, invalid, serverOnly int
	for _, c := range loadCases(t) {
		assert.NotEmpty(t, c.Name)
		assert.False(t, names[c.Name], "duplicate case %q", c.Name)
		names[c.Name] = true
		switch {
		case c.Valid:
			assert.Empty(t, c.Field, "valid case %q names a field", c.Name)
			assert.True(t, c.schemaCheckable(), "valid case %q must be schema-checkable", c.Name)
			valid++
		default:
			assert.NotEmpty(t, c.Field, "invalid case %q names no field", c.Name)
			invalid++
		}
		if !c.schemaCheckable() {
			serverOnly++
		}
		if c.Zod != nil {
			assert.False(t, *c.Zod, "case %q: zod is only ever false", c.Name)
			assert.True(t, !c.Valid && c.schemaCheckable(), "case %q: only a schema-checkable invalid case can skip zod", c.Name)
		}
	}
	assert.Positive(t, valid)
	assert.Positive(t, invalid)
	assert.Positive(t, serverOnly)
}
