package usecase

import (
	"math"
	"slices"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

type actorPlacement struct {
	x, y, unit float64
	box        scene.Element
	awesome    bool
}

func placeActor(n *node, box scene.Element, size float64) actorPlacement {
	return actorPlacement{
		x: box.X + box.W/2, y: box.Y + 8, unit: min(size/16, box.W/28),
		box: box, awesome: n.actorType == "awesome",
	}
}

func drawActor(d *scene.Drawing, n *node, box scene.Element, style scene.Style, size float64) {
	actor := placeActor(n, box, size)
	x, y, u := actor.x, actor.y, actor.unit
	if style.Stroke == "" {
		style.Stroke = "fg"
	}
	if style.Width == 0 {
		style.Width = 1.6
	}
	if style.Fill == "" {
		style.Fill = style.Stroke
		if n.actorType == "hollow" {
			style.Fill = "bg"
		}
	}
	style.ID = n.id
	d.Ellipse(x, y+6*u, 5.5*u, 5.5*u, style)
	style.ID = ""
	if actor.awesome {
		d.Polygon([]scene.Point{
			{X: x - 5*u, Y: y + 14*u}, {X: x + 5*u, Y: y + 14*u},
			{X: x + 12*u, Y: y + 35*u}, {X: x + 10*u, Y: y + 39*u},
			{X: x - 10*u, Y: y + 39*u}, {X: x - 12*u, Y: y + 35*u},
		}, style)
		return
	}
	style.Fill = "none"
	d.Polyline([]scene.Point{{X: x, Y: y + 12*u}, {X: x, Y: y + 27*u}}, style)
	d.Polyline([]scene.Point{{X: x - 11*u, Y: y + 18*u}, {X: x + 11*u, Y: y + 18*u}}, style)
	d.Polyline([]scene.Point{{X: x - 9*u, Y: y + 39*u}, {X: x, Y: y + 27*u}, {X: x + 9*u, Y: y + 39*u}}, style)
	if n.business {
		drawBusinessSlash(d, x, y+20*u, 13*u, 23*u, style)
	}
}

// Keep the graph's space for the caption and extend side ports to the figure.
func attachActorEdges(d *scene.Drawing, edges []graph.Edge, nodes map[string]*node, size float64) {
	actors := make(map[string]actorPlacement)
	paths := make(map[string]int)
	for i, e := range d.Elements {
		if (e.Kind == "polyline" || e.Kind == "path") && e.Style.ID != "" {
			paths[e.Style.ID] = i
		}
		if n := nodes[e.Style.ID]; n != nil && n.kind == "actor" && e.Kind == "rect" {
			actors[n.id] = placeActor(n, e, size)
		}
	}
	for _, edge := range edges {
		i, ok := paths[edge.Style.ID]
		if !ok {
			continue
		}
		from, hasFrom := actors[edge.From]
		to, hasTo := actors[edge.To]
		if !hasFrom && !hasTo {
			continue
		}
		path := &d.Elements[i]
		shift := connectActorEdge(path, from, hasFrom, to, hasTo)
		if i > 0 && d.Elements[i-1].Style.Class == "pele-edge-casing" {
			connectActorEdge(&d.Elements[i-1], from, hasFrom, to, hasTo)
		}
		moveMarker(d.Elements[i+1:], path.Style.Class, edge.End, shift)
	}
}

func connectActorEdge(el *scene.Element, from actorPlacement, hasFrom bool, to actorPlacement, hasTo bool) scene.Point {
	if el.Kind == "path" {
		if hasFrom {
			el.Path = from.connectPathStart(el.Path)
		}
		if hasTo {
			var shift scene.Point
			el.Path, shift = to.connectPathEnd(el.Path)
			return shift
		}
		return scene.Point{}
	}
	if hasFrom {
		el.Points, _ = from.connect(el.Points)
	}
	if hasTo {
		slices.Reverse(el.Points)
		points, shift := to.connect(el.Points)
		slices.Reverse(points)
		el.Points = points
		return shift
	}
	return scene.Point{}
}

func (a actorPlacement) portContact(at, next scene.Point) (scene.Point, scene.Point, bool) {
	if math.Abs(at.Y-next.Y) > 1e-6 || at.X == next.X {
		return scene.Point{}, scene.Point{}, false
	}
	outside := math.Copysign(1, next.X-at.X)
	reach, height := 11*a.unit, 18*a.unit
	if a.awesome {
		reach, height = 12*a.unit, 35*a.unit
	}
	shift := scene.Point{X: outside * (reach - a.box.W/2), Y: a.y + height - at.Y}
	return scene.Point{X: at.X + shift.X, Y: at.Y + shift.Y}, shift, true
}

func (a actorPlacement) connect(path []scene.Point) ([]scene.Point, scene.Point) {
	if len(path) < 2 {
		return path, scene.Point{}
	}
	contact, shift, ok := a.portContact(path[0], path[1])
	if !ok {
		return path, scene.Point{}
	}
	if shift.Y == 0 {
		path = slices.Clone(path)
		path[0] = contact
		return path, shift
	}
	points := make([]scene.Point, 0, len(path)+2)
	points = append(points, contact, scene.Point{X: path[0].X, Y: contact.Y})
	return append(points, path...), shift
}

func (a actorPlacement) connectPathStart(cmds []scene.PathCmd) []scene.PathCmd {
	if len(cmds) < 2 || cmds[0].Op != scene.PathMove {
		return cmds
	}
	start := scene.Point{X: cmds[0].X, Y: cmds[0].Y}
	next := scene.Point{X: cmds[1].X, Y: cmds[1].Y}
	if cmds[1].Op == scene.PathQuad || cmds[1].Op == scene.PathCube {
		if cp := (scene.Point{X: cmds[1].X1, Y: cmds[1].Y1}); cp != start {
			next = cp
		}
	}
	contact, shift, ok := a.portContact(start, next)
	if !ok {
		return cmds
	}
	if shift.Y == 0 {
		if cmds[1].Op == scene.PathLine {
			out := slices.Clone(cmds)
			out[0].X, out[0].Y = contact.X, contact.Y
			return out
		}
		out := make([]scene.PathCmd, 0, len(cmds)+1)
		out = append(out,
			scene.PathCmd{Op: scene.PathMove, X: contact.X, Y: contact.Y},
			scene.PathCmd{Op: scene.PathLine, X: start.X, Y: start.Y},
		)
		return append(out, cmds[1:]...)
	}
	out := make([]scene.PathCmd, 0, len(cmds)+2)
	out = append(out,
		scene.PathCmd{Op: scene.PathMove, X: contact.X, Y: contact.Y},
		scene.PathCmd{Op: scene.PathLine, X: start.X, Y: contact.Y},
		scene.PathCmd{Op: scene.PathLine, X: start.X, Y: start.Y},
	)
	return append(out, cmds[1:]...)
}

func (a actorPlacement) connectPathEnd(cmds []scene.PathCmd) ([]scene.PathCmd, scene.Point) {
	if len(cmds) < 2 {
		return cmds, scene.Point{}
	}
	last := len(cmds) - 1
	if cmds[last].Op == scene.PathClose {
		return cmds, scene.Point{}
	}
	end := scene.Point{X: cmds[last].X, Y: cmds[last].Y}
	prev := scene.Point{X: cmds[last-1].X, Y: cmds[last-1].Y}
	switch cmds[last].Op {
	case scene.PathCube:
		if cp := (scene.Point{X: cmds[last].X2, Y: cmds[last].Y2}); cp != end {
			prev = cp
		}
	case scene.PathQuad:
		if cp := (scene.Point{X: cmds[last].X1, Y: cmds[last].Y1}); cp != end {
			prev = cp
		}
	}
	contact, shift, ok := a.portContact(end, prev)
	if !ok {
		return cmds, scene.Point{}
	}
	if shift.Y == 0 {
		if cmds[last].Op == scene.PathLine {
			out := slices.Clone(cmds)
			out[last].X, out[last].Y = contact.X, contact.Y
			return out, shift
		}
		out := make([]scene.PathCmd, 0, len(cmds)+1)
		out = append(out, cmds...)
		return append(out, scene.PathCmd{Op: scene.PathLine, X: contact.X, Y: contact.Y}), shift
	}
	out := make([]scene.PathCmd, 0, len(cmds)+2)
	out = append(out, cmds...)
	return append(out,
		scene.PathCmd{Op: scene.PathLine, X: end.X, Y: contact.Y},
		scene.PathCmd{Op: scene.PathLine, X: contact.X, Y: contact.Y},
	), shift
}

func moveMarker(elements []scene.Element, class, marker string, shift scene.Point) {
	if marker == "" || shift == (scene.Point{}) {
		return
	}
	count := 1
	if marker == "cross" {
		count = 2
	}
	for i := range min(count, len(elements)) {
		e := &elements[i]
		if e.Style.ID != "" || e.Style.Class != class {
			break
		}
		e.Translate(shift.X, shift.Y)
	}
}
