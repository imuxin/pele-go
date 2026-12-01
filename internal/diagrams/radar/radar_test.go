package radar_test

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/diagrams/radar"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestNamedValuesOnPolygonGrid(t *testing.T) {
	m := parse(t, `radar-beta:
  axis A["North"], B, C, D
  curve team["Team"]{D 60,
    B: 120, A: 40, C: 0}
  curve short{1, 2}
  ticks 3, min 20, max 100, graticule polygon`)
	d := draw(t, m, scene.Options{})
	grid, axes, curves := elements(d, "pele-graticule"), elements(d, "pele-axes"), elements(d, "pele-curve")
	if len(grid) != 3 || len(axes) != 4 || len(curves) != 1 || len(elements(d, "pele-legend-item")) != 2 {
		t.Fatalf("got %d levels, %d axes, %d plots", len(grid), len(axes), len(curves))
	}
	for _, ring := range grid {
		if ring.Kind != "polygon" || len(ring.Points) != 4 {
			t.Fatalf("invalid polygon ring: %+v", ring)
		}
	}
	center := axes[0].Points[0]
	outer := grid[2].Points
	near(t, outer[0].X, center.X)
	near(t, outer[1].Y, center.Y)
	near(t, outer[0].Y, center.Y-160)
	near(t, outer[1].X, center.X+160)
	near(t, grid[1].Points[0].Y, center.Y-160*2.0/3)
	if curves[0].Kind != "polygon" || curves[0].Style.ID != "team" || len(curves[0].Points) != 4 {
		t.Fatalf("invalid series polygon: %+v", curves[0])
	}
	for i, share := range []float64{0.25, 1, 0, 0.5} {
		point := curves[0].Points[i]
		near(t, point.X, center.X+(outer[i].X-center.X)*share)
		near(t, point.Y, center.Y+(outer[i].Y-center.Y)*share)
	}
}

func TestCircularGridAndCurves(t *testing.T) {
	body := `radar-beta
  axis A, B, C, D
  curve series{1, 2, 3, 4}
  showLegend false`
	m := parse(t, `---
config:
  radar:
    width: 240
    height: 200
    axisScaleFactor: 0.25
    curveTension: 0.3
---
`+body)
	d := draw(t, m, scene.Options{})
	grid, axes, curves := elements(d, "pele-graticule"), elements(d, "pele-axes"), elements(d, "pele-curve")
	if len(grid) != 5 || len(axes) != 4 || len(curves) != 1 || len(elements(d, "pele-legend-item")) != 0 {
		t.Fatalf("got %d levels, %d axes, %d plots", len(grid), len(axes), len(curves))
	}
	center := axes[0].Points[0]
	for i, ring := range grid {
		if ring.Kind != "ellipse" || ring.X != center.X || ring.Y != center.Y {
			t.Errorf("invalid ring: %+v", ring)
		}
		near(t, ring.W, float64(i+1)*20)
		near(t, ring.H, ring.W)
	}
	near(t, axes[0].Points[1].Y, center.Y-25)
	points := curves[0].Points
	if len(points) <= 4 {
		t.Fatal("a rounded curve must include samples between the axes")
	}
	near(t, points[0].Y, center.Y-25)
	near(t, points[len(points)/4].X, center.X+50)
	straight := parse(t, "---\nconfig:\n  radar: {curveTension: 0}\n---\n"+body)
	if points := elements(draw(t, straight, scene.Options{}), "pele-curve")[0].Points; len(points) != 4 {
		t.Errorf("zero tension must use the four axis vertices, got %d vertices", len(points))
	}
}

func TestMeasuredAxisLabelsAndResponsiveLegend(t *testing.T) {
	m := parse(t, `radar-beta
  title Comparison
  axis A["Up"], B["An exceptionally long axis to the right"], C["Down"], D["An exceptionally long axis to the left"]
  curve first["One"]{1, 2, 3, 4}
  curve second["Two"]{4, 3, 2, 1}`)
	natural := draw(t, m, scene.Options{})
	measured := scene.Options{Measurer: func(text string, size float64) float64 {
		return float64(len(text)) * size * 0.8
	}}
	if wider := draw(t, m, measured); wider.Width <= natural.Width {
		t.Errorf("wider text should enlarge the natural layout")
	}
	measured.MaxWidth = 320
	narrow := draw(t, m, measured)
	if narrow.Width > 320 || narrow.Width >= natural.Width {
		t.Fatalf("layout did not reflow to 320: %g → %g", natural.Width, narrow.Width)
	}
	outer := elements(narrow, "pele-graticule")[4]
	if swatch := elements(narrow, "pele-legend-item")[0]; swatch.Y <= outer.Y+outer.H {
		t.Errorf("legend must sit below the chart when width is limited")
	}
	for _, label := range elements(narrow, "pele-axis-label") {
		measured.FontSize = label.Size
		width := measured.Measure(label.Text)
		left := label.X
		switch label.Anchor {
		case "middle":
			left -= width / 2
		case "end":
			left -= width
		}
		if left < -1e-8 || left+width > narrow.Width+1e-8 {
			t.Errorf("axis label is outside the drawing: %+v", label)
		}
	}
}

