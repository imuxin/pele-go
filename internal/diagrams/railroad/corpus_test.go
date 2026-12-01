package railroad

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/imuxin/pele-go/scene"
)

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/railroad-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	if err := json.Unmarshal(data, &sources); err != nil {
		t.Fatal(err)
	}
	want := [...]struct{ rules, boxes int }{
		{1, 10}, {2, 4}, {1, 3}, {1, 2}, {3, 14}, {3, 12}, {2, 5}, {5, 23}, {5, 21},
		{4, 13}, {3, 7}, {5, 23}, {3, 10}, {5, 23},
	}
	if len(sources) != len(want) {
		t.Fatalf("corpus contains %d examples, want %d", len(sources), len(want))
	}
	for i, source := range sources {
		t.Run(fmt.Sprintf("example-%02d", i+1), func(t *testing.T) {
			m := parse(t, source)
			var natural scene.Drawing
			for _, width := range []struct {
				name string
				max  float64
			}{{"natural", 0}, {"phone", 320}} {
				t.Run(width.name, func(t *testing.T) {
					d := layout(t, m, width.max)
					checkGeometry(t, d)
					checkCorpusSVG(t, d, want[i].rules, want[i].boxes)
					t.Logf("%g × %g", d.Width, d.Height)
					if width.max == 0 {
						natural = d
						return
					}
					if d.Width > width.max || d.Width > natural.Width {
						t.Errorf("320px layout is %g wide, natural width is %g", d.Width, natural.Width)
					}
					if !reflect.DeepEqual(grammarLabels(d), grammarLabels(natural)) {
						t.Error("narrow layout changed the grammar labels")
					}
				})
			}
			if again := layout(t, m, 0); !reflect.DeepEqual(natural, again) {
				t.Error("layout is not deterministic across width changes")
			}
		})
	}
}

func checkCorpusSVG(t *testing.T, drawing scene.Drawing, rules, boxes int) {
	t.Helper()
	svg, err := scene.SVG(drawing, scene.SVGOptions{Type: "railroad"})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		XMLName xml.Name   `xml:"http://www.w3.org/2000/svg svg"`
		Nodes   []struct{} `xml:"rect"`
		Tracks  []struct{} `xml:"polyline"`
		Markers []struct{} `xml:"ellipse"`
	}
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatalf("invalid SVG: %v", err)
	}
	if len(doc.Markers) != 2*rules || len(doc.Nodes) != boxes || len(doc.Tracks) < 2*rules {
		t.Errorf("SVG has %d markers, %d boxes, %d tracks; want %d markers, %d boxes, and at least %d tracks",
			len(doc.Markers), len(doc.Nodes), len(doc.Tracks), 2*rules, boxes, 2*rules)
	}
}
