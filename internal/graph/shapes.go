package graph

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	shapePadX       = 18.0
	shapePadY       = 12.0
	shapeCornerKeep = 12.0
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
		s.Width = 1.0
	}
	return s
}

func (l *layout) measureNode(n Node) vertex {
	size := l.opts.FontSize
	v := vertex{shape: shapeOf(n.Shape), title: l.text(n.Label, size, 200), note: n.Note}
	w, h := v.title.w, v.title.h
	table := (l.style == ClassDocument || l.style == EntityDocument) && v.shape == "rect"
	addCompartment := func(lines []string) {
		font := size
		if table {
			font = math.Round(size * .875)
		}
		block := l.label(strings.Join(lines, "\n"), font, 200, n.LiteralCompartments)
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
	v.contentW = max(48, w+2*shapePadX)
	if len(v.compartments) > 0 {
		v.contentH = max(38, h+16)
	} else {
		v.contentH = max(38, h+2*shapePadY)
	}
	blank := v.title.h == 0 && len(v.compartments) == 0
	v.w, v.h = v.shape.size(v.contentW, v.contentH, blank)
	if table {
		v.measureTable(l.style, w)
	} else if l.style != 0 && len(v.compartments) == 0 {
		v.measureDocumentShape(w, h, blank)
	}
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
	if l.style != 0 && n.Style.Width == 0 {
		v.style.Width = .75
	}
	if n.Href != "" {
		v.style.Href = n.Href
	}
	return v
}

func (v *vertex) measureDocumentShape(w, h float64, blank bool) {
	width, height := max(60, w+40), h+20
	switch v.shape {
	case "rect", "rounded", "stadium", "subroutine":
		v.w, v.h = width, height
	case "cylinder":
		v.contentH = height
		v.w, v.h = width, height+14
	case "diamond":
		// A square diamond must contain the entire multiline label.
		side := max(64, w+64, w+h+12)
		v.w, v.h = side, side
	case "circle", "doublecircle":
		side := math.Ceil(math.Hypot(width, height)) + 8
		if v.shape == "doublecircle" {
			side += 12
		}
		v.w, v.h = side, side
	case "point", "final":
		if blank {
			v.w, v.h = 28, 28
		}
	case "parallelogram", "inv-parallelogram":
		v.w, v.h = width+8, height
	case "hexagon", "trapezoid", "inv-trapezoid":
		v.w, v.h = width+20, height
	case "asymmetric":
		v.w, v.h = width+12, height
	}
}

func (v *vertex) measureTable(style DocumentStyle, w float64) {
	row, minWidth := 20.0, 120.0
	v.headerH = max(32, v.title.h+14)
	if style == EntityDocument {
		row, minWidth = 22, 140
		v.headerH = max(34, v.headerH)
	}
	v.w, v.h = max(minWidth, w+24), v.headerH
	for i := range v.compartments {
		b := &v.compartments[i]
		b.h = max(b.h, row*float64(len(b.lines)))
		v.h += b.h
		if style == ClassDocument {
			v.h += 8
		}
	}
	if style == EntityDocument && len(v.compartments) == 0 {
		v.h += row
	}
}

func (s shape) size(w, h float64, blank bool) (float64, float64) {
	switch s {
	case "stadium":
		return w + h*.5, h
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
		return w + 16, h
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
		return min(12, b.w/2, b.h/2)
	case "stadium":
		return min(b.w, b.h) / 2
	default:
		return 0
	}
}

func (s shape) usesThemeRadius() bool {
	return s == "rect" || s == "subroutine"
}

func (s shape) elliptical() bool {
	return s == "ellipse" || s == "circle" || s == "doublecircle" || s == "point" || s == "final"
}

// span returns how much of the side perpendicular to the flow edges may spread
// along, leaving corner margins so arrows stay cleanly on straight segments.
func (s shape) span(w, h float64, sideways bool) float64 {
	side := w
	if sideways {
		side = h
	}
	switch s {
	case "rect", "rounded", "subroutine", "note", "text", "fork":
		return max(0, side-2*shapeCornerKeep)
	case "stadium":
		if sideways {
			return max(0, h*0.6)
		}
		return max(0, w-h)
	case "cylinder":
		if sideways {
			return max(0, h-2*shapeCornerKeep-12)
		}
		return max(0, w*0.6)
	case "circle", "doublecircle", "ellipse":
		return max(0, side*0.6)
	case "point", "final":
		if side <= 22 {
			return 0
		}
		return max(0, side*0.6)
	case "diamond":
		// Keep single edges at the tip (spread skips sides with < 2 edges),
		// while giving parallel multi-edges room to separate along the faces.
		return max(0, side*0.45)
	case "hexagon", "parallelogram", "inv-parallelogram", "trapezoid", "inv-trapezoid", "asymmetric":
		if sideways {
			return 0
		}
		return max(0, w-2*s.slant(h)-2*shapeCornerKeep)
	default:
		return max(0, side-2*shapeCornerKeep)
	}
}

func (v vertex) polygon() []scene.Point {
	s, b := v.shape, v.frame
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
		k := v.cylinderRadius()
		points = append(cylinderArc(b, t+k, k, false), cylinderArc(b, bot-k, k, true)...)
	}
	return points
}

