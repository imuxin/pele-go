package flowchart

import (
	"math"
	"slices"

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
	e.Translate(offset.X, offset.Y)
	return e
}

func positionEdge(e scene.Element, from, to placedVertex) (scene.Element, edgePlacement) {
	if e.Kind == "path" {
		return positionPathEdge(e, from, to)
	}
	if len(e.Points) < 2 {
		return e, edgePlacement{}
	}
	last := len(e.Points) - 1
	p := edgePlacement{start: e.Points[0], end: e.Points[last]}
	p.shiftStart = outlineShift(p.start, e.Points[1], from)
	p.shiftEnd = outlineShift(p.end, e.Points[last-1], to)
	if p.shiftStart == (scene.Point{}) && p.shiftEnd == (scene.Point{}) {
		return e, p
	}
	e.Points = slices.Clone(e.Points)
	e.Points[0].X += p.shiftStart.X
	e.Points[0].Y += p.shiftStart.Y
	e.Points[last].X += p.shiftEnd.X
	e.Points[last].Y += p.shiftEnd.Y
	return e, p
}

func positionPathEdge(e scene.Element, from, to placedVertex) (scene.Element, edgePlacement) {
	if len(e.Path) < 2 || e.Path[0].Op != scene.PathMove {
		return e, edgePlacement{}
	}
	last := len(e.Path) - 1
	if e.Path[last].Op == scene.PathClose {
		return e, edgePlacement{}
	}
	start := scene.Point{X: e.Path[0].X, Y: e.Path[0].Y}
	next := pathStartControl(e.Path[1], start)
	end := scene.Point{X: e.Path[last].X, Y: e.Path[last].Y}
	prev := pathEndControl(e.Path[last], scene.Point{X: e.Path[last-1].X, Y: e.Path[last-1].Y}, end)

	p := edgePlacement{start: start, end: end}
	p.shiftStart = outlineShift(start, next, from)
	p.shiftEnd = outlineShift(end, prev, to)
	if p.shiftStart == (scene.Point{}) && p.shiftEnd == (scene.Point{}) {
		return e, p
	}
	e.Path = slices.Clone(e.Path)
	e.Path[0].X += p.shiftStart.X
	e.Path[0].Y += p.shiftStart.Y
	if e.Path[1].Op == scene.PathCube {
		e.Path[1].X1 += p.shiftStart.X
		e.Path[1].Y1 += p.shiftStart.Y
	}
	e.Path[last].X += p.shiftEnd.X
	e.Path[last].Y += p.shiftEnd.Y
	if e.Path[last].Op == scene.PathCube {
		e.Path[last].X2 += p.shiftEnd.X
		e.Path[last].Y2 += p.shiftEnd.Y
	}
	return e, p
}

func pathStartControl(cmd scene.PathCmd, start scene.Point) scene.Point {
	if cmd.Op == scene.PathQuad || cmd.Op == scene.PathCube {
		if cp := (scene.Point{X: cmd.X1, Y: cmd.Y1}); cp != start {
			return cp
		}
	}
	return scene.Point{X: cmd.X, Y: cmd.Y}
}

func pathEndControl(cmd scene.PathCmd, prevPt, end scene.Point) scene.Point {
	switch cmd.Op {
	case scene.PathCube:
		if cp := (scene.Point{X: cmd.X2, Y: cmd.Y2}); cp != end {
			return cp
		}
	case scene.PathQuad:
		if cp := (scene.Point{X: cmd.X1, Y: cmd.Y1}); cp != end {
			return cp
		}
	}
	return prevPt
}
