package conventions_test

import (
	"fmt"
	"go/ast"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

var durationUnits = []string{"Nanosecond", "Microsecond", "Millisecond", "Second", "Minute", "Hour"}

func durationLiteralExempt(rel string) bool {
	if strings.HasSuffix(rel, "_test.go") || strings.HasPrefix(rel, "internal/config/") || strings.HasPrefix(rel, "tools/") {
		return true
	}
	for dir := range strings.SplitSeq(path.Dir(rel), "/") {
		if dir == "testdata" || strings.HasSuffix(dir, "test") || dir == "testutil" {
			return true
		}
	}
	return false
}

func timeImportNames(f *ast.File) []string {
	var names []string
	for _, imp := range f.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err != nil || p != "time" {
			continue
		}
		name := "time"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		names = append(names, name)
	}
	return names
}

func durationLiteralViolations(t *testing.T, root string) []string {
	t.Helper()
	var bad []string
	for _, rel := range goFiles(t, root) {
		if durationLiteralExempt(rel) {
			continue
		}
		fset, f := parseGo(t, root, rel)
		names := timeImportNames(f)
		if ast.IsGenerated(f) || len(names) == 0 {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if ok && slices.Contains(names, pkg.Name) && slices.Contains(durationUnits, sel.Sel.Name) {
				bad = append(bad, fmt.Sprintf("%s:%d: %s.%s", rel, fset.Position(sel.Pos()).Line, pkg.Name, sel.Sel.Name))
			}
			return true
		})
	}
	return bad
}

func TestDurationsLiveInConfig(t *testing.T) {
	assert.Empty(t, durationLiteralViolations(t, repoRoot(t)),
		"name the duration in internal/config's Timings and pass it in through internal/app")
}

func TestDurationCheckCatchesFixture(t *testing.T) {
	assert.Equal(t, []string{
		"internal/pkg/bad.go:8: time.Second",
		"internal/pkg/bad.go:10: clock.Minute",
		"internal/pkg/bad.go:12: time.Millisecond",
	}, durationLiteralViolations(t, "testdata/durations"))
}
