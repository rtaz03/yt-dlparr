package conventions_test

import (
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	userErrorType   = "UserError"
	maxMessageWords = 25
)

var (
	sentenceEnd = regexp.MustCompile(`[.!?](\s|$)`)
	formatVerb  = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z]`)
)

func isUserError(t types.Type) bool {
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Name() != userErrorType {
		return false
	}
	b, ok := n.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func typeCheckDir(t *testing.T, dir string) (*token.FileSet, []*ast.File, *types.Info) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		require.NoError(t, err)
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	_, err = conf.Check(dir, fset, files, info)
	require.NoError(t, err)
	return fset, files, info
}

func renderMessage(info *types.Info, e ast.Expr) string {
	if tv, ok := info.Types[e]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value)
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return renderMessage(info, e.X)
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return renderMessage(info, e.X) + renderMessage(info, e.Y)
		}
	case *ast.CallExpr:
		if len(e.Args) == 1 && isUserError(info.Types[e].Type) {
			if _, conv := info.Types[e.Fun]; conv && info.Types[e.Fun].IsType() {
				return renderMessage(info, e.Args[0])
			}
		}
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Sprintf" && len(e.Args) > 0 {
			if lit, ok := e.Args[0].(*ast.BasicLit); ok {
				format, err := strconv.Unquote(lit.Value)
				if err == nil {
					return formatVerb.ReplaceAllString(format, "X")
				}
			}
		}
	default:
	}
	return "X"
}

func userMessages(t *testing.T, dir string) map[string]string {
	t.Helper()
	fset, files, info := typeCheckDir(t, dir)
	out := map[string]string{}
	add := func(e ast.Expr) {
		switch e := e.(type) {
		case *ast.Ident, *ast.SelectorExpr:
			return
		case *ast.CallExpr:
			if !info.Types[e.Fun].IsType() {
				return
			}
		default:
		}
		if tv, ok := info.Types[e]; ok && isUserError(tv.Type) {
			out[fset.Position(e.Pos()).String()] = renderMessage(info, e)
		}
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				for _, v := range n.Values {
					add(v)
				}
			case *ast.ReturnStmt:
				for _, r := range n.Results {
					add(r)
				}
			case *ast.CallExpr:
				for _, a := range n.Args {
					add(a)
				}
				return !isUserError(info.Types[n].Type)
			case *ast.AssignStmt:
				for _, r := range n.Rhs {
					add(r)
				}
			default:
			}
			return true
		})
	}
	return out
}

func messageProblems(msg string) []string {
	var bad []string
	if n := len(strings.Fields(msg)); n > maxMessageWords {
		bad = append(bad, strconv.Itoa(n)+" words")
	}
	if n := len(sentenceEnd.FindAllString(msg, -1)); n < 1 || n > 2 {
		bad = append(bad, strconv.Itoa(n)+" sentences")
	}
	if !strings.HasSuffix(msg, ".") {
		bad = append(bad, "no final period")
	}
	return bad
}

func messageViolations(msgs map[string]string) []string {
	var bad []string
	for at, msg := range msgs {
		if msg == "" {
			continue
		}
		if p := messageProblems(msg); len(p) > 0 {
			bad = append(bad, at+": "+strconv.Quote(msg)+": "+strings.Join(p, ", "))
		}
	}
	slices.Sort(bad)
	return bad
}

func packagesUsingUserError(t *testing.T, root string) []string {
	t.Helper()
	dirs := map[string]bool{}
	for _, rel := range goFiles(t, root) {
		if strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "/testdata/") {
			continue
		}
		if strings.Contains(string(readFile(t, root, rel)), userErrorType) {
			dirs[filepath.Join(root, filepath.Dir(rel))] = true
		}
	}
	return slices.Sorted(maps.Keys(dirs))
}

func TestUserMessagesAreShortSentences(t *testing.T) {
	dirs := packagesUsingUserError(t, repoRoot(t))
	require.NotEmpty(t, dirs)
	all := map[string]string{}
	for _, dir := range dirs {
		msgs := userMessages(t, dir)
		maps.Copy(all, msgs)
		assert.Empty(t, messageViolations(msgs), dir)
	}
	assert.NotEmpty(t, all, "the string-typed UserError check found no messages")
}

func TestMessageTemplatesAreShortSentences(t *testing.T) {
	reg := loadRegistry(t, repoRoot(t), registryFile)
	require.NotEmpty(t, reg.templates)
	assert.Empty(t, messageViolations(reg.renderedTemplates()))
}

func TestUserMessageCheckCatchesFixture(t *testing.T) {
	bad := messageViolations(userMessages(t, filepath.Join("testdata", "usermsg")))
	assert.Len(t, bad, 5, strings.Join(bad, "\n"))
}

func TestMessageTemplateCheckCatchesFixture(t *testing.T) {
	reg := loadRegistry(t, filepath.Join("testdata", "msgcodes"), registryFile)
	assert.Equal(t, []string{`long: "No period here": 0 sentences, no final period`}, messageViolations(reg.renderedTemplates()))
}
