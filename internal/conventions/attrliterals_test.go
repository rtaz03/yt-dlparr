package conventions_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type allowedLiteral struct {
	Path   string `yaml:"path"`
	Text   string `yaml:"text"`
	Reason string `yaml:"reason"`
}

func loadAttrAllowlist(t *testing.T, path string) []allowedLiteral {
	t.Helper()
	var entries []allowedLiteral
	require.NoError(t, yaml.Unmarshal(readFile(t, filepath.Dir(path), filepath.Base(path)), &entries))
	return entries
}

const quotedLiteral = "(?:\"([^\"]*)\"|'([^']*)'|`([^`]*)`)"

const attrNames = "aria-label|aria-valuetext|aria-description|aria-roledescription|title|placeholder|alt"

var (
	attrLiteral   = regexp.MustCompile(`(?:^|\s)(` + attrNames + `)=\s*(?:"([^"]*)"|'([^']*)'|\{\s*` + quotedLiteral + `\s*\})`)
	attrExpr      = regexp.MustCompile(`(?:^|\s)(` + attrNames + `)=\s*\{`)
	branchLiteral = regexp.MustCompile(`(?:\?\?|&&|\|\||\?|:)\s*` + quotedLiteral)
	toastLiteral  = regexp.MustCompile(`\b(toast)(?:\.\w+)?\(\s*` + quotedLiteral)
	fieldLiteral  = regexp.MustCompile(`\b(label|title|description):\s*` + quotedLiteral)
	interpolation = regexp.MustCompile(`\$\{[^}]*\}`)
	anyLetter     = regexp.MustCompile(`\pL`)
)

type literalHit struct {
	kind   string
	text   string
	offset int
}

func braceBody(src string, open int) string {
	depth := 0
	for i := open; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[open+1 : i]
			}
		}
	}
	return src[open+1:]
}

func literalHits(src string) []literalHit {
	var hits []literalHit
	for _, re := range []*regexp.Regexp{attrLiteral, toastLiteral, fieldLiteral} {
		for _, m := range re.FindAllStringSubmatchIndex(src, -1) {
			var groups []string
			for g := 2; g*2 < len(m); g++ {
				if m[g*2] >= 0 {
					groups = append(groups, src[m[g*2]:m[g*2+1]])
				}
			}
			hits = append(hits, literalHit{kind: src[m[2]:m[3]], text: literalText(groups), offset: m[2]})
		}
	}
	for _, m := range attrExpr.FindAllStringSubmatchIndex(src, -1) {
		open := m[1] - 1
		body := braceBody(src, open)
		for _, b := range branchLiteral.FindAllStringSubmatch(body, -1) {
			hits = append(hits, literalHit{kind: src[m[2]:m[3]], text: literalText(b[1:]), offset: m[2]})
		}
	}
	slices.SortStableFunc(hits, func(a, b literalHit) int { return a.offset - b.offset })
	return hits
}

func literalText(groups []string) string {
	for _, g := range groups {
		if g != "" {
			return g
		}
	}
	return ""
}

func isWebSource(rel string) bool {
	return strings.HasPrefix(rel, "web/src/") && !strings.HasPrefix(rel, orvalDir) &&
		!strings.HasSuffix(rel, ".gen.ts") && !isWebTest(rel) &&
		(strings.HasSuffix(rel, ".ts") || strings.HasSuffix(rel, ".tsx"))
}

func attrLiteralViolations(t *testing.T, root string, allow []allowedLiteral) (bad, stale []string) {
	t.Helper()
	used := make([]bool, len(allow))
	allowed := func(rel, text string) bool {
		for i, a := range allow {
			if a.Path == rel && a.Text == text && strings.TrimSpace(a.Reason) != "" {
				used[i] = true
				return true
			}
		}
		return false
	}
	for _, rel := range walkFiles(t, root, isWebSource) {
		src := string(readFile(t, root, rel))
		for _, h := range literalHits(src) {
			if !anyLetter.MatchString(interpolation.ReplaceAllString(h.text, "")) || allowed(rel, h.text) {
				continue
			}
			bad = append(bad, fmt.Sprintf("%s:%d: %s %q", rel, 1+strings.Count(src[:h.offset], "\n"), h.kind, h.text))
		}
	}
	for i, a := range allow {
		if !used[i] {
			stale = append(stale, a.Path+": "+a.Text)
		}
	}
	return bad, stale
}

func TestWebAttributesAndToastsAreTranslated(t *testing.T) {
	bad, stale := attrLiteralViolations(t, repoRoot(t), loadAttrAllowlist(t, filepath.Join("testdata", "attribute_literals_allowlist.yaml")))
	assert.Empty(t, bad, "user-facing text in web/src must go through Lingui (t, msg or Plural)")
	assert.Empty(t, stale, "allowlist entries that match no literal")
}

func TestAttrLiteralCheckCatchesFixture(t *testing.T) {
	root := filepath.Join("testdata", "attrliterals")
	bad, stale := attrLiteralViolations(t, root, loadAttrAllowlist(t, filepath.Join(root, "allowlist.yaml")))
	assert.Equal(t, []string{
		`web/src/bad.tsx:4: aria-label "Close panel"`,
		`web/src/bad.tsx:5: alt "A cat"`,
		`web/src/bad.tsx:6: placeholder "Type here"`,
		`web/src/bad.tsx:7: title "Single quoted"`,
		`web/src/bad.tsx:8: aria-label "${name} link"`,
		`web/src/bad.tsx:9: aria-valuetext "Half done"`,
		`web/src/bad.tsx:15: toast "Saved the file."`,
		`web/src/bad.tsx:16: toast "Couldn't save ${name}."`,
		`web/src/bad.tsx:17: label "Undo"`,
		`web/src/bad.tsx:25: aria-label "Split across lines"`,
		`web/src/bad.tsx:30: title "Template on its own line"`,
		`web/src/bad.tsx:34: aria-label "Wraps\n        inside the value"`,
		`web/src/bad.tsx:36: aria-label "Hide it"`,
		`web/src/bad.tsx:36: aria-label "Show it"`,
		`web/src/bad.tsx:37: title "Named only"`,
		`web/src/bad.tsx:38: title "Fallback"`,
		`web/src/bad.tsx:44: title "Object title"`,
		`web/src/bad.tsx:45: description "Object description"`,
	}, bad)
	assert.Equal(t, []string{"web/src/gone.tsx: Gone"}, stale)
}
