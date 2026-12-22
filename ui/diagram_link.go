package ui

import (
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
)

type diagramLinkSource struct {
	index int
	label string
}

type diagramLink struct {
	index int
	info  pele.LinkInfo
	label string
	area  linkArea
}

type linkArea struct {
	bounds   mygo.Rect
	contains func(float32, float32) bool
}

func (d diagramDrawing) resolveLinks(policy scene.ResourcePolicy, images map[int]mygo.ImageSource, tokens *token.Theme) []diagramLink {
	if policy.DisableLinks {
		return nil
	}
	var links []diagramLink
	canvas := mygo.Rect{W: float32(d.width), H: float32(d.height)}
	for _, source := range d.links {
		i := source.index
		e := d.elements[i]
		href := policy.Link(e.Style.Href)
		if href == "" {
			continue
		}
		area := e.linkArea(images[i], tokens)
		area.bounds = intersectDiagramRects(area.bounds, canvas)
		if area.bounds.W == 0 || area.bounds.H == 0 {
			continue
		}
		links = append(links, diagramLink{
			index: i,
			info:  pele.LinkInfo{ID: e.Style.ID, Href: href, Internal: e.Style.Internal},
			label: preferText(source.label, href),
			area:  area,
		})
	}
	return links
}

// The links and the painter use the same aspect fit in the same layout
// pass. No previous-frame bounds, invalidation loop or resize remount.
type linkLayer struct {
	frame   *mygo.Memo[*diagramFrame]
	buttons map[linkKey]*linkButton
}

type linkKey struct {
	index int
	info  pele.LinkInfo
	label string
}
type linkButton struct {
	element mygo.Element
	area    linkArea
	scale   float64
	offset  float32
	color   style.Color
}

func (l diagramLink) key() linkKey { return linkKey{l.index, l.info, l.label} }

func (v *diagramView) mountLinks() {
	layer := &linkLayer{frame: v.frame, buttons: make(map[linkKey]*linkButton)}
	canvas := mygo.Box().BaseStyle(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0), style.Overflow(style.Clip)).PassThrough(true).Placer(layer)
	canvas.Children(func() {
		// Hit closures change with the geometry. Only native identity and
		// accessible text belong in For, so a repaint keeps keyboard focus.
		keys := mygo.NewMemoFunc(func() []linkKey {
			links := v.frame.Get().links
			out := make([]linkKey, len(links))
			for i, link := range links {
				out[i] = link.key()
			}
			return out
		}, slices.Equal)
		mygo.For(keys.Get, func(k linkKey) linkKey { return k }, func(key linkKey) {
			b := &linkButton{}
			b.element = mygo.ButtonBase().BaseStyle(style.Cursor(style.CursorPointer)).Role(mygo.RoleLink).Label(key.label).
				HitTest(b.hit).OnClick(func() {
				if activate := v.frame.Peek().onLink; activate != nil {
					activate(key.info)
				}
			})
			layer.buttons[key] = b
			mygo.OnCleanup(func() { delete(layer.buttons, key) })
		})
	})
	mygo.Watch(v.frame.Get, func(_, _ *diagramFrame) { canvas.Relayout() })
}

func (l *linkLayer) ContentSize() (float32, float32) { return 0, 0 }

func (l *linkLayer) Place(width, height float32) {
	f := l.frame.Peek()
	if f.drawing == nil {
		return
	}
	view := f.drawing.viewport(mygo.Rect{W: width, H: height})
	ring := f.tokens.FocusRing
	ringWidth := ring.Width
	if ringWidth <= 0 {
		ringWidth = 2
	}
	for _, link := range f.links {
		b := l.buttons[link.key()]
		if b == nil {
			continue
		}
		b.area, b.scale = link.area, view.scale
		bounds := b.area.bounds
		box := view.rect(float64(bounds.X), float64(bounds.Y), float64(bounds.W), float64(bounds.H))
		offset := ring.Offset
		margin := offset + ringWidth
		if min(box.X, box.Y, width-box.X-box.W, height-box.Y-box.H) < margin {
			offset = -ringWidth
		}
		if color := theme.Color(ring.Color); color != b.color || offset != b.offset {
			b.element.FocusRingOffset(offset).FocusRingColor(color)
			b.color, b.offset = color, offset
		}
		b.element.Place(box.X, box.Y, box.W, box.H)
	}
}

func (b *linkButton) hit(x, y float32, r mygo.Rect) bool {
	if b.scale <= 0 {
		return false
	}
	if b.area.contains == nil {
		return true
	}
	// MyGo already inverted the element's visual transform.
	sx := b.area.bounds.X + float32(float64(x-r.X)/b.scale)
	sy := b.area.bounds.Y + float32(float64(y-r.Y)/b.scale)
	return b.area.contains(sx, sy)
}

