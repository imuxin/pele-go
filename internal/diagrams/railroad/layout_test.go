package railroad

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/scene"
)

func TestFoldedSequences(t *testing.T) {
	m := parse(t, `railroad-ebnf-beta
expr = "start" ( "one" "two" "three" "four" "five" "six" "seven"
    | "eight" "nine" "ten" "eleven" "twelve" "thirteen" ) "finish" "really" "done" "now" ;`)
	wide, narrow := layout(t, m, 0), layout(t, m, 320)
	checkGeometry(t, narrow)
	if narrow.Width > 320 || narrow.Height <= wide.Height || !hasArrow(narrow, true) {
		t.Fatalf("expected folded rows with return tracks, got %g × %g at 320px and %g × %g naturally", narrow.Width, narrow.Height, wide.Width, wide.Height)
	}
	if !reflect.DeepEqual(grammarLabels(wide), grammarLabels(narrow)) {
		t.Error("folding changed the order or contents of the grammar labels")
	}
	if got := layout(t, m, wide.Width); !reflect.DeepEqual(wide, got) {
		t.Error("layout changed despite having its natural width available")
	}
}

func TestLargeRepeatUsesOneNode(t *testing.T) {
	for _, tc := range []struct{ count, label string }{
		{"007", "7×"}, {"2*", "≥2×"}, {"*5", "≤5×"}, {"2*4", "2–4×"},
		{"9007199254740991", "9007199254740991×"}, {strings.Repeat("9", 400), "∞×"},
	} {
		source := "railroad-abnf-beta\nr = " + tc.count + `"x" ;`
		d := layout(t, parse(t, source), 0)
		checkGeometry(t, d)
		var nodes int
		for _, e := range d.Elements {
			if e.Kind == "rect" {
				nodes++
			}
		}
		if nodes != 1 || !hasArrow(d, false) || !containsLabel(d, tc.label) {
			t.Errorf("count %q: got %d nodes and labels %q", tc.label, nodes, grammarLabels(d))
		}
	}
}

func TestConfiguredGeometry(t *testing.T) {
	m := parse(t, `---
config:
  railroad:
    arcRadius: 0
    verticalSeparation: 0
    horizontalSeparation: 0
    strokeWidth: 3
    showMarkers: false
---
railroad-ebnf-beta
r = a ( b | [ c d ] | { e | f } )+ g? ;
loop = x+ ;`)
	d := layout(t, m, 250)
	checkGeometry(t, d)
	if !detour(d, nodeBox(t, d, "g"), true) || !detour(d, nodeBox(t, d, "x"), false) {
		t.Error("zero configured separation still needs room for the rails and loop arrow")
	}
	for _, e := range d.Elements {
		if e.Kind == "ellipse" || e.Kind == "polyline" && e.Style.Width != 3 {
			t.Fatalf("marker or track ignores configuration: %+v", e)
		}
	}
}

func layout(t *testing.T, m scene.Model, maxWidth float64) scene.Drawing {
	t.Helper()
	d, err := m.Layout(scene.Options{MaxWidth: maxWidth})
	if err != nil {
		t.Fatalf("Layout at %g: %v", maxWidth, err)
	}
	return d
}

func checkGeometry(t *testing.T, d scene.Drawing) {
	t.Helper()
	if d.Width <= 0 || d.Height <= 0 || !finite(d.Width) || !finite(d.Height) {
		t.Fatalf("invalid canvas %g × %g", d.Width, d.Height)
	}
	inCanvas := func(x, y float64) bool {
		return x >= 0 && x <= d.Width && y >= 0 && y <= d.Height
	}
	var boxes []scene.Element
	for _, e := range d.Elements {
		switch e.Kind {
		case "rect":
			if e.W <= 0 || e.H <= 0 || !inCanvas(e.X, e.Y) || !inCanvas(e.X+e.W, e.Y+e.H) {
				t.Fatalf("out-of-bounds box: %+v", e)
			}
			for _, b := range boxes {
				if math.Min(b.X+b.W, e.X+e.W) > math.Max(b.X, e.X) && math.Min(b.Y+b.H, e.Y+e.H) > math.Max(b.Y, e.Y) {
					t.Fatalf("boxes overlap: %+v and %+v", b, e)
				}
			}
			boxes = append(boxes, e)
		case "ellipse":
			if e.W <= 0 || e.H <= 0 || !inCanvas(e.X-e.W, e.Y-e.H) || !inCanvas(e.X+e.W, e.Y+e.H) {
				t.Fatalf("out-of-bounds marker: %+v", e)
			}
		case "polyline", "polygon":
			for _, p := range e.Points {
				if !inCanvas(p.X, p.Y) {
					t.Fatalf("out-of-bounds route point %+v in %g × %g", p, d.Width, d.Height)
				}
			}
		case "text":
			if e.Size <= 0 || !finite(e.Size) || !inCanvas(e.X, e.Y) {
				t.Fatalf("invalid label: %+v", e)
			}
		default:
			t.Fatalf("unexpected element: %+v", e)
		}
	}
}

func nodeBox(t *testing.T, d scene.Drawing, text string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Kind != "text" || e.Text != text || e.Anchor != "middle" {
			continue
		}
		for _, b := range d.Elements {
			if b.Kind == "rect" && e.X == centerX(b) && e.Y > b.Y && e.Y < b.Y+b.H {
				return b
			}
		}
	}
	t.Fatalf("no node box for %q", text)
	return scene.Element{}
}

func connected(d scene.Drawing, x, y float64) bool {
	port := scene.Point{X: x, Y: y}
	for _, e := range d.Elements {
		if e.Kind == "polyline" && (e.Points[0] == port || e.Points[len(e.Points)-1] == port) {
			return true
		}
	}
	return false
}

func centerX(b scene.Element) float64 { return b.X + b.W/2 }

func detour(d scene.Drawing, b scene.Element, above bool) bool {
	baseline := b.Y + b.H/2
	for _, e := range d.Elements {
		if e.Kind != "polyline" || e.Points[0].Y != baseline || e.Points[len(e.Points)-1].Y != baseline {
			continue
		}
		for i := 1; i < len(e.Points); i++ {
			a, c := e.Points[i-1], e.Points[i]
			if a.Y == c.Y && math.Min(a.X, c.X) < centerX(b) && math.Max(a.X, c.X) > centerX(b) {
				if (above && a.Y < b.Y && a.X < c.X) || (!above && a.Y > b.Y+b.H && a.X > c.X) {
					return true
				}
			}
		}
	}
	return false
}

func hasArrow(d scene.Drawing, right bool) bool {
	for _, e := range d.Elements {
		if e.Kind == "polygon" && (e.Points[0].X > e.Points[1].X) == right {
			return true
		}
	}
	return false
}

func containsLabel(d scene.Drawing, text string) bool {
	for _, e := range d.Elements {
		if e.Kind == "text" && e.Text == text {
			return true
		}
	}
	return false
}

func grammarLabels(d scene.Drawing) []string {
	var labels []string
	for _, e := range d.Elements {
		if e.Kind == "text" && e.Style.Class != "pele-title" {
			labels = append(labels, e.Text)
		}
	}
	return labels
}
