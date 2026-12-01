package graph

import (
	"fmt"
	"math"

	"github.com/imuxin/pele-go/scene"
)

func (l *layout) draw() (scene.Drawing, error) {
	root := l.levels[0]
	d := scene.Drawing{Width: root.width, Height: root.height}
	for _, id := range l.order[1:] {
		v := l.vertices[id]
		d.Rect(v.x, v.y, v.w, v.h, 0, v.style)
	}
	firstEdge := len(d.Elements)
	var labels []relationLabel
	for _, r := range l.relations {
		labels = l.drawRelation(&d, labels, r)
	}
	edges := d.Elements[firstEdge:]
	for _, v := range l.vertices[len(l.levels):] {
		if v.laneEndpoint == 0 {
			v.draw(&d)
		}
	}
	l.drawRelationLabels(&d, labels, edges)
	for _, id := range l.order[1:] {
		v := l.vertices[id]
		v.title.draw(&d, v.x+groupPad, v.y+14, "start", scene.Style{Fill: "fg", Class: v.style.Class})
	}
	if !l.padDrawing(&d) {
		return scene.Drawing{}, fmt.Errorf("graph: layout dimensions are not finite")
	}
	for i := range d.Elements {
		s := &d.Elements[i].Style
		if s.Href != "" || s.Note != "" {
			*s = l.opts.Resources.ResolveLink(*s)
		}
	}
	return d, nil
}

func (l *layout) drawRelation(d *scene.Drawing, labels []relationLabel, r relation) []relationLabel {
	points := l.route(r.pieces)
	if len(points) < 2 {
		return labels
	}
	style := r.style
	style.Fill = "none"
	if style.Stroke == "" {
		style.Stroke = "line"
	}
	if !positive(style.Width) {
		style.Width = 1.5
	}
	for _, pi := range r.pieces {
		p := l.pieces[pi]
		if p.label.h > 0 {
			labels = append(labels, relationLabel{text: p.label, at: p.labelAt})
		}
	}
	first := l.pieces[r.pieces[0]]
	loop := len(r.pieces) == 1 && first.from == first.to
	labels = appendEndLabel(labels, points, r.startLabel, r.start, style.Width, true, loop)
	labels = appendEndLabel(labels, points, r.endLabel, r.end, style.Width, false, loop)

	last := len(points) - 1
	start, afterStart := points[0], points[1]
	end, beforeEnd := points[last], points[last-1]
	startTrim := min(r.start.trim(), distance(start, afterStart)*.9)
	endTrim := min(r.end.trim(), distance(end, beforeEnd)*.9)
	if last == 1 {
		if total, span := startTrim+endTrim, distance(start, end); total > span*.9 {
			startTrim *= span * .9 / total
			endTrim *= span * .9 / total
		}
	}
	points[0] = toward(start, afterStart, startTrim)
	points[last] = toward(end, beforeEnd, endTrim)
	d.Polyline(points, style)
	r.start.draw(d, start, afterStart, style)
	r.end.draw(d, end, beforeEnd, style)
	return labels
}

func toward(a, b scene.Point, length float64) scene.Point {
	if length == 0 || a == b {
		return a
	}
	part := length / distance(a, b)
	return scene.Point{X: a.X + (b.X-a.X)*part, Y: a.Y + (b.Y-a.Y)*part}
}

type bounds struct{ minX, minY, maxX, maxY float64 }

func (b *bounds) include(x, y, w, h, stroke float64) {
	b.minX = min(b.minX, x-stroke)
	b.minY = min(b.minY, y-stroke)
	b.maxX = max(b.maxX, x+w+stroke)
	b.maxY = max(b.maxY, y+h+stroke)
}

// Include strokes and edge-end labels that extend beyond the rank layout.
func (l *layout) padDrawing(d *scene.Drawing) bool {
	b := bounds{maxX: d.Width, maxY: d.Height}
	for _, e := range d.Elements {
		stroke := e.Style.Width / 2
		if e.Style.Stroke == "none" {
			stroke = 0
		}
		switch e.Kind {
		case "rect":
			b.include(e.X, e.Y, e.W, e.H, stroke)
		case "ellipse":
			b.include(e.X-e.W, e.Y-e.H, 2*e.W, 2*e.H, stroke)
		case "polyline", "polygon":
			for _, p := range e.Points {
				b.include(p.X, p.Y, 0, 0, stroke)
			}
		case "text":
			if x, y, w, h, ok := e.LabelBounds(); ok {
				b.include(x, y, w, h, 0)
				continue
			}
			var w float64
			if e.Literal {
				opts := l.opts
				opts.FontSize = e.Size
				w = opts.MeasureLiteral(e.Text)
			} else {
				w = l.measure(e.Text, e.Size)
			}
			x := e.X
			if e.Anchor == "middle" {
				x -= w / 2
			}
			b.include(x, e.Y-e.Size, w, 1.25*e.Size, 0)
		}
	}
	pad := l.opts.Padding
	d.Width, d.Height = math.Ceil(b.maxX-b.minX+2*pad), math.Ceil(b.maxY-b.minY+2*pad)
	if !positive(d.Width) || !positive(d.Height) {
		return false
	}
	offset := scene.Point{X: pad - b.minX, Y: pad - b.minY}
	for i := range d.Elements {
		e := &d.Elements[i]
		if len(e.Points) > 0 {
			for j, p := range e.Points {
				e.Points[j] = translated(p, offset)
			}
		} else {
			e.X += offset.X
			e.Y += offset.Y
		}
	}
	return true
}
