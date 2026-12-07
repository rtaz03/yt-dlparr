package conventions_test

import (
	"fmt"
	"path/filepath"
	"regexp"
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

var (
	attrLiteral   = regexp.MustCompile(`(?:^|\s)(aria-label|aria-valuetext|aria-description|aria-roledescription|title|placeholder|alt)=(?:"([^"]*)"|'([^']*)'|\{\s*` + quotedLiteral + `\s*\})`)
	toastLiteral  = regexp.MustCompile(`\b(toast)(?:\.\w+)?\(\s*` + quotedLiteral)
	labelLiteral  = regexp.MustCompile(`\b(label):\s*` + quotedLiteral)
	interpolation = regexp.MustCompile(`\$\{[^}]*\}`)
	anyLetter     = regexp.MustCompile(`\pL`)
)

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
		for i, line := range strings.Split(string(readFile(t, root, rel)), "\n") {
			for _, re := range []*regexp.Regexp{attrLiteral, toastLiteral, labelLiteral} {
				for _, m := range re.FindAllStringSubmatch(line, -1) {
					text := literalText(m[2:])
					if !anyLetter.MatchString(interpolation.ReplaceAllString(text, "")) || allowed(rel, text) {
						continue
					}
					bad = append(bad, fmt.Sprintf("%s:%d: %s %q", rel, i+1, m[1], text))
				}
			}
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
	}, bad)
	assert.Equal(t, []string{"web/src/gone.tsx: Gone"}, stale)
}
