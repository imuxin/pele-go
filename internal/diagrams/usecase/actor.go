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
		if e.Kind == "polyline" && e.Style.ID != "" {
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
		path := &d.Elements[i]
		if actor, ok := actors[edge.From]; ok {
			path.Points, _ = actor.connect(path.Points)
		}
		if actor, ok := actors[edge.To]; ok {
			slices.Reverse(path.Points)
			points, shift := actor.connect(path.Points)
			slices.Reverse(points)
			path.Points = points
			moveMarker(d.Elements[i+1:], path.Style.Class, edge.End, shift)
		}
	}
}

func (a actorPlacement) connect(path []scene.Point) ([]scene.Point, scene.Point) {
	if len(path) < 2 || path[0].Y != path[1].Y || path[0].X == path[1].X {
		return path, scene.Point{}
	}
	outside := math.Copysign(1, path[1].X-path[0].X)
	reach, height := 11*a.unit, 18*a.unit
	if a.awesome {
		reach, height = 12*a.unit, 35*a.unit
	}
	shift := scene.Point{X: outside * (reach - a.box.W/2), Y: a.y + height - path[0].Y}
	contact := scene.Point{X: path[0].X + shift.X, Y: path[0].Y + shift.Y}
	if shift.Y == 0 {
		path[0] = contact
		return path, shift
	}
	points := make([]scene.Point, 0, len(path)+2)
	points = append(points, contact, scene.Point{X: path[0].X, Y: contact.Y})
	return append(points, path...), shift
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
		if e.Kind == "ellipse" {
			e.X += shift.X
			e.Y += shift.Y
		}
		for j := range e.Points {
			e.Points[j].X += shift.X
			e.Points[j].Y += shift.Y
		}
	}
}