func TestDegenerateCharts(t *testing.T) {
	huge := "1" + strings.Repeat("0", 308)
	for _, body := range []string{
		"", "axis A", "curve c{1, 2}", "axis A\ncurve c{5}",
		"axis A, B\ncurve c{1, 2}\ngraticule polygon\nmin 9\nmax 2\nticks 0",
		"axis A, B, C\ncurve c{0, 0, 0}\nmin 0\nmax 0\nticks 0.3",
		"axis A, B, C\ncurve c{-" + huge + ", 0, " + huge + "}\nmin -" + huge + "\nmax " + huge,
	} {
		_, _ = render(t, parse(t, "radar-beta\n"+body), 180)
	}
	ticks := draw(t, parse(t, "radar-beta\naxis A\nticks 100"), scene.Options{})
	if got := len(elements(ticks, "pele-graticule")); got != 32 {
		t.Errorf("got %d ticks after cap, want 32", got)
	}
}

func TestInvalidRowsAndColumns(t *testing.T) {
	for _, tc := range []struct {
		body         string
		line, column int
		code         string
	}{
		{`  axis A, ["Empty"]`, 3, 11, syntax.CodeSyntax},
		{"  axis A B", 3, 10, syntax.CodeSyntax},
		{"  curve c{1, A: 2}", 3, 14, syntax.CodeSyntax},
		{"  curve c{1 2}", 3, 13, syntax.CodeSyntax},
		{"  min " + strings.Repeat("9", 400), 3, 7, syntax.CodeSyntax},
		{"  ticks -1", 3, 9, syntax.CodeSemantic},
		{"  axis A[\"Alpha\"], B\n  curve c{B: 2}", 4, 9, syntax.CodeSemantic},
	} {
		in, err := syntax.Prepare("radar-beta\n%% skipped comment\n"+tc.body, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = radar.Parse(in)
		var diagnostic *syntax.Error
		if !errors.As(err, &diagnostic) || diagnostic.Line != tc.line || diagnostic.Column != tc.column || diagnostic.Code != tc.code || diagnostic.Snippet == "" {
			t.Errorf("%q: got %v, want %s at %d:%d", tc.body, err, tc.code, tc.line, tc.column)
		}
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/radar-docs.json")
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
	for i, source := range examples {
		t.Run(fmt.Sprintf("example-%d", i+1), func(t *testing.T) {
			m := parse(t, source)
			d, svg := render(t, m, 0)
			axes, curves := elements(d, "pele-axes"), elements(d, "pele-curve")
			if len(axes) != []int{6, 4, 5}[i] || len(curves) != []int{2, 4, 3}[i] || len(elements(d, "pele-graticule")) != 5 {
				t.Fatalf("missing axes, curves, or grid levels")
			}
			switch i {
			case 0:
				for _, text := range []string{"Grades", "Math", "Alice", "Bob"} {
					if !strings.Contains(svg, ">"+text+"<") {
						t.Errorf("missing %q in SVG", text)
					}
				}
			case 1:
				if grid := elements(d, "pele-graticule")[0]; grid.Kind != "polygon" {
					t.Errorf("graticule is %s, want polygon", grid.Kind)
				}
			case 2:
				for j, color := range []string{"#FF0000", "#00FF00", "#0000FF"} {
					if curves[j].Style.Stroke != color || curves[j].Style.Fill != "none" {
						t.Errorf("unexpected series paint: %+v", curves[j].Style)
					}
				}
				near(t, axes[0].Points[0].Y-axes[0].Points[1].Y, 40)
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
	m, err := radar.Parse(in)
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
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "radar"})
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
		if e.Style.Class == class {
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
