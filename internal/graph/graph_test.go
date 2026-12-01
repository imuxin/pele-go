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
	"github.com/imuxin/pele-go/token"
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
	forwardPts := edgeSamplePoints(element(t, d, "forward"))
	parallelPts := edgeSamplePoints(element(t, d, "parallel"))
	if forwardPts[0] == parallelPts[0] || forwardPts[len(forwardPts)-1] == parallelPts[len(parallelPts)-1] {
		t.Fatalf("parallel edges share ports: %v, %v", forwardPts, parallelPts)
	}
	if !onPolygon(diamond, forwardPts[0]) {
		t.Fatalf("source port %v is outside the diamond outline %v", forwardPts[0], diamond.Points)
	}
	back := element(t, d, "back")
	backPts := edgeSamplePoints(back)
	start := backPts[0]
	norm := math.Hypot((start.X-ellipse.X)/ellipse.W, (start.Y-ellipse.Y)/ellipse.H)
	if math.Abs(norm-1) > 1e-6 || intersectsRect(backPts, middle) || !slices.Equal(back.Style.Dash, []float64{5, 3}) {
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
	loopPts := edgeSamplePoints(loop)
	if len(loopPts) < 2 || loopPts[0] == loopPts[len(loopPts)-1] || !onPolygon(diamond, loopPts[0]) || !onPolygon(diamond, loopPts[len(loopPts)-1]) {
		t.Fatalf("self-loop must have two distinct ports on the shape: %v", loopPts)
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
		pts := edgeSamplePoints(element(t, d, pair.id))
		if len(pts) < 2 || !onRect(pair.from, pts[0]) || !onRect(pair.to, pts[len(pts)-1]) || intersectsRect(pts, pair.obstacle) {
			t.Fatalf("route %s must connect its real endpoints and avoid other nodes: %v", pair.id, pts)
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
			pts := edgeSamplePoints(element(t, d, "handoff"))
			if !onRect(b, pts[0]) || !onRect(c, pts[len(pts)-1]) {
				t.Fatalf("handoff must connect the nodes inside both lanes: %v", pts)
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
	pts := edgeSamplePoints(element(t, d, "handoff"))
	if !contains(target, inner) || !contains(inner, node) || !onRect(start, pts[0]) || !onRect(node, pts[len(pts)-1]) {
		t.Fatalf("handoff from a lane frame must reach the nested node: %v", pts)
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
			case "rect":
				if !e.ThemeRadius || e.R != 0 {
					t.Fatalf("standard rect must use ThemeRadius: %+v", e)
				}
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
		if e.Style.Class == "double" && e.Kind == "polygon" && e.Style.Fill != "none" && e.Style.Stroke == "none" {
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
		points := edgeSamplePoints(element(t, d, fmt.Sprintf("skip%d", i)))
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

// multiRankFixture builds a 3-layer cross-rank dependency graph isomorphic to
// screenshot-4.png / screenshot-5.png: 4 top nodes, 2 mid nodes, 4 bottom nodes,
// multiple cross-rank direct edges, and 1 independent 2-node subgraph.
func multiRankFixture() graph.Graph {
	return graph.Graph{
		Direction: "TB",
		Groups: []graph.Group{
			{ID: "side", Label: "Side Subgraph"},
		},
		Nodes: []graph.Node{
			{ID: "t1", Label: "Top 1"},
			{ID: "t2", Label: "Top 2"},
			{ID: "t3", Label: "Top 3"},
			{ID: "t4", Label: "Top 4"},
			{ID: "m1", Label: "Mid 1"},
			{ID: "m2", Label: "Mid 2"},
			{ID: "b1", Label: "Bot 1"},
			{ID: "b2", Label: "Bot 2"},
			{ID: "b3", Label: "Bot 3"},
			{ID: "b4", Label: "Bot 4"},
			{ID: "s1", Label: "Side A", Group: "side"},
			{ID: "s2", Label: "Side B", Group: "side"},
		},
		Edges: []graph.Edge{
			// Adjacent rank edges
			{From: "t1", To: "m1", End: "arrow", Style: scene.Style{ID: "e_t1_m1"}},
			{From: "t2", To: "m1", End: "arrow", Style: scene.Style{ID: "e_t2_m1"}},
			{From: "t3", To: "m2", End: "arrow", Style: scene.Style{ID: "e_t3_m2"}},
			{From: "t4", To: "m2", End: "arrow", Style: scene.Style{ID: "e_t4_m2"}},
			{From: "m1", To: "b2", End: "arrow", Style: scene.Style{ID: "e_m1_b2"}},
			{From: "m2", To: "b3", End: "arrow", Style: scene.Style{ID: "e_m2_b3"}},
			// Cross-rank direct edges skipping the middle rank
			{From: "t1", To: "b1", End: "arrow", Style: scene.Style{ID: "skip_1"}},
			{From: "t2", To: "b2", End: "arrow", Style: scene.Style{ID: "skip_2"}},
			{From: "t3", To: "b3", End: "arrow", Style: scene.Style{ID: "skip_3"}},
			{From: "t4", To: "b4", End: "arrow", Style: scene.Style{ID: "skip_4"}},
			// Independent subgraph edge
			{From: "s1", To: "s2", End: "arrow", Style: scene.Style{ID: "e_side"}},
		},
	}
}

func TestMultiRankCrossLayerAndIndependentSubgraph(t *testing.T) {
	mainNodeIDs := []string{"t1", "t2", "t3", "t4", "m1", "m2", "b1", "b2", "b3", "b4"}
	mainEdgeIDs := []string{"e_t1_m1", "e_t2_m1", "e_t3_m2", "e_t4_m2", "e_m1_b2", "e_m2_b3", "skip_1", "skip_2", "skip_3", "skip_4"}
	skipEdgeIDs := []string{"skip_1", "skip_2", "skip_3", "skip_4"}

	checkMainGraphBounds := func(t *testing.T, d scene.Drawing) {
		t.Helper()
		maxMainRight := 0.0
		for _, id := range mainNodeIDs {
			n := element(t, d, id)
			maxMainRight = max(maxMainRight, n.X+n.W)
		}
		side := element(t, d, "side")
		if side.X <= maxMainRight {
			t.Fatalf("independent subgraph must sit cleanly to the right of main DAG: side.X=%g <= maxMainRight=%g", side.X, maxMainRight)
		}
		m1, m2 := element(t, d, "m1"), element(t, d, "m2")
		for _, eid := range mainEdgeIDs {
			pts := edgeSamplePoints(element(t, d, eid))
			for _, p := range pts {
				if p.X > maxMainRight+1 {
					t.Fatalf("edge %s swings outside rightmost main node (x=%g > %g): old outer-rail regression", eid, p.X, maxMainRight)
				}
			}
		}
		for _, eid := range skipEdgeIDs {
			pts := edgeSamplePoints(element(t, d, eid))
			if intersectsRect(pts, m1) || intersectsRect(pts, m2) {
				t.Fatalf("cross-rank edge %s intersects middle-rank node: %v", eid, pts)
			}
		}
		// Side subgraph vertical edge must stay straight.
		sidePts := edgeSamplePoints(element(t, d, "e_side"))
		if len(sidePts) != 2 || math.Abs(sidePts[0].X-sidePts[1].X) > 1e-6 {
			t.Fatalf("aligned edge in independent subgraph must stay strictly vertical: %v", sidePts)
		}
	}

	t.Run("Pele_Smooth_ClusterTinted", func(t *testing.T) {
		opts := scene.Options{Diagram: token.DiagramStyle{EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterTinted}}
		d := layout(t, multiRankFixture(), opts)
		checkMainGraphBounds(t, d)

		// Must have smooth cubic Bezier curves.
		cubicEdges := 0
		straightEdges := 0
		for _, eid := range mainEdgeIDs {
			e := element(t, d, eid)
			if e.Style.Width != 1.0 {
				t.Errorf("edge %s width = %g, want 1.0", eid, e.Style.Width)
			}
			if !e.Style.RoundCap {
				t.Errorf("smooth edge %s must set RoundCap=true", eid)
			}
			if e.Kind == "path" {
				if slices.ContainsFunc(e.Path, func(c scene.PathCmd) bool { return c.Op == scene.PathCube }) {
					cubicEdges++
				}
			} else if e.Kind == "polyline" && len(e.Points) == 2 && math.Abs(e.Points[0].X-e.Points[1].X) < 1e-6 {
				straightEdges++
			}
		}
		if cubicEdges == 0 {
			t.Fatal("expected at least one smooth PathCube edge in EdgeSmooth mode")
		}
		if straightEdges == 0 {
			t.Fatal("expected vertically aligned edges to remain straight lines")
		}

		// Nodes use ThemeRadius and 1.0 stroke width.
		t1 := element(t, d, "t1")
		if !t1.ThemeRadius || t1.Style.Width != 1.0 {
			t.Fatalf("node t1 must use ThemeRadius and width=1.0: %+v", t1)
		}

		// Cluster uses translucent surface-alt container.
		side := element(t, d, "side")
		if !side.ThemeRadius || side.Style.Fill != "surface-alt" || side.Style.FillTransparency != 0.5 || side.Style.Stroke != "border" || side.Style.Width != 1.0 {
			t.Fatalf("ClusterTinted subgraph style mismatch: %+v", side)
		}

		// Arrows use slim upstream ARROW=8 pure fill (no stroke).
		arrows := 0
		for _, e := range d.Elements {
			if e.Kind != "polygon" || len(e.Points) != 3 {
				continue
			}
			arrows++
			if e.Style.Stroke != "none" || e.Style.Fill != "line" {
				t.Fatalf("arrow must be pure fill without stroke: %+v", e.Style)
			}
			tip, baseL, baseR := e.Points[0], e.Points[1], e.Points[2]
			baseMid := scene.Point{X: (baseL.X + baseR.X) / 2, Y: (baseL.Y + baseR.Y) / 2}
			length := math.Hypot(tip.X-baseMid.X, tip.Y-baseMid.Y)
			width := math.Hypot(baseL.X-baseR.X, baseL.Y-baseR.Y)
			if math.Abs(length-8) > 1e-6 || math.Abs(width-2*8*0.42) > 1e-6 {
				t.Fatalf("arrow dimensions = %.3f × %.3f, want 8 × %.3f", length, width, 2*8*0.42)
			}
		}
		if arrows != len(mainEdgeIDs)+1 {
			t.Fatalf("got %d arrows, want %d", arrows, len(mainEdgeIDs)+1)
		}
	})

	t.Run("Agy_Orthogonal_ClusterHeader", func(t *testing.T) {
		opts := scene.Options{Diagram: token.DiagramStyle{EdgeStyle: token.EdgeOrthogonal, ClusterStyle: token.ClusterHeader}}
		d := layout(t, multiRankFixture(), opts)
		checkMainGraphBounds(t, d)

		// Every edge must be crisp 90-degree horizontal/vertical polyline with RoundCap=false.
		for _, eid := range append(slices.Clone(mainEdgeIDs), "e_side") {
			e := element(t, d, eid)
			if e.Kind != "polyline" || e.Style.RoundCap || len(e.Points) < 2 {
				t.Fatalf("orthogonal edge %s must be crisp polyline with RoundCap=false: %+v", eid, e)
			}
			for i := 0; i+1 < len(e.Points); i++ {
				a, b := e.Points[i], e.Points[i+1]
				if math.Abs(a.X-b.X) > 1e-6 && math.Abs(a.Y-b.Y) > 1e-6 {
					t.Fatalf("orthogonal edge %s has non-axis-aligned segment %v -> %v", eid, a, b)
				}
			}
		}

		// Cluster uses clean bg body + surface-alt top header bar + muted title inside bar.
		side := element(t, d, "side")
		if !side.ThemeRadius || side.Style.Fill != "bg" || side.Style.FillTransparency != 0 || side.Style.Stroke != "border" || side.Style.Width != 1.0 {
			t.Fatalf("ClusterHeader outer rect mismatch: %+v", side)
		}
		var header *scene.Element
		var title *scene.Element
		for i := range d.Elements {
			el := &d.Elements[i]
			if el.Kind == "rect" && el.Style.Class == "pele-cluster-header" {
				header = el
			}
			if el.Kind == "text" && el.Text == "Side Subgraph" {
				title = el
			}
		}
		if header == nil {
			t.Fatal("missing pele-cluster-header bar rect in ClusterHeader mode")
		}
		if !header.ThemeRadius || header.Style.Fill != "surface-alt" || header.Style.Stroke != "border" || header.Style.Width != 1.0 {
			t.Fatalf("header bar style mismatch: %+v", header)
		}
		if header.X != side.X || header.Y != side.Y || header.W != side.W || header.H <= 0 || header.H >= side.H {
			t.Fatalf("header bar geometry %+v does not cap cluster %+v", header, side)
		}
		if title == nil || title.Style.Fill != "muted" || title.Y <= header.Y || title.Y >= header.Y+header.H {
			t.Fatalf("cluster title must be muted and vertically inside header bar: title=%+v header=%+v", title, header)
		}
	})

	t.Run("EdgeRoundedStep", func(t *testing.T) {
		opts := scene.Options{Diagram: token.DiagramStyle{EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterTinted}}
		d := layout(t, multiRankFixture(), opts)
		checkMainGraphBounds(t, d)

		quadEdges := 0
		for _, eid := range mainEdgeIDs {
			e := element(t, d, eid)
			if !e.Style.RoundCap {
				t.Errorf("step edge %s must set RoundCap=true", eid)
			}
			if e.Kind == "path" && slices.ContainsFunc(e.Path, func(c scene.PathCmd) bool { return c.Op == scene.PathQuad }) {
				quadEdges++
			}
		}
		if quadEdges == 0 {
			t.Fatal("expected PathQuad rounded-corner paths in EdgeRoundedStep mode")
		}
	})

	t.Run("ExplicitEdgeCurveOverride", func(t *testing.T) {
		g := graph.Graph{
			Direction: "TB",
			Nodes:     []graph.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
			Edges: []graph.Edge{
				{From: "a", To: "b", Curve: "linear", Style: scene.Style{ID: "lin"}},
				{From: "a", To: "c", Curve: "step", Style: scene.Style{ID: "stp"}},
			},
		}
		d := layout(t, g, scene.Options{})
		if lin := element(t, d, "lin"); lin.Kind != "polyline" || !lin.Style.RoundCap {
			t.Fatalf("linear override must emit polyline with RoundCap: %+v", lin)
		}
		if stp := element(t, d, "stp"); stp.Kind != "path" || !slices.ContainsFunc(stp.Path, func(c scene.PathCmd) bool { return c.Op == scene.PathQuad }) {
			t.Fatalf("step override must emit PathQuad path: %+v", stp)
		}
	})
}

func TestSmoothCrossingEdgeCasing(t *testing.T) {
	// K_{2,2} forces an unavoidable crossing between two edges.
	g := graph.Graph{
		Direction: "TB",
		Nodes: []graph.Node{
			{ID: "a", Label: "A"}, {ID: "b", Label: "B"},
			{ID: "c", Label: "C"}, {ID: "d", Label: "D"},
		},
		Edges: []graph.Edge{
			{From: "a", To: "c", End: "arrow", Style: scene.Style{ID: "ac"}},
			{From: "a", To: "d", End: "arrow", Style: scene.Style{ID: "ad"}},
			{From: "b", To: "c", End: "arrow", Style: scene.Style{ID: "bc"}},
			{From: "b", To: "d", End: "arrow", Style: scene.Style{ID: "bd"}},
		},
	}

	smooth := layout(t, g, scene.Options{Diagram: token.DiagramStyle{EdgeStyle: token.EdgeSmooth}})
	casings := 0
	firstNode := len(smooth.Elements)
	for i, e := range smooth.Elements {
		if e.Style.ID == "a" && i < firstNode {
			firstNode = i
		}
	}
	for i, e := range smooth.Elements {
		if e.Style.Class != "pele-edge-casing" {
			continue
		}
		casings++
		if e.Style.Stroke != "bg" || e.Style.Width != 5.0 || !e.Style.RoundCap {
			t.Fatalf("unexpected casing style: %+v", e.Style)
		}
		if i >= firstNode {
			t.Fatalf("casing at %d must be drawn before nodes (first node at %d)", i, firstNode)
		}
	}
	if casings == 0 {
		t.Fatal("expected pele-edge-casing for crossing smooth edges")
	}

	ortho := layout(t, g, scene.Options{Diagram: token.DiagramStyle{EdgeStyle: token.EdgeOrthogonal}})
	for _, e := range ortho.Elements {
		if e.Style.Class == "pele-edge-casing" {
			t.Fatalf("unexpected casing in orthogonal mode: %+v", e)
		}
	}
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
		if e.Kind == "path" {
			for _, p := range edgeSamplePoints(e) {
				if math.IsNaN(p.X+p.Y) || p.X < 0 || p.Y < 0 || p.X > d.Width || p.Y > d.Height {
					t.Fatalf("path point %v outside the drawing %.2f × %.2f", p, d.Width, d.Height)
				}
			}
		}
	}
	return d
}

func edgeSamplePoints(e scene.Element) []scene.Point {
	if e.Kind != "path" {
		return e.Points
	}
	const steps = 8
	var out []scene.Point
	var x, y float64
	for _, cmd := range e.Path {
		switch cmd.Op {
		case scene.PathMove, scene.PathLine:
			x, y = cmd.X, cmd.Y
			out = append(out, scene.Point{X: x, Y: y})
		case scene.PathQuad:
			for i := 1; i <= steps; i++ {
				t := float64(i) / steps
				ax := x + (cmd.X1-x)*t
				ay := y + (cmd.Y1-y)*t
				bx := cmd.X1 + (cmd.X-cmd.X1)*t
				by := cmd.Y1 + (cmd.Y-cmd.Y1)*t
				out = append(out, scene.Point{X: ax + (bx-ax)*t, Y: ay + (by-ay)*t})
			}
			x, y = cmd.X, cmd.Y
		case scene.PathCube:
			for i := 1; i <= steps; i++ {
				t := float64(i) / steps
				ax := x + (cmd.X1-x)*t
				ay := y + (cmd.Y1-y)*t
				bx := cmd.X1 + (cmd.X2-cmd.X1)*t
				by := cmd.Y1 + (cmd.Y2-cmd.Y1)*t
				cx := cmd.X2 + (cmd.X-cmd.X2)*t
				cy := cmd.Y2 + (cmd.Y-cmd.Y2)*t
				ax += (bx - ax) * t
				ay += (by - ay) * t
				bx += (cx - bx) * t
				by += (cy - by) * t
				out = append(out, scene.Point{X: ax + (bx-ax)*t, Y: ay + (by-ay)*t})
			}
			x, y = cmd.X, cmd.Y
		}
	}
	return out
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
	const eps = 1e-6
	dx := math.Min(math.Abs(p.X-e.X), math.Abs(p.X-e.X-e.W))
	dy := math.Min(math.Abs(p.Y-e.Y), math.Abs(p.Y-e.Y-e.H))
	return dx < eps && p.Y >= e.Y-eps && p.Y <= e.Y+e.H+eps ||
		dy < eps && p.X >= e.X-eps && p.X <= e.X+e.W+eps
}

func onPolygon(e scene.Element, p scene.Point) bool {
	for i, a := range e.Points {
		b := e.Points[(i+1)%len(e.Points)]
		if edge := math.Hypot(b.X-a.X, b.Y-a.Y); math.Abs(math.Hypot(p.X-a.X, p.Y-a.Y)+math.Hypot(p.X-b.X, p.Y-b.Y)-edge) < 1e-6 {
			return true
		}
	}
	return false
}

func intersectsRect(points []scene.Point, e scene.Element) bool {
	if len(points) < 2 {
		return false
	}
	for i, a := range points[:len(points)-1] {
		b := points[i+1]
		if segmentIntersectsRect(a, b, e.X, e.Y, e.X+e.W, e.Y+e.H) {
			return true
		}
	}
	return false
}

func segmentIntersectsRect(a, b scene.Point, l, t, r, bot float64) bool {
	if max(a.X, b.X) <= l || min(a.X, b.X) >= r || max(a.Y, b.Y) <= t || min(a.Y, b.Y) >= bot {
		return false
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	lo, hi := 0.0, 1.0
	for side := range 4 {
		var p, q float64
		switch side {
		case 0:
			p, q = -dx, a.X-l
		case 1:
			p, q = dx, r-a.X
		case 2:
			p, q = -dy, a.Y-t
		case 3:
			p, q = dy, bot-a.Y
		}
		if p == 0 {
			if q <= 0 {
				return false
			}
		} else if p < 0 {
			lo = max(lo, q/p)
		} else {
			hi = min(hi, q/p)
		}
	}
	return lo < hi
}
