package conventions_test

import (
	"go/ast"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	registryFile     = "internal/ytdlp/messages.go"
	specFile         = "api/openapi.yaml"
	templatesVar     = "templates"
	messageCodeEnum  = "MessageCode"
	placeholderParam = "X"
)

var templatePlaceholder = regexp.MustCompile(`\{[A-Za-z0-9]+\}`)

type registry struct {
	consts    map[string]string
	templates map[string]string
}

func (r registry) renderedTemplates() map[string]string {
	out := map[string]string{}
	for code, tmpl := range r.templates {
		out[code] = templatePlaceholder.ReplaceAllString(tmpl, placeholderParam)
	}
	return out
}

func loadRegistry(t *testing.T, root, rel string) registry {
	t.Helper()
	_, f := parseGo(t, root, rel)
	reg := registry{consts: map[string]string{}, templates: map[string]string{}}
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 {
				continue
			}
			switch {
			case gd.Tok == token.CONST:
				reg.consts[vs.Names[0].Name] = stringLit(t, vs.Values[0])
			case gd.Tok == token.VAR && vs.Names[0].Name == templatesVar:
				lit, ok := vs.Values[0].(*ast.CompositeLit)
				require.True(t, ok, "%s is a map literal", templatesVar)
				for _, elt := range lit.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					require.True(t, ok)
					key, ok := kv.Key.(*ast.Ident)
					require.True(t, ok, "%s keys are code constants", templatesVar)
					code, ok := reg.consts[key.Name]
					require.True(t, ok, "%s is declared before %s", key.Name, templatesVar)
					reg.templates[code] = stringLit(t, kv.Value)
				}
			default:
			}
		}
	}
	return reg
}

func stringLit(t *testing.T, e ast.Expr) string {
	t.Helper()
	lit, ok := e.(*ast.BasicLit)
	require.True(t, ok && lit.Kind == token.STRING, "a string literal")
	s, err := strconv.Unquote(lit.Value)
	require.NoError(t, err)
	return s
}

func usedIdents(t *testing.T, root, skip string) map[string]bool {
	t.Helper()
	used := map[string]bool{}
	for _, rel := range goFiles(t, root) {
		if rel == skip || strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "/testdata/") {
			continue
		}
		_, f := parseGo(t, root, rel)
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				used[id.Name] = true
			}
			return true
		})
	}
	return used
}

func specEnum(t *testing.T, root, rel, schema string) []string {
	t.Helper()
	enum := field(field(field(field(loadSpec(t, root+"/"+rel).root, "components"), "schemas"), schema), "enum")
	require.NotNil(t, enum, "%s has an enum", schema)
	out := make([]string, 0, len(enum.Content))
	for _, v := range enum.Content {
		out = append(out, v.Value)
	}
	return out
}

func messageCodeViolations(t *testing.T, root string) []string {
	t.Helper()
	reg := loadRegistry(t, root, registryFile)
	used := usedIdents(t, root, registryFile)
	enum := specEnum(t, root, specFile, messageCodeEnum)
	var bad []string
	for name, code := range reg.consts {
		if !used[name] {
			bad = append(bad, code+": never produced")
		}
		if _, ok := reg.templates[code]; !ok {
			bad = append(bad, code+": no template")
		}
		if !slices.Contains(enum, code) {
			bad = append(bad, code+": not in the "+messageCodeEnum+" enum")
		}
	}
	codes := slices.Collect(maps.Values(reg.consts))
	for _, v := range enum {
		if !slices.Contains(codes, v) {
			bad = append(bad, v+": in the "+messageCodeEnum+" enum but not a code")
		}
	}
	slices.Sort(bad)
	return bad
}

func TestEveryMessageCodeIsProducedAndInTheSpec(t *testing.T) {
	assert.Empty(t, messageCodeViolations(t, repoRoot(t)))
}

func TestMessageCodeCheckCatchesFixture(t *testing.T) {
	assert.Equal(t, []string{
		"extra: in the MessageCode enum but not a code",
		"no_template: no template",
		"not_in_enum: not in the MessageCode enum",
		"unused: never produced",
	}, messageCodeViolations(t, "testdata/msgcodes"))
}
