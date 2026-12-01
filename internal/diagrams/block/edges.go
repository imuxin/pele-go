package block

import (
	"math"
	"strconv"

	"github.com/imuxin/pele-go/scene"
)

type outline struct {
	box
	polygon []scene.Point
	ellipse bool
}

func (b *box) include(x, y, w, h float64) {
	right, bottom := max(b.x+b.w, x+w), max(b.y+b.h, y+h)
	b.x, b.y = min(b.x, x), min(b.y, y)
	b.w, b.h = right-b.x, bottom-b.y
}

func (b box) overlap(c box) float64 {
	x := max(0, min(b.x+b.w, c.x+c.w)-max(b.x, c.x))
	y := max(0, min(b.y+b.h, c.y+c.h)-max(b.y, c.y))
	return x * y
}

func (m *model) drawEdges(d, labels *scene.Drawing, bounds *box, boxes []box, opts scene.Options, size float64) {
	if len(m.edges) == 0 {
		return
	}
	nodes := make([]outline, len(boxes))
	var obstacles []int
	for i, n := range m.blocks[1:] {
		i++
		if n.shape == "space" {
			continue
		}
		nodes[i] = outline{boxes[i], blockOutline(n, boxes[i]), n.shape == "circle" || n.shape == "doublecircle"}
		if n.shape != "composite" {
			obstacles = append(obstacles, i)
		}
	}
	if len(obstacles) > 150_000/len(m.edges) {
		obstacles = nil
	}
	grouped := make(map[[2]int]int, len(m.edges))
	for _, e := range m.edges {
		grouped[[2]int{min(e.from, e.to), max(e.from, e.to)}]++
	}
	used := make(map[[2]int]int, len(grouped))
	ids := make(map[[2]int]int, len(grouped))
	var previous []box
	for _, e := range m.edges {
		pair := [2]int{min(e.from, e.to), max(e.from, e.to)}
		used[pair]++
		a, b := nodes[e.from], nodes[e.to]
		width := 2 * min(a.w, b.w, a.h, b.h) / 5
		step := min(9, width/float64(max(1, grouped[pair]-1)))
		offset := step * (float64(used[pair]-1) - float64(grouped[pair]-1)/2)
		points := linkRoute(a, b, offset, used[pair]-1, obstacles, nodes, e)
		if len(points) < 2 {
			continue
		}
		forward := [2]int{e.from, e.to}
		ids[forward]++
		id := m.blocks[e.from].id + "-" + m.blocks[e.to].id
		if k := ids[forward]; k > 1 {
			id += "-" + strconv.Itoa(k)
		}
		style := scene.Style{ID: id, Class: "pele-edge", Fill: "none", Stroke: "line", Width: 1.5}
		if e.thick {
			style.Width = 3
		}
		if e.dotted {
			style.Dash = []float64{3, 4}
		}
		d.Polyline(points, style)
		for _, p := range points {
			bounds.include(p.X-5, p.Y-5, 10, 10)
		}
		marker(d, points[0], points[1], e.start, style.Width)
		last := len(points) - 1
		marker(d, points[last], points[last-1], e.end, style.Width)
		label := labelText(opts, e.label, size, 170)
		if label.h == 0 {
			continue
		}
		l := edgeLabel(points, label.w+8, label.h+4, a.box, b.box, previous)
		if len(previous) < 256 {
			previous = append(previous, l)
		}
		bounds.include(l.x, l.y, l.w, l.h)
		labels.Rect(l.x, l.y, l.w, l.h, 3, scene.Style{Class: "pele-edge-label", Fill: "bg"})
		label.draw(labels, l.x+l.w/2, l.y+2, scene.Style{Class: "pele-edge-label-text", Fill: "fg"})
	}
}

func linkRoute(a, b outline, offset float64, occurrence int, obstacles []int, nodes []outline, e connection) []scene.Point {
	p, q := a.center(), b.center()
	if e.from == e.to {
		p.Y -= a.h / 5
		q.Y += a.h / 5
		x := a.x + a.w + 24 + 7*float64(occurrence)
		return clipped(a, b, []scene.Point{p, {X: x, Y: p.Y}, {X: x, Y: q.Y}, q})
	}
	if math.Abs(p.X-q.X) >= math.Abs(p.Y-q.Y) {
		p.Y, q.Y = p.Y+offset, q.Y+offset
	} else {
		p.X, q.X = p.X+offset, q.X+offset
	}
	if p == q {
		p.Y -= a.h / 6
		q.Y += b.h / 6
	}
	if math.Abs(p.Y-q.Y) < .001 {
		q.Y = p.Y
	}
	if math.Abs(p.X-q.X) < .001 {
		q.X = p.X
	}
	best := clipped(a, b, []scene.Point{p, q})
	if len(obstacles) == 0 {
		return best
	}
	bestCost := routeCost(best, obstacles, nodes, e)
	var alternatives [][]scene.Point
	switch {
	case p.Y == q.Y:
		top, bottom := min(a.y, b.y)-12, max(a.y+a.h, b.y+b.h)+12
		alternatives = [][]scene.Point{
			{p, {X: p.X, Y: top}, {X: q.X, Y: top}, q},
			{p, {X: p.X, Y: bottom}, {X: q.X, Y: bottom}, q},
		}
	case p.X == q.X:
		left, right := min(a.x, b.x)-12, max(a.x+a.w, b.x+b.w)+12
		alternatives = [][]scene.Point{
			{p, {X: left, Y: p.Y}, {X: left, Y: q.Y}, q},
			{p, {X: right, Y: p.Y}, {X: right, Y: q.Y}, q},
		}
	default:
		alternatives = [][]scene.Point{{p, {X: p.X, Y: q.Y}, q}, {p, {X: q.X, Y: p.Y}, q}}
		// A bend keeps the link in its grid lanes when a corner has room.
		bestCost += .5
	}
	for _, points := range alternatives {
		candidate := clipped(a, b, points)
		n := routeCost(candidate, obstacles, nodes, e)
		if n < bestCost {
			best, bestCost = candidate, n
		}
	}
	return best
}

