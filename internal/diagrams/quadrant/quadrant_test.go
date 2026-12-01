package quadrant_test

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/diagrams/quadrant"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestQuadrantOrderCoordinatesAndStyles(t *testing.T) {
	m := parse(t, `quadrantChart
  title Priorities
  x-axis Low --> High
  y-axis Less --> More
  quadrant-1 Plan
  quadrant-2 Do
  quadrant-3 Delegate
  quadrant-4 Delete
  Bottom left: [0, 0]
  Top right: [1, 1]
  中心:::plan: [0.5, 0.5] color: #f00, radius: 9
  Shared:::plan: [0.5, 0.5]
  classDef plan color: 00f, radius: 11, stroke-color: #abc, stroke-width: 3px`)
	d := draw(t, m, scene.Options{})
	tiles := elements(d, "pele-quadrant")
	if len(tiles) != 4 {
		t.Fatalf("got %d tiles, want 4", len(tiles))
	}
	q1, q2, q3, q4 := tiles[0], tiles[1], tiles[2], tiles[3]
	if q1.X <= q2.X || q1.Y != q2.Y || q3.X != q2.X || q3.Y <= q2.Y || q4.X != q1.X || q4.Y != q3.Y {
		t.Fatalf("quadrants are not numbered anticlockwise from top right: %+v", tiles)
	}
	dots := elements(d, "pele-point")
	if len(dots) != 4 || dots[0].Style.ID != "Shared" || dots[3].Style.ID != "Bottom left" {
		t.Fatalf("points must paint in reverse declaration order: %+v", dots)
	}
	shared, center, topRight, bottomLeft := dots[0], dots[1], dots[2], dots[3]
	near(t, topRight.X, q1.X+q1.W)
	near(t, topRight.Y, q1.Y)
	near(t, bottomLeft.X, q3.X)
	near(t, bottomLeft.Y, q3.Y+q3.H)
	near(t, center.X, (topRight.X+bottomLeft.X)/2)
	near(t, center.Y, (topRight.Y+bottomLeft.Y)/2)
	if shared.W != 11 || shared.Style.Fill != "#00f" || center.W != 9 || center.Style.Fill != "#f00" || center.Style.Stroke != "#abc" || center.Style.Width != 3 {
		t.Errorf("styles did not resolve per property: shared=%+v center=%+v", shared, center)
	}
	for _, e := range elements(d, "pele-x-axis-label") {
		if e.Y <= bottomLeft.Y {
			t.Errorf("x-axis label %q must sit below a chart with points", e.Text)
		}
	}
}

func TestReservesMeasuredRoomForLabels(t *testing.T) {
	m := parse(t, `---
config:
  quadrantChart: {pointLabelFontSize: 13, yAxisPosition: right}
---
quadrantChart
  y-axis Bottom side --> Top side
  Near: [0.5, 0]
  Next: [0.5, 0.025]
  Top: [1, 1]
  Left: [0, 0.5]`)
	d := draw(t, m, scene.Options{})
	opts := scene.Options{MaxWidth: 360, Measurer: func(text string, size float64) float64 {
		return float64(len(text)) * size * 0.84
	}}
	narrow := draw(t, m, opts)
	if narrow.Width != 360 || narrow.Width >= d.Width {
		t.Fatalf("did not fit available width: %g → %g", d.Width, narrow.Width)
	}
	q := elements(narrow, "pele-quadrant")
	for _, e := range elements(narrow, "pele-y-axis-label") {
		if e.Anchor != "start" || e.X <= q[0].X+q[0].W {
			t.Errorf("y-axis label should be to the right: %+v", e)
		}
	}
	labels := elements(narrow, "pele-point-label")
	if len(labels) != 4 {
		t.Fatalf("got %d point labels, want 4", len(labels))
	}
	for _, e := range labels {
		opts.FontSize = e.Size
		half := opts.Measure(e.Text) / 2
		if e.Size != 13 || e.X-half < q[1].X-1e-8 || e.X+half > q[0].X+q[0].W+1e-8 || e.Y < q[0].Y || e.Y > q[3].Y+q[3].H {
			t.Errorf("label should fit inside plot at configured size: %+v", e)
		}
	}
	if labels[0].X == labels[1].X && math.Abs(labels[0].Y-labels[1].Y) < labels[0].Size {
		t.Errorf("adjacent points placed overlapping labels")
	}
}

func TestMarkdownAndMultilineLabels(t *testing.T) {
	m := parse(t, "quadrantChart\n  quadrant-1 \"`**Bold** text`\"\n  \"two<br>lines\": [0.5, 0.5]")
	d, svg := render(t, m, 0)
	labels := elements(d, "pele-quadrant-label")
	if len(labels) != 1 || labels[0].Text != "Bold text" {
		t.Errorf("unexpected Markdown label: %+v", labels)
	}
	if !strings.Contains(svg, `>two</tspan><tspan`) || !strings.Contains(svg, `>lines</tspan>`) {
		t.Errorf("expected two SVG text lines")
	}
}

