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

func commentViolations(t *testing.T, root string, allow []allowedComment) (bad, stale []string) {
	t.Helper()
	used := make([]bool, len(allow))
	for _, rel := range goFiles(t, root) {
		fset, f := parseGo(t, root, rel)
		if ast.IsGenerated(f) {
			continue
		}
		for _, g := range f.Comments {
			for _, c := range g.List {
				if compilerDirective.MatchString(c.Text) || nolintComment.MatchString(c.Text) {
					continue
				}
				allowed := false
				for i, a := range allow {
					if a.Path == rel && a.Comment == c.Text && strings.TrimSpace(a.Reason) != "" {
						used[i], allowed = true, true
					}
				}
				if !allowed {
					bad = append(bad, fmt.Sprintf("%s:%d: %s", rel, fset.Position(c.Pos()).Line, c.Text))
				}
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

func TestGoCodeHasNoCommentsOutsideTheAllowlist(t *testing.T) {
	root := repoRoot(t)
	bad, stale := commentViolations(t, root, loadAllowlist(t, filepath.Join("testdata", "go_comments_allowlist.yaml")))
	assert.Empty(t, bad, "comments outside the allowlist")
	assert.Empty(t, stale, "allowlist entries that match no comment")
}

func TestCommentsCheckCatchesFixture(t *testing.T) {
	root := filepath.Join("testdata", "comments")
	bad, stale := commentViolations(t, root, loadAllowlist(t, filepath.Join(root, "allowlist.yaml")))
	assert.Len(t, bad, 3)
	assert.Equal(t, []string{"fixture.go: // stale entry"}, stale)
}

func TestNolintNeverSilencesABoundaryLinter(t *testing.T) {
	assert.Empty(t, nolintViolations(t, repoRoot(t)))
}

func TestNolintCheckCatchesFixture(t *testing.T) {
	assert.Len(t, nolintViolations(t, filepath.Join("testdata", "nolint")), 5)
}
