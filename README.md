# Pele Go

[简体中文](README-zh.md)

Pele Go renders Mermaid text to SVG within a Go process. It can also draw the same layout in desktop applications using MyGo. Ported from Pele 1.13.0, it supports all 33 diagram types registered upstream and uses Mermaid 12.1.0 as its syntax baseline. The rendering core and command-line tool depend only on the Go standard library. The project requires Go 1.27.3 or later.

## Generate SVG from the command line

Run the following command from the repository root to generate `flow.svg`:

```sh
go run ./cmd/pele -o flow.svg <<'MERMAID'
flowchart LR
  A[Read source] --> B[Generate SVG]
MERMAID
```

To read from a file and select a built-in theme, run `go run ./cmd/pele -theme agy-light -o flow.svg diagram.mmd`. Available themes are `pele-light`, `pele-dark`, `agy-light`, and `agy-dark`; the group names `pele` and `agy` are also accepted as shortcuts. The default is `pele-light`. Omit `-o` to write the SVG to standard output. Errors are written to standard error, and syntax diagnostics point to the line, column, and excerpt in the original input where possible.

## Render in Go

```go
package main

import (
	"fmt"
	"log"

	"github.com/imuxin/pele-go"
)

func main() {
	result, err := pele.Render("flowchart LR\n  A[Input] --> B[Output]")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.SVG)
}
```

`Result` contains the SVG, canvas dimensions, links, the Pele diagram type (`Type`), and the detected Mermaid type (`MermaidType`). For example, `graph TD` corresponds to `flowchart` and `flowchart-v2`. To draw the same source at multiple widths, call `pele.Parse` once, then call `Render` or `Layout` on the returned `*pele.Diagram`. Each layout can specify `MaxWidth` and a text measurement function; use `Options.Now` to fix the current time for Gantt charts. Use `errors.As` to access the diagnostic fields of a `*pele.Error`.

`Options.Theme` sets the semantic colors used by SVG output. Pass a read-only built-in theme from `github.com/imuxin/pele-go/token/preset` (`preset.Light()`, `preset.Dark()`, `preset.AgyLight()`, or `preset.AgyDark()`), or use `preset.ByID` and `preset.Registry()` to look up themes by ID or group. Web pages can also customize colors through CSS variables such as `--pele-fg`, `--pele-surface`, and `--pele-series-1`. `Options.Resources` controls links and images independently. Hosts can use `Options.Icons` and `Options.Math` to provide vector elements shared by SVG and MyGo.

## Display in MyGo

The native UI targets MyGo 1.0. The exact pre-release revision is pinned in `go.mod`. Mount a static drawing with `ui.Diagram(parsed)` inside a MyGo view. The component takes its context from the window. Set the key on the returned element.

For live previews, parse on source changes and set the diagram signal on the UI thread. Keep parsing separate from the presentation so resizing and recoloring can reuse the same scene.

```go
package preview

import (
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token/preset"
	"github.com/imuxin/pele-go/ui"
)

func View(diagram *mygo.Signal[*pele.Diagram]) {
	theme.ApplyThemes(preset.Light(), preset.Dark())
	ui.DiagramFunc(func() (*pele.Diagram, ui.DiagramProps) {
		return diagram.Get(), ui.DiagramProps{Width: 480}
	}).Key("mermaid-preview")
}
```

Use `theme.Apply(t)` for a fixed window theme, `theme.Scoped(t).Children(fn)` for one subtree, or `theme.ScopedFunc(active.Get, fn)` to switch that subtree in place. Capture `read := theme.Bound()` while mounting a custom component, then call `read()` from its bindings.

`DiagramProps.OnLink` receives permitted links. `ResolveImage` can read a signal containing an already decoded image. Supply a read-only `Drawing` to share layout coordinates with SVG export. Replace the pointer when the layout changes. The [gallery source](examples/gallery/workspace.go) demonstrates error recovery and a responsive canvas.

The interactive gallery lets you edit examples of all 33 diagram types, switch between light and dark themes, and navigate with `Cmd+K` or `Ctrl+K`.

```sh
go run ./examples/gallery
GALLERY_SNAPSHOT_DIR=/tmp/pele-gallery go run ./examples/gallery
```

On Linux, gallery text rendering requires Pango and fonts. See the [gallery guide](examples/gallery/README.md) for installation and keyboard shortcuts.

## Verification and compatibility

`make ci` checks formatting, runs `go tool mygo vet .`, builds with cgo disabled both with and without `mygo_noinspector`, and runs uncached race and architecture tests. `go test ./internal/compat` separately replays 522 examples from a pinned version of the upstream documentation corpus, covering every diagram type. The tests also check type aliases, SVG structure, geometry, diagnostics, and repeated rendering from source and parsed models with a fixed clock. To run a specific case, for example:

```sh
go test ./internal/compat -run '^TestDocumentationCorpus$/^flowchart$/^example-007$'
```

The engine uses Go layout and text measurement; geometric spacing, connector paths, and host fonts can affect the final image. See the [corpus sources](internal/compat/testdata/README.md) for compatibility evidence and the [architecture guide](docs/architecture.md) for the layered design.
