package flowchart

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

type placedVertex struct {
	proxy scene.Element
	parts []scene.Element
	band  float64
}

// A graph edge has already been routed and clipped against the proxy. Move
// only its first or last straight segment and any marker at that endpoint.
func outlineShift(at, next scene.Point, vertex placedVertex) scene.Point {
	if len(vertex.parts) == 0 || at == next {
		return scene.Point{}
	}
	horizontal := math.Abs(next.X-at.X) >= math.Abs(next.Y-at.Y)
	across, along := at.X, next.Y-at.Y
	if horizontal {
		across, along = at.Y, next.X-at.X
	}
	sign := math.Copysign(1, along)
	old := outlinePort(vertex.proxy, across, horizontal, sign)
	if math.IsInf(old, -1) {
		return scene.Point{}
	}
	port := math.Inf(-1)
	for _, part := range vertex.parts {
		port = max(port, outlinePort(part, across, horizontal, sign))
	}
	if math.IsInf(port, -1) {
		return scene.Point{}
	}
	shift := sign * min(port-old, math.Abs(along)*.4)
	if horizontal {
		return scene.Point{X: shift}
	}
	return scene.Point{Y: shift}
}

// The signed coordinate makes max select the visible outline on either side.
func outlinePort(e scene.Element, across float64, horizontal bool, sign float64) float64 {
	const tolerance = 1e-7
	if e.Kind == "polygon" {
		best := math.Inf(-1)
		last := e.Points[len(e.Points)-1]
		for _, point := range e.Points {
			a, b, start, end := last.X, point.X, last.Y, point.Y
			if horizontal {
				a, b, start, end = start, end, a, b
			}
			if across >= min(a, b)-tolerance && across <= max(a, b)+tolerance {
				if math.Abs(a-b) < tolerance {
					best = max(best, sign*start, sign*end)
				} else {
					t := min(1, max(0, (across-a)/(b-a)))
					best = max(best, sign*(start+(end-start)*t))
				}
			}
			last = point
		}
		return best
	}
	if e.Kind != "ellipse" && e.Kind != "rect" && e.Kind != "image" {
		return math.Inf(-1)
	}
	b := elementBox(e)
	center, cross, radius, span := b.y+b.h/2, b.x+b.w/2, b.h/2, b.w/2
	if horizontal {
		center, cross, radius, span = cross, center, span, radius
	}
	delta := math.Abs(across - cross)
	if delta > span+tolerance {
		return math.Inf(-1)
	}
	if e.Kind == "ellipse" {
		factor := delta / span
		radius *= math.Sqrt(max(0, 1-factor*factor))
	} else if r := min(e.R, radius, span); r > 0 {
		corner := max(0, delta-(span-r))
		radius += math.Sqrt(max(0, r*r-corner*corner)) - r
	}
	return center*sign + radius
}

type edgePlacement struct {
	start, end           scene.Point
	shiftStart, shiftEnd scene.Point
}

func (p edgePlacement) moveMarker(e scene.Element) scene.Element {
	if p.shiftStart == (scene.Point{}) && p.shiftEnd == (scene.Point{}) {
		return e
	}
	mid := elementBox(e).point(.5, .5)
	shift := p.shiftEnd
	if distance(mid, p.start) < distance(mid, p.end) {
		shift = p.shiftStart
	}
	return moveElement(e, shift)
}

func distance(a, b scene.Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

func moveElement(e scene.Element, offset scene.Point) scene.Element {
	e.X += offset.X
	e.Y += offset.Y
	for i := range e.Points {
		e.Points[i].X += offset.X
		e.Points[i].Y += offset.Y
	}
	return e
}

func mix(a, b scene.Point, t float64) scene.Point {
	return scene.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
}

func curvePath(points []scene.Point, curve string) []scene.Point {
	switch curve {
	case "basis", "cardinal", "catmullRom", "monotoneX", "monotoneY", "natural", "bumpX", "bumpY":
	default:
		return points
	}
	if len(points) < 3 {
		return points
	}
	out := make([]scene.Point, 0, len(points)*3)
	out = append(out, points[0])
	for i := 1; i < len(points)-1; i++ {
		p, c, n := points[i-1], points[i], points[i+1]
		d1, d2 := distance(p, c), distance(c, n)
		if min(d1, d2) == 0 || (p.X == c.X) == (c.X == n.X) {
			out = append(out, c)
			continue
		}
		radius := min(12, .4*d1, .4*d2)
		before, after := mix(c, p, radius/d1), mix(c, n, radius/d2)
		out = append(out, before)
		for segment := 1; segment <= 6; segment++ {
			t := float64(segment) / 6
			out = append(out, mix(mix(before, c, t), mix(c, after, t), t))
		}
	}
	return append(out, points[len(points)-1])
}

func positionEdge(e scene.Element, from, to placedVertex, curve string) (scene.Element, edgePlacement) {
	if len(e.Points) < 2 {
		return e, edgePlacement{}
	}
	last := len(e.Points) - 1
	p := edgePlacement{start: e.Points[0], end: e.Points[last]}
	p.shiftStart = outlineShift(p.start, e.Points[1], from)
	p.shiftEnd = outlineShift(p.end, e.Points[last-1], to)
	e.Points[0].X += p.shiftStart.X
	e.Points[0].Y += p.shiftStart.Y
	e.Points[last].X += p.shiftEnd.X
	e.Points[last].Y += p.shiftEnd.Y
	e.Points = curvePath(e.Points, curve)
	return e, p
}
