package graph

import (
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const arrowSize = 8.0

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
	case arrow, openArrow, dot, ring, cross:
		return arrowSize
	case triangle:
		return 9
	case one, many:
		return 11
	case diamond, openDiamond:
		return 14
	case zeroOrOne, oneOrMore, zeroOrMore:
		return 18
	default:
		return 0
	}
}

func (m marker) trim() float64 {
	switch m {
	case arrow:
		return arrowSize - 1
	case triangle, diamond, openDiamond, dot, ring:
		return m.reach()
	case cross:
		return 4
	default:
		return 0
	}
}

// drawDir paints a marker whose tip sits at tip, pointing along unit vector (dx, dy).
func (m marker) drawDir(d *scene.Drawing, tip scene.Point, dx, dy float64, edge scene.Style) {
	if m == noMarker || edge.Stroke == "none" || (dx == 0 && dy == 0) {
		return
	}
	// Back vector points away from the tip along the shaft: (-dx, -dy).
	ux, uy := -dx, -dy
	at := func(back, side float64) scene.Point {
		return scene.Point{X: tip.X + ux*back - uy*side, Y: tip.Y + uy*back + ux*side}
	}
	width := edge.Width
	if !positive(width) {
		width = 1.0
	}
	style := scene.Style{Fill: "none", Stroke: edge.Stroke, Width: width, Class: edge.Class}
	stroke := func(points ...scene.Point) { d.Polyline(points, style) }
	bar := func(back float64) { stroke(at(back, -5), at(back, 5)) }
	circle := func(back, radius float64, fill, strokeColor string) {
		c := at(back, 0)
		s := style
		s.Fill = fill
		s.Stroke = strokeColor
		if strokeColor == "none" {
			s.Width = 0
		}
		d.Ellipse(c.X, c.Y, radius, radius, s)
	}
	reach := m.reach()
	switch m {
	case arrow:
		half := arrowSize * 0.42
		s := scene.Style{Fill: edge.Stroke, Stroke: "none", Class: edge.Class}
		d.Polygon([]scene.Point{tip, at(arrowSize, half), at(arrowSize, -half)}, s)
	case triangle:
		s := scene.Style{Fill: "bg", Stroke: edge.Stroke, Width: width, Class: edge.Class}
		d.Polygon([]scene.Point{tip, at(reach, 4.2), at(reach, -4.2)}, s)
	case openArrow:
		s := style
		s.RoundCap = true
		d.Polyline([]scene.Point{at(reach, 3.6), tip, at(reach, -3.6)}, s)
	case diamond, openDiamond:
		s := style
		s.Fill = edge.Stroke
		if m == openDiamond {
			s.Fill = "bg"
		}
		d.Polygon([]scene.Point{tip, at(reach/2, 4.2), at(reach, 0), at(reach/2, -4.2)}, s)
	case ring:
		circle(4, 3.5, "bg", edge.Stroke)
	case dot:
		circle(4, 3.5, edge.Stroke, "none")
	case cross:
		c := at(4, 0)
		nx, ny := -dy, dx
		const a = 3.5
		ax, ay := (dx+nx)*a, (dy+ny)*a
		bx, by := (dx-nx)*a, (dy-ny)*a
		stroke(scene.Point{X: c.X - ax, Y: c.Y - ay}, scene.Point{X: c.X + ax, Y: c.Y + ay})
		stroke(scene.Point{X: c.X - bx, Y: c.Y - by}, scene.Point{X: c.X + bx, Y: c.Y + by})
	case one:
		bar(5)
		bar(10)
	case zeroOrOne:
		bar(5)
		circle(13, 3.5, "bg", edge.Stroke)
	case many, oneOrMore, zeroOrMore:
		stroke(at(0, -6), at(10, 0), at(0, 6))
		if m == oneOrMore {
			bar(14)
		} else if m == zeroOrMore {
			circle(14, 3.5, "bg", edge.Stroke)
		}
	}
}
