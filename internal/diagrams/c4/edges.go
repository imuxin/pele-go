package c4

import (
	"math"
	"strconv"

	"github.com/imuxin/pele-go/scene"
)

func (b *box) include(x, y, w, h float64) {
	right, bottom := max(b.x+b.w, x+w), max(b.y+b.h, y+h)
	b.x, b.y = min(b.x, x), min(b.y, y)
	b.w, b.h = right-b.x, bottom-b.y
}

func (p panel) port(horizontal bool, side, offset float64) scene.Point {
	c := p.center()
	if horizontal {
		y := c.Y + offset
		if p.form == "person" {
			y = max(y, p.y+36)
		}
		x := p.w / 2
		if p.form == "queue" {
			x -= 16 * (1 - ellipsePart(offset, p.h/2))
		}
		return scene.Point{X: c.X + side*x, Y: y}
	}
	y := p.h / 2
	switch p.form {
	case "cylinder":
		y -= 12 * (1 - ellipsePart(offset, p.w/2))
	case "person":
		if side < 0 {
			y -= 18 * (1 - ellipsePart(offset, 18))
		}
	}
	return scene.Point{X: c.X + offset, Y: c.Y + side*y}
}

func ellipsePart(offset, radius float64) float64 {
	return math.Sqrt(max(0, 1-(offset/radius)*(offset/radius)))
}

// Route from facing sides through the gap between nodes, or from a shared
// side around their boxes. Deliberate bends keep ports perpendicular.
func alongAxis(a, b panel, horizontal bool, offset float64) []scene.Point {
	start, end := a.center(), b.center()
	xa, xb, wa, wb := start.X, end.X, a.w, b.w
	if !horizontal {
		xa, xb, wa, wb = start.Y, end.Y, a.h, b.h
	}
	sign := math.Copysign(1, xb-xa)
	if math.Abs(xb-xa) > (wa+wb)/2 {
		p, q := a.port(horizontal, sign, offset*sign), b.port(horizontal, -sign, offset*sign)
		if horizontal {
			x := (p.X + q.X) / 2
			return []scene.Point{p, {X: x, Y: p.Y}, {X: x, Y: q.Y}, q}
		}
		y := (p.Y + q.Y) / 2
		return []scene.Point{p, {X: p.X, Y: y}, {X: q.X, Y: y}, q}
	}
	return around(a, b, horizontal, sign, offset)
}

func around(a, b panel, horizontal bool, side, offset float64) []scene.Point {
	p, q := a.port(horizontal, side, offset), b.port(horizontal, side, offset)
	const reach = 24
	if horizontal {
		x := max(p.X, q.X) + reach
		if side < 0 {
			x = min(p.X, q.X) - reach
		}
		return []scene.Point{p, {X: x, Y: p.Y}, {X: x, Y: q.Y}, q}
	}
	y := max(p.Y, q.Y) + reach
	if side < 0 {
		y = min(p.Y, q.Y) - reach
	}
	return []scene.Point{p, {X: p.X, Y: y}, {X: q.X, Y: y}, q}
}

func route(a, b panel, same bool, offset float64, obstacles []int, panels []panel, r relation) []scene.Point {
	if same {
		p, q := a.port(true, 1, -8), a.port(true, 1, 8)
		x := p.X + 34
		return []scene.Point{p, {X: x, Y: p.Y}, {X: x, Y: q.Y}, q}
	}
	s, t := a.center(), b.center()
	horizontal := math.Abs(s.X-t.X) >= math.Abs(s.Y-t.Y)
	if s.X != t.X && s.Y != t.Y {
		switch r.kind {
		case "up", "down":
			horizontal = false
		case "left", "right":
			horizontal = true
		}
	}
	best := alongAxis(a, b, horizontal, offset)
	hits := crossings(best, obstacles, panels, r)
	if hits == 0 {
		return compact(best)
	}
	preferredSide := -1.0
	if offset < 0 || offset > 0 && (s.X > t.X || s.X == t.X && s.Y > t.Y) {
		preferredSide = 1
	}
	alternatives := [][]scene.Point{
		alongAxis(a, b, !horizontal, offset),
		around(a, b, !horizontal, preferredSide, offset), around(a, b, !horizontal, -preferredSide, offset),
		around(a, b, horizontal, preferredSide, offset), around(a, b, horizontal, -preferredSide, offset),
	}
	for _, candidate := range alternatives {
		if n := crossings(candidate, obstacles, panels, r); n < hits {
			best, hits = candidate, n
			if hits == 0 {
				break
			}
		}
	}
	return compact(best)
}

func crossings(points []scene.Point, obstacles []int, panels []panel, r relation) int {
	var count int
	for _, id := range obstacles {
		if id == r.from || id == r.to {
			continue
		}
		b := panels[id].box
		for i, p := range points[1:] {
			q := points[i]
			if max(p.X, q.X) > b.x && min(p.X, q.X) < b.x+b.w && max(p.Y, q.Y) > b.y && min(p.Y, q.Y) < b.y+b.h {
				count++
				break
			}
		}
	}
	return count
}

