package conventions_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type allowedComment struct {
	Path    string `yaml:"path"`
	Comment string `yaml:"comment"`
	Reason  string `yaml:"reason"`
}

var (
	nolintComment     = regexp.MustCompile(`^//nolint:[a-z0-9_]+(,[a-z0-9_]+)* // \S`)
	compilerDirective = regexp.MustCompile(`^//(go:[a-z]+|line |export |extern )`)
	anyNolint         = regexp.MustCompile(`^//\s*nolint\b(:([A-Za-z0-9_,-]+))?`)
	boundaryLinters   = []string{"depguard", "gomoddirectives", "gomodguard", "gomodguard_v2", "nolintlint", "forbidigo", "all"}
)

func parseGo(t *testing.T, root, rel string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), readFile(t, root, rel), parser.ParseComments)
	require.NoError(t, err)
	return fset, f
}

func loadAllowlist(t *testing.T, path string) []allowedComment {
	t.Helper()
	var entries []allowedComment
	require.NoError(t, yaml.Unmarshal(readFile(t, filepath.Dir(path), filepath.Base(path)), &entries))
	return entries
}

const wholeFile = "*"

func commentsIn(t *testing.T, root, rel string) []foundComment {
	t.Helper()
	kind := commentKindOf(rel)
	if kind != kindGo {
		text := readFile(t, root, rel)
		if strings.HasSuffix(rel, genTSSuffix) && goStyleHeader.Match(firstLine(text)) {
			return nil
		}
		return scanComments(kind, string(text))
	}
	fset, f := parseGo(t, root, rel)
	if ast.IsGenerated(f) {
		return nil
	}
	var out []foundComment
	for _, g := range f.Comments {
		for _, c := range g.List {
			out = append(out, foundComment{Line: fset.Position(c.Pos()).Line, Text: c.Text})
		}
	}
	return out
}

func isDirectiveComment(rel, text string) bool {
	if kind := commentKindOf(rel); kind != kindGo {
		return isDirective(kind, text)
	}
	return compilerDirective.MatchString(text) || nolintComment.MatchString(text)
}

func commentViolations(t *testing.T, root string, allow []allowedComment) (bad, stale []string) {
	t.Helper()
	used := make([]bool, len(allow))
	files := walkFiles(t, root, func(rel string) bool { return commentKindOf(rel) != kindNone })
	for _, rel := range files {
		for _, c := range commentsIn(t, root, rel) {
			if isDirectiveComment(rel, c.Text) {
				continue
			}
			allowed := false
			for i, a := range allow {
				if a.Path == rel && (a.Comment == c.Text || a.Comment == wholeFile) && strings.TrimSpace(a.Reason) != "" {
					used[i], allowed = true, true
				}
			}
			if !allowed {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", rel, c.Line, c.Text))
			}
		}
	}
	for i, a := range allow {
		if !used[i] {
			stale = append(stale, a.Path+": "+a.Comment)
		}
	}
	return bad, stale
}

func nolintViolations(t *testing.T, root string) []string {
	t.Helper()
	var bad []string
	for _, rel := range goFiles(t, root) {
		fset, f := parseGo(t, root, rel)
		for _, g := range f.Comments {
			for _, c := range g.List {
				m := anyNolint.FindStringSubmatch(c.Text)
				if m == nil {
					continue
				}
				if m[2] == "" || hasBoundaryLinter(m[2]) {
					bad = append(bad, fmt.Sprintf("%s:%d: %s", rel, fset.Position(c.Pos()).Line, c.Text))
				}
			}
		}
	}
	return bad
}

func hasBoundaryLinter(list string) bool {
	for l := range strings.SplitSeq(list, ",") {
		if slices.Contains(boundaryLinters, l) {
			return true
		}
	}
	return false
}

func TestNoFileHasCommentsOutsideTheAllowlist(t *testing.T) {
	root := repoRoot(t)
	bad, stale := commentViolations(t, root, loadAllowlist(t, filepath.Join("testdata", "comments_allowlist.yaml")))
	assert.Empty(t, bad, "comments outside the allowlist")
	assert.Empty(t, stale, "allowlist entries that match no comment")
}

func TestCommentsCheckCatchesFixture(t *testing.T) {
	root := filepath.Join("testdata", "comments")
	bad, stale := commentViolations(t, root, loadAllowlist(t, filepath.Join(root, "allowlist.yaml")))
	assert.Equal(t, []string{
		".gitignore:1: # an ignore-file comment the check must catch",
		"Dockerfile:2: # a Dockerfile comment the check must catch",
		"Dockerfile:4: # trailing, caught",
		"config.yaml:2: # a YAML comment the check must catch",
		"config.yaml:7: # a comment inside a block scalar",
		"config.yaml:8: # trailing, caught",
		"config.yaml:10: # caught after an apostrophe in a plain value",
		"config.yaml:14: # caught after a quoted script in a block scalar",
		"data.jsonc:2: // a JSONC comment the check must catch",
		"fixture.go:1: // Package fixture has a doc comment the check must catch.",
		"fixture.go:4: /* A block comment the check must catch. */",
		"fixture.go:13: // a trailing comment the check must catch",
		"justfile:1: # a justfile comment the check must catch",
		"notgen.gen.ts:1: // a comment in a file without the generated header",
		"page.html:2: <!-- an HTML comment the check must catch -->",
		"shell.sh:3: # a header the check must catch",
		"shell.sh:5: # a trailing comment the check must catch",
		"shell.sh:10: # shellcheck disable=SC2016",
		"shell.sh:12: # caught after a quote inside a command substitution",
		"shell.sh:13: # caught after ANSI-C quoting",
		"shell.sh:16: # caught inside a quoted script",
		"style.css:2: /* a CSS comment the check must catch */",
		"web.ts:4: // a TypeScript comment the check must catch",
		"web.ts:7: /* a block comment the check must catch */",
		"web.ts:8: /* caught in a template */",
		"web.ts:10: // caught after an apostrophe",
	}, bad)
	assert.Equal(t, []string{"fixture.go: // stale entry"}, stale)
}

func TestNolintNeverSilencesABoundaryLinter(t *testing.T) {
	assert.Empty(t, nolintViolations(t, repoRoot(t)))
}

func TestNolintCheckCatchesFixture(t *testing.T) {
	assert.Len(t, nolintViolations(t, filepath.Join("testdata", "nolint")), 5)
}
