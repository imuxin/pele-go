package sankey

import (
	"encoding/json"
	"encoding/xml"
	"math"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/sankey-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	if err := json.Unmarshal(data, &sources); err != nil {
		t.Fatal(err)
	}
	if len(sources) != 8 {
		t.Fatalf("got %d examples, want 8", len(sources))
	}
	for i, source := range sources {
		t.Run(strconv.Itoa(i+1), func(t *testing.T) {
			model := parseSource(t, source)
			var natural scene.Drawing
			for i, width := range []float64{0, 320, 500, 0} {
				d := drawModel(t, model, scene.Options{MaxWidth: width})
				if d.Width <= 0 || d.Height <= 0 || !finite(d.Width) || !finite(d.Height) {
					t.Fatalf("invalid drawing dimensions %g × %g", d.Width, d.Height)
				}
				var shapes int
				for _, e := range d.Elements {
					for _, n := range []float64{e.X, e.Y, e.W, e.H, e.R, e.Size, e.Style.Width} {
						if !finite(n) {
							t.Fatalf("non-finite element: %+v", e)
						}
					}
					for _, p := range e.Points {
						if !finite(p.X) || !finite(p.Y) {
							t.Fatalf("non-finite point: %+v", p)
						}
					}
					if e.Kind == "polygon" {
						shapes++
					}
				}
				if shapes < 2 {
					t.Errorf("got %d polygon elements at width %g, want at least 2", shapes, width)
				}
				switch {
				case i == 0:
					natural = d
				case width == 0:
					if !reflect.DeepEqual(d, natural) {
						t.Error("natural layout changed after sizing for other widths")
					}
				case d.Width > natural.Width:
					t.Errorf("width hint %g grew drawing from %g to %g", width, natural.Width, d.Width)
				}
				svg, err := scene.SVG(d, scene.SVGOptions{Type: "sankey"})
				if err != nil {
					t.Fatal(err)
				}
				var root struct{ XMLName xml.Name }
				if err := xml.Unmarshal([]byte(svg), &root); err != nil || root.XMLName.Local != "svg" {
					t.Fatalf("invalid SVG root %v: %v", root.XMLName, err)
				}
			}
		})
	}
}

func parseSource(t *testing.T, source string) scene.Model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	model, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func drawModel(t *testing.T, model scene.Model, opts scene.Options) scene.Drawing {
	t.Helper()
	drawing, err := model.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	return drawing
}

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
