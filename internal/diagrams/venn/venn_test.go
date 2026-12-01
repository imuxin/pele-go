package venn

import (
	"errors"
	"math"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestIntersectionWeightsChangeVisibleLens(t *testing.T) {
	const base = `venn-beta
set "Alpha Team"[Alpha]:20
set B["Beta"]:12
style "Alpha Team" fill:#ff6b6b
style "Alpha Team",B fill:gold,color:#333
union B,"Alpha Team"[Both]:`
	small := drawModel(t, parseSource(t, base+"2"), scene.Options{})
	large := drawModel(t, parseSource(t, base+"7"), scene.Options{})
	smaller := inspectLens(t, small, 2)
	larger := inspectLens(t, large, 7)
	if smaller <= larger {
		t.Errorf("larger overlap should bring circle centers closer: %g <= %g", smaller, larger)
	}
}

func inspectLens(t *testing.T, d scene.Drawing, shared float64) float64 {
	t.Helper()
	var a, b, lens, alpha, beta, label scene.Element
	for _, e := range d.Elements {
		switch {
		case e.Kind == "ellipse" && e.Style.ID == "Alpha Team":
			a = e
		case e.Kind == "ellipse" && e.Style.ID == "B":
			b = e
		case e.Kind == "polygon":
			lens = e
		case e.Text == "Alpha":
			alpha = e
		case e.Text == "Beta":
			beta = e
		case e.Text == "Both":
			label = e
		}
	}
	if a.W <= b.W || b.W <= 0 || math.Abs(a.W*a.W/(b.W*b.W)-20.0/12) > 1e-7 {
		t.Fatalf("set areas do not follow 20:12: A %+v, B %+v", a, b)
	}
	if lens.Style.Fill != "gold" || label.Style.Fill != "#333" || a.Style.Fill != "#ff6b6b" {
		t.Errorf("explicit set or lens paint lost: %q, %q, %q", a.Style.Fill, lens.Style.Fill, label.Style.Fill)
	}
	if !inside(label.X, label.Y, a) || !inside(label.X, label.Y, b) || !inside(alpha.X, alpha.Y, a) || inside(alpha.X, alpha.Y, b) || !inside(beta.X, beta.Y, b) || inside(beta.X, beta.Y, a) {
		t.Errorf("label is outside its exclusive or shared region: %+v, %+v, %+v", alpha, beta, label)
	}
	var twiceArea float64
	for i, point := range lens.Points {
		if !inside(point.X, point.Y, a) || !inside(point.X, point.Y, b) {
			t.Fatalf("lens point is outside a circle: %+v", point)
		}
		next := lens.Points[(i+1)%len(lens.Points)]
		twiceArea += point.X*next.Y - next.X*point.Y
	}
	fraction := math.Abs(twiceArea) / 2 / (math.Pi * a.W * a.W)
	if math.Abs(fraction-shared/20) > 0.006 {
		t.Errorf("lens polygon area fraction %g, want %g", fraction, shared/20)
	}
	return math.Hypot(a.X-b.X, a.Y-b.Y) / a.W
}

func inside(x, y float64, c scene.Element) bool {
	return math.Hypot(x-c.X, y-c.Y) <= c.W+1e-7
}

func TestThreeWayIntersectionAndRegionNotes(t *testing.T) {
	const source = `venn-beta
title "The teams"
set A
  text A1[Inside A]
set B
set C
union A,B[AB]
union A,C[AC]
union B,C[BC]
union C,A,B[All]
  text Shared[OpenAPI]
style Shared color:red
`
	d := drawModel(t, parseSource(t, source), scene.Options{})
	var all, note, pair scene.Element
	sets := make(map[string]scene.Element)
	var intersections int
	for _, e := range d.Elements {
		if e.Kind == "ellipse" {
			sets[e.Style.ID] = e
		}
		if e.Kind == "polygon" {
			intersections++
		}
		switch e.Text {
		case "All":
			all = e
		case "OpenAPI":
			note = e
		case "AB":
			pair = e
		}
	}
	if d.Title != "The teams" || len(sets) != 3 || intersections != 4 || all.Kind != "text" || note.Y <= all.Y || note.Size >= all.Size || note.Style.Fill != "red" {
		t.Fatalf("missing title, set geometry or region note: %q, %d, %d, %+v, %+v", d.Title, len(sets), intersections, all, note)
	}
	for id, c := range sets {
		if !inside(all.X, all.Y, c) || inside(pair.X, pair.Y, c) != (id != "C") {
			t.Errorf("pair or triple label has wrong membership in set %q", id)
		}
	}
}

func TestConnectedSetsOverlapAndIndependentSetsStayApart(t *testing.T) {
	const source = `venn-beta
set A
set B
set C
set D
set E
union A,B[ab]
union B,C[bc]
union C,D[cd]
`
	d := drawModel(t, parseSource(t, source), scene.Options{})
	sets := make(map[string]scene.Element)
	labels := make(map[string]scene.Element)
	for _, e := range d.Elements {
		if e.Kind == "ellipse" {
			sets[e.Style.ID] = e
		}
		if e.Kind == "text" {
			labels[e.Text] = e
		}
	}
	for _, id := range []string{"A", "B", "C", "D"} {
		a, b := sets[id], sets["E"]
		if math.Hypot(a.X-b.X, a.Y-b.Y) <= a.W+b.W {
			t.Errorf("independent set E overlaps %s", id)
		}
	}
	for _, ids := range [][3]string{{"A", "B", "ab"}, {"B", "C", "bc"}, {"C", "D", "cd"}} {
		a, b, label := sets[ids[0]], sets[ids[1]], labels[ids[2]]
		if !inside(label.X, label.Y, a) || !inside(label.X, label.Y, b) {
			t.Errorf("label %q is outside the overlap of %s and %s", label.Text, ids[0], ids[1])
		}
	}
}

func TestKeywordHyphenNamesAndGluedIndentedText(t *testing.T) {
	const source = `venn-beta
set set-theory
set union-x
union set-theory,union-x["both"]
  text-5
text set-theory text-books
style set-theory fill:red,x:style-y`
	m := parseSource(t, source).(diagram)
	if len(m.sets) != 2 || m.sets[0].id != "set-theory" || m.sets[1].id != "union-x" {
		t.Fatalf("unexpected sets: %+v", m.sets)
	}
	if m.sets[0].style.fill != "red" || len(m.sets[0].notes) != 1 || m.sets[0].notes[0].id != "text-books" {
		t.Fatalf("unexpected set-theory notes or style: %+v", m.sets[0])
	}
	if len(m.overlaps) != 1 || m.overlaps[0].label != "both" || len(m.overlaps[0].notes) != 1 || m.overlaps[0].notes[0].id != "-5" {
		t.Fatalf("unexpected overlap notes: %+v", m.overlaps)
	}
	d := drawModel(t, m, scene.Options{})
	labels := make(map[string]scene.Element)
	for _, e := range d.Elements {
		if e.Kind == "text" {
			labels[e.Text] = e
		}
	}
	for _, want := range []string{"set-theory", "union-x", "both", "-5", "text-books"} {
		if labels[want].Kind != "text" {
			t.Errorf("missing label %q in drawing", want)
		}
	}
}

func TestFillOpacityAndTextContrast(t *testing.T) {
	const source = `venn-beta
set A
set B
set C
union A,B["ab"]
  text T["note"]
union B,C["bc"]
style A fill:navy
style B fill-opacity:0.5
style C fill:black,fill-opacity:1
style A,B fill:#1f3a5f`
	d := drawModel(t, parseSource(t, source), scene.Options{})
	shapes := make(map[string]scene.Element)
	labels := make(map[string]scene.Element)
	for _, e := range d.Elements {
		switch e.Kind {
		case "ellipse", "polygon":
			shapes[e.Style.ID] = e
		case "text":
			labels[e.Text] = e
		}
	}
	if got := shapes["A"].Style.FillOpacity(); math.Abs(got-0.2) > 1e-9 {
		t.Errorf("set A fill opacity = %g, want 0.2", got)
	}
	if got := shapes["B"].Style.FillOpacity(); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("set B fill opacity = %g, want 0.5", got)
	}
	if got := shapes["C"].Style.FillOpacity(); math.Abs(got-1) > 1e-9 {
		t.Errorf("set C fill opacity = %g, want 1", got)
	}
	if shapes["B|C"].Style.Fill != "none" {
		t.Errorf("unstyled overlap B|C fill = %q, want none", shapes["B|C"].Style.Fill)
	}
	if got := shapes["A|B"].Style.FillOpacity(); shapes["A|B"].Style.Fill != "#1f3a5f" || math.Abs(got-1) > 1e-9 {
		t.Errorf("styled overlap A|B fill/opacity = %q / %g, want #1f3a5f / 1", shapes["A|B"].Style.Fill, got)
	}
	if labels["A"].Style.Fill != "fg" || labels["B"].Style.Fill != "fg" || labels["bc"].Style.Fill != "fg" {
		t.Errorf("translucent set/overlap labels must keep theme fg: A=%q B=%q bc=%q", labels["A"].Style.Fill, labels["B"].Style.Fill, labels["bc"].Style.Fill)
	}
	if labels["C"].Style.Fill != "#fff" {
		t.Errorf("opaque dark set C label fill = %q, want #fff", labels["C"].Style.Fill)
	}
	if labels["ab"].Style.Fill != "#fff" || labels["note"].Style.Fill != "#fff" {
		t.Errorf("opaque dark overlap A|B labels = %q / %q, want #fff", labels["ab"].Style.Fill, labels["note"].Style.Fill)
	}
}

func TestVennDiagnosticsKeepOriginalLocation(t *testing.T) {
	for _, tc := range []struct {
		row, code string
		column    int
	}{
		{"  union A,Missing", syntax.CodeSemantic, 11},
		{"  union A,A", syntax.CodeSemantic, 11},
		{"  set B[\"broken]", syntax.CodeSyntax, 10},
		{"  set B:Infinity", syntax.CodeSyntax, 9},
	} {
		t.Run(tc.row, func(t *testing.T) {
			in, err := syntax.Prepare("---\ntitle: Sets\n---\nvenn-beta\n  set A\n%% note\n"+tc.row, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != tc.code || diagnostic.Line != 7 || diagnostic.Column != tc.column {
				t.Fatalf("got %v, want %s diagnostic at 7:%d", err, tc.code, tc.column)
			}
		})
	}
}
