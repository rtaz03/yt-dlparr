package conventions_test

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rtaz03/yt-dlparr/internal/jobs"
)

var generatedRoots = []string{"Job", "Progress", "JobRemoved", "Info", "Problem", "ValidationProblem"}

func generatedCookieFields(t *testing.T, root, rel string) []string {
	t.Helper()
	_, f := parseGo(t, root, rel)
	specs := map[string]*ast.TypeSpec{}
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			for _, s := range g.Specs {
				if ts, ok := s.(*ast.TypeSpec); ok {
					specs[ts.Name.Name] = ts
				}
			}
		}
	}
	var bad []string
	seen := map[string]bool{}
	var walk func(where string, e ast.Expr)
	walk = func(where string, e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok {
			if ts := specs[id.Name]; ts != nil && !seen[id.Name] {
				seen[id.Name] = true
				walk(id.Name, ts.Type)
			}
			return
		}
		if st, ok := e.(*ast.StarExpr); ok {
			walk(where, st.X)
			return
		}
		if at, ok := e.(*ast.ArrayType); ok {
			walk(where, at.Elt)
			return
		}
		if mt, ok := e.(*ast.MapType); ok {
			walk(where, mt.Value)
			return
		}
		st, ok := e.(*ast.StructType)
		if !ok {
			return
		}
		for _, fl := range st.Fields.List {
			tag := ""
			if fl.Tag != nil {
				tag = reflect.StructTag(strings.Trim(fl.Tag.Value, "`")).Get("json")
			}
			for _, n := range fl.Names {
				if carriesCookies(n.Name) || carriesCookies(strings.Split(tag, ",")[0]) {
					bad = append(bad, where+"."+n.Name)
				}
			}
			walk(where, fl.Type)
		}
	}
	roots := slices.Clone(generatedRoots)
	for name := range specs {
		if strings.HasSuffix(name, "Response") {
			roots = append(roots, name)
		}
	}
	slices.Sort(roots)
	for _, r := range roots {
		walk(r, &ast.Ident{Name: r})
	}
	return bad
}

var cookieName = regexp.MustCompile(`(?i)cookie`)

func carriesCookies(name string) bool {
	return cookieName.MatchString(name) && !strings.EqualFold(name, useCookiesFlag)
}

func cookieFields(types ...reflect.Type) []string {
	var bad []string
	seen := map[reflect.Type]bool{}
	var walk func(where string, t reflect.Type)
	walk = func(where string, t reflect.Type) {
		if seen[t] {
			return
		}
		seen[t] = true
		if k := t.Kind(); k == reflect.Pointer || k == reflect.Slice || k == reflect.Array || k == reflect.Map {
			walk(where, t.Elem())
			return
		}
		if t.Kind() == reflect.Struct {
			for f := range t.Fields() {
				if carriesCookies(f.Name) || carriesCookies(strings.Split(f.Tag.Get("json"), ",")[0]) {
					bad = append(bad, where+"."+f.Name)
				}
				walk(where+"."+f.Name, f.Type)
			}
		}
	}
	for _, t := range types {
		walk(t.String(), t)
	}
	return bad
}

func TestJobsAndRecordsHaveNoCookieFields(t *testing.T) {
	assert.Empty(t, cookieFields(
		reflect.TypeFor[jobs.Job](),
		reflect.TypeFor[jobs.Record](),
	))
}

func TestGeneratedResponsesAndEventsHaveNoCookieFields(t *testing.T) {
	assert.Empty(t, generatedCookieFields(t, repoRoot(t), "internal/httpapi/api/api.gen.go"))
}

func TestGeneratedCookieFieldCheckCatchesFixture(t *testing.T) {
	assert.ElementsMatch(t, []string{
		"Job.Session",
		"Nested.SessionCookie",
	}, generatedCookieFields(t, filepath.Join("testdata", "cookies"), "fixture.go"))
}

type cookieFixture struct {
	Name       string
	UseCookies bool
	Inner      []struct {
		Session map[string]*struct {
			SessionCookie string
		}
	}
	Text string `json:"cookies"`
}

func TestCookieFieldCheckCatchesFixture(t *testing.T) {
	assert.ElementsMatch(t, []string{
		"conventions_test.cookieFixture.Inner.Session.SessionCookie",
		"conventions_test.cookieFixture.Text",
	}, cookieFields(reflect.TypeFor[cookieFixture]()))
}
