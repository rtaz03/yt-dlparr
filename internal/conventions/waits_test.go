package conventions_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type allowedWait struct {
	Path   string `yaml:"path"`
	Test   string `yaml:"test"`
	Reason string `yaml:"reason"`
}

func loadWaitAllowlist(t *testing.T, path string) []allowedWait {
	t.Helper()
	var entries []allowedWait
	require.NoError(t, yaml.Unmarshal(readFile(t, filepath.Dir(path), filepath.Base(path)), &entries))
	return entries
}

func isBareTimerWait(n ast.Node) bool {
	stmt, ok := n.(*ast.ExprStmt)
	if !ok {
		return false
	}
	recv, ok := stmt.X.(*ast.UnaryExpr)
	if !ok || recv.Op != token.ARROW {
		return false
	}
	call, ok := recv.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "time" && (sel.Sel.Name == "After" || sel.Sel.Name == "Tick")
}

func timerWaitViolations(t *testing.T, root string, allow []allowedWait) (bad, stale []string) {
	t.Helper()
	used := make([]bool, len(allow))
	for _, rel := range goFiles(t, root) {
		if !strings.HasSuffix(rel, "_test.go") {
			continue
		}
		fset, f := parseGo(t, root, rel)
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var visit func(n ast.Node) bool
			visit = func(n ast.Node) bool {
				if cc, ok := n.(*ast.CommClause); ok {
					for _, s := range cc.Body {
						ast.Inspect(s, visit)
					}
					return false
				}
				if !isBareTimerWait(n) {
					return true
				}
				for i, a := range allow {
					if a.Path == rel && a.Test == fn.Name.Name && strings.TrimSpace(a.Reason) != "" {
						used[i] = true
						return true
					}
				}
				bad = append(bad, fmt.Sprintf("%s:%d: %s", rel, fset.Position(n.Pos()).Line, fn.Name.Name))
				return true
			}
			ast.Inspect(fn.Body, visit)
		}
	}
	for i, a := range allow {
		if !used[i] {
			stale = append(stale, a.Path+": "+a.Test)
		}
	}
	return bad, stale
}

func TestTestsNeverWaitOnABareTimer(t *testing.T) {
	bad, stale := timerWaitViolations(t, repoRoot(t), loadWaitAllowlist(t, filepath.Join("testdata", "test_waits_allowlist.yaml")))
	assert.Empty(t, bad, "a bare <-time.After or <-time.Tick is a sleep; wait with require.Eventually or the injected clock")
	assert.Empty(t, stale, "allowlist entries that match no wait")
}

func TestTimerWaitCheckCatchesFixture(t *testing.T) {
	root := filepath.Join("testdata", "sleeps")
	bad, stale := timerWaitViolations(t, root, loadWaitAllowlist(t, filepath.Join(root, "allowlist.yaml")))
	assert.Equal(t, []string{"fixture_test.go:9: TestWaitsForRealTime", "fixture_test.go:13: TestTicks"}, bad)
	assert.Equal(t, []string{"fixture_test.go: TestGone"}, stale)
}
