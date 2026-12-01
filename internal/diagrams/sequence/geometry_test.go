package sequence

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/scene"
)

func TestArrowGeometry(t *testing.T) {
	cases := []struct {
		arrow, shape string
		sender       bool
		receiver     bool
		side         float64
	}{
		{"->", "", false, false, 0},
		{"->>", "filled", false, true, 0},
		{"<<->>", "filled", true, true, 0},
		{"-x", "cross", false, true, 0},
		{"-)", "open", false, true, 0},
		{`-|\`, "half", false, true, -1},
		{"-|/", "half", false, true, 1},
		{`-\\`, "stick", false, true, -1},
		{"-//", "stick", false, true, 1},
		{"/|-", "half", true, false, -1},
		{`\|-`, "half", true, false, 1},
		{"//-", "stick", true, false, -1},
		{`\\-`, "stick", true, false, 1},
	}
	for _, tc := range cases {
		for _, dotted := range []bool{false, true} {
			arrow := tc.arrow
			if dotted {
				arrow = strings.Replace(arrow, "-", "--", 1)
			}
			for _, back := range []bool{false, true} {
				from, to, dir := "A", "B", 1.0
				if back {
					from, to, dir = "B", "A", -1
				}
				t.Run(from+arrow+to, func(t *testing.T) {
					source := "sequenceDiagram\nparticipant A\nparticipant B\n" + from + arrow + to + ": signal\n"
					_, _, root := renderModel(t, parseSource(t, source, nil), scene.Options{})
					line := root.byID("i0")
					points := line.points(t)
					x0, x1 := root.byID(from).points(t)[0].X, root.byID(to).points(t)[0].X
					if len(points) != 2 || points[0].Y != points[1].Y || points[0].X*dir >= points[1].X*dir || (line.attr("stroke-dasharray") != "") != dotted {
						t.Fatalf("unexpected message line: %+v", line)
					}
					wantHeads := 0
					if tc.sender {
						wantHeads++
						assertHead(t, root.byID("i0-start"), tc.shape, x0, points[0].Y, -dir, tc.side*dir)
					}
					if tc.receiver {
						wantHeads++
						assertHead(t, root.byID("i0-end"), tc.shape, x1, points[0].Y, dir, tc.side*dir)
					}
					trim := 0.0
					switch tc.shape {
					case "filled":
						trim = 7
					case "cross":
						trim = 4
						wantHeads++
						other := root.byID("i0-end-stroke").points(t)
						if other[0].Y <= other[1].Y || (other[0].Y+other[1].Y)/2 != points[0].Y {
							t.Fatalf("missing crossing stroke: %v", other)
						}
					}
					if tc.sender {
						x0 += dir * trim
					}
					if tc.receiver {
						x1 -= dir * trim
					}
					if len(root.withClass("pele-marker")) != wantHeads || points[0].X != x0 || points[1].X != x1 {
						t.Fatalf("line must reach its heads at the lifelines, got %v, want x=(%g, %g)", points, x0, x1)
					}
				})
			}
		}
	}
}

func assertHead(t *testing.T, head svgElement, shape string, x, y, dir, side float64) {
	t.Helper()
	points := head.points(t)
	tip, base, kind := points[0], points[1], "polyline"
	switch shape {
	case "filled", "half":
		kind = "polygon"
	case "open":
		tip, base = base, tip
	case "cross":
		if points[0].Y >= points[1].Y || (points[0].X+points[1].X)/2 != x || (points[0].Y+points[1].Y)/2 != y {
			t.Fatalf("cross is not centered on the receiving lifeline: %v", points)
		}
		return
	}
	if head.XMLName.Local != kind || tip != (scene.Point{X: x, Y: y}) || (tip.X-base.X)*dir <= 0 {
		t.Fatalf("arrowhead points in the wrong direction: %s %v at (%g, %g)", kind, points, x, y)
	}
	if side != 0 && (base.Y-y)*side <= 0 {
		t.Fatalf("half head drawn on the wrong side of the shaft: %v", points)
	}
}

func TestMessageTimeline(t *testing.T) {
	source := "sequenceDiagram\n  actor A as Alice\n  participant B\n" +
		"  A->>+B: open\n  A->>+B: nested\n  B-->>-A: return nested\n  B-->>-A: return open\n" +
		"  create participant C as Worker\n  A->>C: spawn\n  C()->>()B: connected\n  destroy C\n  B-xC: stop\n" +
		"  A->>A: first<br/>second<br/>third\n  A->>B: next\n"
	d, _, root := renderModel(t, parseSource(t, source, nil), scene.Options{})
	assertBounds(t, d, scene.Options{})
	lineA, lineB, lineC := root.byID("A").points(t), root.byID("B").points(t), root.byID("C").points(t)
	messages := root.withClass("pele-message")
	var last float64
	for _, message := range messages {
		points := message.points(t)
		if points[0].Y <= last {
			t.Fatalf("messages are out of order: %v after y=%g", points, last)
		}
		last = points[len(points)-1].Y
	}
	bars := root.withClass("pele-activation")
	if len(messages) != 9 || len(bars) != 2 {
		t.Fatalf("got %d messages and %d activations", len(messages), len(bars))
	}
	for i, bar := range bars {
		y := bar.number(t, "y")
		x := bar.number(t, "x")
		if y != messages[i].points(t)[0].Y || y+bar.number(t, "height") != messages[3-i].points(t)[0].Y || x != lineB[0].X-5+float64(i)*4 {
			t.Fatalf("activation %d does not start and finish on its paired messages: %+v", i, bar)
		}
	}
	if root.byID("i0-end").points(t)[0].X != bars[0].number(t, "x") {
		t.Fatal("first arrow does not touch the new activation")
	}
	head := root.withClass("pele-actor-participant")
	var c svgElement
	for _, actor := range head {
		if actor.attr("data-id") == "C" {
			c = actor
		}
	}
	creatingArrow := root.byID("i4-end").points(t)[0]
	if creatingArrow.X != c.number(t, "x") || creatingArrow.Y != c.number(t, "y")+c.number(t, "height")/2 || lineC[0].Y != c.number(t, "y")+c.number(t, "height") {
		t.Fatal("creation arrow, header and lifeline do not meet")
	}
	connections := root.withClass("pele-central")
	if len(connections) != 2 || connections[0].number(t, "cx") != lineC[0].X || connections[1].number(t, "cx") != lineB[0].X {
		t.Fatal("central connections are not centered on both lifelines")
	}
	connected := messages[5].points(t)
	tip := root.byID("i5-end").points(t)[0]
	if connected[0].X != lineC[0].X-connections[0].number(t, "rx") || tip.X != lineB[0].X+connections[1].number(t, "rx") {
		t.Fatal("central dots do not connect to shaft and arrowhead")
	}
	death := root.byID("C-destroy").points(t)
	if (death[0].Y+death[1].Y)/2 != lineC[1].Y || lineC[1].Y <= messages[6].points(t)[0].Y || root.byID("C-footer").XMLName.Local != "" || lineA[1].Y <= lineC[1].Y {
		t.Fatal("destroyed participant must end at the cross after its final message")
	}
	self := messages[7].points(t)
	selfHead := root.byID("i7-end").points(t)[0]
	if len(self) != 8 || self[0].X != lineA[0].X || selfHead.X != self[0].X || selfHead.Y <= self[0].Y || self[2].X <= self[0].X {
		t.Fatalf("self message does not return to its lifeline: %v", self)
	}
	label := root.byID("i7-label")
	if len(label.Children) != 3 || messages[8].points(t)[0].Y <= label.Children[2].number(t, "y") {
		t.Fatal("multiline self label intrudes on the following message")
	}
}

func TestSelfMessageLifecycle(t *testing.T) {
	source := "sequenceDiagram\nactivate A\ndestroy A\nA->>-A: finish"
	_, _, root := renderModel(t, parseSource(t, source, nil), scene.Options{})
	loop := root.byID("i1").points(t)
	arrival := loop[len(loop)-1].Y
	bar := root.byID("A-activation")
	if bottomEdge(t, bar) != arrival || root.byID("A").points(t)[1].Y <= arrival {
		t.Fatal("the activation must continue through the return and the lifeline must end after it")
	}
}

func TestNotesBoxesAndFragments(t *testing.T) {
	source := "sequenceDiagram\nbox Aqua Group One\nparticipant A\nparticipant B\nend\nbox Group Two\nparticipant C\nend\n" +
		"Note left of A: left\nNote right of B: right\nNote over B,A: both<br>more\n" +
		"alt Healthy\nloop Retry\nA->>B: send\nend\nelse Unavailable\nrect rgb(191, 223, 255)\n" +
		"break Stop\nrect rgb(200, 150, 255)\nB-->>A: reply\nend\nend\nend\nend\n" +
		"par Branch A\nA->>B: run\nand Branch B\ncritical Connect\nB->>C: query\noption Timeout\nC->>C: log\nend\nend\n" +
		"opt Cleanup\nA->>C: finish\nend"
	d, _, root := renderModel(t, parseSource(t, source, nil), scene.Options{})
	assertBounds(t, d, scene.Options{})
	x0, x1, x2 := root.byID("A").points(t)[0].X, root.byID("B").points(t)[0].X, root.byID("C").points(t)[0].X
	notes := root.withClass("pele-note")
	if len(notes) != 3 || rightEdge(t, notes[0]) >= x0 || notes[1].number(t, "x") <= x1 || rightEdge(t, notes[1]) >= x2 || notes[2].number(t, "x") >= x0 || rightEdge(t, notes[2]) <= x1 {
		t.Fatal("notes are on the wrong side or do not cover both lifelines")
	}
	boxes := root.withClass("pele-box")
	if len(boxes) != 2 || boxes[0].attr("fill") != "Aqua" || rightEdge(t, boxes[0]) < x1 || boxes[1].number(t, "x") <= rightEdge(t, boxes[0]) {
		t.Fatal("participant groups overlap or use the wrong fill")
	}
	for _, kind := range []string{"alt", "loop", "par", "critical", "break", "opt"} {
		if count := len(root.withClass("pele-frame-" + kind)); count != 1 {
			t.Fatalf("expected one %s frame, found %d", kind, count)
		}
	}
	alt := root.withClass("pele-frame-alt")[0]
	loop := root.withClass("pele-frame-loop")[0]
	rects := root.withClass("pele-rect")
	if !containsRect(t, alt, loop) || len(rects) != 2 || !containsRect(t, alt, rects[0]) || !containsRect(t, rects[0], rects[1]) || rects[0].attr("fill") != "rgb(191, 223, 255)" || rects[1].attr("fill") != "rgb(200, 150, 255)" {
		t.Fatal("nested frames or rect backgrounds are missing, mispositioned, or painted in the wrong order")
	}
	messages := root.withClass("pele-message")
	var found int
	for _, divider := range root.withClass("pele-frame-divider") {
		if y := divider.points(t)[0].Y; y > messages[0].points(t)[0].Y && y < messages[1].points(t)[0].Y {
			found++
		}
	}
	if len(root.withClass("pele-frame-divider")) != 3 || found != 1 {
		t.Fatal("expected the alt divider between its two branches, plus par and critical dividers")
	}
	opts := scene.Options{FontSize: 42, MaxWidth: 600, Measurer: fixedMeasure}
	largeText, _, _ := renderModel(t, parseSource(t, source, nil), opts)
	assertBounds(t, largeText, opts)
}

func TestWidthAndNumberingOptions(t *testing.T) {
	long := "a very long message with several words and ▽#9829;abcdefghijklmnoqrstuvwxyz"
	source := "sequenceDiagram\nautonumber 10.01 .01\n" +
		"A->>B: " + long + "\n  autonumber off\n  Note over A: note\n  B-->>A: hidden\n" +
		"autonumber\nA->>A: think\n"
	config := map[string]any{"sequence": map[string]any{"mirrorActors": false, "rightAngles": true, "messageAlign": "left"}}
	model := parseSource(t, source, config)
	opts := scene.Options{Measurer: fixedMeasure}
	wide, _, natural := renderModel(t, model, opts)
	opts.MaxWidth = 260
	small, _, wrapped := renderModel(t, model, opts)
	if wide.Width <= small.Width || small.Width > opts.MaxWidth || len(natural.byID("i0-label").Children) != 0 || len(wrapped.byID("i0-label").Children) < 2 {
		t.Fatalf("width budget did not reflow text: wide=%g compact=%g", wide.Width, small.Width)
	}
	label := wrapped.byID("i0-label")
	var lines []string
	for _, line := range label.Children {
		lines = append(lines, line.Text)
	}
	text := strings.ReplaceAll(strings.Join(lines, ""), " ", "")
	wantText := strings.ReplaceAll(strings.ReplaceAll(long, "#9829;", "♥"), " ", "")
	if text != wantText {
		t.Fatalf("wrapping broke message characters or an entity: %q", text)
	}
	if label.attr("text-anchor") != "start" || len(wrapped.withClass("pele-actor-footer")) != 0 || len(wrapped.byID("i3").points(t)) != 4 {
		t.Fatal("message alignment, mirroring or self-angle setting ignored")
	}
	var numbers []string
	for _, n := range wrapped.withClass("pele-sequence-number") {
		numbers = append(numbers, n.Text)
	}
	if !slices.Equal(numbers, []string{"10.01", "10.03"}) {
		t.Fatalf("notes or hidden messages changed numbering: %v", numbers)
	}
	assertBounds(t, small, opts)
}

func rightEdge(t *testing.T, e svgElement) float64 {
	return e.number(t, "x") + e.number(t, "width")
}

func bottomEdge(t *testing.T, e svgElement) float64 {
	return e.number(t, "y") + e.number(t, "height")
}

func containsRect(t *testing.T, outer, inner svgElement) bool {
	return outer.number(t, "x") <= inner.number(t, "x") && rightEdge(t, outer) >= rightEdge(t, inner) &&
		outer.number(t, "y") < inner.number(t, "y") && bottomEdge(t, outer) > bottomEdge(t, inner)
}

func assertBounds(t *testing.T, d scene.Drawing, opts scene.Options) {
	t.Helper()
	if !finite(d.Width) || !finite(d.Height) || d.Width <= 0 || d.Height <= 0 {
		t.Fatalf("invalid drawing bounds: %g x %g", d.Width, d.Height)
	}
	for _, e := range d.Elements {
		x0, y0, x1, y1 := e.X, e.Y, e.X+e.W, e.Y+e.H
		switch e.Kind {
		case "polyline", "polygon":
			x0, y0, x1, y1 = e.Points[0].X, e.Points[0].Y, e.Points[0].X, e.Points[0].Y
			for _, p := range e.Points {
				x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
			}
		case "ellipse":
			x0, y0 = e.X-e.W, e.Y-e.H
		case "text":
			opts.FontSize = e.Size
			width := opts.Measure(e.Text)
			switch e.Anchor {
			case "start":
				x1 += width
			case "end":
				x0 -= width
			case "middle":
				x0, x1 = x0-width/2, x1+width/2
			}
			lineHeight := max(1, math.Round(e.Size*1.3))
			y0 -= e.Size
			y1 = y0 + float64(strings.Count(e.Text, "\n")+1)*lineHeight
		}
		if !finite(x0) || !finite(y0) || !finite(x1) || !finite(y1) || x0 < -0.001 || y0 < -0.001 || x1 > d.Width+0.001 || y1 > d.Height+0.001 || x1 < x0 || y1 < y0 {
			t.Fatalf("%s %q %q outside %g x %g: (%g, %g)–(%g, %g)", e.Kind, e.Style.Class, e.Text, d.Width, d.Height, x0, y0, x1, y1)
		}
	}
}
