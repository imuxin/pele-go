package railroad

import (
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

type painter struct {
	*metrics
	drawing *scene.Drawing
}

func (p painter) draw(b box, x, y float64) {
	switch b.kind {
	case sequence:
		if b.folded {
			p.folded(b, x, y)
			return
		}
		for i, child := range b.children {
			if i > 0 {
				p.horizontal(x, x+p.gap, y)
				x += p.gap
			}
			p.draw(child, x, y)
			x += child.width
		}
	case choice:
		p.choice(b, x, y)
	case optional:
		p.bypass(b, x, y)
	case repetition:
		p.loop(b, x, y)
	default:
		p.leaf(b, x, y)
	}
}

func (p painter) choice(b box, x, y float64) {
	right := x + b.width
	entry, exit := x+p.turn, right-p.turn
	branchY := y
	for i, child := range b.children {
		if i > 0 {
			branchY += p.branchGap(b.children[i-1], child)
		}
		left := x + (b.width-child.width)/2
		end := left + child.width
		switch {
		case i == 0:
			p.horizontal(x, left, y)
			p.horizontal(end, right, y)
		case i == len(b.children)-1:
			p.route(point(x, y), point(entry, y), point(entry, branchY), point(left, branchY))
			p.route(point(end, branchY), point(exit, branchY), point(exit, y), point(right, y))
		default:
			p.route(point(entry, branchY-p.turn), point(entry, branchY), point(left, branchY))
			p.route(point(end, branchY), point(exit, branchY), point(exit, branchY-p.turn))
		}
		p.draw(child, left, branchY)
	}
}

func (p painter) bypass(b box, x, y float64) {
	child := b.children[0]
	left, right := x+2*p.turn, x+b.width
	top := y - b.reach
	p.horizontal(x, left, y)
	p.horizontal(left+child.width, right, y)
	p.route(point(x, y), point(x+p.turn, y), point(x+p.turn, top),
		point(right-p.turn, top), point(right-p.turn, y), point(right, y))
	p.draw(child, left, y)
}

func (p painter) loop(b box, x, y float64) {
	child := b.children[0]
	left, right := x+(b.width-child.width)/2, x+b.width
	bottom, middle := y+b.reach, x+b.width/2
	p.horizontal(x, left, y)
	p.horizontal(left+child.width, right, y)
	p.route(point(right-p.turn, y), point(right, y), point(right, bottom),
		point(x, bottom), point(x, y), point(x+p.turn, y))
	p.arrow(middle-arrowSize/2, bottom, -1, arrowSize)
	if b.label != "" {
		p.drawing.Label(middle, bottom+countSize+3, b.label, countSize, "middle", scene.Style{Fill: "muted", Class: "pele-edge-label pele-count"})
	}
	p.draw(child, left, y)
}

func (p painter) folded(b box, x, y float64) {
	start, right := x+2*p.turn, x+b.width
	p.horizontal(x, start, y)
	rowY := y
	for i, row := range b.children {
		p.draw(row, start, rowY)
		end := start + row.width
		if i == len(b.children)-1 {
			// The final rail runs outside the returns between consecutive rows.
			p.route(point(end, rowY), point(right-p.turn, rowY), point(right-p.turn, y), point(right, y))
			break
		}
		gap := p.rowGap()
		mid := rowY + row.down + gap/2
		nextY := rowY + row.down + gap + b.children[i+1].up
		p.route(point(end, rowY), point(right-2*p.turn, rowY), point(right-2*p.turn, mid),
			point(x+p.turn, mid), point(x+p.turn, nextY), point(start, nextY))
		p.arrow(start, nextY, 1, min(arrowSize, p.turn))
		rowY = nextY
	}
}

func (p painter) leaf(b box, x, y float64) {
	style := scene.Style{Fill: "bg", Stroke: "border", Width: p.stroke, ID: b.id}
	radius := min(b.up, 4)
	switch b.kind {
	case terminal:
		style.Fill, style.Class, radius = "surface", "pele-node pele-terminal", b.up
	case reference:
		style.Class = "pele-node pele-nonterminal"
	case special:
		style.Class = "pele-node pele-special"
		style.Dash = []float64{4, 3}
	}
	p.drawing.Rect(x, y-b.up, b.width, b.up+b.down, radius, style)
	p.drawing.Label(x+b.width/2, y+p.size*0.35, b.label, p.size, "middle", scene.Style{})
}

func (p painter) arrow(tip, y, direction, size float64) {
	tail := tip - direction*size
	p.drawing.Polygon([]scene.Point{point(tip, y), point(tail, y-size/2), point(tail, y+size/2)},
		scene.Style{Fill: "line", Stroke: "none", Class: "pele-marker"})
}

func (p painter) horizontal(start, end, y float64) {
	if start < end {
		p.route(point(start, y), point(end, y))
	}
}

func (p painter) route(points ...scene.Point) {
	points = slices.Compact(points)
	if len(points) < 2 {
		return
	}
	if len(points) > 2 && p.arc > 0 {
		points = roundedTurns(points, p.arc)
	}
	p.drawing.Polyline(points, scene.Style{Stroke: "line", Width: p.stroke, Class: "pele-edge pele-track"})
}

// Sample each quarter turn for backends that draw only straight segments.
func roundedTurns(points []scene.Point, radius float64) []scene.Point {
	route := make([]scene.Point, 0, 3*len(points)-4)
	route = append(route, points[0])
	for i := 1; i < len(points)-1; i++ {
		a, c, b := points[i-1], points[i], points[i+1]
		if a.X == b.X || a.Y == b.Y {
			route = append(route, c)
			continue
		}
		in, out := distance(a, c), distance(c, b)
		r := min(radius, in/2, out/2)
		before := towards(c, a, r/in)
		after := towards(c, b, r/out)
		middle := towards(c, point((before.X+after.X)/2, (before.Y+after.Y)/2), 2-math.Sqrt2)
		route = append(route, before, middle, after)
	}
	return append(route, points[len(points)-1])
}

func point(x, y float64) scene.Point { return scene.Point{X: x, Y: y} }

func distance(a, b scene.Point) float64 { return math.Abs(b.X-a.X) + math.Abs(b.Y-a.Y) }

func towards(a, b scene.Point, fraction float64) scene.Point {
	return point(a.X+(b.X-a.X)*fraction, a.Y+(b.Y-a.Y)*fraction)
}