func TestInvalidRowsAndColumns(t *testing.T) {
	for _, tc := range []struct {
		body   string
		column int
		code   string
	}{
		{"  A: [0.1, 2]", 12, syntax.CodeSyntax},
		{"  A: [1.2, 0.4]", 8, syntax.CodeSyntax},
		{"  A: [.5, .5]", 7, syntax.CodeSyntax},
		{"  策略: [0.5, nope]", 13, syntax.CodeSyntax},
		{"  A: [0.2, 0.4", 15, syntax.CodeSyntax},
		{"  A: [0.2, 0.4] radius: big", 25, syntax.CodeSemantic},
		{"  A: [0.2 0.4]", 11, syntax.CodeSyntax},
	} {
		in, err := syntax.Prepare("quadrantChart\n%% skipped comment\n"+tc.body, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = quadrant.Parse(in)
		var diagnostic *syntax.Error
		if !errors.As(err, &diagnostic) || diagnostic.Line != 3 || diagnostic.Column != tc.column || diagnostic.Code != tc.code || diagnostic.Snippet == "" {
			t.Errorf("%q: got %v, want %s at 3:%d", tc.body, err, tc.code, tc.column)
		}
	}
}

func TestPermissiveCoordinatesAndExtremeStyles(t *testing.T) {
	m := parse(t, "quadrantChart\n A: [0x5, 0.5]\n B: [0,5, 0.5]\n C: [0.5, 0.5]")
	d, _ := render(t, m, 0)
	dots := elements(d, "pele-point")
	if len(dots) != 1 || dots[0].Style.ID != "C" {
		t.Fatalf("got points %+v, want only C", dots)
	}

	m = parse(t, "quadrantChart\n  A: [0x5, 0e9]\n  B: [0,5, 0 5]\n  C: [055, 0b1]")
	d, _ = render(t, m, 0)
	if dots := elements(d, "pele-point"); len(dots) != 0 {
		t.Fatalf("expected all out-of-range/NaN points to be omitted, got %+v", dots)
	}

	tiny := "0." + strings.Repeat("0", 400) + "1"
	m = parse(t, fmt.Sprintf("quadrantChart\n  Corner: [0b1, 0e9]\n  Tiny: [%s, 0o0]", tiny))
	d, _ = render(t, m, 0)
	if dots := elements(d, "pele-point"); len(dots) != 2 {
		t.Fatalf("got %d visible points for in-range permissive coordinates, want 2", len(dots))
	}

	huge := strings.Repeat("9", 400)
	m = parse(t, fmt.Sprintf("quadrantChart\n  A: [0.5, 0.5] radius: %s, stroke-width: %spx", huge, huge))
	d, _ = render(t, m, 0)
	if dots := elements(d, "pele-point"); len(dots) != 1 || math.IsInf(dots[0].W, 0) || math.IsNaN(dots[0].W) {
		t.Fatalf("expected finite clamped dot for huge radius/stroke-width, got %+v", dots)
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/quadrant-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []string
	if err := json.Unmarshal(data, &examples); err != nil {
		t.Fatal(err)
	}
	if len(examples) != 3 {
		t.Fatalf("got %d examples, want 3", len(examples))
	}
	wantPoints := []int{6, 0, 6}
	for i, source := range examples {
		t.Run(fmt.Sprintf("example-%d", i+1), func(t *testing.T) {
			m := parse(t, source)
			d, svg := render(t, m, 0)
			if got := len(elements(d, "pele-quadrant")); got != 4 {
				t.Errorf("got %d quadrants, want 4", got)
			}
			if got := len(elements(d, "pele-point")); got != wantPoints[i] {
				t.Errorf("got %d points, want %d", got, wantPoints[i])
			}
			if i == 1 {
				if d.Width != 400 || d.Height != 400 || !strings.Contains(svg, "Important ❤") || !strings.Contains(svg, `fill="#ff0000"`) {
					t.Errorf("configured width, height, quadrant text color or axis label is missing")
				}
			}
			if i == 2 {
				for _, e := range elements(d, "pele-point") {
					if e.Style.ID == "Campaign E" && (e.W != 10 || e.Style.Width != 10 || e.Style.Stroke != "#310085") {
						t.Errorf("class style was not applied: %+v", e)
					}
				}
			}
			for _, width := range []float64{0, 320, 500} {
				t.Run(fmt.Sprintf("width-%g", width), func(t *testing.T) {
					t.Parallel()
					_, got := render(t, m, width)
					_, again := render(t, m, width)
					if got != again || width == 0 && got != svg {
						t.Error("rendering the same model changed the SVG")
					}
				})
			}
		})
	}
}

func parse(t *testing.T, source string) scene.Model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := quadrant.Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func draw(t *testing.T, m scene.Model, opts scene.Options) scene.Drawing {
	t.Helper()
	d, err := m.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func render(t *testing.T, m scene.Model, width float64) (scene.Drawing, string) {
	t.Helper()
	d := draw(t, m, scene.Options{MaxWidth: width})
	if _, err := json.Marshal(d); err != nil || d.Width <= 0 || d.Height <= 0 || width > 0 && d.Width > width {
		t.Fatalf("invalid geometry at MaxWidth %g: %g × %g (%v)", width, d.Width, d.Height, err)
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "quadrantChart"})
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
		Width   float64  `xml:"width,attr"`
		Height  float64  `xml:"height,attr"`
	}
	if err := xml.Unmarshal([]byte(svg), &root); err != nil || root.Width != d.Width || root.Height != d.Height {
		t.Fatalf("invalid SVG root: %+v, %v", root, err)
	}
	return d, svg
}

func elements(d scene.Drawing, class string) []scene.Element {
	var out []scene.Element
	for _, e := range d.Elements {
		if slices.Contains(strings.Fields(e.Style.Class), class) {
			out = append(out, e)
		}
	}
	return out
}

func near(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-8 {
		t.Errorf("got %.10g, want %.10g", got, want)
	}
}
