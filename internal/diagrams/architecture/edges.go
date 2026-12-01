package architecture

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

const stub = 12

type extent struct{ left, top, right, bottom float64 }

func (b *extent) include(x, y, w, h float64) {
	b.left, b.top = min(b.left, x), min(b.top, y)
	b.right, b.bottom = max(b.right, x+w), max(b.bottom, y+h)
}

type port struct {
	point, normal, junction scene.Point
	box                     box
	wire                    bool
}

func (m *model) port(places []placementBox, end endpoint) port {
	it, placement := m.items[end.item], places[end.item]
	n := step(end.side)
	center := placement.center()
	p := port{point: center, normal: scene.Point{X: float64(n.x), Y: float64(n.y)}, box: placement.box}
	p.box.h = placement.height
	if it.kind == junction {
		p.box = box{center.X - junctionRadius, center.Y - junctionRadius, 2 * junctionRadius, 2 * junctionRadius}
	}
	if end.group && it.parent != 0 {
		p.box = places[it.parent].box
		p.wire, p.junction = it.kind == junction, center
	}
	switch end.side {
	case 'L':
		p.point.X = p.box.x
	case 'R':
		p.point.X = p.box.x + p.box.w
	case 'T':
		p.point.Y = p.box.y
	case 'B':
		p.point.Y = p.box.y + p.box.h
	}
	return p
}

func (p port) outside(distance float64) scene.Point {
	return scene.Point{X: p.point.X + distance*p.normal.X, Y: p.point.Y + distance*p.normal.Y}
}

func (p port) faces(point scene.Point) bool {
	return (point.X-p.point.X)*p.normal.X+(point.Y-p.point.Y)*p.normal.Y > 0
}

func route(a, b port) []scene.Point {
	s, t := a.point, b.point
	u, v := a.outside(stub), b.outside(stub)
	horizontal := a.normal.X != 0
	if horizontal != (b.normal.X != 0) {
		turn := scene.Point{X: s.X, Y: t.Y}
		if horizontal {
			turn = scene.Point{X: t.X, Y: s.Y}
		}
		if a.faces(turn) && b.faces(turn) {
			return []scene.Point{s, turn, t}
		}
		if horizontal {
			turn = scene.Point{X: u.X, Y: v.Y}
		} else {
			turn = scene.Point{X: v.X, Y: u.Y}
		}
		return []scene.Point{s, u, turn, v, t}
	}
	if a.faces(t) && b.faces(s) {
		if horizontal {
			x := (s.X + t.X) / 2
			return []scene.Point{s, {X: x, Y: s.Y}, {X: x, Y: t.Y}, t}
		}
		y := (s.Y + t.Y) / 2
		return []scene.Point{s, {X: s.X, Y: y}, {X: t.X, Y: y}, t}
	}
	if a.normal == b.normal {
		if horizontal && s.Y != t.Y {
			x := math.Max(u.X, v.X)
			if a.normal.X < 0 {
				x = math.Min(u.X, v.X)
			}
			return []scene.Point{s, {X: x, Y: s.Y}, {X: x, Y: t.Y}, t}
		}
		if !horizontal && s.X != t.X {
			y := math.Max(u.Y, v.Y)
			if a.normal.Y < 0 {
				y = math.Min(u.Y, v.Y)
			}
			return []scene.Point{s, {X: s.X, Y: y}, {X: t.X, Y: y}, t}
		}
	}
	// Take the gap between the boxes, or the outside of both when they overlap.
	if horizontal {
		y := lane(a.box.y, a.box.y+a.box.h, b.box.y, b.box.y+b.box.h)
		return []scene.Point{s, u, {X: u.X, Y: y}, {X: v.X, Y: y}, v, t}
	}
	x := lane(a.box.x, a.box.x+a.box.w, b.box.x, b.box.x+b.box.w)
	return []scene.Point{s, u, {X: x, Y: u.Y}, {X: x, Y: v.Y}, v, t}
}

func lane(a0, a1, b0, b1 float64) float64 {
	if a1+stub <= b0 {
		return (a1 + b0) / 2
	}
	if b1+stub <= a0 {
		return (b1 + a0) / 2
	}
	return max(a1, b1) + stub
}

func simplify(points []scene.Point) []scene.Point {
	out := points[:0]
	for _, p := range points {
		n := len(out)
		if n != 0 && out[n-1] == p {
			continue
		}
		if n >= 2 {
			a, b := out[n-2], out[n-1]
			if (a.X == p.X && b.X == p.X && (b.Y-a.Y)*(p.Y-b.Y) >= 0) ||
				(a.Y == p.Y && b.Y == p.Y && (b.X-a.X)*(p.X-b.X) >= 0) {
				out[n-1] = p
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

func (m *model) drawEdge(d, labels *scene.Drawing, bounds *extent, places []placementBox, e edge, opts scene.Options, size float64) {
	a, b := m.port(places, e.from), m.port(places, e.to)
	if a.point == b.point && a.normal == b.normal {
		spread := min(8, min(a.box.w, a.box.h)/3)
		a.point.X, b.point.X = a.point.X-spread*a.normal.Y, b.point.X+spread*a.normal.Y
		a.point.Y, b.point.Y = a.point.Y-spread*a.normal.X, b.point.Y+spread*a.normal.X
	}
	points := route(a, b)
	if a.wire {
		points = append([]scene.Point{a.junction}, points...)
	}
	if b.wire {
		points = append(points, b.junction)
	}
	points = simplify(points)
	if len(points) < 2 {
		return
	}
	id := m.items[e.from.item].id + "-" + m.items[e.to.item].id
	style := scene.Style{ID: id, Class: "pele-edge", Stroke: "line", Width: 1.5, Fill: "none"}
	for _, p := range points {
		bounds.include(p.X-5, p.Y-5, 10, 10)
	}
	d.Polyline(points, style)
	if e.from.arrow {
		drawArrow(d, a)
	}
	if e.to.arrow {
		drawArrow(d, b)
	}
	l := measureLabel(opts, e.label, size, 160)
	if l.h == 0 {
		return
	}
	best, length := 1, -1.0
	for i := 1; i < len(points); i++ {
		p, q := points[i-1], points[i]
		weight := math.Abs(q.X-p.X) + math.Abs(q.Y-p.Y)
		if p.Y == q.Y && weight >= l.w+8 {
			weight += 1e6
		}
		if weight > length {
			best, length = i, weight
		}
	}
	p, q := points[best-1], points[best]
	x, y := (p.X+q.X)/2, (p.Y+q.Y)/2
	if p.X == q.X {
		x += l.w/2 + 5
	}
	labelBox := box{x - l.w/2 - 4, y - l.h/2 - 2, l.w + 8, l.h + 4}
	bounds.include(labelBox.x, labelBox.y, labelBox.w, labelBox.h)
	labels.Rect(labelBox.x, labelBox.y, labelBox.w, labelBox.h, 3, scene.Style{Fill: "bg", Class: "pele-edge-label"})
	l.draw(labels, x, y-l.h/2, "middle", scene.Style{Fill: "fg", Class: "pele-edge-label-text"})
}

func drawArrow(d *scene.Drawing, p port) {
	base := p.outside(8)
	x, y := 4*p.normal.Y, 4*p.normal.X
	d.Polygon([]scene.Point{p.point, {X: base.X - x, Y: base.Y - y}, {X: base.X + x, Y: base.Y + y}}, scene.Style{Class: "pele-marker", Fill: "line"})
}