func (e diagramElement) linkArea(image mygo.ImageSource, tokens *token.Theme) linkArea {
	units := diagramViewport{scale: 1}
	switch e.Kind {
	case "rect", "ellipse":
		if path := units.shapePath(e.Element, tokens); path != nil {
			return linkArea{bounds: path.Bounds(), contains: path.Contains}
		}
	case "image":
		box := units.rect(e.X, e.Y, e.W, e.H)
		return linkArea{bounds: diagramImageBounds(box, e.ImageFit, image)}
	case "text":
		return e.labelArea(units)
	case "polyline", "polygon":
		return e.pointArea(units, tokens)
	case "path":
		return e.pathArea(units, tokens)
	}
	return linkArea{}
}

func (e diagramElement) labelArea(units diagramViewport) linkArea {
	x, y := units.point(e.X, e.Y)
	var area linkArea
	var rows []mygo.Rect
	for _, line := range e.lines {
		metrics := line.layout.Lines[0]
		row := mygo.Rect{X: x + line.left + metrics.X, Y: y + line.top + metrics.Baseline - metrics.Ascent,
			W: metrics.Width, H: metrics.Ascent + metrics.Descent}
		if row.W <= 0 || row.H <= 0 {
			continue
		}
		if len(rows) == 0 {
			area.bounds = row
		} else {
			left, top := min(area.bounds.X, row.X), min(area.bounds.Y, row.Y)
			right, bottom := max(area.bounds.X+area.bounds.W, row.X+row.W), max(area.bounds.Y+area.bounds.H, row.Y+row.H)
			area.bounds = mygo.Rect{X: left, Y: top, W: right - left, H: bottom - top}
		}
		rows = append(rows, row)
	}
	area.contains = func(x, y float32) bool {
		for _, row := range rows {
			if row.Contains(mygo.Point{X: x, Y: y}) {
				return true
			}
		}
		return false
	}
	return area
}

func (e diagramElement) pointArea(units diagramViewport, tokens *token.Theme) linkArea {
	if len(e.Points) < 2 {
		return linkArea{}
	}
	closed := e.Kind == "polygon"
	path := units.pointsPath(e.Points, closed)
	bounds := path.Bounds()
	fill := len(e.Points) >= 3 && (closed || diagramColor(tokens, e.Style.Fill, "none").A != 0)
	strokeRole := "line"
	if closed {
		strokeRole = "border"
	}
	var half float32
	if diagramColor(tokens, e.Style.Stroke, strokeRole).A != 0 {
		half = units.strokeWidth(&e.Style) / 2
		bounds.X, bounds.Y = bounds.X-half, bounds.Y-half
		bounds.W, bounds.H = bounds.W+2*half, bounds.H+2*half
	}
	if !fill && half == 0 {
		return linkArea{}
	}
	if half == 0 {
		return linkArea{bounds: bounds, contains: path.Contains}
	}
	stroke := newLinkStroke(units, e.Element, closed, half)
	return linkArea{bounds: bounds, contains: func(x, y float32) bool {
		return fill && path.Contains(x, y) || stroke.contains(x, y)
	}}
}

func (e diagramElement) pathArea(units diagramViewport, tokens *token.Theme) linkArea {
	path := units.vectorPath(e.Path)
	if path == nil {
		return linkArea{}
	}
	bounds := path.Bounds()
	fill := diagramColor(tokens, e.Style.Fill, "none").A != 0
	var half float32
	if diagramColor(tokens, e.Style.Stroke, "line").A != 0 {
		half = units.strokeWidth(&e.Style) / 2
		bounds.X, bounds.Y = bounds.X-half, bounds.Y-half
		bounds.W, bounds.H = bounds.W+2*half, bounds.H+2*half
	}
	if !fill && half == 0 {
		return linkArea{}
	}
	if half == 0 {
		return linkArea{bounds: bounds, contains: path.Contains}
	}
	strokes := newPathLinkStrokes(units, e.Element, half)
	if !fill && len(strokes) == 0 {
		return linkArea{}
	}
	return linkArea{bounds: bounds, contains: func(x, y float32) bool {
		if fill && path.Contains(x, y) {
			return true
		}
		for _, stroke := range strokes {
			if stroke.contains(x, y) {
				return true
			}
		}
		return false
	}}
}

type linkStroke struct {
	points []mygo.Point
	dash   []float32
	period float64
	half   float64
}

func makeLinkStroke(points []mygo.Point, dash []float32, half float32) linkStroke {
	s := linkStroke{points: points, dash: dash, half: float64(half)}
	for _, length := range s.dash {
		s.period += float64(length)
	}
	if len(s.dash)%2 != 0 {
		s.period *= 2
	}
	return s
}

func newLinkStroke(units diagramViewport, e scene.Element, closed bool, half float32) linkStroke {
	points := make([]mygo.Point, 0, len(e.Points)+1)
	for _, point := range e.Points {
		x, y := units.point(point.X, point.Y)
		points = append(points, mygo.Point{X: x, Y: y})
	}
	if closed {
		points = append(points, points[0])
	}
	return makeLinkStroke(points, units.dashes(e.Style.Dash), half)
}

