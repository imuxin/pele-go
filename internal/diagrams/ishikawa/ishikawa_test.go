package ishikawa

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestFishboneGeometry(t *testing.T) {
	const source = `ishikawa-beta
       "Late photo
       effect"
  Process
    Focus
      Poor contrast
        Dirty lens
    Exposure
  Operator
    Shaky hands
  Environment
    Too dark`
	m := parseTest(t, source)
	wantParents := []int{-1, 0, 1, 2, 3, 1, 0, 6, 0, 8}
	if len(m.nodes) != len(wantParents) || m.nodes[0].text != "Late photo\neffect" {
		t.Fatalf("incorrect effect or cause inventory: %+v", m.nodes)
	}
	for i, n := range m.nodes {
		if n.parent != wantParents[i] {
			t.Errorf("parent of %q = %d, want %d", n.text, n.parent, wantParents[i])
		}
	}
	d := drawTest(t, m, 0)
	var spine, head scene.Element
	var ribs, boxes []scene.Element
	bones := make(map[string]scene.Element)
	for i, e := range d.Elements {
		switch {
		case e.Style.Class == "pele-ishikawa-spine":
			spine = e
		case strings.Contains(e.Style.Class, "pele-ishikawa-head"):
			head = e
		case strings.Contains(e.Style.Class, "pele-ishikawa-rib"):
			ribs = append(ribs, e)
		case strings.Contains(e.Style.Class, "pele-ishikawa-category"):
			boxes = append(boxes, e)
		case strings.Contains(e.Style.Class, "pele-ishikawa-cause") || strings.Contains(e.Style.Class, "pele-ishikawa-twig"):
			bones[d.Elements[i+1].Text] = e
		}
	}
	if len(spine.Points) != 2 || len(head.Points) < 3 || len(ribs) != 3 || len(boxes) != 3 || len(bones) != 6 {
		t.Fatalf("missing spine, head, ribs, categories or descendants: %+v", d)
	}
	before, end := spine.Points[0], spine.Points[1]
	if before.Y != end.Y || before.X >= end.X || head.Points[0].X != end.X {
		t.Fatal("the main spine must rise level to the effect at its right end")
	}
	for i, rib := range ribs {
		a, b := rib.Points[0], rib.Points[1]
		box := boxes[i]
		if a.Y != end.Y || b.X >= a.X || (b.Y < a.Y) != (i%2 == 0) || box.X+box.W/2 != b.X {
			t.Fatalf("category %d is off its side, spine or label box: %+v, %+v", i, rib, box)
		}
	}
	if ribs[0].Points[0] != ribs[1].Points[0] || ribs[2].Points[0].X >= ribs[0].Points[0].X {
		t.Fatal("category ribs should share pair anchors arranged toward the tail")
	}
	focus, contrast, lens := bones["Focus"], bones["Poor contrast"], bones["Dirty lens"]
	if len(focus.Points) != 2 || len(contrast.Points) != 2 || len(lens.Points) != 2 {
		t.Fatalf("cause chain is missing parts: %+v", bones)
	}
	if !onSegment(focus.Points[0], ribs[0].Points) || !onSegment(contrast.Points[0], focus.Points) || !onSegment(lens.Points[0], contrast.Points) {
		t.Fatalf("each descendant bone must meet its true parent: %+v", bones)
	}
	if focus.Points[0].Y != focus.Points[1].Y || lens.Points[0].Y != lens.Points[1].Y || contrast.Points[0].Y == contrast.Points[1].Y {
		t.Fatalf("level bones and slanted twigs must alternate: %+v", bones)
	}
}

func TestDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		body        string
		row, column int
	}{
		{"", 4, 14},
		{"\n  Effect\n%% skipped\n  ::bogus", 7, 3},
		{"\n  Effect\n  Cat @{bogus}", 6, 7},
		{"\n  Effect\n  ishikawa again", 6, 3},
		{"\n  \"Effect\ncontinued", 5, 3},
		{"\n  \"Effect\ncontinued\" @{}", 6, 12},
	} {
		source := "---\ntitle: Causes\n---\nishikawa-beta" + tc.body
		in, err := syntax.Prepare(source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(in)
		var diag *syntax.Error
		want := strings.Split(source, "\n")[tc.row-1]
		if !errors.As(err, &diag) || diag.Line != tc.row || diag.Column != tc.column || diag.Code != syntax.CodeSyntax || !strings.HasPrefix(diag.Snippet, want+"\n") {
			t.Errorf("expected syntax error on %d:%d (%q), got %+v", tc.row, tc.column, want, err)
		}
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/ishikawa-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []string
	if err := json.Unmarshal(data, &examples); err != nil || len(examples) != 1 {
		t.Fatalf("read fishbone corpus: %d examples, %v", len(examples), err)
	}
	m := parseTest(t, examples[0])
	var natural scene.Drawing
	var original string
	for pass, width := range []float64{0, 320, 500, 0} {
		d := drawTest(t, m, width)
		if d.Width <= 0 || d.Height <= 0 || math.IsNaN(d.Width+d.Height) || math.IsInf(d.Width+d.Height, 0) {
			t.Fatalf("invalid drawing dimensions: %g × %g", d.Width, d.Height)
		}
		svg, err := scene.SVG(d, scene.SVGOptions{Type: "ishikawa"})
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			XMLName xml.Name `xml:"svg"`
			Routes  []string `xml:"polyline"`
			Labels  []string `xml:"text"`
		}
		if err := xml.Unmarshal([]byte(svg), &doc); err != nil || doc.XMLName.Space != "http://www.w3.org/2000/svg" {
			t.Fatalf("invalid SVG: %v", err)
		}
		if len(doc.Labels) != len(m.nodes) || len(doc.Routes) < len(m.nodes)-1 {
			t.Errorf("width %g rendered %d/%d labels and %d/%d connectors", width, len(doc.Labels), len(m.nodes), len(doc.Routes), len(m.nodes)-1)
		}
		for _, label := range []string{"Blurry Photo", "Equipment", "Shaky hands", "Too dark"} {
			if !strings.Contains(svg, ">"+label+"<") {
				t.Errorf("missing visible text %q at width %g", label, width)
			}
		}
		switch pass {
		case 0:
			natural, original = d, svg
		case 3:
			if !reflect.DeepEqual(natural, d) || original != svg {
				t.Fatal("layout or SVG changed after width-constrained renders")
			}
		default:
			if d.Width > width || d.Width >= natural.Width {
				t.Errorf("width %g did not compact natural drawing from %g to %g", width, natural.Width, d.Width)
			}
		}
	}
}

func onSegment(point scene.Point, segment []scene.Point) bool {
	a, b := segment[0], segment[1]
	length := math.Hypot(b.X-a.X, b.Y-a.Y)
	return math.Abs(math.Hypot(point.X-a.X, point.Y-a.Y)+math.Hypot(point.X-b.X, point.Y-b.Y)-length) < 1e-8
}

func parseTest(t *testing.T, source string) *fishbone {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*fishbone)
}

func drawTest(t *testing.T, m scene.Model, width float64) scene.Drawing {
	t.Helper()
	d, err := m.Layout(scene.Options{MaxWidth: width})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
