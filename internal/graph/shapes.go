package graph

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type shape string

func shapeOf(name string) shape {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "round", "rounded", "roundedrect", "rounded-rect", "rounded-rectangle", "state", "event":
		return "rounded"
	case "stadium", "terminal", "pill":
		return "stadium"
	case "circle", "circ":
		return "circle"
	case "doublecircle", "double-circle", "dbl-circ":
		return "doublecircle"
	case "ellipse", "oval", "usecaseellipse":
		return "ellipse"
	case "diamond", "diam", "decision", "question", "choice":
		return "diamond"
	case "hexagon", "hex", "prepare":
		return "hexagon"
	case "cylinder", "cyl", "db", "database", "datastore", "data-store", "lin-cyl", "disk":
		return "cylinder"
	case "subroutine", "subprocess", "subproc", "fr-rect", "framed-rectangle":
		return "subroutine"
	case "parallelogram", "lean-r", "lean-right", "lean_right", "in-out":
		return "parallelogram"
	case "inv-parallelogram", "reverse-parallelogram", "lean-l", "lean-left", "lean_left", "out-in":
		return "inv-parallelogram"
	case "trapezoid", "trapezoid-bottom", "trap-b", "priority":
		return "trapezoid"
	case "inv-trapezoid", "inv_trapezoid", "trapezoid-top", "trap-t", "manual":
		return "inv-trapezoid"
	case "asymmetric", "asym", "odd", "rect_left_inv_arrow":
		return "asymmetric"
	case "point", "start", "statestart", "state-start", "sm-circ", "small-circle", "junction", "f-circ":
		return "point"
	case "stop", "stateend", "state-end", "fr-circ", "final", "framed-circle":
		return "final"
	case "fork", "join", "forkjoin", "fork-join":
		return "fork"
	case "note", "card", "notch-rect", "notched-rectangle":
		return "note"
	case "text", "label", "labelrect":
		return "text"
	default:
		return "rect"
	}
}

func shapeStyle(s scene.Style, id, fill, stroke string) scene.Style {
	if s.ID == "" {
		s.ID = id
	}
	if s.Fill == "" {
		s.Fill = fill
	}
	if s.Stroke == "" {
		s.Stroke = stroke
	}
	if !positive(s.Width) {
		s.Width = 1.4
	}
	return s
}

func (l *layout) measureNode(n Node) vertex {
	size := l.opts.FontSize
	v := vertex{shape: shapeOf(n.Shape), title: l.text(n.Label, size, 200), note: n.Note}
	w, h := v.title.w, v.title.h+16
	addCompartment := func(lines []string) {
		block := l.label(strings.Join(lines, "\n"), size, 200, n.LiteralCompartments)
		v.compartments = append(v.compartments, block)
		w = max(w, block.w)
		h += block.h + 12
	}
	if len(n.Lines) > 0 {
		addCompartment(n.Lines)
	}
	for _, lines := range n.Compartments {
		addCompartment(lines)
	}
	v.contentW, v.contentH = max(44, w+28), max(34, h)
	blank := v.title.h == 0 && len(v.compartments) == 0
	v.w, v.h = v.shape.size(v.contentW, v.contentH, blank)
	fill, stroke := "surface", "border"
	switch v.shape {
	case "point", "fork":
		if blank {
			fill, stroke = "fg", "fg"
		}
	case "note":
		fill = "surface-alt"
	case "text":
		fill, stroke = "none", "none"
	}
	v.style = shapeStyle(n.Style, n.ID, fill, stroke)
	if n.Href != "" {
		v.style.Href = n.Href
	}
	return v
}

func (s shape) size(w, h float64, blank bool) (float64, float64) {
	switch s {
	case "stadium":
		return w + h*.65, h
	case "circle", "doublecircle", "point", "final":
		d := math.Hypot(w, h)
		switch s {
		case "point":
			if blank {
				d = 12
			}
		case "final":
			if blank {
				d = 20
			}
		case "doublecircle":
			d += 10
		}
		return d, d
	case "ellipse":
		return w * math.Sqrt2, h * math.Sqrt2
	case "diamond":
		return 2 * w, 2 * h
	case "cylinder":
		return w, h + 24
	case "hexagon", "parallelogram", "inv-parallelogram", "trapezoid", "inv-trapezoid", "asymmetric":
		return w + 2*s.slant(h), h
	case "subroutine", "note":
		return w + 20, h
	case "fork":
		if blank {
			return 58, 10
		}
	}
	return w, h
}

