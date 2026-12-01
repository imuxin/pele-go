package xychart_test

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

	"github.com/imuxin/pele-go/internal/diagrams/xychart"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestGroupedBarsAndClippedLine(t *testing.T) {
	m := parse(t, `xychart
  accTitle: Values
  accDescr {
      Signed bars
      Clipped line
  }
  x-axis [left, middle, right]
  y-axis Units -10 --> 10
  bar "A" [8, -5, 15]
  bar "B" [4, -2.5, -10, 99]
  line "Trend" [-20, 0 "Break even", 20]`)
	d := draw(t, m, scene.Options{})
	bars := elements(d, "pele-bars")
	if len(bars) != 6 {
		t.Fatalf("got %d bars, want 6", len(bars))
	}
	zero := bars[0].Y + bars[0].H
	near(t, bars[1].Y, zero)
	near(t, bars[3].Y+bars[3].H, zero)
	near(t, bars[1].H, bars[0].H*5/8)
	near(t, bars[3].H, bars[0].H/2)
	near(t, bars[2].H, bars[0].H*10/8)
	if bars[3].X <= bars[0].X+bars[0].W || bars[1].X <= bars[3].X {
		t.Errorf("bar groups are not side by side: %+v", bars)
	}
	if bars[0].Style.Fill != "series-1" || bars[3].Style.Fill != "series-2" {
		t.Errorf("bad bar colors: %s, %s", bars[0].Style.Fill, bars[3].Style.Fill)
	}
	paths := elements(d, "pele-line")
	if len(paths) != 1 || len(paths[0].Points) != 3 || paths[0].Style.Stroke != "series-3" {
		t.Fatalf("expected one clipped three-point path, got %+v", paths)
	}
	p := paths[0].Points
	near(t, p[0].Y, zero+bars[2].H)
	near(t, p[1].Y, zero)
	near(t, p[2].Y, zero-bars[2].H)
	near(t, p[1].X-p[0].X, p[2].X-p[1].X)
	dots := elements(d, "pele-line-point")
	if len(dots) != 1 || dots[0].X != p[1].X || dots[0].Y != p[1].Y {
		t.Errorf("want a dot on the one visible datum, got %+v", dots)
	}
	if labels := elements(d, "pele-point-label"); len(labels) != 1 || labels[0].Text != "Break even" {
		t.Errorf("wrong point labels: %+v", labels)
	}
	if len(elements(d, "pele-legend-item")) != 3 || d.Title != "Values" || d.Description != "Signed bars\nClipped line" {
		t.Errorf("missing legend or accessibility metadata")
	}
}

func TestNumericHorizontalAxis(t *testing.T) {
	m := parse(t, `xychart-beta horizontal; x-axis "Time" -1 --> 1
  y-axis "Amount" -10 --> 10
  bar [-10, 5, 10]
  line [1, 4, 9]`)
	d := draw(t, m, scene.Options{})
	bars := elements(d, "pele-bars")
	if len(bars) != 3 {
		t.Fatalf("got %d bars, want 3", len(bars))
	}
	near(t, bars[1].X, bars[0].X+bars[0].W)
	near(t, bars[2].X, bars[1].X)
	near(t, bars[1].W, bars[0].W/2)
	near(t, bars[2].Y-bars[1].Y, bars[1].Y-bars[0].Y)
	near(t, bars[2].H, bars[0].H)
	p := elements(d, "pele-line")[0].Points
	near(t, p[1].Y-p[0].Y, p[2].Y-p[1].Y)
	near(t, (p[2].X-p[1].X)/(p[1].X-p[0].X), 5.0/3)
	for _, text := range []string{"-1", "0", "1", "Time", "Amount"} {
		if !hasText(d, text) {
			t.Errorf("missing axis text %q", text)
		}
	}
}

func TestAxesAndMeasurer(t *testing.T) {
	m := parse(t, `---
config:
  xyChart:
    chartOrientation: horizontal
    showLegend: false
    xAxis: {showLabel: false, showTick: false, showAxisLine: false}
---
xychart vertical
  x-axis [a, b]
  y-axis 1000 --> 5000
  bar "Count" [3000, 5000]`)
	d := draw(t, m, scene.Options{})
	if hasText(d, "a") || hasText(d, "Count") || len(elements(d, "pele-axis")) != 1 {
		t.Errorf("axis and legend toggles were ignored")
	}
	bars := elements(d, "pele-bars")
	near(t, bars[1].H, 2*bars[0].H)
	measured := draw(t, m, scene.Options{Measurer: func(text string, size float64) float64 {
		return float64(len(text)) * size * 2
	}})
	if elements(measured, "pele-bars")[0].X <= bars[0].X {
		t.Errorf("wide measured axis labels did not enlarge the plot margin")
	}
}

