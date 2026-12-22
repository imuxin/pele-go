package archtest

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/token/preset"
)

type themeChecker struct {
	fset       *token.FileSet
	imports    types.Importer
	forbidden  map[types.Object]string
	mode       types.Type
	identities map[string]bool
}

type themeUse struct {
	position token.Position
	expr     string
	field    string
}

func newThemeChecker(t *testing.T, module string, pkgs map[string]goPackage) themeChecker {
	t.Helper()
	fset := token.NewFileSet()
	imports := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if name := pkgs[path].Export; name != "" {
			return os.Open(name)
		}
		return nil, fmt.Errorf("go list did not report export data for %s", path)
	})
	checker := themeChecker{fset: fset, imports: imports, forbidden: make(map[types.Object]string)}
	checker.identities = map[string]bool{"light": true, "dark": true}
	for _, t := range preset.All() {
		for _, value := range []string{t.Name, t.ID, t.Group} {
			checker.identities[strings.ToLower(value)] = true
		}
	}
	for _, tc := range []struct {
		path   string
		fields []string
	}{
		{module + "/token", []string{"ID", "Name", "Group", "Mode"}},
		{mygoUI, []string{"Dark"}},
	} {
		pkg, err := imports.Import(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		theme := pkg.Scope().Lookup("Theme")
		if theme == nil {
			t.Fatalf("%s.Theme is missing", tc.path)
		}
		for _, name := range tc.fields {
			obj, _, _ := types.LookupFieldOrMethod(theme.Type(), false, pkg, name)
			if field, ok := obj.(*types.Var); !ok || !field.IsField() {
				t.Fatalf("%s.Theme.%s is missing or is not a field", tc.path, name)
			}
			checker.forbidden[obj] = tc.path + ".Theme." + name
		}
		if tc.path == module+"/token" {
			mode := pkg.Scope().Lookup("Mode")
			if mode == nil {
				t.Fatalf("%s.Mode is missing", tc.path)
			}
			checker.mode = mode.Type()
			for _, name := range []string{"ModeLight", "ModeDark"} {
				obj, ok := pkg.Scope().Lookup(name).(*types.Const)
				if !ok {
					t.Fatalf("%s.%s is missing or is not a constant", tc.path, name)
				}
				checker.forbidden[obj] = tc.path + "." + name
			}
		}
	}
	return checker
}

func (c themeChecker) checkPackage(t *testing.T, pkg goPackage) {
	t.Helper()
	files := make([]*ast.File, 0, len(pkg.CompiledGoFiles))
	for _, name := range pkg.CompiledGoFiles {
		if !filepath.IsAbs(name) {
			name = filepath.Join(pkg.Dir, name)
		}
		file, err := parser.ParseFile(c.fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		t.Fatalf("go list did not report compiled sources for %s", pkg.ImportPath)
	}
	for _, use := range c.check(t, pkg.ImportPath, files) {
		t.Errorf("%s: shared UI depends on %s via %s; use semantic tokens", use.position, use.field, use.expr)
	}
}

func (c themeChecker) check(t *testing.T, path string, files []*ast.File) []themeUse {
	t.Helper()
	info := &types.Info{
		Uses:       make(map[*ast.Ident]types.Object),
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	config := types.Config{Importer: c.imports, Sizes: types.SizesFor("gc", runtime.GOARCH)}
	if _, err := config.Check(path, c.fset, files, info); err != nil {
		t.Fatalf("type-check %s: %v", path, err)
	}
	var found []themeUse
	report := func(e ast.Expr, field string) {
		found = append(found, themeUse{c.fset.Position(e.Pos()), types.ExprString(e), field})
	}
	checkCondition := func(cond ast.Expr) {
		if match := c.appearanceIn(cond, info); match != nil {
			report(match, "theme identity in a condition")
		}
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.SelectorExpr:
				if sel := info.Selections[n]; sel != nil {
					if field, ok := c.forbidden[sel.Obj()]; ok {
						report(n, field)
					}
				}
			case *ast.Ident:
				if constant, ok := info.Uses[n].(*types.Const); ok {
					if name, forbidden := c.forbidden[constant]; forbidden {
						report(n, name)
					}
				}
			case *ast.IfStmt:
				checkCondition(n.Cond)
			case *ast.ForStmt:
				checkCondition(n.Cond)
			case *ast.SwitchStmt:
				checkCondition(n.Tag)
			case *ast.CaseClause:
				for _, expr := range n.List {
					checkCondition(expr)
				}
			}
			return true
		})
	}
	return found
}

// Appearance values can reach conditions through parameters and helpers as
// well as selectors. Their declared type determines whether they are tokens.
func (c themeChecker) appearanceIn(cond ast.Expr, info *types.Info) ast.Expr {
	if cond == nil {
		return nil
	}
	var match ast.Expr
	ast.Inspect(cond, func(node ast.Node) bool {
		if match != nil {
			return false
		}
		if _, closure := node.(*ast.FuncLit); closure {
			return false
		}
		expr, ok := node.(ast.Expr)
		if !ok {
			return true
		}
		value := info.Types[expr]
		if !value.IsValue() {
			return true
		}
		if value.Value != nil && value.Value.Kind() == constant.String && c.identities[strings.ToLower(constant.StringVal(value.Value))] {
			match = expr
			return false
		}
		if id, ok := expr.(*ast.Ident); ok && types.Identical(value.Type, types.Typ[types.Bool]) {
			switch strings.ToLower(id.Name) {
			case "dark", "light", "isdark", "islight", "darkmode", "lightmode":
				match = id
				return false
			}
		}
		if value.Value != nil || !types.Identical(value.Type, c.mode) {
			return true
		}
		if selector, ok := expr.(*ast.SelectorExpr); ok {
			if sel := info.Selections[selector]; sel != nil && c.forbidden[sel.Obj()] != "" {
				return false
			}
		}
		match = expr
		return false
	})
	return match
}

func checkThemeFixture(t *testing.T, checker themeChecker, module string) {
	t.Helper()
	const source = `package fixture
import (
	look %q
	paint %q
)
type alias = look.Theme
type embedded struct { *alias }
type native = paint.Theme
type nested struct { *native }
type record struct { ID, Name, Group, Mode string; Dark bool }
func check(th embedded, n nested, ctx *paint.Context, mode look.Mode, unrelated record, dark bool) {
	_, _, _, _, _ = unrelated.ID, unrelated.Name, unrelated.Group, unrelated.Mode, unrelated.Dark
	if unrelated.Dark || unrelated.Name == "data" {}
 if dark {}
 if unrelated.Name == "agy-dark" {}
	_ = th.ID
	_ = th.Name
	_ = th.Group
	_ = th.Mode
	_ = n.Dark
	_ = ctx.Theme().Dark
	_ = look.ModeDark
	if mode == "dark" {}
	switch mode { case "light": }
	_ = th.Colors.Background
}
`
	file, err := parser.ParseFile(checker.fset, "theme-fixture.go", fmt.Sprintf(source, module+"/token", mygoUI), parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var expressions []string
	for _, use := range checker.check(t, module+"/internal/archtest/fixture", []*ast.File{file}) {
		expressions = append(expressions, use.expr)
	}
	want := []string{"dark", `"agy-dark"`, "th.ID", "th.Name", "th.Group", "th.Mode", "n.Dark", "ctx.Theme().Dark", "ModeDark", "mode", "mode", `"light"`}
	if !slices.Equal(expressions, want) {
		t.Errorf("theme identity fixture reported %v, want %v", expressions, want)
	}
}
