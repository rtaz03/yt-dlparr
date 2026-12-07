package conventions_test

import (
	"go/build"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

const thisModule = "github.com/rtaz03/yt-dlparr"

var acceptedRuntimeModules = []string{
	"github.com/oapi-codegen/runtime",
	"github.com/google/uuid",
	"github.com/apapsch/go-jsonmerge/v2",
}

type listedPackage struct {
	ImportPath string `yaml:"importPath"`
	Standard   bool   `yaml:"standard"`
}

func binaryDeps(t *testing.T, root, mainPkg string) []listedPackage {
	t.Helper()
	seen := map[string]bool{}
	var out []listedPackage
	var visit func(importPath, srcDir string)
	visit = func(importPath, srcDir string) {
		if importPath == "C" || importPath == "unsafe" || seen[importPath] {
			return
		}
		seen[importPath] = true
		p, err := build.Import(importPath, srcDir, 0)
		require.NoError(t, err, importPath)
		out = append(out, listedPackage{ImportPath: p.ImportPath, Standard: p.Goroot})
		for _, imp := range p.Imports {
			visit(imp, p.Dir)
		}
	}
	visit(mainPkg, root)
	return out
}

func inModule(importPath, module string) bool {
	return importPath == module || strings.HasPrefix(importPath, module+"/")
}

func binaryDepViolations(pkgs []listedPackage) []string {
	var bad []string
	for _, p := range pkgs {
		switch {
		case p.Standard:
		case strings.HasSuffix(path.Base(p.ImportPath), "test"), path.Base(p.ImportPath) == "testutil":
			bad = append(bad, p.ImportPath+": a test helper package")
		case inModule(p.ImportPath, "github.com/stretchr/testify"):
			bad = append(bad, p.ImportPath+": testify")
		case inModule(p.ImportPath, thisModule):
		case slices.ContainsFunc(acceptedRuntimeModules, func(m string) bool { return inModule(p.ImportPath, m) }):
		default:
			bad = append(bad, p.ImportPath+": not the standard library, this module or an accepted runtime module")
		}
	}
	return bad
}

func TestBinaryDependsOnlyOnAcceptedModules(t *testing.T) {
	pkgs := binaryDeps(t, repoRoot(t), thisModule+"/cmd/yt-dlparr")
	require.Greater(t, len(pkgs), 1)
	assert.Empty(t, binaryDepViolations(pkgs))
}

func TestBinaryDepsCheckCatchesFixture(t *testing.T) {
	var pkgs []listedPackage
	require.NoError(t, yaml.Unmarshal(readFile(t, filepath.Join("testdata", "deps"), "packages.yaml"), &pkgs))
	assert.Equal(t, []string{
		"github.com/rtaz03/yt-dlparr/internal/ytdlp/ytdlptest: a test helper package",
		"github.com/rtaz03/yt-dlparr/internal/testutil: a test helper package",
		"github.com/stretchr/testify/require: testify",
		"github.com/example/other: not the standard library, this module or an accepted runtime module",
	}, binaryDepViolations(pkgs))
}
