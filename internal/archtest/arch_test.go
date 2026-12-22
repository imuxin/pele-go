// Package archtest checks production packages against the active Go build.
package archtest

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	mygoModule = "github.com/egoist/mygo"
	mygoUI     = mygoModule + "/ui"
)

// rasterModules are the pure Go glyph and vector rasterizers the raster
// backend may use in place of a window system.
var rasterModules = map[string]bool{
	"github.com/go-text/typesetting": true,
	"github.com/srwiley/rasterx":     true,
	"golang.org/x/image":             true,
}

type goPackage struct {
	ImportPath, Dir, Export            string
	Standard                           bool
	Imports, Deps                      []string
	GoFiles, CompiledGoFiles, CgoFiles []string
	Module                             *struct {
		Path string
		Main bool
	}
}

func TestArchitecture(t *testing.T) {
	pkgs := listPackages(t, "./...")
	var module string
	for path, pkg := range pkgs {
		if pkg.inModule(path) {
			module = path
			break
		}
	}
	if module == "" {
		t.Fatal("go list found no main rendering package")
	}
	paths := slices.Sorted(maps.Keys(pkgs))
	t.Run("dependencies", func(t *testing.T) {
		for _, path := range paths {
			pkg := pkgs[path]
			if !pkg.inModule(module) {
				continue
			}
			checkDependencies(t, module, pkg, pkgs)
		}
	})
	t.Run("theme identity", func(t *testing.T) {
		var shared []string
		for _, path := range paths {
			pkg := pkgs[path]
			if pkg.inModule(module) && boundaryOf(relativePath(module, path)).layer == sharedUI && len(pkg.GoFiles)+len(pkg.CgoFiles) != 0 {
				shared = append(shared, path)
			}
		}
		args := []string{"-compiled", "-export", module + "/token", mygoUI}
		exports := listPackages(t, append(args, shared...)...)
		checker := newThemeChecker(t, module, exports)
		checkThemeFixture(t, checker, module)
		for _, path := range shared {
			t.Run(relativePath(module, path), func(t *testing.T) {
				checker.checkPackage(t, exports[path])
			})
		}
	})
}

func listPackages(t *testing.T, options ...string) map[string]goPackage {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	// The module resolver can add checksums even in readonly mode.
	modDir := t.TempDir()
	for _, name := range []string{"go.mod", "go.sum"} {
		content, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(modDir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const fields = "ImportPath,Dir,Standard,Imports,Deps,GoFiles,CompiledGoFiles,CgoFiles,Export,Module"
	args := []string{"list", "-mod=readonly", "-modfile=" + filepath.Join(modDir, "go.mod"), "-deps", "-json=" + fields}
	cmd := exec.CommandContext(t.Context(), "go", append(args, options...)...)
	cmd.Dir = root
	cmd.Env = append(cmd.Environ(), "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list from %s: %v\n%s", root, err, &stderr)
	}

	pkgs := make(map[string]goPackage)
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg goPackage
		if err := decoder.Decode(&pkg); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("decode go list: %v", err)
		}
		pkgs[pkg.ImportPath] = pkg
	}
	return pkgs
}

func (p goPackage) inModule(module string) bool {
	return p.Module != nil && p.Module.Main && p.Module.Path == module
}

func relativePath(module, path string) string {
	if path == module {
		return "."
	}
	return strings.TrimPrefix(path, module+"/")
}

// Layer names follow docs/architecture.md. The owner identifies one diagram
// family, tool, or application, including any subpackages it owns.
type layer string

const (
	core        layer = "core"
	cli         layer = "CLI"
	diagram     layer = "diagram"
	graph       layer = "graph"
	syntax      layer = "syntax"
	scene       layer = "scene"
	tokens      layer = "token"
	presets     layer = "preset"
	bridge      layer = "theme bridge"
	raster      layer = "raster"
	sharedUI    layer = "shared UI"
	app         layer = "application"
	testSupport layer = "UI test support"
	tests       layer = "test gate"
)

type boundary struct {
	layer layer
	owner string
}

func boundaryOf(path string) boundary {
	root, rest, _ := strings.Cut(path, "/")
	child, tail, _ := strings.Cut(rest, "/")
	switch root {
	case ".":
		return boundary{core, "."}
	case "cmd", "examples":
		if child != "" {
			if root == "cmd" {
				return boundary{cli, root + "/" + child}
			}
			return boundary{app, root + "/" + child}
		}
	case "scene":
		return boundary{scene, root}
	case "token":
		if child == "preset" {
			return boundary{presets, "token/preset"}
		}
		return boundary{tokens, root}
	case "theme":
		return boundary{bridge, root}
	case "ui":
		return boundary{sharedUI, root}
	case "raster":
		return boundary{raster, root}
	case "internal":
		switch child {
		case "diagrams":
			family, _, _ := strings.Cut(tail, "/")
			if family != "" {
				return boundary{diagram, "internal/diagrams/" + family}
			}
		case "graph":
			return boundary{graph, "internal/graph"}
		case "syntax":
			return boundary{syntax, "internal/syntax"}
		case "uitest":
			return boundary{testSupport, "internal/uitest"}
		case "archtest", "compat":
			return boundary{tests, "internal/" + child}
		}
	}
	return boundary{}
}

