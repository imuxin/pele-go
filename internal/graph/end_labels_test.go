package graph_test

import (
	"math"
	"slices"
	"testing"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

func cardinalityModes() []struct {
	name string
	opts scene.Options
} {
	return []struct {
		name string
		opts scene.Options
	}{
		{name: "smooth", opts: scene.Options{}},
		{name: "orthogonal", opts: scene.Options{Diagram: token.DiagramStyle{EdgeStyle: token.EdgeOrthogonal}}},
	}
}

func TestCardinalitiesFollowBothTurns(t *testing.T) {
	// The reviewer reproduced this fan with Hub "0..1" --> "1" Order and
	// Hub "1..*" --> "1" Invoice in a class diagram.
	for _, mode := range cardinalityModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, direction := range []string{"TD", "LR", "BT", "RL"} {
				t.Run(direction, func(t *testing.T) {
					d := layout(t, graph.Graph{
						Direction: direction,
						Nodes: []graph.Node{
							{ID: "Hub", Label: "Hub", Compartments: [][]string{{}, {}}},
							{ID: "Order", Label: "Order", Compartments: [][]string{{}, {}}},
							{ID: "Invoice", Label: "Invoice", Compartments: [][]string{{}, {}}},
						},
						Edges: []graph.Edge{
							{From: "Hub", To: "Order", StartLabel: "0..1", EndLabel: "1", End: "arrow", Style: scene.Style{ID: "order"}},
							{From: "Hub", To: "Invoice", StartLabel: "1..*", EndLabel: "1", End: "arrow", Style: scene.Style{ID: "invoice"}},
						},
					}, mode.opts)
					a, b := element(t, d, "order"), element(t, d, "invoice")
					cards := cardinalityBoxes(t, d, "0..1", "1", "1..*", "1")
					assertUnobstructed(t, cards, a, b)
					for i, edge := range []scene.Element{a, b} {
						pts := edgeSamplePoints(edge)
						assertBendSide(t, cards[2*i], pts)
						reversed := slices.Clone(pts)
						slices.Reverse(reversed)
						assertBendSide(t, cards[2*i+1], reversed)
					}
				})
			}
		})
	}
}

func TestCardinalitiesAvoidStraightNeighbors(t *testing.T) {
	for _, mode := range cardinalityModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, direction := range []string{"TD", "LR"} {
				t.Run(direction, func(t *testing.T) {
					d := layout(t, graph.Graph{
						Direction: direction,
						Nodes:     []graph.Node{{ID: "A"}, {ID: "B"}},
						Edges: []graph.Edge{
							{From: "A", To: "B", StartLabel: "0..1", EndLabel: "1..*", Style: scene.Style{ID: "one"}},
							{From: "A", To: "B", StartLabel: "0..*", EndLabel: "2..*", Style: scene.Style{ID: "two"}},
							{From: "A", To: "B", Style: scene.Style{ID: "plain"}},
						},
					}, mode.opts)
					a, b, c := element(t, d, "one"), element(t, d, "two"), element(t, d, "plain")
					cards := cardinalityBoxes(t, d, "0..1", "1..*", "0..*", "2..*")
					assertUnobstructed(t, cards, a, b, c)
					for i, edge := range []scene.Element{a, b} {
						if len(edge.Points) != 2 {
							t.Fatalf("expected straight parallel edges, got %+v", edge)
						}
						assertNearEnd(t, cards[2*i], edge.Points[0], edge.Points[1])
						assertNearEnd(t, cards[2*i+1], edge.Points[1], edge.Points[0])
					}
				})
			}
		})
	}
}

func TestCardinalitiesOnLoopAndBackEdge(t *testing.T) {
	for _, mode := range cardinalityModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, direction := range []string{"TD", "LR"} {
				t.Run(direction, func(t *testing.T) {
					d := layout(t, graph.Graph{
						Direction: direction,
						Nodes:     []graph.Node{{ID: "A", Label: "A"}, {ID: "B", Label: "B"}, {ID: "C", Label: "C"}},
						Edges: []graph.Edge{
							{From: "A", To: "B", Style: scene.Style{ID: "forward"}},
							{From: "B", To: "C", Style: scene.Style{ID: "next"}},
							{From: "C", To: "A", StartLabel: "back start", EndLabel: "back end", Style: scene.Style{ID: "back"}},
							{From: "A", To: "A", StartLabel: "loop start", EndLabel: "loop end", Style: scene.Style{ID: "loop"}},
						},
					}, mode.opts)
					back, loop := element(t, d, "back"), element(t, d, "loop")
					cards := cardinalityBoxes(t, d, "back start", "back end", "loop start", "loop end")
					assertUnobstructed(t, cards, back, loop, element(t, d, "forward"), element(t, d, "next"))
					backPts := edgeSamplePoints(back)
					assertBendSide(t, cards[0], backPts)
					reversed := slices.Clone(backPts)
					slices.Reverse(reversed)
					assertBendSide(t, cards[1], reversed)
					loopPts := edgeSamplePoints(loop)
					for i, card := range cards[2:] {
						ends := loopPts
						if i == 1 {
							ends = slices.Clone(ends)
							slices.Reverse(ends)
						}
						assertNearEnd(t, card, ends[0], ends[len(ends)-1])
					}
				})
			}
		})
	}
}

