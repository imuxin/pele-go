package xychart

import "github.com/imuxin/pele-go/scene"

func (l layout) drawSeries(d, labels *scene.Drawing, m chart) {
	span := l.area.w / float64(l.slots)
	if l.area.horizontal {
		span = l.area.h / float64(l.slots)
	}
	bar := 0
	for i, s := range m.series {
		if !s.bar {
			continue
		}
		l.drawBars(d, labels, s.data[:m.visibleCount(s)], m, m.settings.seriesColor(i), span, bar)
		bar++
	}
	// Lines sit in front of the bars, with colors in declaration order.
	for i, s := range m.series {
		if !s.bar {
			l.drawLine(d, labels, s.data[:m.visibleCount(s)], m, m.settings.seriesColor(i), span)
		}
	}
}

func (l layout) position(x axis, i, n int) float64 {
	if x.categories != nil {
		return (float64(i) + 0.5) / float64(l.slots)
	}
	if n > 1 {
		return l.inset + (1-2*l.inset)*float64(i)/float64(n-1)
	}
	if x.domain.first != x.domain.last {
		return l.inset
	}
	return 0.5
}

func (l layout) drawBars(d, labels *scene.Drawing, data []datum, m chart, color string, span float64, bar int) {
	a := l.area
	base := l.values.fraction(l.values.clamp(0))
	thickness := span * 0.7 / float64(l.bars)
	style := scene.Style{Fill: color, Stroke: "none", Class: "pele-series pele-bars"}
	radius := 0.0
	if m.settings.document {
		thickness = min(40, thickness)
		style.Stroke, style.Width, style.FillTransparency = color, min(1.5, thickness/2), .75
		radius = 8
	}
	var gap float64
	if l.bars > 1 {
		gap = min(2, thickness*0.2)
	}
	offset := (float64(bar) - float64(l.bars-1)/2) * thickness
	breadth := thickness - gap
	for i, item := range data {
		v := l.values.fraction(l.values.clamp(item.value))
		c := l.position(m.x, i, len(data))
		start, end := a.point(c, min(base, v)), a.point(c, max(base, v))
		if a.horizontal {
			d.Rect(start.X, start.Y+offset-breadth/2, end.X-start.X, breadth, min(radius, breadth/2, (end.X-start.X)/2), style)
		} else {
			d.Rect(end.X+offset-breadth/2, end.Y, breadth, start.Y-end.Y, min(radius, breadth/2, (start.Y-end.Y)/2), style)
		}
		if m.settings.showValues {
			p := a.point(c, v)
			l.barLabel(labels, p, item.value, v >= base, offset, breadth)
		}
	}
}

func (l layout) barLabel(d *scene.Drawing, p scene.Point, value float64, forward bool, offset, breadth float64) {
	opts := l.opts
	opts.FontSize = l.tiny
	text := valueLabel(value)
	width := min(l.width-2*l.padding, opts.Measure(text))
	x, y, anchor := p.X, p.Y, "middle"
	if l.area.horizontal {
		if breadth < l.tiny {
			return
		}
		y += offset
		if forward {
			x, anchor = min(p.X+6, l.width-l.padding-width), "start"
		} else {
			x, anchor = max(p.X-6, l.padding+width), "end"
		}
	} else {
		if width+2 > breadth/0.7 {
			return
		}
		x += offset
		distance := l.tiny/2 + 3
		if forward {
			y -= distance
		} else {
			y += distance
		}
	}
	d.Label(x, y+l.tiny*0.35, text, l.tiny, anchor, scene.Style{Fill: "fg", Class: "pele-data-label"})
}

type linePoint struct{ along, value float64 }

func (l layout) drawLine(d, labels *scene.Drawing, data []datum, m chart, color string, span float64) {
	if len(data) == 0 {
		return
	}
	style := scene.Style{Stroke: color, Width: 2, Class: "pele-series pele-line"}
	previous := linePoint{along: l.position(m.x, 0, len(data)), value: data[0].value}
	var path []scene.Point
	for i := 1; i < len(data); i++ {
		current := linePoint{along: l.position(m.x, i, len(data)), value: data[i].value}
		start, end, ok := l.clip(previous, current)
		if ok {
			if len(path) == 0 {
				path = append(path, start)
			}
			path = append(path, end)
		}
		if !l.values.contains(current.value) && len(path) > 0 {
			d.Polyline(path, style)
			path = path[:0]
		}
		previous = current
	}
	if len(path) > 0 {
		d.Polyline(path, style)
	}

	for i, item := range data {
		if !l.values.contains(item.value) {
			continue
		}
		p := l.area.point(l.position(m.x, i, len(data)), l.values.fraction(item.value))
		if span >= 12 || len(data) == 1 {
			r := min(3, span/4)
			d.Ellipse(p.X, p.Y, r, r, scene.Style{Fill: color, Stroke: "none", Class: "pele-line-point"})
		}
		if item.label != "" {
			l.pointLabel(labels, p, item.label)
		}
	}
}

// Clip the segment in data space. Normalizing an outlier first can overflow
// when the visible range is very small.
func (l layout) clip(a, b linePoint) (scene.Point, scene.Point, bool) {
	lo, hi := l.values.ordered()
	if max(a.value, b.value) < lo || min(a.value, b.value) > hi {
		return scene.Point{}, scene.Point{}, false
	}
	position := func(p linePoint) scene.Point {
		value := l.values.clamp(p.value)
		along := p.along
		if value != p.value {
			t := (interval{a.value, b.value}).fraction(value)
			along = a.along + (b.along-a.along)*t
		}
		return l.area.point(along, l.values.fraction(value))
	}
	return position(a), position(b), true
}

func (l layout) pointLabel(d *scene.Drawing, p scene.Point, text string) {
	style := scene.Style{Fill: "fg", Class: "pele-point-label"}
	room := l.area.w
	if l.area.horizontal {
		room = l.width * 0.23
	}
	label := measureLabel(l.opts, text, l.tiny, room)
	if l.area.horizontal {
		x := min(p.X+10, l.width-l.padding-label.width)
		label.draw(d, x, p.Y, "start", style)
		return
	}
	half := label.width / 2
	x := min(max(p.X, l.area.x+half), l.area.x+l.area.w-half)
	label.draw(d, x, p.Y-6-label.height/2, "middle", style)
}
