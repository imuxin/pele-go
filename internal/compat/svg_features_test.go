package compat_test

import (
	"encoding/xml"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

func TestSVGImages(t *testing.T) {
	family := lookupFamily(t, "flowchart")
	const example = 70
	const image = `flowchart LR
  A@{ img: "URL", label: "Picture", pos: "t", w: 120, h: 72, constraint: "off" }
`
	const webURL = "https://example.com/a.svg?x=1&y=2"
	for _, tc := range []struct {
		name, source string
		want         []svgImage
	}{
		{"flowchart/example-070", readExamples(t, family)[example-1], []svgImage{{"https://mermaid.js.org/favicon.svg", "xMidYMid meet", 80, 60}}},
		{"stretch", strings.Replace(image, "URL", webURL, 1), []svgImage{{webURL, "none", 120, 72}}},
		{"blocked-scheme", strings.Replace(image, "URL", "file:///tmp/private.png", 1), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content, result := inspectSVG(t, tc.source, family.kind, pele.Options{Now: frozenNow})
			if !slices.Equal(content.images, tc.want) {
				t.Errorf("SVG images = %+v, want %+v", content.images, tc.want)
			}
			if len(result.Links) != 0 {
				t.Errorf("image resource returned as navigation: %+v", result.Links)
			}
		})
	}
}

func TestSVGAccessibleText(t *testing.T) {
	const source = `flowchart LR
  accTitle: Reader #amp; map
  accDescr: Route #lt; review
  A[Visible label] --> B[Next stop]
  click A href "https://example.com/details" "Inspect #amp; follow" _blank
`
	const prefix = "compat-a11y"
	const href = "https://example.com/details"
	const tooltip = "Inspect & follow"
	kind := diagramType{"flowchart", "flowchart-v2"}
	content, result := inspectSVG(t, source, kind, pele.Options{Now: frozenNow, IDPrefix: prefix})
	if content.labelledBy != prefix+"-title" || content.describedBy != prefix+"-desc" {
		t.Errorf("accessible references = %q / %q, want document title and description IDs with prefix %q", content.labelledBy, content.describedBy, prefix)
	}
	for _, want := range []svgMetadata{
		{kind: "title", id: content.labelledBy, text: "Reader & map", atRoot: true},
		{kind: "desc", id: content.describedBy, text: "Route < review", atRoot: true},
		{kind: "title", text: tooltip},
	} {
		if !slices.Contains(content.metadata, want) {
			t.Errorf("missing SVG metadata %+v in %+v", want, content.metadata)
		}
	}
	var labels []string
	for _, label := range content.labels {
		labels = append(labels, label.text)
	}
	slices.Sort(labels)
	if !slices.Equal(labels, []string{"Next stop", "Visible label"}) {
		t.Errorf("visible labels = %q, want only the node labels", labels)
	}

	type anchor struct {
		Href   string `xml:"href,attr"`
		Target string `xml:"target,attr"`
	}
	var svg struct {
		Anchors []anchor `xml:"a"`
	}
	if err := xml.Unmarshal([]byte(result.SVG), &svg); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(svg.Anchors, anchor{Href: href, Target: "_blank"}) {
		t.Errorf("SVG anchors = %+v, want %q with target _blank", svg.Anchors, href)
	}
	if want := []pele.LinkInfo{{ID: "A", Href: href}}; !slices.Equal(result.Links, want) {
		t.Errorf("result links = %+v, want %+v", result.Links, want)
	}
}

func TestSVGTextTooltip(t *testing.T) {
	drawing := scene.Drawing{Width: 160, Height: 80}
	drawing.Label(8, 20, "First line\nSecond line", 16, "start", scene.Style{Tooltip: "Inspect & follow"})
	kind := diagramType{"flowchart", "flowchart-v2"}
	svg, err := scene.SVG(drawing, scene.SVGOptions{Type: kind.canonical})
	if err != nil {
		t.Fatal(err)
	}
	result := pele.Result{SVG: svg, Type: kind.canonical, MermaidType: kind.mermaid, Width: drawing.Width, Height: drawing.Height}
	content := checkSVG(t, result, drawing, kind, nil)
	if len(content.labels) != 1 || content.labels[0].text != "First line Second line" {
		t.Errorf("visible text = %+v, want only the two rendered lines", content.labels)
	}
	if !slices.Equal(content.metadata, []svgMetadata{{kind: "title", text: "Inspect & follow"}}) {
		t.Errorf("text tooltip metadata = %+v", content.metadata)
	}
}

func TestSVGPathAndThemeRadius(t *testing.T) {
	drawing := scene.Drawing{Width: 160, Height: 80}
	drawing.Path([]scene.PathCmd{
		{Op: scene.PathMove, X: 4, Y: 10},
		{Op: scene.PathLine, X: 20, Y: 10},
		{Op: scene.PathQuad, X1: 30, Y1: 10, X: 30, Y: 20},
		{Op: scene.PathCube, X1: 30, Y1: 30, X2: 50, Y2: 30, X: 60, Y: 20},
		{Op: scene.PathClose},
	}, scene.Style{ID: "edge-1", Class: "pele-edge smooth", Width: 1.5, Dash: []float64{4, 2}, RoundCap: true})
	drawing.Elements = append(drawing.Elements,
		scene.Element{Kind: "rect", X: 70, Y: 10, W: 30, H: 20, ThemeRadius: true},
		scene.Element{Kind: "rect", X: 110, Y: 10, W: 6, H: 20, ThemeRadius: true},
		scene.Element{Kind: "rect", X: 70, Y: 40, W: 30, H: 20, R: 6},
		scene.Element{Kind: "rect", X: 110, Y: 40, W: 30, H: 20, R: 0},
	)
	checkDrawing(t, drawing)

	kind := diagramType{"flowchart", "flowchart-v2"}
	sharp := token.Default().Clone()
	sharp.Diagram.Radius = 0
	for _, tc := range []struct {
		name  string
		theme *token.Theme
	}{
		{"default-theme", nil},
		{"sharp-theme", sharp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svg, err := scene.SVG(drawing, scene.SVGOptions{Type: kind.canonical, Theme: tc.theme})
			if err != nil {
				t.Fatal(err)
			}
			result := pele.Result{SVG: svg, Type: kind.canonical, MermaidType: kind.mermaid, Width: drawing.Width, Height: drawing.Height}
			content := checkSVG(t, result, drawing, kind, tc.theme)
			if content.routes != 1 || content.shapes != 4 {
				t.Errorf("got %d routes and %d shapes, want 1 route and 4 shapes", content.routes, content.shapes)
			}
		})
	}
}

func inspectSVG(t *testing.T, source string, kind diagramType, opts pele.Options) (svgContent, pele.Result) {
	t.Helper()
	model := parseExample(t, source, kind)
	drawing := layoutExample(t, model, opts)
	checkDrawing(t, drawing)
	result, err := pele.Render(source, opts)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if fromModel := renderModel(t, model, opts); !reflect.DeepEqual(result, fromModel) {
		t.Error("Render and model.Render differ")
	}
	return checkSVG(t, result, drawing, kind, opts.Theme), result
}
