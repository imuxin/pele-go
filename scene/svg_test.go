package scene_test

import (
	"encoding/xml"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

func TestSVGDrawing(t *testing.T) {
	d := scene.Drawing{Width: 180.125, Height: 92, Title: "画布 &amp; 形状", Description: "图形 <示例>"}
	d.Rect(1, 2, 30, 40, 5, scene.Style{ID: "title", Fill: "surface", Class: "node primary"})
	d.Ellipse(50, 20, 8, 9, scene.Style{ID: "title-2", Fill: "accent", Stroke: "rebeccapurple"})
	points := []scene.Point{{X: 1, Y: 2}, {X: 3, Y: 4}, {X: 5, Y: 6}}
	dash := []float64{2.5, 4}
	d.Polyline(points, scene.Style{ID: "title", Width: 1.5, Dash: dash})
	d.Polygon(points, scene.Style{ID: "desc", Fill: "series-1", Href: "https://example.test/?a=1&b=2"})
	d.Label(80, 18, "猫<br />🙂\r\n\r\n&Omega;", 16, "middle", scene.Style{ID: "甲 乙"})
	d.Label(100, 40, "Last", 9, "end", scene.Style{ID: "甲-乙"})
	points[0], dash[0] = scene.Point{}, 0

	o := scene.SVGOptions{Type: "flowchart", IDPrefix: "example", Responsive: true, FontFamily: `"思源黑体", sans-serif`, FontFamilyMono: "Consolas"}
	svg := render(t, d, o)
	if repeat := render(t, d, o); repeat != svg {
		t.Fatal("identical renders produced different SVG")
	}
	root := parseSVG(t, svg)
	assertAttrs(t, root, map[string]string{
		"class": "pele pele-flowchart", "viewBox": "0 0 180.125 92", "width": "180.125", "height": "92",
		"role": "graphics-document document", "aria-roledescription": "flowchart",
		"aria-labelledby": "example-title", "aria-describedby": "example-desc",
	})
	style := root.attr("style")
	if !strings.HasPrefix(style, "max-width:100%;height:auto;") ||
		!strings.Contains(style, `var(--pele-font,"思源黑体", sans-serif)`) ||
		!strings.Contains(style, "var(--pele-font-mono,Consolas)") {
		t.Errorf("unexpected root style %q", style)
	}
	var order []string
	for _, node := range root.Children {
		order = append(order, node.XMLName.Local)
	}
	wantOrder := []string{"title", "desc", "rect", "ellipse", "polyline", "a", "text", "text"}
	if !slices.Equal(order, wantOrder) {
		t.Fatalf("paint order = %v, want %v", order, wantOrder)
	}
	if root.Children[0].Text != "画布 & 形状" || root.Children[1].Text != "图形 <示例>" {
		t.Fatalf("unexpected accessible text: %q, %q", root.Children[0].Text, root.Children[1].Text)
	}
	assertAttrs(t, root.Children[2], map[string]string{
		"x": "1", "y": "2", "width": "30", "height": "40", "rx": "5", "data-id": "title", "class": "node primary",
		"fill": "var(--pele-surface," + token.Default().CSS("surface") + ")",
	})
	assertAttrs(t, root.Children[3], map[string]string{"cx": "50", "cy": "20", "rx": "8", "ry": "9", "stroke": "rebeccapurple"})
	assertAttrs(t, root.Children[4], map[string]string{
		"points": "1,2 3,4 5,6", "fill": "none", "stroke-width": "1.5", "stroke-dasharray": "2.5 4", "data-id": "title",
	})
	link := root.Children[5]
	assertAttrs(t, link, map[string]string{"href": "https://example.test/?a=1&b=2", "rel": "noopener"})
	if len(link.Children) != 1 || link.Children[0].XMLName.Local != "polygon" {
		t.Fatalf("expected the hyperlink to wrap a polygon")
	}
	assertAttrs(t, link.Children[0], map[string]string{
		"points": "1,2 3,4 5,6", "data-id": "desc", "fill": "var(--pele-series-1," + token.Default().CSS("series-1") + ")",
	})
	label := root.Children[6]
	assertAttrs(t, label, map[string]string{"x": "80", "y": "18", "text-anchor": "middle", "data-id": "甲 乙"})
	var lines, baselines []string
	for _, line := range label.Children {
		if line.XMLName.Local != "tspan" || line.attr("x") != "80" {
			t.Fatalf("invalid label span %+v", line)
		}
		lines = append(lines, line.Text)
		baselines = append(baselines, line.attr("y"))
	}
	if !slices.Equal(lines, []string{"猫", "🙂", " ", "Ω"}) || !slices.Equal(baselines, []string{"18", "39", "60", "81"}) {
		t.Fatalf("label lines = %q, baselines = %v", lines, baselines)
	}
	assertAttrs(t, root.Children[7], map[string]string{"x": "100", "y": "40", "text-anchor": "end", "data-id": "甲-乙"})

	ids := map[string]bool{}
	var checkIDs func(svgNode)
	checkIDs = func(node svgNode) {
		if id := node.attr("id"); id != "" {
			if ids[id] || !strings.HasPrefix(id, "example-") {
				t.Errorf("duplicate or invalid id %q", id)
			}
			ids[id] = true
		}
		for _, child := range node.Children {
			checkIDs(child)
		}
	}
	checkIDs(root)
	if len(ids) != 8 {
		t.Errorf("IDs = %v, want one per titled or identified element", ids)
	}
}

func TestSVGEscapesAndFilters(t *testing.T) {
	theme := token.Default().Clone()
	theme.Colors.Surface = token.OKLCH(.5, .1, 240)
	nan, inf := math.NaN(), math.Inf(1)
	d := scene.Drawing{Width: nan, Height: -2, Title: "坏\xff\x00\x7f\uffff &lt;title&gt;"}
	id := "A\"&amp;\n<来源>"
	d.Rect(nan, -inf, inf, -7, nan, scene.Style{
		ID: id, Href: "javascr%2569pt&colon;example", Fill: "url(https://example.test/item)",
		Stroke: "red;opacity:0", Width: inf, Dash: []float64{1, nan}, Class: `ok" onclick="example`,
	})
	d.Label(1, 2, `<script>&#65;&notthis;</script>`, nan, `bad"`, scene.Style{})
	d.Elements = append(d.Elements, scene.Element{Kind: `script`})

	svg := render(t, d, scene.SVGOptions{Theme: theme, FontFamily: `Arial;fill:red`, FontFamilyMono: `A\B`, IDPrefix: `1" onload="example`})
	root := parseSVG(t, svg)
	assertAttrs(t, root, map[string]string{"width": "1", "height": "1", "viewBox": "0 0 1 1"})
	if !strings.Contains(root.attr("style"), "font-family:var(--pele-font,sans-serif)") ||
		!strings.Contains(root.attr("style"), "var(--pele-font-mono,monospace)") || strings.Contains(root.attr("style"), "max-width") {
		t.Errorf("unexpected fixed SVG style %q", root.attr("style"))
	}
	if len(root.Children) != 3 || root.Children[0].XMLName.Local != "title" || root.Children[0].Text != "坏 <title>" {
		t.Fatalf("unexpected SVG children %+v", root.Children)
	}
	shape, label := root.Children[1], root.Children[2]
	if shape.XMLName.Local != "rect" || label.XMLName.Local != "text" || len(label.Children) != 0 || label.Text != "<script>A&notthis;</script>" {
		t.Fatalf("unexpected SVG elements %+v, %+v", shape, label)
	}
	assertAttrs(t, shape, map[string]string{
		"data-id": id, "x": "0", "y": "0", "width": "0", "height": "0", "fill": "var(--pele-surface," + theme.CSS("surface") + ")",
		"stroke": "var(--pele-border," + theme.CSS("border") + ")", "stroke-width": "", "stroke-dasharray": "", "onclick": "",
	})
	assertAttrs(t, label, map[string]string{"font-size": "16", "text-anchor": "start"})
}

func TestSVGOutputLimit(t *testing.T) {
	d := scene.Drawing{Width: 100, Height: 50}
	d.Label(0, 12, strings.Repeat("<字&", 100), 12, "start", scene.Style{})
	o := scene.SVGOptions{Type: "info"}
	full := render(t, d, o)
	o.OutputLimit = len(full)
	if svg := render(t, d, o); svg != full {
		t.Fatal("exact output budget changed the SVG")
	}
	for _, limit := range []int{1, len(full) / 2, len(full) - 1} {
		o.OutputLimit = limit
		svg, err := scene.SVG(d, o)
		if svg != "" || !errors.Is(err, scene.ErrOutputLimit) {
			t.Errorf("budget %d: got %d bytes and %v, want empty SVG and ErrOutputLimit", limit, len(svg), err)
		}
	}
}

func TestSVGConcurrentThemes(t *testing.T) {
	d := scene.Drawing{Width: 20, Height: 20}
	d.Rect(0, 0, 10, 10, 0, scene.Style{Fill: "accent"})
	for _, color := range []string{"#123456", "#abcdef"} {
		t.Run(color, func(t *testing.T) {
			t.Parallel()
			theme := token.Default().Clone()
			theme.Colors.Accent = token.MustHex(color)
			root := parseSVG(t, render(t, d, scene.SVGOptions{Theme: theme}))
			assertAttrs(t, root.Children[0], map[string]string{"fill": "var(--pele-accent," + color + ")"})
		})
	}
}

func TestSVGSeriesOverridesTransparencyAndInkAgainst(t *testing.T) {
	base := token.Default().Clone()
	originalSeries1 := base.Colors.Series[0]
	originalSeries2 := base.Colors.Series[1]

	d := scene.Drawing{Width: 120, Height: 80}
	d.Series[0] = "#112233"     // dark override
	d.Series[1] = "#f5f5dc"     // light override
	d.Series[2] = "not-a-color" // ignored
	d.Rect(0, 0, 20, 20, 0, scene.Style{Fill: "series-1", FillTransparency: 0.25})
	d.Rect(20, 0, 20, 20, 0, scene.Style{Fill: "none", FillTransparency: 0.5})
	d.Polyline([]scene.Point{{X: 0, Y: 0}, {X: 10, Y: 10}}, scene.Style{FillTransparency: 0.5})
	d.Rect(40, 0, 20, 20, 0, scene.Style{Fill: "series-3", FillTransparency: math.NaN()})
	d.Rect(60, 0, 20, 20, 0, scene.Style{Fill: "accent", FillTransparency: 1.5, InkAgainst: "#000"})
	d.Label(10, 40, "Dark role", 12, "start", scene.Style{InkAgainst: "series-1"})
	d.Label(10, 52, "Light role", 12, "start", scene.Style{InkAgainst: "series-2"})
	d.Label(10, 64, "Dark literal", 12, "start", scene.Style{InkAgainst: "#101010", FillTransparency: 0.5})
	d.Label(10, 76, "Light literal", 12, "start", scene.Style{InkAgainst: "#fafafa"})
	d.Label(60, 40, "Translucent", 12, "start", scene.Style{InkAgainst: "rgb(0 0 0 / 25%)"})
	d.Label(60, 52, "Explicit fill", 12, "start", scene.Style{Fill: "accent", InkAgainst: "#000"})
	d.Rect(80, 0, 20, 20, 0, scene.Style{Fill: "accent", FillTransparency: 0.8})
	d.Rect(100, 0, 20, 20, 0, scene.Style{Fill: "accent", FillTransparency: 0.6})
	d.Rect(80, 20, 20, 20, 0, scene.Style{Fill: "accent", FillTransparency: 0.75})
	d.Rect(100, 20, 20, 20, 0, scene.Style{Fill: "accent", FillTransparency: 1e-5})

	root := parseSVG(t, render(t, d, scene.SVGOptions{Theme: base}))
	if base.Colors.Series[0] != originalSeries1 || base.Colors.Series[1] != originalSeries2 {
		t.Fatal("SVG mutated caller theme")
	}
	fg := "var(--pele-fg," + base.CSS("fg") + ")"
	accent := "var(--pele-accent," + base.CSS("accent") + ")"
	series3 := "var(--pele-series-3," + base.CSS("series-3") + ")"

	assertAttrs(t, root.Children[0], map[string]string{"fill": "var(--pele-series-1,#112233)", "fill-opacity": "0.75"})
	assertAttrs(t, root.Children[1], map[string]string{"fill": "none", "fill-opacity": ""})
	assertAttrs(t, root.Children[2], map[string]string{"fill": "none", "fill-opacity": ""})
	assertAttrs(t, root.Children[3], map[string]string{"fill": series3, "fill-opacity": ""})
	assertAttrs(t, root.Children[4], map[string]string{"fill": accent, "fill-opacity": "0"})
	assertAttrs(t, root.Children[5], map[string]string{"fill": "#fff"})
	assertAttrs(t, root.Children[6], map[string]string{"fill": "#1f1f1f"})
	assertAttrs(t, root.Children[7], map[string]string{"fill": "#fff", "fill-opacity": "0.5"})
	assertAttrs(t, root.Children[8], map[string]string{"fill": "#1f1f1f"})
	assertAttrs(t, root.Children[9], map[string]string{"fill": fg})
	assertAttrs(t, root.Children[10], map[string]string{"fill": accent})
	assertAttrs(t, root.Children[11], map[string]string{"fill": accent, "fill-opacity": "0.2"})
	assertAttrs(t, root.Children[12], map[string]string{"fill": accent, "fill-opacity": "0.4"})
	assertAttrs(t, root.Children[13], map[string]string{"fill": accent, "fill-opacity": "0.25"})
	assertAttrs(t, root.Children[14], map[string]string{"fill": accent, "fill-opacity": ""})

	// Also verify nil Theme works with Drawing.Series.
	defaultRoot := parseSVG(t, render(t, d, scene.SVGOptions{}))
	assertAttrs(t, defaultRoot.Children[0], map[string]string{"fill": "var(--pele-series-1,#112233)"})
}

func TestSVGPathRoundCapAndThemeRadius(t *testing.T) {
	cmds := []scene.PathCmd{
		{Op: scene.PathMove, X: 1, Y: 2},
		{Op: scene.PathLine, X: 10, Y: 2},
		{Op: scene.PathQuad, X1: 15, Y1: 2, X: 15, Y: 8},
		{Op: scene.PathCube, X1: 15, Y1: 14, X2: 25, Y2: 14, X: 30, Y: 8},
		{Op: scene.PathClose},
	}
	d := scene.Drawing{Width: 120, Height: 60}
	d.Path(cmds, scene.Style{ID: "curve", Width: 2, RoundCap: true})
	cmds[0].X = 999 // verify Path cloned input slice
	d.Path(nil, scene.Style{ID: "empty", Href: "#skip"})
	d.Polyline([]scene.Point{{X: 2, Y: 20}, {X: 20, Y: 20}}, scene.Style{RoundCap: true})
	d.Polygon([]scene.Point{{X: 2, Y: 30}, {X: 12, Y: 30}, {X: 7, Y: 40}}, scene.Style{RoundCap: true})
	d.Elements = append(d.Elements,
		scene.Element{Kind: "rect", X: 40, Y: 10, W: 30, H: 20, R: 9, ThemeRadius: true, Style: scene.Style{RoundCap: true}},
		scene.Element{Kind: "rect", X: 80, Y: 10, W: 6, H: 20, ThemeRadius: true},
	)

	rounded := token.Default().Clone()
	rounded.Diagram.Radius = 4
	root := parseSVG(t, render(t, d, scene.SVGOptions{Theme: rounded}))
	if len(root.Children) != 5 {
		t.Fatalf("got %d SVG children, want 5 (empty path should be skipped)", len(root.Children))
	}
	assertAttrs(t, root.Children[0], map[string]string{
		"d":               "M 1,2 L 10,2 Q 15,2 15,8 C 15,14 25,14 30,8 Z",
		"fill":            "none",
		"stroke":          "var(--pele-line," + rounded.CSS("line") + ")",
		"stroke-width":    "2",
		"stroke-linecap":  "round",
		"stroke-linejoin": "round",
	})
	assertAttrs(t, root.Children[1], map[string]string{"stroke-linecap": "round", "stroke-linejoin": "round"})
	assertAttrs(t, root.Children[2], map[string]string{"stroke-linecap": "round", "stroke-linejoin": "round"})
	assertAttrs(t, root.Children[3], map[string]string{"rx": "4", "stroke-linecap": "", "stroke-linejoin": ""})
	assertAttrs(t, root.Children[4], map[string]string{"rx": "3"})

	sharp := token.Default().Clone()
	sharp.Diagram.Radius = 0
	sharpRoot := parseSVG(t, render(t, d, scene.SVGOptions{Theme: sharp}))
	assertAttrs(t, sharpRoot.Children[3], map[string]string{"rx": ""})
	assertAttrs(t, sharpRoot.Children[4], map[string]string{"rx": ""})
}

type svgNode struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []svgNode  `xml:",any"`
}

func (n svgNode) attr(name string) string {
	for _, attr := range n.Attrs {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func assertAttrs(t *testing.T, n svgNode, want map[string]string) {
	t.Helper()
	for name, value := range want {
		if got := n.attr(name); got != value {
			t.Errorf("<%s %s> = %q, want %q", n.XMLName.Local, name, got, value)
		}
	}
}

func parseSVG(t *testing.T, text string) svgNode {
	t.Helper()
	var root svgNode
	if err := xml.Unmarshal([]byte(text), &root); err != nil {
		t.Fatalf("parse SVG: %v", err)
	}
	if root.XMLName.Space != "http://www.w3.org/2000/svg" || root.XMLName.Local != "svg" {
		t.Fatalf("unexpected root %v", root.XMLName)
	}
	return root
}

func render(t *testing.T, d scene.Drawing, o scene.SVGOptions) string {
	t.Helper()
	svg, err := scene.SVG(d, o)
	if err != nil {
		t.Fatal(err)
	}
	return svg
}
