package conventions_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

const (
	maxDescriptionWords = 25
	problemJSON         = "application/problem+json"
	probesTag           = "probes"
	useCookiesFlag      = "useCookies"
)

var (
	httpMethods  = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}
	eventSchemas = []string{"Job", "Progress", "JobRemoved"}
)

type spec struct {
	doc, root *yaml.Node
}

func loadSpec(t *testing.T, path string) spec {
	t.Helper()
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(readFile(t, filepath.Dir(path), filepath.Base(path)), &doc))
	require.Len(t, doc.Content, 1)
	return spec{doc: &doc, root: doc.Content[0]}
}

func field(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func pairs(n *yaml.Node) [][2]*yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	out := make([][2]*yaml.Node, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
	}
	return out
}

func (s spec) resolve(n *yaml.Node) *yaml.Node {
	for range 10 {
		ref := field(n, "$ref")
		if ref == nil {
			return n
		}
		n = s.root
		for part := range strings.SplitSeq(strings.TrimPrefix(ref.Value, "#/"), "/") {
			n = field(n, part)
		}
	}
	return n
}

type operation struct {
	name string
	node *yaml.Node
}

func (s spec) operations() []operation {
	var ops []operation
	for _, p := range pairs(field(s.root, "paths")) {
		for _, m := range pairs(p[1]) {
			if slices.Contains(httpMethods, m[0].Value) {
				ops = append(ops, operation{name: strings.ToUpper(m[0].Value) + " " + p[0].Value, node: m[1]})
			}
		}
	}
	return ops
}

func tags(op *yaml.Node) []string {
	var out []string
	if t := field(op, "tags"); t != nil {
		for _, c := range t.Content {
			out = append(out, c.Value)
		}
	}
	return out
}

func walkNodes(n *yaml.Node, visit func(*yaml.Node)) {
	if n == nil {
		return
	}
	visit(n)
	for _, c := range n.Content {
		walkNodes(c, visit)
	}
}

func specHygieneViolations(s spec) []string {
	var bad []string
	walkNodes(s.doc, func(n *yaml.Node) {
		if n.HeadComment != "" || n.LineComment != "" || n.FootComment != "" {
			bad = append(bad, "YAML comment: "+strings.TrimSpace(n.HeadComment+n.LineComment+n.FootComment))
		}
		if d := field(n, "description"); d != nil && len(strings.Fields(d.Value)) > maxDescriptionWords {
			bad = append(bad, fmt.Sprintf("line %d: description over %d words", d.Line, maxDescriptionWords))
		}
	})
	for _, op := range s.operations() {
		if id := field(op.node, "operationId"); id == nil || id.Value == "" {
			bad = append(bad, op.name+": no operationId")
		}
		if len(tags(op.node)) == 0 {
			bad = append(bad, op.name+": no tag")
		}
		if slices.Contains(tags(op.node), probesTag) {
			continue
		}
		for _, r := range pairs(field(op.node, "responses")) {
			if r[0].Value[0] != '4' && r[0].Value[0] != '5' {
				continue
			}
			var types []string
			for _, c := range pairs(field(s.resolve(r[1]), "content")) {
				types = append(types, c[0].Value)
			}
			if !slices.Equal(types, []string{problemJSON}) {
				bad = append(bad, op.name+" "+r[0].Value+": not "+problemJSON)
			}
		}
	}
	return bad
}

func (s spec) cookieProperties() []string {
	var bad []string
	seen := map[*yaml.Node]bool{}
	var walk func(where string, n *yaml.Node)
	walk = func(where string, n *yaml.Node) {
		n = s.resolve(n)
		if n == nil || seen[n] {
			return
		}
		seen[n] = true
		for _, p := range pairs(field(n, "properties")) {
			if carriesCookies(p[0].Value) {
				bad = append(bad, where+": property "+p[0].Value)
			}
			walk(where, p[1])
		}
		walk(where, field(n, "items"))
		walk(where, field(n, "additionalProperties"))
		for _, k := range []string{"allOf", "oneOf", "anyOf"} {
			if l := field(n, k); l != nil {
				for _, c := range l.Content {
					walk(where, c)
				}
			}
		}
	}
	for _, op := range s.operations() {
		for _, r := range pairs(field(op.node, "responses")) {
			for _, c := range pairs(field(s.resolve(r[1]), "content")) {
				walk(op.name+" "+r[0].Value, field(c[1], "schema"))
			}
		}
	}
	schemas := field(field(s.root, "components"), "schemas")
	for _, name := range eventSchemas {
		walk("event "+name, field(schemas, name))
	}
	return bad
}

func TestSpecFollowsTheSpecRules(t *testing.T) {
	assert.Empty(t, specHygieneViolations(loadSpec(t, filepath.Join(repoRoot(t), "api", "openapi.yaml"))))
}

func TestSpecHygieneCheckCatchesFixture(t *testing.T) {
	assert.ElementsMatch(t, []string{
		"YAML comment: # A comment the check must catch.",
		"line 9: description over 25 words",
		"GET /a: no operationId",
		"GET /a 404: not application/problem+json",
		"GET /b: no tag",
	}, specHygieneViolations(loadSpec(t, filepath.Join("testdata", "spec", "hygiene.yaml"))))
}

func TestSpecResponsesAndEventsHaveNoCookies(t *testing.T) {
	assert.Empty(t, loadSpec(t, filepath.Join(repoRoot(t), "api", "openapi.yaml")).cookieProperties())
}

func TestSpecCookiesCheckCatchesFixture(t *testing.T) {
	assert.ElementsMatch(t, []string{
		"GET /a 200: property cookies",
		"event Job: property sessionCookie",
	}, loadSpec(t, filepath.Join("testdata", "spec", "cookies.yaml")).cookieProperties())
}