func allowedImport(from, to boundary) bool {
	if from.layer == "" || to.layer == "" || to.layer == tests || from.layer == tests {
		return false
	}
	if from == to {
		return true
	}
	switch from.layer {
	case cli:
		return to.layer == core || to.layer == tokens || to.layer == presets
	case core:
		return to.layer == diagram || to.layer == syntax || to.layer == scene || to.layer == tokens
	case diagram:
		return to.layer == syntax || to.layer == graph || to.layer == scene
	case graph:
		return to.layer == scene
	case scene, presets:
		return to.layer == tokens
	case bridge:
		return to.layer == tokens || to.layer == presets
	case raster:
		return to.layer == scene || to.layer == tokens
	case sharedUI:
		return to.layer == core || to.layer == scene || to.layer == bridge || to.layer == tokens
	case app:
		return to.layer == sharedUI || to.layer == core || to.layer == scene || to.layer == bridge || to.layer == tokens || to.layer == presets
	default:
		return false
	}
}

func (b boundary) headless() bool {
	switch b.layer {
	case core, cli, diagram, graph, syntax, scene, tokens, presets:
		return true
	default:
		return false
	}
}

func checkDependencies(t *testing.T, module string, pkg goPackage, pkgs map[string]goPackage) {
	t.Helper()
	from := boundaryOf(relativePath(module, pkg.ImportPath))
	if from.layer == "" {
		t.Errorf("%s needs a package boundary in docs/architecture.md and this test", pkg.ImportPath)
		return
	}
	if from.layer == tests && len(pkg.GoFiles)+len(pkg.CgoFiles) != 0 {
		t.Errorf("%s must contain only test code", pkg.ImportPath)
	}
	for _, path := range pkg.Imports {
		dep := pkgs[path]
		switch {
		case dep.Standard:
		case dep.inModule(module):
			to := boundaryOf(relativePath(module, path))
			if !allowedImport(from, to) {
				t.Errorf("%s cannot import %s (%s → %s)", pkg.ImportPath, path, from.owner, to.owner)
			}
		case from.headless():
			// The transitive dependency check below includes direct imports.
		case from.layer == raster && dep.Module != nil && rasterModules[dep.Module.Path]:
		case dep.Module != nil && dep.Module.Path == mygoModule:
			// Framework adapters and applications use the declared MyGo module.
		default:
			t.Errorf("%s cannot import external dependency %s", pkg.ImportPath, path)
		}
	}
	if from.headless() {
		if len(pkg.CgoFiles) != 0 {
			t.Errorf("%s uses cgo in %v; the headless renderer and CLI require pure Go", pkg.ImportPath, pkg.CgoFiles)
		}
		for _, path := range pkg.Deps {
			dep := pkgs[path]
			if !dep.Standard && !dep.inModule(module) {
				t.Errorf("%s reaches non-standard dependency %s", pkg.ImportPath, path)
			}
		}
	}
}

func TestImportDirections(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		allowed  bool
	}{
		{"cmd/pele", ".", true},
		{"cmd/pele", "token", true},
		{"cmd/pele", "token/preset", true},
		{"cmd/pele", "theme", false},
		{"cmd/pele", "cmd/other", false},
		{".", "internal/diagrams/pie", true},
		{".", "ui", false},
		{"internal/diagrams/pie", "internal/diagrams/pie/labels", true},
		{"internal/diagrams/pie", "internal/diagrams/state", false},
		{"internal/diagrams/pie", "internal/graph", true},
		{"internal/graph", "internal/diagrams/state", false},
		{"internal/syntax", "scene", false},
		{"scene", "token", true},
		{"scene", "theme", false},
		{"token/preset", "token", true},
		{"token", "token/preset", false},
		{"theme", "token/preset", true},
		{"theme", "scene", false},
		{"ui", "theme", true},
		{"ui", "internal/uitest", false},
		{"examples/gallery", "internal/uitest", false},
		{"raster", "scene", true},
		{"raster", "ui", false},
		{".", "raster", false},
		{"ui/widget", "token/preset", false},
		{"ui/widget", "examples/gallery", false},
		{"examples/gallery/live", "examples/gallery/assets", true},
		{"examples/gallery", "token/preset", true},
		{"examples/gallery", "examples/other/assets", false},
		{"examples/gallery", "internal/diagrams/pie", false},
		{".", "internal/compat", false},
		{"theme", "helper", false},
	} {
		if got := allowedImport(boundaryOf(tc.from), boundaryOf(tc.to)); got != tc.allowed {
			t.Errorf("%s → %s allowed = %t, want %t", tc.from, tc.to, got, tc.allowed)
		}
	}
}