func newPathLinkStrokes(units diagramViewport, e scene.Element, half float32) []linkStroke {
	dash := units.dashes(e.Style.Dash)
	var strokes []linkStroke
	var points []mygo.Point
	var cur, start mygo.Point
	var hasCur bool
	flush := func() {
		if len(points) >= 2 {
			strokes = append(strokes, makeLinkStroke(points, dash, half))
		}
		points = nil
	}
	pt := func(x, y float64) mygo.Point {
		px, py := units.point(x, y)
		return mygo.Point{X: px, Y: py}
	}
	ensureCur := func() {
		if !hasCur {
			cur = pt(0, 0)
			start, hasCur = cur, true
			points = []mygo.Point{cur}
		} else if len(points) == 0 {
			points = []mygo.Point{cur}
		}
	}
	for _, cmd := range e.Path {
		switch cmd.Op {
		case scene.PathMove:
			flush()
			cur = pt(cmd.X, cmd.Y)
			start, hasCur = cur, true
			points = []mygo.Point{cur}
		case scene.PathLine:
			ensureCur()
			cur = pt(cmd.X, cmd.Y)
			points = append(points, cur)
		case scene.PathQuad:
			ensureCur()
			c1, end := pt(cmd.X1, cmd.Y1), pt(cmd.X, cmd.Y)
			points = flattenQuad(points, cur, c1, end, 0)
			cur = end
		case scene.PathCube:
			ensureCur()
			c1, c2, end := pt(cmd.X1, cmd.Y1), pt(cmd.X2, cmd.Y2), pt(cmd.X, cmd.Y)
			points = flattenCube(points, cur, c1, c2, end, 0)
			cur = end
		case scene.PathClose:
			if hasCur {
				if cur != start {
					ensureCur()
					points = append(points, start)
					cur = start
				}
				flush()
			}
		}
	}
	flush()
	return strokes
}

const (
	curveFlatnessTol = 0.25
	curveMaxDepth    = 6
)

func midpoint(a, b mygo.Point) mygo.Point {
	return mygo.Point{X: (a.X + b.X) * 0.5, Y: (a.Y + b.Y) * 0.5}
}

func flattenQuad(dst []mygo.Point, p0, p1, p2 mygo.Point, depth int) []mygo.Point {
	dx := float64(p0.X) - 2*float64(p1.X) + float64(p2.X)
	dy := float64(p0.Y) - 2*float64(p1.Y) + float64(p2.Y)
	if depth >= curveMaxDepth || dx*dx+dy*dy <= 16*curveFlatnessTol*curveFlatnessTol {
		return append(dst, p2)
	}
	q0, q1 := midpoint(p0, p1), midpoint(p1, p2)
	m := midpoint(q0, q1)
	dst = flattenQuad(dst, p0, q0, m, depth+1)
	return flattenQuad(dst, m, q1, p2, depth+1)
}

func flattenCube(dst []mygo.Point, p0, p1, p2, p3 mygo.Point, depth int) []mygo.Point {
	ux := 3*float64(p1.X) - 2*float64(p0.X) - float64(p3.X)
	uy := 3*float64(p1.Y) - 2*float64(p0.Y) - float64(p3.Y)
	vx := 3*float64(p2.X) - 2*float64(p3.X) - float64(p0.X)
	vy := 3*float64(p2.Y) - 2*float64(p3.Y) - float64(p0.Y)
	if depth >= curveMaxDepth || max(ux*ux+uy*uy, vx*vx+vy*vy) <= 16*curveFlatnessTol*curveFlatnessTol {
		return append(dst, p3)
	}
	a, b, c := midpoint(p0, p1), midpoint(p1, p2), midpoint(p2, p3)
	d, e := midpoint(a, b), midpoint(b, c)
	m := midpoint(d, e)
	dst = flattenCube(dst, p0, a, d, m, depth+1)
	return flattenCube(dst, m, e, c, p3, depth+1)
}

func (s linkStroke) contains(x, y float32) bool {
	var prefix float64
	for i, start := range s.points[:len(s.points)-1] {
		end := s.points[i+1]
		dx, dy := float64(end.X)-float64(start.X), float64(end.Y)-float64(start.Y)
		px, py := float64(x)-float64(start.X), float64(y)-float64(start.Y)
		length := math.Hypot(dx, dy)
		if length == 0 {
			continue
		}
		t := (px*dx + py*dy) / (length * length)
		along := min(1, max(0, t))
		if math.Hypot(px-along*dx, py-along*dy) <= s.half &&
			(s.period == 0 || t == along && s.onDash(prefix+along*length)) {
			return true
		}
		prefix += length
	}
	return false
}

func (s linkStroke) onDash(distance float64) bool {
	distance = math.Mod(distance, s.period)
	for i := range 2 * len(s.dash) {
		length := float64(s.dash[i%len(s.dash)])
		if distance < length {
			return i%2 == 0
		}
		distance -= length
	}
	return false
}

func intersectDiagramRects(a, b mygo.Rect) mygo.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	right, bottom := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	return mygo.Rect{X: x, Y: y, W: max(0, right-x), H: max(0, bottom-y)}
}
