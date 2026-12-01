package treemap

import (
	"encoding/xml"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestNestedBoxesKeepSiblingAreaRatios(t *testing.T) {
	const source = `---
config:
  treemap:
    padding: 0
    valueFormat: '$0,0'
---
treemap-beta
"Section":::frame
  "Nested"
    'Large': 20:::hot
    "Small" , 10
  "Other": 10
"Unrelated": 20
classDef frame fill:#eee,stroke-width:2px;
classDef hot fill:rgb(220,10,20),color:blue,stroke:#ff0;
`
	d := drawModel(t, parseSource(t, source), scene.Options{})
	boxes := make(map[string]scene.Element)
	labels := make(map[string]scene.Element)
	for _, e := range d.Elements {
		switch e.Kind {
		case "rect":
			boxes[e.Style.ID] = e
		case "text":
			labels[e.Text] = e
		}
	}
	if len(boxes) != 6 {
		t.Fatalf("got %d boxes, want the complete nested hierarchy", len(boxes))
	}
	section, nested, large := boxes["Section"], boxes["Nested"], boxes["Large"]
	for _, pair := range [][2]scene.Element{{section, nested}, {nested, large}, {nested, boxes["Small"]}, {section, boxes["Other"]}} {
		p, c := pair[0], pair[1]
		if !(c.X > p.X && c.Y > p.Y && c.X+c.W < p.X+p.W && c.Y+c.H < p.Y+p.H) {
			t.Errorf("%q not inside the child area of %q: %+v / %+v", c.Style.ID, p.Style.ID, c, p)
		}
	}
	assertAreaRatio(t, section, boxes["Unrelated"], 2)
	assertAreaRatio(t, nested, boxes["Other"], 3)
	assertAreaRatio(t, large, boxes["Small"], 2)
	if section.Style.Width != 2 || large.Style.Fill != "rgb(220,10,20)" || large.Style.Stroke != "#ff0" || labels["Large"].Style.Fill != "blue" {
		t.Errorf("class definitions were not applied to shape and text: %v / %v", large.Style, labels["Large"].Style)
	}
	if heading := labels["Nested"]; heading.Y <= nested.Y || heading.Y >= large.Y || labels["$40"].Kind != "text" {
		t.Errorf("missing section total or header placed over a child: %+v", heading)
	}
}

func assertAreaRatio(t *testing.T, a, b scene.Element, want float64) {
	t.Helper()
	ratio := a.W * a.H / (b.W * b.H)
	if !finite(ratio) || math.Abs(ratio-want) > 1e-7 {
		t.Errorf("area ratio %q / %q = %g, want %g", a.Style.ID, b.Style.ID, ratio, want)
	}
}

func TestTreemapValueAndClassDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		row string
		col int
	}{
		{`  "坏值": invalid`, 9},
		{`  "leaf": 1e400`, 11},
		{`  "leaf":::`, 12},
		{`  classDef`, 11},
	} {
		t.Run(tc.row, func(t *testing.T) {
			in, err := syntax.Prepare("---\ntitle: Tree\n---\ntreemap\n\"Root\"\n%% note\n"+tc.row, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != syntax.CodeSyntax || diagnostic.Line != 7 || diagnostic.Column != tc.col {
				t.Fatalf("got %v, want syntax error at 7:%d", err, tc.col)
			}
		})
	}
}

func TestHugeWeightsStillHaveProportionalAreas(t *testing.T) {
	d := drawModel(t, parseSource(t, "treemap\n\"Root\"\n\t\"A\":1.7e308\n\t\"B\":1.7e308\n\t\"Empty\":0"), scene.Options{})
	boxes := make(map[string]scene.Element)
	for _, e := range d.Elements {
		if e.Kind == "rect" {
			boxes[e.Style.ID] = e
		}
	}
	if len(boxes) != 3 {
		t.Fatalf("got %d boxes, want Root and both weighted leaves", len(boxes))
	}
	assertAreaRatio(t, boxes["A"], boxes["B"], 1)
}

func TestMultilineQuotedLabels(t *testing.T) {
	const source = "treemap-beta\n\"Delivery\"\n  \"North\nAmerica\": 45\n  'South\nAmerica': 35\n"
	d := drawModel(t, parseSource(t, source), scene.Options{})
	boxes := make(map[string]scene.Element)
	labels := make(map[string]scene.Element)
	for _, e := range d.Elements {
		switch e.Kind {
		case "rect":
			boxes[e.Style.ID] = e
		case "text":
			labels[e.Text] = e
		}
	}
	if len(boxes) != 3 {
		t.Fatalf("got %d boxes, want Delivery and two multiline leaves", len(boxes))
	}
	if labels["North\nAmerica"].Kind != "text" || labels["South\nAmerica"].Kind != "text" || labels["80"].Kind != "text" {
		t.Fatalf("missing multiline labels or section total: %+v", labels)
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "treemap"})
	if err != nil {
		t.Fatal(err)
	}
	var root struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(svg), &root); err != nil {
		t.Fatalf("invalid SVG: %v", err)
	}
	if !strings.Contains(svg, ">North</tspan>") || !strings.Contains(svg, ">America</tspan>") {
		t.Errorf("multiline label not rendered as tspan lines: %s", svg)
	}

	in, err := syntax.Prepare("treemap\n  \"Unclosed\nline", 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(in)
	var diag *syntax.Error
	if !errors.As(err, &diag) || diag.Code != syntax.CodeSyntax || diag.Line != 2 || diag.Column != 3 {
		t.Fatalf("got %v, want syntax error at 2:3", err)
	}
}

func TestUnsizedAndDotLeafValuesRenderSafely(t *testing.T) {
	for _, src := range []string{
		"treemap\n\"a\": 0\n\"b\": .",
		"treemap\n\"a\": " + strings.Repeat("9", 400),
		"treemap\n\"Only a section\"",
	} {
		d := drawModel(t, parseSource(t, src), scene.Options{})
		if len(d.Elements) != 0 {
			t.Errorf("%q produced %d elements, want 0", src, len(d.Elements))
		}
		svg, err := scene.SVG(d, scene.SVGOptions{Type: "treemap"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(svg, "NaN") || strings.Contains(svg, "Infinity") {
			t.Errorf("non-finite value leaked into SVG for %q: %s", src, svg)
		}
	}

	d := drawModel(t, parseSource(t, "treemap\n\"Root\"\n  \"a\": 10\n  \"b\": ."), scene.Options{})
	var rects int
	for _, e := range d.Elements {
		if e.Kind == "rect" {
			rects++
		}
	}
	if rects != 2 {
		t.Fatalf("got %d rects, want Root and leaf a (ignoring dot leaf b)", rects)
	}
}
