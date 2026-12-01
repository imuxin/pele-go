package graph_test

import (
	"encoding/xml"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

func TestLayoutDirections(t *testing.T) {
	for _, tc := range []struct {
		direction           string
		horizontal, reverse bool
	}{
		{direction: "TD"}, {direction: "TB"}, {direction: "BT", reverse: true},
		{direction: "LR", horizontal: true}, {direction: "RL", horizontal: true, reverse: true},
	} {
		t.Run(tc.direction, func(t *testing.T) {
			d := layout(t, graph.Graph{
				Direction: tc.direction,
				Nodes:     []graph.Node{{ID: "a", Label: "First"}, {ID: "b", Label: "Second"}},
				Edges:     []graph.Edge{{From: "a", To: "b", Style: scene.Style{ID: "edge"}}},
			}, scene.Options{})
			a, b := element(t, d, "a"), element(t, d, "b")
			alongA, alongB := a.Y+a.H/2, b.Y+b.H/2
			if tc.horizontal {
				alongA, alongB = a.X+a.W/2, b.X+b.W/2
			}
			if alongA == alongB || (alongA > alongB) != tc.reverse {
				t.Fatalf("rank positions %v then %v in %s", alongA, alongB, tc.direction)
			}
			pts := element(t, d, "edge").Points
			if len(pts) != 2 || !onRect(a, pts[0]) || !onRect(b, pts[1]) {
				t.Fatalf("plain aligned edge must meet both boxes: %v", pts)
			}
			if len(d.Elements) != 5 || d.Title != "" {
				t.Fatalf("unexpected decoration or drawing title: %+v", d)
			}
		})
	}
}

func TestLayoutCyclesParallelEdgesAndLoops(t *testing.T) {
	g := graph.Graph{
		Nodes: []graph.Node{
			{ID: "a", Label: "Choice", Shape: "diamond"}, {ID: "b", Label: "Middle"},
			{ID: "c", Label: "Result", Shape: "ellipse"}, {ID: "isolated", Label: "Isolated"},
		},
		Edges: []graph.Edge{
			{From: "a", To: "b", Style: scene.Style{ID: "forward"}},
			{From: "a", To: "b", Label: "another way", Style: scene.Style{ID: "parallel"}},
			{From: "b", To: "c"},
			{From: "c", To: "a", End: "arrow", Style: scene.Style{ID: "back", Class: "back", Dash: []float64{5, 3}}},
			{From: "a", To: "a", End: "open", Label: "retry", Style: scene.Style{ID: "loop"}},
		},
	}
	d := layout(t, g, scene.Options{})
	if next := layout(t, g, scene.Options{}); !reflect.DeepEqual(d, next) {
		t.Fatal("layout changed between calls")
	}
	diamond, middle, ellipse := element(t, d, "a"), element(t, d, "b"), element(t, d, "c")
	forward, parallel := element(t, d, "forward"), element(t, d, "parallel")
	if forward.Points[0] == parallel.Points[0] || forward.Points[len(forward.Points)-1] == parallel.Points[len(parallel.Points)-1] {
		t.Fatalf("parallel edges share ports: %v, %v", forward.Points, parallel.Points)
	}
	if !onPolygon(diamond, forward.Points[0]) {
		t.Fatalf("source port %v is outside the diamond outline %v", forward.Points[0], diamond.Points)
	}
	back := element(t, d, "back")
	start := back.Points[0]
	norm := math.Hypot((start.X-ellipse.X)/ellipse.W, (start.Y-ellipse.Y)/ellipse.H)
	if math.Abs(norm-1) > 1e-8 || intersectsRect(back.Points, middle) || !slices.Equal(back.Style.Dash, []float64{5, 3}) {
		t.Fatalf("back edge must leave the ellipse, bypass the middle rank and retain dashes: %v", back)
	}
	for _, e := range d.Elements {
		if e.Kind == "polygon" && e.Style.Class == "back" {
			if !onPolygon(diamond, e.Points[0]) {
				t.Fatalf("back edge marker points to %v instead of the first node", e.Points[0])
			}
			break
		}
		if e.Style.ID == "a" {
			t.Fatal("back edge has no arrowhead")
		}
	}
	loop := element(t, d, "loop")
	if len(loop.Points) != 4 || loop.Points[0] == loop.Points[3] || !onPolygon(diamond, loop.Points[0]) || !onPolygon(diamond, loop.Points[3]) {
		t.Fatalf("self-loop must have two distinct ports on the shape: %v", loop.Points)
	}
	element(t, d, "isolated")
}

func TestNestedGroupsAndCrossGroupEdges(t *testing.T) {
	d := layout(t, graph.Graph{
		Direction: "TB",
		Groups: []graph.Group{
			{ID: "inner", Parent: "outer", Direction: "LR", Label: "Inner group"},
			{ID: "outer", Label: "Outer group"},
		},
		Nodes: []graph.Node{{ID: "a", Group: "inner"}, {ID: "b", Group: "inner"}, {ID: "c"}},
		Edges: []graph.Edge{
			{From: "a", To: "b"},
			{From: "b", To: "c", Style: scene.Style{ID: "across"}},
			{From: "outer", To: "a", Style: scene.Style{ID: "inward"}},
		},
	}, scene.Options{})
	outer, inner := element(t, d, "outer"), element(t, d, "inner")
	a, b, c := element(t, d, "a"), element(t, d, "b"), element(t, d, "c")
	if d.Elements[0].Style.ID != "outer" || !contains(outer, inner) || !contains(inner, a) || !contains(inner, b) || b.X <= a.X {
		t.Fatalf("unexpected nested group or local direction. Outer %v, inner %v, A %v, B %v", outer, inner, a, b)
	}
	titles := 0
	for _, e := range d.Elements {
		switch e.Text {
		case "Outer group":
			titles++
			if e.Y >= inner.Y || e.Y <= outer.Y {
				t.Fatalf("outer group title outside its header: %v", e)
			}
		case "Inner group":
			titles++
			if e.Y >= a.Y || e.Y <= inner.Y {
				t.Fatalf("inner group title outside its header: %v", e)
			}
		}
	}
	if titles != 2 {
		t.Fatalf("expected two group titles, got %d", titles)
	}
	for _, pair := range []struct {
		id       string
		from, to scene.Element
		obstacle scene.Element
	}{{"across", b, c, a}, {"inward", outer, a, b}} {
		path := element(t, d, pair.id).Points
		if len(path) < 4 || !onRect(pair.from, path[0]) || !onRect(pair.to, path[len(path)-1]) || intersectsRect(path, pair.obstacle) {
			t.Fatalf("route %s must connect its real endpoints and avoid other nodes: %v", pair.id, path)
		}
	}
}

func TestSwimlanesHaveEqualLength(t *testing.T) {
	for _, dir := range []string{"TD", "BT", "LR", "RL"} {
		t.Run(dir, func(t *testing.T) {
			d := layout(t, graph.Graph{
				Direction: dir, Swimlane: true,
				Groups: []graph.Group{{ID: "long", Label: "Long lane"}, {ID: "short", Label: "Short lane"}},
				Nodes:  []graph.Node{{ID: "a", Group: "long"}, {ID: "b", Group: "long"}, {ID: "c", Group: "short"}, {ID: "d", Group: "short"}},
				Edges:  []graph.Edge{{From: "a", To: "b"}, {From: "d", To: "c"}, {From: "b", To: "c", Style: scene.Style{ID: "handoff"}}},
			}, scene.Options{})
			first, second := element(t, d, "long"), element(t, d, "short")
			if dir == "LR" || dir == "RL" {
				if first.X != second.X || first.W != second.W || first.Y+first.H >= second.Y {
					t.Fatalf("horizontal lanes have different spans or overlap: %v, %v", first, second)
				}
			} else if first.Y != second.Y || first.H != second.H || first.X+first.W >= second.X {
				t.Fatalf("vertical lanes have different spans or overlap: %v, %v", first, second)
			}
			a, b, c, start := element(t, d, "a"), element(t, d, "b"), element(t, d, "c"), element(t, d, "d")
			coordinate := func(e scene.Element) float64 {
				if dir == "LR" || dir == "RL" {
					return e.X + e.W/2
				}
				return e.Y + e.H/2
			}
			if coordinate(a) != coordinate(start) || (coordinate(c) < coordinate(b)) != (dir == "BT" || dir == "RL") {
				t.Fatalf("lanes do not share their ranks in %s", dir)
			}
			path := element(t, d, "handoff").Points
			if !onRect(b, path[0]) || !onRect(c, path[len(path)-1]) {
				t.Fatalf("handoff must connect the nodes inside both lanes: %v", path)
			}
		})
	}
}

func TestSwimlaneGroupEndpoints(t *testing.T) {
	d := layout(t, graph.Graph{
		Swimlane: true,
		Groups:   []graph.Group{{ID: "start"}, {ID: "target"}, {ID: "inner", Parent: "target"}},
		Nodes:    []graph.Node{{ID: "node", Group: "inner"}},
		Edges:    []graph.Edge{{From: "start", To: "node", Style: scene.Style{ID: "handoff"}}},
	}, scene.Options{})
	start, target, inner, node := element(t, d, "start"), element(t, d, "target"), element(t, d, "inner"), element(t, d, "node")
	path := element(t, d, "handoff").Points
	if !contains(target, inner) || !contains(inner, node) || !onRect(start, path[0]) || !onRect(node, path[len(path)-1]) {
		t.Fatalf("handoff from a lane frame must reach the nested node: %v", path)
	}
}

func TestLayoutShapes(t *testing.T) {
	for _, tc := range []struct {
		shape, kind string
		vertices    int
	}{
		{"rect", "rect", 0}, {"event", "rect", 0}, {"terminal", "rect", 0},
		{"circ", "ellipse", 0}, {"dbl-circ", "ellipse", 0}, {"ellipse", "ellipse", 0},
		{"decision", "polygon", 4}, {"hexagon", "polygon", 6}, {"database", "polygon", 30},
		{"subroutine", "rect", 0}, {"parallelogram", "polygon", 4}, {"odd", "polygon", 5},
		{"point", "ellipse", 0},
	} {
		t.Run(tc.shape, func(t *testing.T) {
			d := layout(t, graph.Graph{Nodes: []graph.Node{{ID: "shape", Shape: tc.shape}}}, scene.Options{})
			e := element(t, d, "shape")
			if e.Kind != tc.kind || len(e.Points) != tc.vertices {
				t.Fatalf("unexpected shape geometry: %v", e)
			}
			switch tc.shape {
			case "event", "terminal":
				if e.R <= 0 || tc.shape == "terminal" && e.R != e.H/2 {
					t.Fatalf("invalid corner radius: %v", e)
				}
			case "dbl-circ":
				if len(d.Elements) != 2 || d.Elements[1].Kind != "ellipse" || d.Elements[1].W >= e.W {
					t.Fatalf("double circle needs an inner circle: %v", d.Elements)
				}
			case "point":
				if e.W > 8 || e.W != e.H {
					t.Fatalf("point needs a small circular outline: %v", e)
				}
			}
		})
	}
}

func TestLayoutCompartmentsAndMarkers(t *testing.T) {
	opts := scene.Options{
		MaxWidth: 124, Padding: 10,
		Measurer: func(text string, _ float64) float64 { return float64(utf8.RuneCountInString(text)) * 10 },
	}
	d := layout(t, graph.Graph{
		Nodes: []graph.Node{
			{ID: "class", Label: "Wide words<BR />Header", Lines: []string{"id int", "name"}, Compartments: [][]string{{"save()"}}, Href: "#class-docs"},
			{ID: "entity", Label: "Entity"}, {ID: "other", Label: "Other"},
		},
		Edges: []graph.Edge{
			{From: "class", To: "entity", Start: "zero_or_more", End: "aggregation", StartLabel: "0..*", EndLabel: "1", Label: "contains", Style: scene.Style{Class: "relation"}},
			{From: "entity", To: "other", End: "double_arrow_point", Style: scene.Style{Class: "double"}},
		},
	}, opts)
	box := element(t, d, "class")
	if box.Style.Href != "#class-docs" {
		t.Fatalf("node link missing from its visible shape: %v", box.Style)
	}
	var labels, markers []string
	var dividers, arrows int
	for _, e := range d.Elements {
		if e.Kind == "text" && e.Y > box.Y && e.Y < box.Y+box.H {
			labels = append(labels, e.Text)
		}
		if e.Kind == "polyline" && len(e.Points) == 2 && onRect(box, e.Points[0]) && onRect(box, e.Points[1]) {
			dividers++
		}
		if e.Style.Class == "relation" {
			markers = append(markers, e.Kind)
		}
		if e.Style.Class == "double" && e.Kind == "polygon" && e.Style.Fill == e.Style.Stroke {
			arrows++
		}
	}
	if !slices.Equal(labels, []string{"Wide", "words", "Header", "id int", "name", "save()"}) || dividers != 2 {
		t.Fatalf("unexpected compartments. Labels %q, dividers %d", labels, dividers)
	}
	if !slices.Equal(markers, []string{"polyline", "polyline", "ellipse", "polygon"}) || arrows != 2 {
		t.Fatalf("unexpected relationship geometry: %v, %d arrowheads", markers, arrows)
	}
	for _, text := range []string{"0..*", "1", "contain", "s"} {
		if !slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Kind == "text" && e.Text == text }) {
			t.Fatalf("missing relation text %q", text)
		}
	}
	svg, err := scene.SVG(d, scene.SVGOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var root struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(svg), &root); err != nil || root.XMLName.Local != "svg" || !strings.Contains(svg, `href="#class-docs"`) {
		t.Fatalf("linked graph did not project to valid SVG: %v", err)
	}
}