func clipped(a, b outline, points []scene.Point) []scene.Point {
	last := len(points) - 1
	points[0] = a.intersect(points[0], points[1])
	points[last] = b.intersect(points[last], points[last-1])
	return points
}

func (b outline) intersect(from, toward scene.Point) scene.Point {
	dx, dy := toward.X-from.X, toward.Y-from.Y
	if dx == 0 && dy == 0 || b.w <= 0 || b.h <= 0 {
		return from
	}
	t := math.Inf(1)
	switch {
	case b.ellipse:
		c := b.center()
		x, y := (from.X-c.X)/(b.w/2), (from.Y-c.Y)/(b.h/2)
		u, v := dx/(b.w/2), dy/(b.h/2)
		a, z := u*u+v*v, x*u+y*v
		t = (-z + math.Sqrt(max(0, z*z-a*(x*x+y*y-1)))) / a
	case len(b.polygon) != 0:
		p := b.polygon[len(b.polygon)-1]
		for _, q := range b.polygon {
			x, y := q.X-p.X, q.Y-p.Y
			denom := dx*y - dy*x
			if denom != 0 {
				u := ((p.X-from.X)*y - (p.Y-from.Y)*x) / denom
				v := ((p.X-from.X)*dy - (p.Y-from.Y)*dx) / denom
				if u >= 0 && v >= -1e-9 && v <= 1+1e-9 {
					t = min(t, u)
				}
			}
			p = q
		}
	default:
		if dx != 0 {
			t = max((b.x-from.X)/dx, (b.x+b.w-from.X)/dx)
		}
		if dy != 0 {
			t = min(t, max((b.y-from.Y)/dy, (b.y+b.h-from.Y)/dy))
		}
	}
	if math.IsInf(t, 0) {
		return from
	}
	return scene.Point{X: from.X + t*dx, Y: from.Y + t*dy}
}

func routeCost(points []scene.Point, obstacles []int, nodes []outline, e connection) float64 {
	var blocked float64
	for _, id := range obstacles {
		if id == e.from || id == e.to {
			continue
		}
		for k, p := range points[1:] {
			if nodes[id].box.crosses(points[k], p) {
				blocked++
				break
			}
		}
	}
	return blocked
}

// Intersect the position interval of a line with the two axes of a box.
func (b box) crosses(p, q scene.Point) bool {
	lo, hi := 0.0, 1.0
	for _, axis := range [][4]float64{{p.X, q.X, b.x, b.x + b.w}, {p.Y, q.Y, b.y, b.y + b.h}} {
		start, end, left, right := axis[0], axis[1], axis[2], axis[3]
		if start == end {
			if start <= left || start >= right {
				return false
			}
			continue
		}
		x, y := (left-start)/(end-start), (right-start)/(end-start)
		lo, hi = max(lo, min(x, y)), min(hi, max(x, y))
		if lo >= hi {
			return false
		}
	}
	return true
}

func edgeLabel(points []scene.Point, w, h float64, a, b box, previous []box) box {
	var start, end scene.Point
	best := -1.0
	for i, q := range points[1:] {
		p := points[i]
		length := math.Hypot(q.X-p.X, q.Y-p.Y)
		if p.Y == q.Y && length >= w+8 {
			length += 1e6
		}
		if length > best {
			start, end, best = p, q, length
		}
	}
	var chosen box
	minCover := math.Inf(1)
	for _, side := range []float64{0, -1, 1, -2, 2} {
		for _, fraction := range []float64{.5, .35, .65} {
			x := start.X + fraction*(end.X-start.X) - w/2
			y := start.Y + fraction*(end.Y-start.Y) - h/2
			if math.Abs(end.X-start.X) >= math.Abs(end.Y-start.Y) {
				y += side * (h + 4)
			} else {
				x += side * (w + 4)
			}
			l := box{x, y, w, h}
			cover := l.overlap(a) + l.overlap(b)
			for _, other := range previous {
				cover += l.overlap(other)
			}
			if cover < minCover {
				chosen, minCover = l, cover
				if cover == 0 {
					return chosen
				}
			}
		}
	}
	return chosen
}

func marker(d *scene.Drawing, tip, toward scene.Point, kind byte, width float64) {
	dx, dy := toward.X-tip.X, toward.Y-tip.Y
	n := math.Hypot(dx, dy)
	if kind == 0 || n == 0 {
		return
	}
	dx, dy = dx/n, dy/n
	at := func(back, side float64) scene.Point {
		return scene.Point{X: tip.X + back*dx - side*dy, Y: tip.Y + back*dy + side*dx}
	}
	style := scene.Style{Class: "pele-marker", Stroke: "line", Width: width, Fill: "none"}
	switch kind {
	case '<', '>':
		style.Stroke, style.Fill = "none", "line"
		d.Polygon([]scene.Point{tip, at(8, 4), at(8, -4)}, style)
	case 'o':
		style.Fill = "bg"
		c := at(4, 0)
		d.Ellipse(c.X, c.Y, 3, 3, style)
	case 'x':
		d.Polyline([]scene.Point{at(1, -3), at(7, 3)}, style)
		d.Polyline([]scene.Point{at(1, 3), at(7, -3)}, style)
	}
}
