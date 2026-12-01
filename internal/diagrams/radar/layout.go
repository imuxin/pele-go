package radar

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type bounds struct{ left, top, right, bottom float64 }

func (b *bounds) include(other bounds) {
	b.left = min(b.left, other.left)
	b.top = min(b.top, other.top)
	b.right = max(b.right, other.right)
	b.bottom = max(b.bottom, other.bottom)
}

func (b bounds) width() float64 { return b.right - b.left }

type frame struct {
	body                  bounds
	width, height, radius float64
	legendX, legendY      float64
}

type axesLayout struct {
	directions []scene.Point
	labels     []label
}

type layout struct {
	settings                  settings
	axes                      axesLayout
	curves                    []curveShape
	curveBounds               bounds
	padding, gap, swatch      float64
	marginLimit               float64
	legendWidth, legendHeight float64
	legend                    []label
	title                     label
}

func (m chart) Layout(opts scene.Options) (scene.Drawing, error) {
	limit := 0.0
	if opts.MaxWidth > 0 && !math.IsInf(opts.MaxWidth, 0) {
		limit = max(1, opts.MaxWidth)
	}
	l := m.measure(opts, limit)
	f := l.fit(limit)
	d := scene.Drawing{Width: math.Ceil(f.width), Height: math.Ceil(f.height), Title: m.accTitle, Description: m.description}
	if limit > 0 {
		d.Width = min(d.Width, limit)
	}
	if d.Title == "" {
		d.Title = m.title
	}
	l.title.draw(&d, d.Width/2, l.padding+l.title.height/2, "middle", scene.Style{Fill: m.settings.titleColor, Class: "pele-title"})
	origin := scene.Point{X: (d.Width-f.body.width())/2 - f.body.left, Y: l.padding + l.titleSpace() - f.body.top}
	l.drawGrid(&d, origin, f.radius, m)
	l.drawSpokes(&d, origin, f.radius)
	l.drawCurves(&d, origin, f.radius)
	for i, direction := range l.axes.directions {
		label := l.axes.labels[i]
		x, y, anchor := l.axisPosition(direction, label, f.radius)
		label.draw(&d, x+origin.X, y+origin.Y, anchor, scene.Style{Fill: m.settings.labelColor, Class: "pele-axis-label", ID: m.axes[i].name})
	}
	l.drawLegend(&d, f.legendX+origin.X, f.legendY+origin.Y)
	return d, nil
}

func (m chart) measure(opts scene.Options, limit float64) layout {
	size := positive(opts.FontSize, 16)
	pad := min(positive(opts.Padding, 8), 200)
	room := 4000.0
	axisRoom := room
	marginLimit := math.Inf(1)
	if limit > 0 {
		size = min(size, limit/8)
		pad = min(pad, limit/8)
		room = limit - 2*pad
		axisRoom = room * 0.36
		marginLimit = room / 8
	}
	size = min(size, 400)
	small := size * 0.875
	l := layout{settings: m.settings, padding: pad, gap: min(24, size*1.5), swatch: min(12, small), marginLimit: marginLimit}
	l.title = measureLabel(opts, m.title, size, room)
	l.axes.directions = make([]scene.Point, len(m.axes))
	l.axes.labels = make([]label, len(m.axes))
	for i, axis := range m.axes {
		angle := float64(i) * (2 * math.Pi / float64(len(m.axes)))
		x, y := math.Sincos(angle)
		l.axes.directions[i] = scene.Point{X: snap(x), Y: snap(-y)}
		l.axes.labels[i] = measureLabel(opts, axis.label, small, axisRoom)
	}
	l.curves, l.curveBounds = m.curveShapes(l.axes.directions)
	if m.showLegend {
		for _, curve := range m.curves {
			text := measureLabel(opts, curve.label, small, room-l.swatch-l.gap/3)
			l.legend = append(l.legend, text)
			l.legendWidth = max(l.legendWidth, l.swatch+l.gap/3+text.width)
			l.legendHeight += l.legendRow(text)
		}
	}
	return l
}

func (l layout) fit(limit float64) frame {
	f := l.frame(1, false)
	if limit == 0 || f.width <= limit {
		return f
	}
	// Give the spokes the full available width by moving the legend below the plot.
	f = l.frame(1, true)
	if f.width <= limit {
		return f
	}
	f = l.frame(0, true)
	low, high := 0.0, 1.0
	for range 20 {
		scale := (low + high) / 2
		attempt := l.frame(scale, true)
		if attempt.width <= limit {
			f, low = attempt, scale
		} else {
			high = scale
		}
	}
	return f
}

