package flowchart

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

func TestFlowDirections(t *testing.T) {
	for _, test := range []struct {
		dir    string
		dx, dy int
	}{
		{"TB", 0, 1}, {"TD", 0, 1}, {"BT", 0, -1}, {"LR", 1, 0}, {"RL", -1, 0},
		{"v", 0, 1}, {"^", 0, -1}, {">", 1, 0}, {"<", -1, 0},
	} {
		t.Run(test.dir, func(t *testing.T) {
			m := parseForTest(t, "flowchart "+test.dir+"\nA -->\n B")
			d := renderForTest(t, m, scene.Options{})
			a, b := centerOf(findElement(t, d, "A")), centerOf(findElement(t, d, "B"))
			if axisSign(b.X-a.X) != test.dx || axisSign(b.Y-a.Y) != test.dy {
				t.Fatalf("%s places A at %v, B at %v", test.dir, a, b)
			}
		})
	}
}

func axisSign(v float64) int {
	switch {
	case v > 1e-6:
		return 1
	case v < -1e-6:
		return -1
	default:
		return 0
	}
}

func TestClassicShapeOutlines(t *testing.T) {
	for _, test := range []struct {
		source, shape, kind string
	}{
		{`[Node]`, "rect", "rect"}, {`(Node)`, "rounded", "rect"}, {`([Node])`, "stadium", "rect"},
		{`[[Node]]`, "fr-rect", "rect"}, {`[(Node)]`, "cyl", "polygon"}, {`((Node))`, "circle", "ellipse"},
		{`(((Node)))`, "dbl-circ", "ellipse"}, {`(-Node-)`, "ellipse", "ellipse"}, {`>Node]`, "odd", "polygon"},
		{`{Node}`, "diam", "polygon"}, {`{{Node}}`, "hex", "polygon"}, {`[/Node/]`, "lean-r", "polygon"},
		{`[\Node\]`, "lean-l", "polygon"}, {`[/Node\]`, "trap-b", "polygon"}, {`[\Node/]`, "trap-t", "polygon"},
		{`[|borders:lt|Node]`, "rect", "rect"},
	} {
		t.Run(test.shape+test.source, func(t *testing.T) {
			m := parseForTest(t, "flowchart TD\nA"+test.source)
			d := renderForTest(t, m, scene.Options{})
			e := findElement(t, d, "A")
			if e.Kind != test.kind || !slices.Contains(strings.Fields(e.Style.Class), "pele-shape-"+test.shape) {
				t.Fatalf("outline = %+v", e)
			}
			if !slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Kind == "text" && e.Text == "Node" }) {
				t.Fatal("shape lost its label")
			}
		})
	}
}

func TestExtendedShapeOutlinesAndPorts(t *testing.T) {
	source := `flowchart LR
A@{ shape: stored-data, label: "Entries" } --> B@{ shape: manual-file, label: "Manual" }
B <--> C@{ shape: documents, label: "Pages" }`
	m := parseForTest(t, source)
	d := renderForTest(t, m, scene.Options{})
	a := findElement(t, d, "A")
	b := findElement(t, d, "B")
	if a.Kind != "polygon" || len(a.Points) < 20 || b.Kind != "polygon" || len(b.Points) != 3 {
		t.Fatalf("expected curved storage and triangular file shapes, got %s/%d, %s/%d", a.Kind, len(a.Points), b.Kind, len(b.Points))
	}
	box := elementBox(a)
	edge := findElement(t, d, "L_A_B_0")
	start := edge.Points[0]
	if start.X >= box.x+box.w-1 || math.Abs(start.Y-(box.y+box.h/2)) > 1e-6 {
		t.Fatalf("edge missed the concave side of the stored-data outline: start %v, box %+v", start, box)
	}
	pages := 0
	markers := 0
	for _, e := range d.Elements {
		if e.Kind == "polygon" && slices.Contains(strings.Fields(e.Style.Class), "pele-shape-docs") {
			pages++
		}
		if e.Kind == "polygon" && e.Style.Class == "pele-marker" {
			markers++
		}
	}
	if pages != 3 || markers != 3 {
		t.Fatalf("got %d sheets and %d arrowheads", pages, markers)
	}
}