func (s shape) slant(height float64) float64 {
	return min(20, height*.42)
}

func (s shape) radius(b frame) float64 {
	switch s {
	case "rounded":
		return min(9, b.w/2, b.h/2)
	case "stadium":
		return min(b.w, b.h) / 2
	default:
		return 0
	}
}

func (s shape) elliptical() bool {
	return s == "ellipse" || s == "circle" || s == "doublecircle" || s == "point" || s == "final"
}

func (s shape) polygon(b frame) []scene.Point {
	l, t, r, bot := b.x, b.y, b.x+b.w, b.y+b.h
	c := b.center()
	k := s.slant(b.h)
	var points []scene.Point
	switch s {
	case "diamond":
		points = []scene.Point{{X: c.X, Y: t}, {X: r, Y: c.Y}, {X: c.X, Y: bot}, {X: l, Y: c.Y}}
	case "hexagon":
		points = []scene.Point{{X: l + k, Y: t}, {X: r - k, Y: t}, {X: r, Y: c.Y}, {X: r - k, Y: bot}, {X: l + k, Y: bot}, {X: l, Y: c.Y}}
	case "parallelogram":
		points = []scene.Point{{X: l + k, Y: t}, {X: r, Y: t}, {X: r - k, Y: bot}, {X: l, Y: bot}}
	case "inv-parallelogram":
		points = []scene.Point{{X: l, Y: t}, {X: r - k, Y: t}, {X: r, Y: bot}, {X: l + k, Y: bot}}
	case "trapezoid":
		points = []scene.Point{{X: l + k, Y: t}, {X: r - k, Y: t}, {X: r, Y: bot}, {X: l, Y: bot}}
	case "inv-trapezoid":
		points = []scene.Point{{X: l, Y: t}, {X: r, Y: t}, {X: r - k, Y: bot}, {X: l + k, Y: bot}}
	case "asymmetric":
		points = []scene.Point{{X: l, Y: t}, {X: r, Y: t}, {X: r, Y: bot}, {X: l, Y: bot}, {X: l + k, Y: c.Y}}
	case "note":
		points = []scene.Point{{X: l, Y: t}, {X: r - 12, Y: t}, {X: r, Y: t + 12}, {X: r, Y: bot}, {X: l, Y: bot}}
	case "cylinder":
		k := cylinderRadius(b)
		points = append(cylinderArc(b, t+k, false), cylinderArc(b, bot-k, true)...)
	}
	return points
}

func cylinderRadius(b frame) float64 { return min(12, b.h/5) }

// Sample the two halves so every backend draws and clips the same outline.
func cylinderArc(b frame, y float64, lower bool) []scene.Point {
	const steps = 14
	points := make([]scene.Point, steps+1)
	for i := range points {
		a := math.Pi * float64(i) / steps
		if !lower {
			a += math.Pi
		}
		points[i] = scene.Point{X: b.x + b.w/2*(1+math.Cos(a)), Y: y + cylinderRadius(b)*math.Sin(a)}
	}
	return points
}

