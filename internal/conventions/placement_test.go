package conventions_test

import (
	"fmt"
	"go/ast"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

var integrationOnlyCalls = map[string][]string{
	"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest": {"Build", "BuildFake", "Main"},
	"os/exec":           {"Command", "CommandContext"},
	"net/http/httptest": {"NewServer", "NewTLSServer", "NewUnstartedServer"},
	"net":               {"Listen", "ListenPacket"},
}

func inIntegrationLayer(rel string) bool {
	parts := strings.Split(rel, "/")
	return parts[0] == "e2e" || slices.Contains(parts[:len(parts)-1], "integration")
}

func placementViolations(t *testing.T, root string) []string {
	t.Helper()
	var bad []string
	for _, rel := range goFiles(t, root) {
		if !strings.HasSuffix(rel, "_test.go") || inIntegrationLayer(rel) {
			continue
		}
		fset, f := parseGo(t, root, rel)
		names := map[string]string{}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if _, ok := integrationOnlyCalls[path]; !ok {
				continue
			}
			name := filepath.Base(path)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			names[name] = path
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			path, ok := names[x.Name]
			if ok && slices.Contains(integrationOnlyCalls[path], sel.Sel.Name) {
				bad = append(bad, fmt.Sprintf("%s:%d: %s.%s belongs in an integration/ folder or e2e/",
					rel, fset.Position(sel.Pos()).Line, x.Name, sel.Sel.Name))
			}
			return true
		})
	}
	return bad
}

func TestSubprocessAndSocketTestsAreNotUnitTests(t *testing.T) {
	assert.Empty(t, placementViolations(t, repoRoot(t)))
}

func TestPlacementCheckCatchesFixture(t *testing.T) {
	assert.Equal(t, []string{
		"bad_test.go:13: ytdlptest.BuildFake belongs in an integration/ folder or e2e/",
		"bad_test.go:14: run.CommandContext belongs in an integration/ folder or e2e/",
		"bad_test.go:15: httptest.NewServer belongs in an integration/ folder or e2e/",
	}, placementViolations(t, filepath.Join("testdata", "placement")))
}