func (v vertex) cylinderRadius() float64 { return min(12, v.h/5, (v.h-v.contentH)/2) }

// Sample the two halves so every backend draws and clips the same outline.
func cylinderArc(b frame, y, radius float64, lower bool) []scene.Point {
	const steps = 14
	points := make([]scene.Point, steps+1)
	for i := range points {
		a := math.Pi * float64(i) / steps
		if !lower {
			a += math.Pi
		}
		points[i] = scene.Point{X: b.x + b.w/2*(1+math.Cos(a)), Y: y + radius*math.Sin(a)}
	}
	return points
}

// endSide returns the side of b that p lies on: 0 top, 1 right, 2 bottom,
// 3 left, or -1 if p is not on the box boundary.
func endSide(p scene.Point, b frame) int {
	c := b.center()
	dx, dy := p.X-c.X, p.Y-c.Y
	if math.Abs(math.Abs(dy)-b.h/2) < 0.5 && math.Abs(dx) <= b.w/2+0.5 {
		if dy < 0 {
			return 0
		}
		return 2
	}
	if math.Abs(math.Abs(dx)-b.w/2) < 0.5 && math.Abs(dy) <= b.h/2+0.5 {
		if dx < 0 {
			return 3
		}
		return 1
	}
	return -1
}

// clipSide moves a port lying on the given side (0 top, 1 right, 2 bottom, 3 left)
// of a node's layout box onto the visible shape outline.
func (v vertex) clipSide(p scene.Point, side int) scene.Point {
	if side < 0 {
		return p
	}
	horizontal := side == 1 || side == 3
	sign := 1.0
	if side == 0 || side == 3 {
		sign = -1.0
	}
	c := v.center()
	fixed, along := p.X, p.Y
	center, radius, span := c.Y, v.h/2, v.w/2
	if horizontal {
		fixed, along = p.Y, p.X
		center, radius, span = c.X, v.w/2, v.h/2
	}
	switch {
	case v.shape.elliptical():
		delta := math.Abs(fixed - c.X)
		if horizontal {
			delta = math.Abs(fixed - c.Y)
		}
		ratio := min(1, delta/max(1e-9, span))
		along = center + sign*radius*math.Sqrt(max(0, 1-ratio*ratio))
	default:
		if polygon := v.polygon(); len(polygon) > 0 {
			along = polygonPort(polygon, fixed, horizontal, sign, along)
		} else if r := v.shape.radius(v.frame); r > 0 {
			crossCenter := c.X
			if horizontal {
				crossCenter = c.Y
			}
			delta := max(0, math.Abs(fixed-crossCenter)-(span-r))
			along = center + sign*(radius-r+math.Sqrt(max(0, r*r-delta*delta)))
		} else {
			along = center + sign*radius
		}
	}
	if horizontal {
		p.X = along
	} else {
		p.Y = along
	}
	return p
}