func TestDenseGraphKeepsSkippedRanksClear(t *testing.T) {
	g := graph.Graph{Direction: "LR", Nodes: []graph.Node{{ID: "start"}, {ID: "finish"}}}
	for i := range 32 {
		id := fmt.Sprintf("item%d", i)
		g.Nodes = append(g.Nodes, graph.Node{ID: id, Label: "A wider middle label"})
		g.Edges = append(g.Edges, graph.Edge{From: "start", To: id}, graph.Edge{From: id, To: "finish"})
		g.Edges = append(g.Edges, graph.Edge{From: "start", To: "finish", Style: scene.Style{ID: fmt.Sprintf("skip%d", i)}})
	}
	d := layout(t, g, scene.Options{})
	for i := range 32 {
		points := element(t, d, fmt.Sprintf("skip%d", i)).Points
		for _, n := range g.Nodes[2:] {
			if intersectsRect(points, element(t, d, n.ID)) {
				t.Fatalf("skipped rank route %d passes through %s", i, n.ID)
			}
		}
	}
}

func TestLayoutWrapsIsolatedNodes(t *testing.T) {
	g := graph.Graph{Nodes: []graph.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}, {ID: "f"}}}
	d := layout(t, g, scene.Options{MaxWidth: 180})
	if a, c := element(t, d, "a"), element(t, d, "c"); d.Width > 180 || c.Y <= a.Y {
		t.Fatalf("isolated nodes did not wrap at the requested width: %v × %v", d.Width, d.Height)
	}
	layout(t, graph.Graph{Nodes: []graph.Node{{ID: "wide", Label: "字"}}}, scene.Options{
		MaxWidth: 100, Measurer: func(string, float64) float64 { return 500 },
	})
}

