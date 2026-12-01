package block

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestBlockGridAndEdges(t *testing.T) {
	source := `block-beta
  columns 3
  a["First"] space:1 b
  block:region["Region"]:2
    columns 2
    x y z
  end
  tail
  last:4
  b -- "feeds" --> region
  x -. "dotted" .-> tail
  last <--> a
  classDef special fill:#851f2b,stroke:#222;
  class b special`
	d := layout(t, source)
	a, b, region, tail, last := element(t, d, "a"), element(t, d, "b"), element(t, d, "region"), element(t, d, "tail"), element(t, d, "last")
	if a.Y != b.Y || a.W != b.W || math.Abs(b.X-a.X-2*(a.W+12)) > 1e-8 || b.Style.Fill != "#851f2b" {
		t.Fatalf("row with an empty cell: %v %v", a, b)
	}
	if math.Abs(region.W-2*a.W-12) > 1e-8 || math.Abs(last.W-3*a.W-24) > 1e-8 || tail.X != b.X || last.X != a.X || last.Y <= region.Y {
		t.Fatalf("spans do not share grid tracks: %v %v %v", region, tail, last)
	}
	x, y, z := element(t, d, "x"), element(t, d, "y"), element(t, d, "z")
	if x.X != z.X || x.Y != y.Y || z.Y <= x.Y || x.X < region.X+12 || y.X+y.W > region.X+region.W-12+1e-8 {
		t.Fatalf("nested blocks do not keep their own grid: %v %v %v", x, y, z)
	}
	if e := element(t, d, "x-tail"); e.Kind != "polyline" || len(e.Style.Dash) == 0 || len(e.Points) < 2 {
		t.Fatalf("dotted link across the boundary: %v", e)
	}
	labels := make(map[string]bool)
	markers := 0
	for _, e := range d.Elements {
		labels[e.Text] = true
		if e.Style.Class == "pele-marker" {
			markers++
		}
	}
	if !labels["feeds"] || !labels["dotted"] || !labels["Region"] || markers != 4 {
		t.Fatalf("edge marks and labels: %d %v", markers, labels)
	}
}

func TestBlockArrowGeometry(t *testing.T) {
	d := layout(t, `block
  columns auto
  u<[" "]>(up) d<[" "]>(down) m<[" "]>(x, down)
  a b c literal["<i x="r">t</i>"]
  a("Start") --> b --> c["End"]`)
	for _, tc := range []struct {
		id     string
		points int
		up     bool
	}{
		{"u", 7, true}, {"d", 7, false}, {"m", 13, false},
	} {
		e := element(t, d, tc.id)
		if e.Kind != "polygon" || len(e.Points) != tc.points {
			t.Fatalf("shape %q = %v", tc.id, e)
		}
		if tc.points == 7 {
			count := 0
			tip := math.Inf(1)
			for _, p := range e.Points {
				y := p.Y
				if !tc.up {
					y = -y
				}
				if y < tip {
					tip, count = y, 0
				}
				if y == tip {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("arrow %q has no tip on the requested side: %v", tc.id, e.Points)
			}
		}
	}
	d = (scene.Options{}).ExpandLabels(d)
	labels := make(map[string]int)
	var italic bool
	for _, e := range d.Elements {
		if e.Kind == "text" {
			labels[e.Text]++
			italic = italic || e.Text == "t" && e.Style.Italic
		}
	}
	if labels["Start"] != 1 || labels["End"] != 1 || labels["t"] != 1 || !italic || labels["a"] != 0 || labels["c"] != 0 {
		t.Fatalf("link endpoint declarations did not revise the first blocks: %v", labels)
	}
	for _, id := range []string{"a-b", "b-c"} {
		if edge := element(t, d, id); edge.Kind != "polyline" {
			t.Fatalf("chain missing %q", id)
		}
	}
}

func TestBlockDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		source, code string
		line, column int
	}{
		{"block\n \tBad[naked]", syntax.CodeSyntax, 2, 7},
		{"block\n a - b", syntax.CodeSyntax, 2, 4},
		{"block\n a\n end", syntax.CodeSyntax, 3, 2},
		{"block\n columns 0\n a", syntax.CodeSemantic, 2, 10},
		{"block\n space:100001", syntax.CodeLimit, 2, 2},
		{"block\n columns 2\n block:n\n  a\n", syntax.CodeSyntax, 4, 4},
		{"block\n a\n accTitle: title\n b", syntax.CodeSyntax, 3, 2},
		{"block\n 情 --> )", syntax.CodeSyntax, 2, 8},
	} {
		in, err := syntax.Prepare(tc.source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(in)
		var diagnostic *syntax.Error
		if !errors.As(err, &diagnostic) || diagnostic.Code != tc.code || diagnostic.Line != tc.line || diagnostic.Column != tc.column || !strings.HasSuffix(diagnostic.Snippet, "^") {
			t.Errorf("%q: %v, expected %s at %d:%d", tc.source, err, tc.code, tc.line, tc.column)
		}
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/block-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	if err := json.Unmarshal(data, &sources); err != nil || len(sources) != 30 {
		t.Fatalf("block corpus has %d sources: %v", len(sources), err)
	}
	for i, source := range sources {
		t.Run(fmt.Sprintf("example-%02d", i+1), func(t *testing.T) {
			m := parseSource(t, source)
			var first scene.Drawing
			for k, width := range []float64{0, 320, 500, 0} {
				d, err := m.Layout(scene.Options{MaxWidth: width})
				if err != nil {
					t.Fatal(err)
				}
				checkDrawing(t, d)
				if k == 0 {
					first = d
				} else if width == 0 && !reflect.DeepEqual(d, first) || width > 0 && d.Width > first.Width {
					t.Fatalf("inconsistent layout at width %g: natural %g, got %g", width, first.Width, d.Width)
				}
			}
		})
	}
}

func parseSource(t *testing.T, source string) scene.Model {
	t.Helper()
	input, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func layout(t *testing.T, source string) scene.Drawing {
	t.Helper()
	d, err := parseSource(t, source).Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func element(t *testing.T, d scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Style.ID == id {
			return e
		}
	}
	t.Fatalf("drawing has no %q", id)
	return scene.Element{}
}

func checkDrawing(t *testing.T, d scene.Drawing) {
	t.Helper()
	check := func(nums ...float64) {
		for _, n := range nums {
			if math.IsNaN(n) || math.IsInf(n, 0) {
				t.Fatalf("non-finite geometry: %v", nums)
			}
		}
	}
	if d.Width <= 0 || d.Height <= 0 || len(d.Elements) == 0 {
		t.Fatalf("empty drawing: %gx%g", d.Width, d.Height)
	}
	check(d.Width, d.Height)
	for _, e := range d.Elements {
		check(e.X, e.Y, e.W, e.H, e.R, e.Size)
		for _, p := range e.Points {
			check(p.X, p.Y)
		}
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "block"})
	var document struct{ XMLName xml.Name }
	if err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal([]byte(svg), &document); err != nil || document.XMLName.Local != "svg" {
		t.Fatalf("invalid SVG: %v", err)
	}
}