func (l layout) frame(scale float64, below bool) frame {
	s := l.settings
	w, h := s.width*scale/2, s.height*scale/2
	r := min(w, h)
	b := bounds{-w - min(s.left, l.marginLimit), -h - s.top, w + min(s.right, l.marginLimit), h + s.bottom}
	if len(l.curves) > 0 {
		p := l.curveBounds
		b.include(bounds{r * p.left, r * p.top, r * p.right, r * p.bottom})
	}
	for i, direction := range l.axes.directions {
		p := polar(scene.Point{}, direction, r*s.axisScale)
		b.include(bounds{p.X, p.Y, p.X, p.Y})
		text := l.axes.labels[i]
		x, y, anchor := l.axisPosition(direction, text, r)
		left := x - text.width/2
		if anchor == "start" {
			left = x
		} else if anchor == "end" {
			left = x - text.width
		}
		b.include(bounds{left, y - text.height/2, left + text.width, y + text.height/2})
	}
	x, y := b.right+l.gap, -l.legendHeight/2
	if len(l.legend) > 0 {
		if below {
			x, y = (b.left+b.right-l.legendWidth)/2, b.bottom+l.gap/2
		}
		b.include(bounds{x, y, x + l.legendWidth, y + l.legendHeight})
	}
	return frame{
		body: b, radius: r, legendX: x, legendY: y,
		width:  max(b.width(), l.title.width) + 2*l.padding,
		height: b.bottom - b.top + l.titleSpace() + 2*l.padding,
	}
}

func (l layout) titleSpace() float64 {
	if l.title.height == 0 {
		return 0
	}
	return l.title.height + l.gap/3
}

func (l layout) axisPosition(direction scene.Point, text label, radius float64) (x, y float64, anchor string) {
	p := polar(scene.Point{}, direction, radius*l.settings.labelFactor+l.gap/4)
	y = p.Y
	if direction.Y > 0.01 {
		y += text.height / 2
	} else if direction.Y < -0.01 {
		y -= text.height / 2
	}
	anchor = "middle"
	if direction.X > 0.01 {
		anchor = "start"
	} else if direction.X < -0.01 {
		anchor = "end"
	}
	return p.X, y, anchor
}

func (l layout) drawGrid(d *scene.Drawing, origin scene.Point, radius float64, m chart) {
	style := scene.Style{Fill: "none", Stroke: l.settings.gridColor, Width: 1, Class: "pele-graticule"}
	for i := 1.0; i <= math.Ceil(m.ticks); i++ {
		r := radius * min(1, i/m.ticks)
		if m.polygon && len(l.axes.directions) >= 3 {
			d.Polygon(polarPoints(origin, l.axes.directions, r), style)
		} else {
			d.Ellipse(origin.X, origin.Y, r, r, style)
		}
	}
}

func (l layout) drawSpokes(d *scene.Drawing, origin scene.Point, radius float64) {
	style := scene.Style{Stroke: l.settings.axisColor, Width: 1, Class: "pele-axes"}
	for _, direction := range l.axes.directions {
		d.Polyline([]scene.Point{origin, polar(origin, direction, radius*l.settings.axisScale)}, style)
	}
}

func (l layout) legendRow(text label) float64 { return max(2*l.swatch+2, text.height+6) }

func (l layout) drawLegend(d *scene.Drawing, x, y float64) {
	for i, text := range l.legend {
		row := l.legendRow(text)
		mid := y + row/2
		color := l.settings.seriesColor(i)
		d.Rect(x, mid-l.swatch/2, l.swatch, l.swatch, min(2, l.swatch/4), scene.Style{Fill: color, Stroke: "none", Class: "pele-legend-item"})
		text.draw(d, x+l.swatch+l.gap/3, mid, "start", scene.Style{Fill: "fg", Class: "pele-legend-label"})
		y += row
	}
}

func snap(n float64) float64 {
	if math.Abs(n) < 1e-15 {
		return 0
	}
	return n
}

type label struct {
	text                string
	width, height, size float64
}

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func measureLabel(opts scene.Options, text string, size, room float64) label {
	if text == "" {
		return label{}
	}
	opts.FontSize = size
	room = max(size/2, room)
	var lines []string
	for _, raw := range labelBreak.Split(text, -1) {
		if opts.Measure(raw) <= room {
			lines = append(lines, raw)
			continue
		}
		line := ""
		for word := range strings.FieldsSeq(raw) {
			if line == "" {
				line = word
			} else if joined := line + " " + word; opts.Measure(joined) <= room {
				line = joined
			} else {
				lines = append(lines, line)
				line = word
			}
		}
		lines = append(lines, line)
	}
	text = strings.Join(lines, "\n")
	width := opts.Measure(text)
	if width > room {
		size *= room / width
		width = room
	}
	return label{text: text, width: width, height: size + float64(len(lines)-1)*max(size, math.Round(size*1.3)), size: size}
}

func (l label) draw(d *scene.Drawing, x, y float64, anchor string, style scene.Style) {
	if l.text != "" {
		d.Label(x, y+l.size*0.35-(l.height-l.size)/2, l.text, l.size, anchor, style)
	}
}

func positive(n, fallback float64) float64 {
	if n > 0 && !math.IsInf(n, 0) {
		return n
	}
	return fallback
}