func cardinalityBoxes(t *testing.T, d scene.Drawing, texts ...string) []scene.Element {
	t.Helper()
	var boxes []scene.Element
	for i, el := range d.Elements {
		if el.Kind != "rect" || el.Style.Fill != "bg" || el.Style.Stroke != "none" {
			continue
		}
		if i+1 == len(d.Elements) || d.Elements[i+1].Kind != "text" || len(boxes) >= len(texts) || d.Elements[i+1].Text != texts[len(boxes)] {
			t.Fatalf("unexpected label after background %+v", el)
		}
		text := d.Elements[i+1]
		x, y, w, h, measured := text.LabelBounds()
		if !measured {
			opts := scene.Options{FontSize: text.Size}
			w, h = opts.Measure(text.Text), 1.25*text.Size
			x, y = text.X-w/2, text.Y-text.Size
		}
		if x < el.X || y < el.Y || x+w > el.X+el.W || y+h > el.Y+el.H {
			t.Errorf("label %q at (%g,%g) %g×%g escapes its box at (%g,%g) %g×%g", text.Text, x, y, w, h, el.X, el.Y, el.W, el.H)
		}
		boxes = append(boxes, el)
	}
	if len(boxes) != len(texts) {
		for _, el := range d.Elements {
			switch el.Kind {
			case "rect", "text":
				t.Logf("%s %s %q at (%g,%g), %g×%g", el.Kind, el.Style.ID, el.Text, el.X, el.Y, el.W, el.H)
			case "polyline":
				t.Log(el.Style.ID, el.Points)
			case "path":
				t.Log(el.Style.ID, el.Path)
			}
		}
		t.Fatalf("got %d label boxes, want %d", len(boxes), len(texts))
	}
	return boxes
}

func assertUnobstructed(t *testing.T, boxes []scene.Element, edges ...scene.Element) {
	t.Helper()
	for i, box := range boxes {
		for j, other := range boxes[:i] {
			if box.X < other.X+other.W && box.X+box.W > other.X && box.Y < other.Y+other.H && box.Y+box.H > other.Y {
				t.Errorf("label boxes %d and %d overlap: %+v, %+v", j, i, other, box)
			}
		}
		for _, edge := range edges {
			stroke := edge.Style.Width / 2
			area := scene.Element{X: box.X - stroke, Y: box.Y - stroke, W: box.W + 2*stroke, H: box.H + 2*stroke}
			pts := edgeSamplePoints(edge)
			if intersectsRect(pts, area) {
				t.Errorf("label box %d (%g,%g %g×%g) covers edge %s %v", i, box.X, box.Y, box.W, box.H, edge.Style.ID, pts)
			}
		}
	}
}

func assertBendSide(t *testing.T, box scene.Element, points []scene.Point) {
	t.Helper()
	if len(points) < 3 {
		t.Fatalf("expected a bend, got %v", points)
	}
	p := points[0]
	// Find the initial axis-aligned tangent and the first point that leaves it.
	var bend, after scene.Point
	var dx, dy float64
	foundDir := false
	foundTurn := false
	for i := 1; i < len(points); i++ {
		if !foundDir {
			if math.Hypot(points[i].X-p.X, points[i].Y-p.Y) < 1e-6 {
				continue
			}
			dx, dy = points[i].X-p.X, points[i].Y-p.Y
			l := math.Hypot(dx, dy)
			dx, dy = dx/l, dy/l
			bend = points[i]
			foundDir = true
			continue
		}
		cross := dx*(points[i].Y-p.Y) - dy*(points[i].X-p.X)
		if math.Abs(cross) > 0.5 {
			after = points[i]
			foundTurn = true
			break
		}
		bend = points[i]
	}
	if !foundTurn {
		t.Fatalf("expected a bend along %v", points)
	}
	x, y := box.X+box.W/2, box.Y+box.H/2
	along := (x-p.X)*dx + (y-p.Y)*dy
	across := dx*(y-p.Y) - dy*(x-p.X)
	turn := dx*(after.Y-bend.Y) - dy*(after.X-bend.X)
	length := (bend.X-p.X)*dx + (bend.Y-p.Y)*dy
	if across*turn <= 0 || along <= 0 || (length > 1 && along > length+box.H+box.W) {
		t.Errorf("label at (%g,%g) must be beside the endpoint segment on its bend side (along=%g, len=%g, across=%g, turn=%g): %v",
			x, y, along, length, across, turn, points)
	}
}

func assertNearEnd(t *testing.T, box scene.Element, own, other scene.Point) {
	t.Helper()
	x, y := box.X+box.W/2, box.Y+box.H/2
	if math.Hypot(x-own.X, y-own.Y) >= math.Hypot(x-other.X, y-other.Y) {
		t.Errorf("label at (%g,%g) is closer to the other end %v than its own %v", x, y, other, own)
	}
}
