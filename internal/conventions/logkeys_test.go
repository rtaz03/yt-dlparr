package conventions_test

import (
	"go/ast"
	"go/build"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	vocabularyDir = "internal/logattr"
	slogPath      = "log/slog"
)

var slogKeyFuncs = []string{"Any", "Bool", "Duration", "Float64", "Group", "Int", "Int64", "String", "Time", "Uint64"}

type typeChecker struct {
	fset *token.FileSet
	imp  types.Importer
}

func newTypeChecker() typeChecker {
	fset := token.NewFileSet()
	return typeChecker{fset: fset, imp: importer.ForCompiler(fset, "source", nil)}
}

func (c typeChecker) check(t *testing.T, dir string) (*token.FileSet, []*ast.File, *types.Info) {
	t.Helper()
	pkg, err := build.Default.ImportDir(dir, 0)
	require.NoError(t, err)
	fset := c.fset
	var files []*ast.File
	for _, name := range pkg.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		require.NoError(t, err)
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: c.imp}
	_, err = conf.Check(dir, fset, files, info)
	require.NoError(t, err, dir)
	return fset, files, info
}

func logVocabulary(t *testing.T, c typeChecker, root string) map[string]bool {
	t.Helper()
	_, _, info := c.check(t, filepath.Join(root, vocabularyDir))
	vocab := map[string]bool{}
	for id, obj := range info.Defs {
		c, ok := obj.(*types.Const)
		if ok && id.IsExported() && c.Val().Kind() == constant.String && c.Parent() == c.Pkg().Scope() {
			vocab[constant.StringVal(c.Val())] = true
		}
	}
	return vocab
}

func isSlogKeyFunc(info *types.Info, fun ast.Expr) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := info.Uses[sel.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == slogPath && slices.Contains(slogKeyFuncs, fn.Name())
}

func isSlogAttr(info *types.Info, lit *ast.CompositeLit) bool {
	tv, ok := info.Types[lit]
	if !ok {
		return false
	}
	n, ok := tv.Type.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == slogPath && n.Obj().Name() == "Attr"
}

func logKeyViolations(t *testing.T, c typeChecker, dir string, vocab map[string]bool) []string {
	t.Helper()
	fset, files, info := c.check(t, dir)
	var bad []string
	check := func(key ast.Expr) {
		tv, ok := info.Types[key]
		if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
			return
		}
		if k := constant.StringVal(tv.Value); !vocab[k] {
			bad = append(bad, filepath.Base(fset.Position(key.Pos()).Filename)+": "+k)
		}
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if len(n.Args) > 0 && isSlogKeyFunc(info, n.Fun) {
					check(n.Args[0])
				}
			case *ast.CompositeLit:
				if isSlogAttr(info, n) {
					for _, el := range n.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Key" {
								check(kv.Value)
							}
						}
					}
				}
			}
			return true
		})
	}
	return bad
}

func productionGoDirs(t *testing.T, root string) []string {
	t.Helper()
	seen := map[string]bool{}
	for _, rel := range goFiles(t, root) {
		if strings.HasSuffix(rel, "_test.go") || strings.HasSuffix(rel, ".gen.go") || strings.Contains(rel, "testdata/") {
			continue
		}
		if !strings.HasPrefix(rel, "internal/") && !strings.HasPrefix(rel, "cmd/") {
			continue
		}
		dir := path.Dir(rel)
		if strings.HasPrefix(dir, "internal/conventions") || strings.HasPrefix(dir, "internal/testutil") || strings.HasSuffix(dir, "test") {
			continue
		}
		seen[dir] = true
	}
	return slices.Sorted(func(yield func(string) bool) {
		for d := range seen {
			if !yield(d) {
				return
			}
		}
	})
}

func TestLogKeysComeFromTheVocabulary(t *testing.T) {
	root := repoRoot(t)
	c := newTypeChecker()
	vocab := logVocabulary(t, c, root)
	require.Contains(t, vocab, "job_id")
	var bad []string
	for _, dir := range productionGoDirs(t, root) {
		for _, v := range logKeyViolations(t, c, filepath.Join(root, dir), vocab) {
			bad = append(bad, dir+"/"+v)
		}
	}
	assert.Empty(t, bad)
}

func TestLogKeyCheckCatchesFixture(t *testing.T) {
	c := newTypeChecker()
	vocab := logVocabulary(t, c, repoRoot(t))
	assert.ElementsMatch(t, []string{
		"fixture.go: job",
		"fixture.go: statusCode",
		"fixture.go: Path",
	}, logKeyViolations(t, c, filepath.Join("testdata", "logkeys"), vocab))
}