func TestAutomaticAxisKeepsDataAtRoundedTick(t *testing.T) {
	m := parse(t, "xychart\nline [0, 0.30000000000000004]")
	if got := len(elements(draw(t, m, scene.Options{}), "pele-line-point")); got != 2 {
		t.Errorf("automatic bounds clipped a datum, got %d points", got)
	}
}

func TestDegenerateScales(t *testing.T) {
	huge := "1" + strings.Repeat("0", 308)
	subnormal := "0." + strings.Repeat("0", 323) + "5"
	for _, source := range []string{
		"xychart\nline [7]", "xychart\nbar [0, 0]", "xychart\ny-axis 5 --> 5\nbar [5, 5]",
		"xychart horizontal\nx-axis 9 --> 1\ny-axis 9 --> 1\nline [1, 5, 9]",
		"xychart\ny-axis -" + huge + " --> " + huge + "\nbar [-" + huge + ", 0, " + huge + "]",
		"xychart\ny-axis 0 --> " + subnormal + "\nline [-" + huge + ", 0, " + huge + "]",
	} {
		d := draw(t, parse(t, source), scene.Options{MaxWidth: 180})
		if _, err := json.Marshal(d); err != nil || d.Width > 180 {
			t.Fatalf("invalid geometry for %q: %v", source, err)
		}
	}
	_, err := parse(t, "xychart\ntitle Empty").Layout(scene.Options{})
	var diagnostic *syntax.Error
	if !errors.As(err, &diagnostic) || diagnostic.Code != syntax.CodeSemantic {
		t.Fatalf("want no-plot diagnostic, got %v", err)
	}
}

func TestInvalidRowsAndColumns(t *testing.T) {
	for _, tc := range []struct {
		body   string
		column int
	}{
		{"  x-axis [a, b", 15},
		{"  bar [1, NaN]", 11},
		{`  y-axis "温度" 0 -- 10`, 17},
		{"  line [1,]", 11},
		{"  line [" + strings.Repeat("9", 400) + "]", 9},
	} {
		in, err := syntax.Prepare("xychart\n%% skipped comment\n"+tc.body, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = xychart.Parse(in)
		var diagnostic *syntax.Error
		if !errors.As(err, &diagnostic) || diagnostic.Line != 3 || diagnostic.Column != tc.column || diagnostic.Snippet == "" {
			t.Errorf("%q: got %v, want line 3, column %d", tc.body, err, tc.column)
		}
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/xychart-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []string
	if err := json.Unmarshal(data, &examples); err != nil {
		t.Fatal(err)
	}
	if len(examples) != 8 {
		t.Fatalf("got %d examples, want 8", len(examples))
	}
	wantBars := []int{12, 0, 8, 6, 6, 0, 0, 12}
	wantLines := []int{1, 3, 2, 0, 0, 1, 1, 1}
	for i, source := range examples {
		t.Run(fmt.Sprintf("example-%d", i+1), func(t *testing.T) {
			m := parse(t, source)
			d, svg := render(t, m, 0)
			if got := len(elements(d, "pele-bars")); got != wantBars[i] {
				t.Errorf("got %d bars, want %d", got, wantBars[i])
			}
			if got := len(elements(d, "pele-line")); got != wantLines[i] {
				t.Errorf("got %d lines, want %d", got, wantLines[i])
			}
			switch i {
			case 1:
				for _, name := range []string{"avg", "p50", "p95"} {
					if !hasText(d, name) {
						t.Errorf("missing legend %q", name)
					}
				}
			case 2:
				if bars := elements(d, "pele-bars"); len(bars) == 8 && (bars[0].Style.Fill != "#0000FF" || bars[4].Style.Fill != "#00FF00") {
					t.Errorf("palette did not follow declaration order")
				}
			case 3, 4:
				if got := len(elements(d, "pele-data-label")); got != 6 {
					t.Errorf("got %d bar labels, want 6", got)
				}
			case 5, 6:
				if !hasText(d, map[int]string{5: "PaLM", 6: "Target Hit"}[i]) {
					t.Error("missing custom line point label")
				}
			case 7:
				if d.Width != 900 || d.Height != 600 || elements(d, "pele-title")[0].Style.Fill != "#ff0000" {
					t.Errorf("unexpected configured dimensions %g × %g or title color", d.Width, d.Height)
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
	m, err := xychart.Parse(in)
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
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "xychart"})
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

func hasText(d scene.Drawing, want string) bool {
	return slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Text == want })
}

func near(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-8 {
		t.Errorf("got %.10g, want %.10g", got, want)
	}
}