// clip moves an orthogonal port from its bounding box onto the visible outline.
func (v vertex) clip(p, outside scene.Point) scene.Point {
	if p.Y == outside.Y {
		if outside.X < p.X {
			return v.clipSide(p, 3)
		}
		return v.clipSide(p, 1)
	}
	if outside.Y < p.Y {
		return v.clipSide(p, 0)
	}
	return v.clipSide(p, 2)
}

func polygonPort(points []scene.Point, fixed float64, horizontal bool, sign, fallback float64) float64 {
	best := math.Inf(-1)
	a := points[len(points)-1]
	for _, b := range points {
		x1, x2, y1, y2 := a.X, b.X, a.Y, b.Y
		if horizontal {
			x1, x2, y1, y2 = y1, y2, x1, x2
		}
		if fixed >= min(x1, x2)-1e-9 && fixed <= max(x1, x2)+1e-9 {
			if math.Abs(x1-x2) < 1e-9 {
				best = max(best, y1*sign, y2*sign)
			} else {
				t := min(1, max(0, (fixed-x1)/(x2-x1)))
				best = max(best, sign*(y1+(y2-y1)*t))
			}
		}
		a = b
	}
	if math.IsInf(best, -1) {
		return fallback
	}
	return best * sign
}

func drawThemeRect(d *scene.Drawing, x, y, w, h float64, s scene.Style) {
	d.Rect(x, y, w, h, 0, s)
	d.Elements[len(d.Elements)-1].ThemeRadius = true
}

func (v vertex) draw(d *scene.Drawing, style DocumentStyle) {
	c := v.center()
	line := scene.Style{Fill: "none", Stroke: v.style.Stroke, Width: v.style.Width}
	switch {
	case v.shape.elliptical():
		d.Ellipse(c.X, c.Y, v.w/2, v.h/2, v.style)
	default:
		if points := v.polygon(); len(points) > 0 {
			d.Polygon(points, v.style)
		} else if v.shape.usesThemeRadius() {
			drawThemeRect(d, v.x, v.y, v.w, v.h, v.style)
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
		k := v.cylinderRadius()
		d.Polyline(cylinderArc(v.frame, v.y+k, k, true), line)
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
	if v.headerH > 0 && (style == ClassDocument || style == EntityDocument) {
		v.drawTable(d, style, titleStyle, line)
		return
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
		section.draw(d, c.X-v.contentW/2+shapePadX, y+6, "start", textStyle)
		y += section.h + 12
	}
}

// Rows share the outer frame. Keep the title and each compartment centred
// on its own line boxes, including empty attribute and method sections.
func (v vertex) drawTable(d *scene.Drawing, style DocumentStyle, title, line scene.Style) {
	if v.style.Fill == "surface" {
		d.Rect(v.x, v.y, v.w, v.headerH, 0, scene.Style{Fill: "surface-alt", Stroke: "border", Width: .75, Class: "pele-table-header"})
	}
	title.Bold = true
	v.title.draw(d, v.center().X, v.y+(v.headerH-v.title.h)/2, "middle", title)
	y := v.y + v.headerH
	if style == EntityDocument && len(v.compartments) == 0 {
		size := min(11, math.Round(v.title.size*.875))
		d.Label(v.center().X, (y+v.y+v.h)/2+size*.35, "(no attributes)", size, "middle", scene.Style{Class: "pele-er-empty", Fill: "muted", Italic: true, FillTransparency: .45})
	}
	for _, b := range v.compartments {
		d.Polyline([]scene.Point{{X: v.x, Y: y}, {X: v.x + v.w, Y: y}}, line)
		pad := 0.0
		if style == ClassDocument {
			pad = 4
		}
		body := scene.Style{Fill: title.Fill, Class: title.Class, Mono: true}
		top := y + pad
		if len(b.lines) > 0 {
			top += (b.h/float64(len(b.lines)) - 1.3*b.size) / 2
		}
		b.draw(d, v.x+8, top, "start", body)
		y += b.h + 2*pad
	}
}