func TestSubgraphDirectionAndCollapse(t *testing.T) {
	source := `flowchart LR
subgraph Team [Production]
  direction TB
  a --> b
end
outside --> Team`
	m := parseForTest(t, source)
	d := renderForTest(t, m, scene.Options{})
	a, b := centerOf(findElement(t, d, "a")), centerOf(findElement(t, d, "b"))
	if axisSign(a.X-b.X) != 0 || a.Y >= b.Y {
		t.Fatalf("edge to frame changed group direction: a %v, b %v", a, b)
	}
	m = parseForTest(t, strings.Replace(source, "outside --> Team", "outside --> a", 1))
	d = renderForTest(t, m, scene.Options{})
	a, b = centerOf(findElement(t, d, "a")), centerOf(findElement(t, d, "b"))
	if axisSign(a.Y-b.Y) != 0 || a.X >= b.X {
		t.Fatalf("crossed group did not inherit root direction: a %v, b %v", a, b)
	}
	m = parseForTest(t, `flowchart TB
subgraph Outer
  subgraph Team [Production]
    a --> b
  end
  c[Keep]
end
subgraph Team [Production repeated]
  d
end
X --> a
b --> Y
Team@{ view: collapsed }`)
	if len(m.graph.Groups) != 1 || m.graph.Groups[0].ID != "Outer" || len(m.graph.Edges) != 2 || m.graph.Edges[0].To != "Team" || m.graph.Edges[1].From != "Team" {
		t.Fatalf("collapsed graph = %+v", m.graph)
	}
	d = renderForTest(t, m, scene.Options{})
	if !containsPoint(findElement(t, d, "Outer"), centerOf(findElement(t, d, "Team"))) {
		t.Fatal("collapsed group moved outside its parent")
	}
	for _, e := range d.Elements {
		if e.Style.ID == "a" || e.Style.ID == "b" || e.Style.ID == "d" {
			t.Fatalf("collapsed member is visible: %q", e.Style.ID)
		}
	}
}

func TestSwimlanePlacement(t *testing.T) {
	m := parseForTest(t, `swimlane-beta LR
subgraph Team [Delivery team]
  direction BT
  subgraph Review [Check]
    direction RL
    a{Ready?} --> b[(Store)]
  end
end
subgraph External
  c --> d
end
subgraph Empty
end
__swimlane_default__ --> a
b --> d
style Team fill:#def`)
	if !m.graph.Swimlane || len(m.graph.Groups) != 5 {
		t.Fatalf("swimlane model = %+v", m.graph)
	}
	d := renderForTest(t, m, scene.Options{})
	team, external, empty := findElement(t, d, "Team"), findElement(t, d, "External"), findElement(t, d, "Empty")
	loose := findElement(t, d, "__swimlane_default__1")
	inside := findElement(t, d, "Review")
	for _, lane := range []scene.Element{external, empty, loose} {
		if lane.X != team.X || lane.W != team.W || !slices.Contains(strings.Fields(lane.Style.Class), "pele-lane") {
			t.Fatalf("lane frame is not aligned with Team: %+v", lane)
		}
	}
	if loose.Y >= team.Y || team.Y >= external.Y || external.Y >= empty.Y {
		t.Fatal("lane order did not follow the declarations")
	}
	for _, item := range []struct {
		id    string
		frame scene.Element
	}{{"a", inside}, {"b", inside}, {"Review", team}, {"c", external}, {"d", external}, {"__swimlane_default__", loose}} {
		if !containsPoint(item.frame, centerOf(findElement(t, d, item.id))) {
			t.Fatalf("%q is outside frame %q", item.id, item.frame.Style.ID)
		}
	}
	if a, b := centerOf(findElement(t, d, "a")), centerOf(findElement(t, d, "b")); a.X >= b.X || axisSign(a.Y-b.Y) != 0 {
		t.Fatalf("group directions must share the lane direction: a %v, b %v", a, b)
	}
	if !slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Style.Class == "pele-lane-header" && e.Style.Fill == "#def" }) {
		t.Fatal("styled lane header is missing")
	}
}

func containsPoint(frame scene.Element, p scene.Point) bool {
	return p.X >= frame.X && p.Y >= frame.Y && p.X <= frame.X+frame.W && p.Y <= frame.Y+frame.H
}