// clip moves an orthogonal port from its bounding box onto the visible outline.
func (v vertex) clip(p, outside scene.Point) scene.Point {
	horizontal := p.Y == outside.Y
	fixed, along, outward := p.X, p.Y, outside.Y
	if horizontal {
		fixed, along, outward = p.Y, p.X, outside.X
	}
	c := v.center()
	center, radius, span := c.Y, v.h/2, v.w/2
	if horizontal {
		center, radius, span = c.X, v.w/2, v.h/2
	}
	sign := math.Copysign(1, outward-center)
	switch {
	case v.shape.elliptical():
		delta := math.Abs(fixed - c.X)
		if horizontal {
			delta = math.Abs(fixed - c.Y)
		}
		along = center + sign*radius*math.Sqrt(max(0, 1-(delta/span)*(delta/span)))
	default:
		if polygon := v.shape.polygon(v.frame); len(polygon) > 0 {
			along = polygonPort(polygon, fixed, horizontal, sign, along)
		} else if r := v.shape.radius(v.frame); r > 0 {
			crossCenter := c.X
			if horizontal {
				crossCenter = c.Y
			}
			delta := max(0, math.Abs(fixed-crossCenter)-(span-r))
			along = center + sign*(radius-r+math.Sqrt(max(0, r*r-delta*delta)))
		}
	}
	if horizontal {
		p.X = along
	} else {
		p.Y = along
	}
	return p
}

func polygonPort(points []scene.Point, fixed float64, horizontal bool, sign, fallback float64) float64 {
	best := math.Inf(-1)
	a := points[len(points)-1]
	for _, b := range points {
		x1, x2, y1, y2 := a.X, b.X, a.Y, b.Y
		if horizontal {
			x1, x2, y1, y2 = y1, y2, x1, x2
		}
		if fixed >= min(x1, x2) && fixed <= max(x1, x2) {
			if x1 == x2 {
				best = max(best, y1*sign, y2*sign)
			} else {
				best = max(best, sign*(y1+(y2-y1)*(fixed-x1)/(x2-x1)))
			}
		}
		a = b
	}
	if math.IsInf(best, -1) {
		return fallback
	}
	return best * sign
}

func (v vertex) draw(d *scene.Drawing) {
	c := v.center()
	line := scene.Style{Fill: "none", Stroke: v.style.Stroke, Width: v.style.Width}
	switch {
	case v.shape.elliptical():
		d.Ellipse(c.X, c.Y, v.w/2, v.h/2, v.style)
	default:
		if points := v.shape.polygon(v.frame); len(points) > 0 {
			d.Polygon(points, v.style)
		} else {
			d.Rect(v.x, v.y, v.w, v.h, v.shape.radius(v.frame), v.style)
		}
	}
	switch v.shape {
	case "doublecircle":
		d.Ellipse(c.X, c.Y, v.w/2-4, v.h/2-4, line)
	case "final":
		inner := line
		inner.Fill = line.Stroke
		if v.title.h > 0 {
			inner.Fill = "none"
		}
		d.Ellipse(c.X, c.Y, v.w/2-4, v.h/2-4, inner)
	case "cylinder":
		d.Polyline(cylinderArc(v.frame, v.y+cylinderRadius(v.frame), true), line)
	case "subroutine":
		for _, x := range []float64{v.x + 8, v.x + v.w - 8} {
			d.Polyline([]scene.Point{{X: x, Y: v.y}, {X: x, Y: v.y + v.h}}, line)
		}
	case "note":
		x, y := v.x+v.w-12, v.y+12
		d.Polyline([]scene.Point{{X: x, Y: v.y}, {X: x, Y: y}, {X: x + 12, Y: y}}, line)
	}
	textStyle := scene.Style{Fill: "fg", Class: v.style.Class}
	titleStyle := textStyle
	if v.note != "" {
		titleStyle.ID, titleStyle.Href, titleStyle.Internal = v.style.ID, v.note, true
	}
	if len(v.compartments) == 0 {
		v.title.draw(d, c.X, c.Y-v.title.h/2, "middle", titleStyle)
		return
	}
	y := c.Y - v.contentH/2 + 8
	v.title.draw(d, c.X, y, "middle", titleStyle)
	y += v.title.h + 8
	for _, section := range v.compartments {
		left := v.clip(scene.Point{X: v.x, Y: y}, scene.Point{X: v.x - 1, Y: y})
		right := v.clip(scene.Point{X: v.x + v.w, Y: y}, scene.Point{X: v.x + v.w + 1, Y: y})
		d.Polyline([]scene.Point{left, right}, line)
		section.draw(d, c.X-v.contentW/2+14, y+6, "start", textStyle)
		y += section.h + 12
	}
}
