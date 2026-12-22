# Pele Go Rendering Engine Design

[简体中文](architecture-zh.md)

The port is based on Pele 1.13.0 (`3a2f075`), which targets Mermaid 12.1.0. Its goal is to generate SVG from Mermaid source within a Go process and draw the same diagram in MyGo 1.0's retained UI. The reference implementation has 33 diagram types and 522 documentation examples.

## Usage paths

The module path is `github.com/imuxin/pele-go`, and the root package is named `pele`. `pele.Render(source, ...pele.Options)` returns a `Result` and an `error`. `Result` contains `SVG`, `Type`, `MermaidType`, `Width`, `Height`, and `Links`. `pele.Parse` returns a `*pele.Diagram` that can be reused concurrently; call `Layout` on it to obtain a `scene.Drawing`, or `Render` to generate SVG. Hosts can use `pele.DetectType` and `pele.Supports` to inspect input before parsing.

`cmd/pele` reads source text from a file specified as an argument or from standard input, optionally selects a built-in theme with `-theme`, and writes SVG to a file or standard output. `ui.Diagram(parsed, ...ui.DiagramProps)` displays a parsed diagram in a MyGo element. When `DiagramProps.Drawing` is supplied, the component uses the caller's layout directly, allowing it to share exact element coordinates with SVG export. The example gallery provides editable source text, error locations, diagram type selection, and theme switching.

`ui.DiagramFunc` tracks inputs in a memo. Layout depends on model or drawing identity, font, locale and any geometry, width and resource settings used during layout. Viewport changes, recoloring and callback changes reuse that geometry. Native links use MyGo's `Placer` with the same frame's viewport transform as the canvas. The test-only `internal/uitest` helper closes test windows and checks reactive diagnostics. Production packages cannot import it.

## Dependencies and data ownership

```text
cmd/pele ───► pele ───► internal/diagrams/<family> ───► internal/syntax
  │             │                  │
  │             │                  ├──► internal/graph ──► scene
  │             │                  └────────────────────► scene
  │             └──► scene ──► token
  └──► token, token/preset
examples/gallery ──► ui ──► pele, scene, theme, MyGo
raster ──► scene, token, go-text, rasterx, x/image
                       theme ──► token, token/preset, MyGo
                       token/preset ──► token ──► Go standard library
```

The root package and `internal/syntax` manage source limits, preprocessing, original line numbers, and dispatch. Diagram directories retain the short names used by upstream's `src/diagrams`. Diagram types are registered statically, and each package owns its model, syntax, and geometry. Node measurement, layering, cycle handling, and boundary intersections for compound directed graphs are collected in `internal/graph`. Sequence diagrams, calendars, and coordinate charts have their own layouts. Each layout produces new elements from the parsed model, so callers can render concurrently with different fonts, widths, and themes.

The drawing contract preserves concrete geometry, semantic colors, and text. The SVG backend handles XML escaping, style and link validation, accessible names, and output limits. MyGo consumes the same geometry, with colors determined by the semantic theme of the enclosing subtree. `raster` draws the same geometry into an `*image.RGBA` for hosts that show bitmaps, such as terminal graphics protocols; its `Fonts` resolves system fonts with the embedded Go fonts as the fallback, and its `Measure` is passed to layout so labels fit. The library, CLI, and token layer can run independently without a window system.

## Contracts between slices

| Package | Contract |
| --- | --- |
| `internal/syntax` | `Line{Number int, Text string}` preserves indentation and original line numbers. In `Input{Type, MermaidType, Header, Title string; HeaderLine int; Lines []Line; Config map[string]any; MaxEdges int}`, `Lines` contains the body after the header. `Prepare(source string, limit, maxEdges int, config map[string]any) (Input, error)` and `Detect(source string) (kind, mermaidType string)` share preprocessing. `At(line Line, column int, message string) error` creates a syntax diagnostic. `Error{Code, Type, MermaidType, Message, Snippet string; Line, Column int}` supports `errors.As`. |
| `internal/diagrams/<type>` | Each package exports `Parse(in syntax.Input) (scene.Model, error)`. The sole method of `scene.Model` is `Layout(scene.Options) (scene.Drawing, error)`. `flowchart.Parse` also handles `swimlane`, retaining the upstream syntax and swimlane layout. |
| `scene` | `Options` provides dimensions, a clock, text measurement, and resource policies. `Drawing` stores intrinsic width and height, an accessible title and description, and elements in drawing order. `WithResolvers` creates icon and math caches for the layout; `ExpandLabels` expands successfully resolved labels into ordinary elements. |
| `scene` drawing methods | `Rect`, `Ellipse`, `Polyline`, `Polygon`, `Label`, and `Image` describe geometry. Rectangles and images use a top-left corner and dimensions; ellipses use a center and radii. Text uses a baseline y-coordinate and a `start`, `middle`, or `end` anchor. Elements can use semantic colors such as `fg`, `surface`, and `series-1`, as well as validated explicit colors. |
| `internal/graph` | `Graph{Direction string; Nodes []Node; Edges []Edge; Groups []Group}` implements `scene.Model`. `Node{ID,Label,Shape,Group,Href string; Lines []string; Style scene.Style}`, `Edge{From,To,Label,Start,End string; Style scene.Style}`, and `Group{ID,Label,Parent,Direction string}` describe its contents. Shapes, edge endpoints, and diagram-family-specific drawing are extended as needed by callers. |
| `token` | `Theme` owns diagram semantic colors and palettes. `token.Default()` returns the default light theme, and `(*Theme).CSS(role string) string` resolves a semantic role. Window projection and preset collections live in `theme` and `token/preset`, respectively. |

## Host extensions

Icon and math callbacks return a `scene.Drawing` and a hit flag, allowing SVG and MyGo to consume the same vector elements. The returned dimensions participate in layout. Math expressions are evaluated only for diagram types and text positions where upstream permits math labels. Caller-provided text measurers, clocks, and resource callbacks should be compatible with the caller's concurrency model.

`scene.ResourcePolicy` specifies separate switches and allowed URL schemes for links and images; it applies both during layout and when writing SVG. `LinkInfo.Internal` identifies a Mermaid internal note reference; an ordinary link to a document fragment is still a regular link. Native applications use `DiagramProps.OnLink` to handle navigable targets and `ResolveImage` to supply prepared images. The host controls external I/O for links and images.

## Acceptance evidence

1. Render through the root package and CLI, parse the SVG tree, check finite dimensions and text, and confirm determinism. The documentation corpus is pinned to a specific source and covers all 33 diagram types. Each diagram type also has assertions focused on syntax, layout, and error handling.
2. Headless rendering depends only on the Go standard library. `internal/archtest` guards dependency direction and theme independence in the shared UI. `make ci` checks gofmt, runs vet, builds, and runs uncached race tests without modifying the repository.
3. MyGo's `NewTester` drives real events to check scoped themes, empty states, error recovery, and rendering results. The gallery can export PNGs for checking geometry, text, and colors.
4. Parsing documentation examples, semantic coverage for each diagram type, and full upstream compatibility tests are distinct forms of evidence. Delivery records list the tests actually run and behavior that remains unverified.
