package pie

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// The two Mermaid documentation examples are recorded in pele/tests/corpus/pie-docs.json.
func TestDocumentedPets(t *testing.T) {
	const source = `pie title Pets adopted by volunteers
    "Dogs" : 386
    "Cats" : 85
    "Rats" : 15
`
	drawing := layout(t, source, scene.Options{})
	if drawing.Title != "Pets adopted by volunteers" {
		t.Fatalf("title is %q", drawing.Title)
	}
	assertLabels(t, drawing, "pele-title", []string{drawing.Title})
	assertLabels(t, drawing, "pele-slice-label", []string{"79%", "17%", "3%"})
	assertLabels(t, drawing, "pele-legend-label", []string{"Dogs", "Cats", "Rats"})
	var slices []scene.Element
	for _, e := range drawing.Elements {
		if e.Style.Class == "pele-slice" {
			slices = append(slices, e)
		}
	}
	if len(slices) != 3 {
		t.Fatalf("got %d slices", len(slices))
	}
	first := slices[0]
	center := first.Points[len(first.Points)-1]
	start := first.Points[0]
	if start.X != center.X || start.Y >= center.Y || first.Points[1].X <= center.X {
		t.Fatalf("first slice should start at the top and turn clockwise: %v, %v", start, center)
	}
	radius := center.Y - start.Y
	for i, value := range []float64{386, 85, 15} {
		got := area(slices[i].Points) / (math.Pi * radius * radius)
		if want := value / 486; math.Abs(got-want) > .002 {
			t.Errorf("slice %d has area share %.4f, want %.4f", i, got, want)
		}
	}
}

func TestDocumentedShowDataAndDonut(t *testing.T) {
	const source = `---
config:
  pie:
    textPosition: 0.5
    donutHole: 0.2
    highlightSlice: Potassium
  themeVariables:
    pieOuterStrokeWidth: "5px"
---
pie showData
    title Key elements in Product X
    "Calcium" : 42.96
    "Potassium" : 50.05
    "Magnesium" : 10.01
    "Iron" :  5
`
	drawing := layout(t, source, scene.Options{})
	assertLabels(t, drawing, "pele-title", []string{"Key elements in Product X"})
	assertLabels(t, drawing, "pele-legend-label", []string{"Calcium [42.96]", "Potassium [50.05]", "Magnesium [10.01]", "Iron [5]"})
	for _, e := range drawing.Elements {
		if e.Style.Class == "pele-slice" {
			// The sector began at 12 o'clock. The matching end of its inner
			// arc is inset by 80% of the radius.
			inset := e.Points[len(e.Points)-1].Y - e.Points[0].Y
			if math.Abs(inset-96) > .001 {
				t.Fatalf("inner arc inset = %g, want 96", inset)
			}
			return
		}
	}
	t.Fatal("expected donut sectors")
}

func TestSingleSliceAndDuplicateLabels(t *testing.T) {
	drawing := layout(t, `pie showData
  "Only" : 5
  "Only" : 2
  "Tiny" : 0.01
`, scene.Options{})
	assertLabels(t, drawing, "pele-slice-label", []string{"100%"})
	assertLabels(t, drawing, "pele-legend-label", []string{"Only [5]", "Tiny [0.01]"})
	full := layout(t, "pie\n  \"Only\" : 5", scene.Options{})
	for _, e := range full.Elements {
		if e.Style.Class == "pele-slice" {
			if e.Kind != "ellipse" || e.W != e.H || e.W <= 0 || e.Style.Fill != "series-1" {
				t.Fatalf("expected a filled circle, got %+v", e)
			}
			return
		}
	}
	t.Fatal("expected a full slice")
}

func TestSliceValueErrors(t *testing.T) {
	for _, tc := range []struct{ value, code string }{
		{"-60.67", syntax.CodeSemantic},
		{"NaN", syntax.CodeSyntax},
		{"01", syntax.CodeSyntax},
	} {
		t.Run(tc.value, func(t *testing.T) {
			in, err := syntax.Prepare("pie\n  \"dogs\" : "+tc.value, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Line != 2 || diagnostic.Column != 12 || diagnostic.Code != tc.code {
				t.Fatalf("got %#v for %s on line 2, column 12", err, tc.code)
			}
		})
	}
}

func layout(t *testing.T, source string, opts scene.Options) scene.Drawing {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	d, err := m.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func assertLabels(t *testing.T, d scene.Drawing, class string, want []string) {
	t.Helper()
	var found []string
	for _, e := range d.Elements {
		if e.Kind == "text" && e.Style.Class == class {
			found = append(found, e.Text)
		}
	}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("%s labels = %q, want %q", class, found, want)
	}
}

func area(points []scene.Point) float64 {
	var cross float64
	for i, a := range points {
		b := points[(i+1)%len(points)]
		cross += a.X*b.Y - a.Y*b.X
	}
	return math.Abs(cross) / 2
}