func layout(t *testing.T, g graph.Graph, opts scene.Options) scene.Drawing {
	t.Helper()
	d, err := g.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	if d.Width <= 0 || d.Height <= 0 || math.IsNaN(d.Width+d.Height) || math.IsInf(d.Width+d.Height, 0) {
		t.Fatalf("non-finite canvas %.2f × %.2f", d.Width, d.Height)
	}
	for _, e := range d.Elements {
		for _, p := range e.Points {
			if math.IsNaN(p.X+p.Y) || p.X < 0 || p.Y < 0 || p.X > d.Width || p.Y > d.Height {
				t.Fatalf("point %v outside the drawing %.2f × %.2f", p, d.Width, d.Height)
			}
		}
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
	t.Fatalf("missing element %q", id)
	return scene.Element{}
}

func contains(a, b scene.Element) bool {
	return b.X > a.X && b.Y > a.Y && b.X+b.W < a.X+a.W && b.Y+b.H < a.Y+a.H
}

func onRect(e scene.Element, p scene.Point) bool {
	const eps = 1e-8
	dx := math.Min(math.Abs(p.X-e.X), math.Abs(p.X-e.X-e.W))
	dy := math.Min(math.Abs(p.Y-e.Y), math.Abs(p.Y-e.Y-e.H))
	return dx < eps && p.Y >= e.Y-eps && p.Y <= e.Y+e.H+eps ||
		dy < eps && p.X >= e.X-eps && p.X <= e.X+e.W+eps
}

func onPolygon(e scene.Element, p scene.Point) bool {
	for i, a := range e.Points {
		b := e.Points[(i+1)%len(e.Points)]
		if edge := math.Hypot(b.X-a.X, b.Y-a.Y); math.Abs(math.Hypot(p.X-a.X, p.Y-a.Y)+math.Hypot(p.X-b.X, p.Y-b.Y)-edge) < 1e-8 {
			return true
		}
	}
	return false
}

func intersectsRect(points []scene.Point, e scene.Element) bool {
	for i, a := range points[:len(points)-1] {
		b := points[i+1]
		if min(a.X, b.X) < e.X+e.W && max(a.X, b.X) > e.X && min(a.Y, b.Y) < e.Y+e.H && max(a.Y, b.Y) > e.Y {
			return true
		}
	}
	return false
}
