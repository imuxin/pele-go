// Package scene defines the geometry shared by the diagram layouts and renderers.
package scene

import (
	"slices"
	"time"

	"github.com/imuxin/pele-go/token"
)

// Model is a parsed diagram that can be laid out repeatedly with different options.
type Model interface {
	Layout(Options) (Drawing, error)
}

// Options supplies the layout constraints and optional text measurer for one drawing.
type Options struct {
	FontSize, MaxWidth, Padding float64
	Now                         time.Time
	Measurer                    func(string, float64) float64
	Resources                   ResourcePolicy
	Diagram                     token.DiagramStyle
	resolvers                   *labelResolvers
}

// DefaultEdgeStyle returns the normalized theme default edge routing style
// ("smooth", "orthogonal", "step", or "linear").
func (o Options) DefaultEdgeStyle() string {
	return string(o.Diagram.Normalized().EdgeStyle)
}

// HeaderClusters reports whether clusters use a top header bar instead of a
// tinted full container.
func (o Options) HeaderClusters() bool {
	return o.Diagram.Normalized().ClusterStyle == token.ClusterHeader
}

// Drawing holds elements in paint order, from back to front.
type Drawing struct {
	Width, Height      float64
	Title, Description string
	Elements           []Element
	// Series overrides series-1 through series-8 with local CSS color literals.
	Series [8]string
}

// Point is a position in the drawing's coordinate space.
type Point struct{ X, Y float64 }

// PathOp identifies a drawing operation in a vector path.
type PathOp uint8

const (
	PathMove PathOp = iota
	PathLine
	PathQuad
	PathCube
	PathClose
)

// PathCmd is one command in a vector path in drawing coordinates.
type PathCmd struct {
	Op             PathOp
	X1, Y1, X2, Y2 float64
	X, Y           float64
}

// Style holds the semantic colors, appearance, and identity of an element.
type Style struct {
	Fill, Stroke string
	// InkAgainst chooses readable text when Fill is empty.
	InkAgainst string
	// FillTransparency is the fraction removed from the paint's fill opacity.
	FillTransparency float64
	Width            float64
	Dash             []float64
	// RoundCap draws strokes on paths, polylines, and polygons with round caps and joins.
	RoundCap        bool
	Class, ID, Href string
	// Tooltip holds diagram text. Target is an SVG browsing context keyword.
	Tooltip, Target string
	// Internal marks a Mermaid note link. Fragment clicks use the zero value.
	Internal bool
	// Note is the internal note name for metadata. Only Href can be navigated as a URL.
	Note                                  string
	Bold, Italic, Mono, Underline, Strike bool
	// Icon names the source icon when the primitive belongs to a resolved glyph.
	Icon string
}

// FillOpacity returns the multiplier for the fill color's alpha.
func (s Style) FillOpacity() float64 {
	if !finite(s.FillTransparency) {
		return 1
	}
	return 1 - max(0, min(1, s.FillTransparency))
}

// Element is a rect, ellipse, polyline, polygon, path, text, or image in a drawing.
// Rect and image coordinates give the top-left corner, ellipse coordinates the
// center, and text coordinates the first baseline.
type Element struct {
	Kind                string
	X, Y, W, H, R, Size float64
	Text, Anchor        string
	Source, ImageFit    string
	Points              []Point
	Path                []PathCmd
	Style               Style
	// ThemeRadius uses the active theme's Diagram.Radius as a rect's corner radius.
	ThemeRadius bool
	// Literal marks a decoded, single line of text.
	Literal bool
	label   *labelLine
}

// Translate shifts the element's coordinates and control points by (dx, dy),
// detaching its Points and Path slices before mutating them.
func (e *Element) Translate(dx, dy float64) {
	if e == nil {
		return
	}
	e.X += dx
	e.Y += dy
	e.Points = slices.Clone(e.Points)
	for i := range e.Points {
		e.Points[i].X += dx
		e.Points[i].Y += dy
	}
	e.Path = slices.Clone(e.Path)
	for i, cmd := range e.Path {
		e.Path[i] = transformPathCmd(cmd, dx, dy, 1)
	}
}

// Rect appends a rectangle with top-left corner (x, y) and corner radius r.
func (d *Drawing) Rect(x, y, w, h, r float64, s Style) {
	d.append(Element{Kind: "rect", X: x, Y: y, W: w, H: h, R: r, Style: s})
}

// Ellipse appends an ellipse with center (cx, cy) and radii rx and ry.
func (d *Drawing) Ellipse(cx, cy, rx, ry float64, s Style) {
	d.append(Element{Kind: "ellipse", X: cx, Y: cy, W: rx, H: ry, Style: s})
}

// Polyline appends an open path using a copy of points.
func (d *Drawing) Polyline(points []Point, s Style) {
	d.append(Element{Kind: "polyline", Points: points, Style: s})
}

// Polygon appends a closed path using a copy of points.
func (d *Drawing) Polygon(points []Point, s Style) {
	d.append(Element{Kind: "polygon", Points: points, Style: s})
}

// Path appends a vector path using a copy of cmds.
func (d *Drawing) Path(cmds []PathCmd, s Style) {
	d.append(Element{Kind: "path", Path: cmds, Style: s})
}

// Label appends text whose first baseline is y and whose anchor is start, middle, or end.
func (d *Drawing) Label(x, y float64, text string, size float64, anchor string, s Style) {
	d.append(Element{Kind: "text", X: x, Y: y, Text: text, Size: size, Anchor: anchor, Style: s})
}

// LiteralLabel appends one line of decoded Unicode without interpreting escapes.
func (d *Drawing) LiteralLabel(x, y float64, text string, size float64, anchor string, s Style) {
	d.append(Element{Kind: "text", X: x, Y: y, Text: text, Size: size, Anchor: anchor, Style: s, Literal: true})
}

// Image appends an image reference at (x, y) with width w and height h.
// Fit is meet, slice, or fill. An empty or unrecognized fit uses meet.
func (d *Drawing) Image(x, y, w, h float64, source, fit string, s Style) {
	if fit != "slice" && fit != "fill" {
		fit = "meet"
	}
	d.append(Element{Kind: "image", X: x, Y: y, W: w, H: h, Source: source, ImageFit: fit, Style: s})
}

func (d *Drawing) append(e Element) {
	e.Points = slices.Clone(e.Points)
	e.Path = slices.Clone(e.Path)
	e.Style.Dash = slices.Clone(e.Style.Dash)
	d.Elements = append(d.Elements, e)
}