func compact(points []scene.Point) []scene.Point {
	out := points[:0]
	for _, p := range points {
		n := len(out)
		if n > 0 && out[n-1] == p {
			continue
		}
		if n >= 2 {
			a, b := out[n-2], out[n-1]
			if a.X == b.X && b.X == p.X && (b.Y-a.Y)*(p.Y-b.Y) >= 0 || a.Y == b.Y && b.Y == p.Y && (b.X-a.X)*(p.X-b.X) >= 0 {
				out[n-1] = p
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

func (m *model) drawRelations(d, labels *scene.Drawing, bounds *box, panels []panel, order []int, opts scene.Options, size float64) {
	var obstacles []int
	for _, p := range order {
		obstacles = append(obstacles, panels[p].shapes...)
	}
	// Keep work proportional to the input when the diagram is dense.
	if len(m.relations) > 0 && len(obstacles) > 150_000/len(m.relations) {
		obstacles = nil
	}
	pairs := make(map[[2]int]bool, len(m.relations))
	for _, r := range m.relations {
		pairs[[2]int{r.from, r.to}] = true
	}
	previousLabels := make([]box, 0, min(len(m.relations), 256))
	for i, rel := range m.relations {
		a, b := panels[rel.from], panels[rel.to]
		if a.w == 0 || b.w == 0 {
			continue
		}
		shift := 0.0
		if pairs[[2]int{rel.to, rel.from}] {
			shift = 7
		}
		points := route(a, b, rel.from == rel.to, shift, obstacles, panels, rel)
		if len(points) < 2 {
			continue
		}
		id := m.elements[rel.from].alias + "-" + m.elements[rel.to].alias
		stroke := paint(rel.fields["lineColor"], "line")
		d.Polyline(points, scene.Style{Class: "pele-edge", ID: id, Fill: "none", Stroke: stroke, Width: 1.5})
		for _, p := range points {
			bounds.include(p.X-5, p.Y-5, 10, 10)
		}
		if rel.kind == "both" || rel.kind == "back" {
			drawArrow(d, points[0], points[1], stroke)
		}
		if rel.kind != "back" {
			n := len(points)
			drawArrow(d, points[n-1], points[n-2], stroke)
		}
		name := rel.fields["label"]
		if m.header == "C4Dynamic" {
			name = strconv.Itoa(i+1) + ": " + name
		}
		label := wrapText(opts, name, size, 118)
		tech := wrapText(opts, bracket(rel.fields["techn"]), size*.88, 118)
		w, h := max(label.w, tech.w)+10, label.h+tech.h+6
		rawLink := rel.fields["link"]
		if h == 6 && rawLink == "" {
			continue
		}
		at := labelPosition(points, w, h, rel, a.box, b.box, previousLabels)
		if len(previousLabels) < 256 {
			previousLabels = append(previousLabels, at)
		}
		bounds.include(at.x, at.y, at.w, at.h)
		href := opts.Resources.Link(rawLink)
		if h == 6 && href == "" {
			continue
		}
		labels.Rect(at.x, at.y, at.w, at.h, 3, scene.Style{Class: "pele-edge-label", Fill: "bg"})
		style := scene.Style{Class: "pele-edge-label-text", Fill: paint(rel.fields["textColor"], "fg")}
		label.draw(labels, at.x+w/2, at.y+3, "middle", style)
		tech.draw(labels, at.x+w/2, at.y+3+label.h, "middle", style)
		drawLink(labels, at, id, href)
	}
}

func labelPosition(points []scene.Point, w, h float64, rel relation, a, b box, labels []box) box {
	var start, end scene.Point
	best := -1.0
	for i, p := range points[1:] {
		q := points[i]
		length := math.Abs(p.X-q.X) + math.Abs(p.Y-q.Y)
		if p.Y == q.Y && length >= w+10 {
			length += 1e6
		}
		if length > best {
			best, start, end = length, p, q
		}
	}
	dx := float64(max(-2000, min(2000, integer(rel.fields["offsetX"]))))
	dy := float64(max(-2000, min(2000, integer(rel.fields["offsetY"]))))
	var chosen box
	minCover := math.Inf(1)
	for _, offset := range []float64{1, 0} {
		for _, fraction := range []float64{.5, .35, .65, .2, .8} {
			x := start.X + fraction*(end.X-start.X) - w/2 + offset*dx
			y := start.Y + fraction*(end.Y-start.Y) - h/2 + offset*dy
			candidate := box{x, y, w, h}
			cover := candidate.overlap(a) + candidate.overlap(b)
			for _, other := range labels {
				cover += candidate.overlap(other)
			}
			if cover < minCover {
				chosen, minCover = candidate, cover
				if cover == 0 {
					return chosen
				}
			}
		}
	}
	return chosen
}

func (a box) overlap(b box) float64 {
	x := max(0, min(a.x+a.w, b.x+b.w)-max(a.x, b.x))
	y := max(0, min(a.y+a.h, b.y+b.h)-max(a.y, b.y))
	return x * y
}

func drawArrow(d *scene.Drawing, tip, toward scene.Point, stroke string) {
	dx, dy := toward.X-tip.X, toward.Y-tip.Y
	n := math.Hypot(dx, dy)
	if n == 0 || stroke == "none" {
		return
	}
	dx, dy = dx/n, dy/n
	d.Polygon([]scene.Point{
		tip, {X: tip.X + 8*dx - 4*dy, Y: tip.Y + 8*dy + 4*dx}, {X: tip.X + 8*dx + 4*dy, Y: tip.Y + 8*dy - 4*dx},
	}, scene.Style{Class: "pele-marker", Fill: stroke})
}