func TestFlowchartPathTitleTranslationAndCurves(t *testing.T) {
	source := "---\ntitle: Smooth Routing\n---\n" + `flowchart TB
A[Root] e1@--> B[Left]
A e2@--> C[Right]
e1@{ curve: orthogonal }
e2@{ curve: linear }
`
	m := parseForTest(t, source)
	d := renderForTest(t, m, scene.Options{})
	e1 := findElement(t, d, "e1")
	e2 := findElement(t, d, "e2")
	if e1.Kind != "polyline" || e1.Style.RoundCap || len(e1.Points) < 2 {
		t.Fatalf("curve: orthogonal must produce crisp polyline: %+v", e1)
	}
	for i := 0; i+1 < len(e1.Points); i++ {
		if math.Abs(e1.Points[i].X-e1.Points[i+1].X) > 1e-6 && math.Abs(e1.Points[i].Y-e1.Points[i+1].Y) > 1e-6 {
			t.Fatalf("curve: orthogonal has diagonal segment: %v -> %v", e1.Points[i], e1.Points[i+1])
		}
	}
	if e2.Kind != "polyline" || len(e2.Points) < 2 {
		t.Fatalf("curve: linear must produce polyline: %+v", e2)
	}

	// Without explicit curve, edges inherit theme Diagram.EdgeStyle and translate with title.
	smoothModel := parseForTest(t, "---\ntitle: Smooth Fanout\n---\nflowchart TB\nA[Start] --> B[Left]\nA --> C[Right]\n")
	smooth := renderForTest(t, smoothModel, scene.Options{})
	aBox := elementBox(findElement(t, smooth, "A"))
	leftEdge := findElement(t, smooth, "L_A_B_0")
	if leftEdge.Kind != "path" || len(leftEdge.Path) < 2 {
		t.Fatalf("default smooth fanout should emit path edge: %+v", leftEdge)
	}
	startY := leftEdge.Path[0].Y
	if math.Abs(startY-(aBox.y+aBox.h)) > 1 {
		t.Fatalf("titled smooth path did not translate with node A: startY=%g, A bottom=%g", startY, aBox.y+aBox.h)
	}
	ortho := renderForTest(t, smoothModel, scene.Options{Diagram: token.DiagramStyle{EdgeStyle: token.EdgeOrthogonal}})
	if e := findElement(t, ortho, "L_A_B_0"); e.Kind != "polyline" || e.Style.RoundCap {
		t.Fatalf("flowchart without explicit curve did not inherit EdgeOrthogonal: %+v", e)
	}
}

func TestExtendedShapeSmoothPathSnappingAndCasing(t *testing.T) {
	source := `flowchart LR
A@{ shape: stored-data, label: "Entries" } --> B@{ shape: manual-file, label: "Upper" }
A --> C@{ shape: manual-file, label: "Lower" }
D[Other] --> B
D --> C
`
	d := renderForTest(t, parseForTest(t, source), scene.Options{})
	aBox := elementBox(findElement(t, d, "A"))
	cBox := elementBox(findElement(t, d, "C"))
	idx := slices.IndexFunc(d.Elements, func(e scene.Element) bool { return e.Style.ID == "L_A_C_0" })
	if idx < 0 || idx+1 >= len(d.Elements) {
		t.Fatal("missing L_A_C_0 or its arrowhead marker")
	}
	edge, marker := d.Elements[idx], d.Elements[idx+1]
	if edge.Kind != "path" || len(edge.Path) < 2 {
		t.Fatalf("expected smooth path for L_A_C_0, got %+v", edge)
	}
	start := scene.Point{X: edge.Path[0].X, Y: edge.Path[0].Y}
	if start.X >= aBox.x+aBox.w-1 {
		t.Fatalf("smooth path L_A_C_0 missed concave side of stored-data: start=%v, box=%+v", start, aBox)
	}
	if marker.Style.Class != "pele-marker" || len(marker.Points) != 3 {
		t.Fatalf("expected arrowhead marker after L_A_C_0, got %+v", marker)
	}
	if tip := marker.Points[0]; tip.X <= cBox.x+1 {
		t.Fatalf("smooth path marker missed slanted side of manual-file: tip=%v, box=%+v", tip, cBox)
	}
	if !slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Style.Class == "pele-edge-casing" }) {
		t.Fatal("expected pele-edge-casing to be preserved for crossing smooth edges")
	}
}
