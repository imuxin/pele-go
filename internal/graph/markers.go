package graph

import (
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type marker uint8

const (
	noMarker marker = iota
	arrow
	openArrow
	triangle
	diamond
	openDiamond
	ring
	dot
	cross
	one
	zeroOrOne
	many
	oneOrMore
	zeroOrMore
)

func markerOf(name string) (marker, bool) {
	name = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "_", "-")
	name, double := strings.CutPrefix(name, "double-")
	var m marker
	switch name {
	case "arrow", "closed", "closed-arrow", "arrow-point", "point", "filled-arrow", "filled-triangle", "double", "both", "bidirectional":
		m = arrow
		double = double || name == "double" || name == "both" || name == "bidirectional"
	case "open", "open-arrow", "arrow-open", "dependency", "vee":
		m = openArrow
	case "triangle", "hollow", "hollow-arrow", "hollow-triangle", "empty-triangle", "extension", "inheritance", "realization":
		m = triangle
	case "diamond", "filled-diamond", "composition":
		m = diamond
	case "open-diamond", "hollow-diamond", "empty-diamond", "aggregation", "md-parent":
		m = openDiamond
	case "circle", "open-circle", "hollow-circle", "ring", "lollipop":
		m = ring
	case "arrow-circle", "dot", "filled-circle":
		m = dot
	case "cross", "arrow-cross", "x":
		m = cross
	case "only-one", "exactly-one", "one", "||", "1":
		m = one
	case "zero-or-one", "zero-one", "optional", "o|", "|o", "0..1":
		m = zeroOrOne
	case "many", "crowfoot", "crow-foot", "crow's foot", "{", "}", "*":
		m = many
	case "one-or-more", "one-many", "one-or-many", "|{", "}|", "1..*":
		m = oneOrMore
	case "zero-or-more", "zero-many", "zero-or-many", "o{", "}o", "0..*":
		m = zeroOrMore
	}
	return m, double
}

func (m marker) reach() float64 {
	switch m {
	case arrow, openArrow, triangle, one, many:
		return 11
	case diamond, openDiamond, zeroOrOne, oneOrMore, zeroOrMore:
		return 18
	case ring, dot, cross:
		return 9
	default:
		return 0
	}
}

func (m marker) trim() float64 {
	switch m {
	case arrow, triangle, diamond, openDiamond, ring, dot, cross:
		return m.reach()
	default:
		return 0
	}
}

func (m marker) draw(d *scene.Drawing, tip, along scene.Point, edge scene.Style) {
	if m == noMarker || edge.Stroke == "none" {
		return
	}
	dist := distance(tip, along)
	if dist == 0 {
		return
	}
	ux, uy := (along.X-tip.X)/dist, (along.Y-tip.Y)/dist
	at := func(back, side float64) scene.Point {
		return scene.Point{X: tip.X + ux*back - uy*side, Y: tip.Y + uy*back + ux*side}
	}
	style := scene.Style{Fill: "none", Stroke: edge.Stroke, Width: edge.Width, Class: edge.Class}
	stroke := func(points ...scene.Point) { d.Polyline(points, style) }
	bar := func(back float64) { stroke(at(back, -5), at(back, 5)) }
	circle := func(back, radius float64, color string) {
		c := at(back, 0)
		s := style
		s.Fill = color
		d.Ellipse(c.X, c.Y, radius, radius, s)
	}
	reach := m.reach()
	switch m {
	case arrow, triangle:
		style.Fill = edge.Stroke
		if m == triangle {
			style.Fill = "bg"
		}
		d.Polygon([]scene.Point{tip, at(reach, 5), at(reach, -5)}, style)
	case openArrow:
		stroke(at(reach, 5), tip, at(reach, -5))
	case diamond, openDiamond:
		style.Fill = edge.Stroke
		if m == openDiamond {
			style.Fill = "bg"
		}
		d.Polygon([]scene.Point{tip, at(reach/2, 5), at(reach, 0), at(reach/2, -5)}, style)
	case ring:
		circle(reach/2, reach/2, "bg")
	case dot:
		circle(reach/2, reach/2, edge.Stroke)
	case cross:
		stroke(at(1, -4), at(reach, 4))
		stroke(at(1, 4), at(reach, -4))
	case one:
		bar(5)
		bar(10)
	case zeroOrOne:
		bar(5)
		circle(13, 3.5, "bg")
	case many, oneOrMore, zeroOrMore:
		stroke(at(0, -6), at(10, 0), at(0, 6))
		if m == oneOrMore {
			bar(14)
		} else if m == zeroOrMore {
			circle(14, 3.5, "bg")
		}
	}
}
