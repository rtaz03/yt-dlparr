package conventions_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

var (
	xssSinks     = regexp.MustCompile(`\.(innerHTML|outerHTML)\b|\binsertAdjacentHTML\b|\bdocument\.write(ln)?\b|\bnew\s+Function\b|(^|[^\w.])eval\s*\(|\.eval\s*\(|\bdangerouslySetInnerHTML\b|\bsrc[Dd]oc\b`)
	lineComment  = regexp.MustCompile(`(^|[^:])//.*$`)
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
)

func isWebTest(rel string) bool {
	return strings.HasSuffix(rel, ".test.ts") || strings.HasSuffix(rel, ".test.tsx")
}

func xssViolations(t *testing.T, root string) []string {
	t.Helper()
	files := walkFiles(t, root, func(rel string) bool {
		return strings.HasPrefix(rel, "web/src/") && !strings.HasPrefix(rel, orvalDir) &&
			(strings.HasSuffix(rel, ".ts") || strings.HasSuffix(rel, ".tsx")) && !isWebTest(rel)
	})
	var bad []string
	for _, rel := range files {
		src := blockComment.ReplaceAllStringFunc(string(readFile(t, root, rel)), func(c string) string {
			return strings.Repeat("\n", strings.Count(c, "\n"))
		})
		for i, line := range strings.Split(src, "\n") {
			line = lineComment.ReplaceAllString(line, "$1")
			if m := xssSinks.FindString(line); m != "" {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", rel, i+1, strings.TrimLeft(m, " (=")))
			}
		}
	}
	return bad
}

func TestWebCodeUsesNoHTMLOrCodeSinks(t *testing.T) {
	assert.Empty(t, xssViolations(t, repoRoot(t)))
}

func TestXSSSinkCheckCatchesFixture(t *testing.T) {
	assert.ElementsMatch(t, []string{
		"web/src/sinks.ts:2: .innerHTML",
		"web/src/sinks.ts:3: .outerHTML",
		"web/src/sinks.ts:4: insertAdjacentHTML",
		"web/src/sinks.ts:5: document.write",
		"web/src/sinks.ts:6: document.writeln",
		"web/src/sinks.ts:7: new Function",
		"web/src/sinks.ts:8: eval(",
		"web/src/sinks.ts:9: .eval(",
		"web/src/components/ui/frame.tsx:4: dangerouslySetInnerHTML",
		"web/src/components/ui/frame.tsx:5: srcDoc",
	}, xssViolations(t, "testdata/xss"))
}
