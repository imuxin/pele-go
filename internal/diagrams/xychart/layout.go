package xychart

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const swatch = 12.0

type mark struct {
	at    float64
	label label
}

type axisLayout struct {
	axisSettings
	title label
	marks []mark
	tick  float64
}

type plotArea struct {
	x, y, w, h float64
	horizontal bool
}

func (a plotArea) point(category, value float64) scene.Point {
	if a.horizontal {
		return scene.Point{X: a.x + value*a.w, Y: a.y + category*a.h}
	}
	return scene.Point{X: a.x + category*a.w, Y: a.y + (1-value)*a.h}
}

func (a plotArea) rule(d *scene.Drawing, value float64, style scene.Style) {
	line(d, a.point(0, value), a.point(1, value), style)
}

func line(d *scene.Drawing, a, b scene.Point, style scene.Style) {
	d.Polyline([]scene.Point{a, b}, style)
}

type legendItem struct {
	index int
	label label
}

type layout struct {
	sideTitle                 bool
	opts                      scene.Options
	width, height, padding    float64
	legendWidth, legendHeight float64
	legendBelow               bool
	legend                    []legendItem
	title                     label
	small, tiny               float64
	left, bottom              axisLayout
	area                      plotArea
	values                    interval
	bars, slots               int
	inset                     float64
}

func (m chart) Layout(opts scene.Options) (scene.Drawing, error) {
	if len(m.series) == 0 {
		return scene.Drawing{}, &syntax.Error{Code: syntax.CodeSemantic, Type: "xychart", Message: "No Plot to render, please provide a plot with some data"}
	}
	l := m.measure(opts)
	d := scene.Drawing{Width: l.width, Height: l.height, Title: m.accTitle, Description: m.description}
	if d.Title == "" && m.settings.showTitle {
		d.Title = m.title
	}
	if m.settings.background != "" {
		d.Rect(0, 0, d.Width, d.Height, 0, scene.Style{Fill: m.settings.background, Stroke: "none", Class: "pele-chart-background"})
	}
	l.title.draw(&d, d.Width/2, l.padding+l.title.height/2, "middle", scene.Style{Fill: m.settings.titleColor, Class: "pele-title", Bold: m.settings.document})
	l.drawGrid(&d, m.settings.document)
	var labels scene.Drawing
	l.drawSeries(&d, &labels, m)
	l.drawAxes(&d)
	d.Elements = append(d.Elements, labels.Elements...)
	l.drawLegend(&d, m)
	return d, nil
}

func (m chart) measure(opts scene.Options) layout {
	s := m.settings
	width := s.width
	if opts.MaxWidth > 0 {
		width = max(1, min(width, opts.MaxWidth))
	}
	height := math.Round(s.height * max(0.6, width/s.width))
	size := min(positive(opts.FontSize, 16), width/7, height/7)
	pad := min(positive(opts.Padding, 8), width/8, height/8)
	l := layout{opts: opts, width: width, height: height, padding: pad, small: size * 0.875, tiny: size * 0.75, slots: 1}
	if s.showTitle {
		l.title = measureLabel(opts, m.title, size, width-2*pad)
	}
	for _, s := range m.series {
		if s.bar {
			l.bars++
		}
		l.slots = max(l.slots, len(s.data))
	}
	if m.x.categories != nil {
		l.slots = len(m.x.categories)
	}
	if m.x.categories != nil || l.bars > 0 {
		l.inset = 0.5 / float64(l.slots)
	}
	l.measureLegend(m)
	l.measureAxes(m)
	if l.legendBelow {
		l.height += l.legendHeight + pad
	}
	return l
}

func (l *layout) measureLegend(m chart) {
	if !m.settings.showLegend {
		return
	}
	for i, series := range m.series {
		if series.name == "" {
			continue
		}
		text := measureLabel(l.opts, series.name, l.small, l.width*0.24)
		l.legend = append(l.legend, legendItem{index: i, label: text})
		l.legendWidth = max(l.legendWidth, text.width+l.swatchSize()+l.small*0.6)
		l.legendHeight += l.legendRow(text)
	}
	l.legendBelow = len(l.legend) > 0 && (l.width <= 420 || l.legendHeight > l.height*0.7)
}

func (l layout) swatchSize() float64 { return min(swatch, l.small) }

func (l layout) legendRow(text label) float64 { return max(l.small*1.85, text.height+6) }

func (l *layout) measureAxes(m chart) {
	s := m.settings
	left, bottom := s.y, s.x
	leftTitle, bottomTitle := m.y.title, m.x.title
	if s.horizontal {
		left, bottom = s.x, s.y
		leftTitle, bottomTitle = m.x.title, m.y.title
	}
	l.left = l.axis(left, leftTitle)
	l.bottom = l.axis(bottom, bottomTitle)
	pad, width := l.padding, l.width
	gap := l.small * 0.4

	right := pad
	if len(l.legend) > 0 && !l.legendBelow {
		right += l.legendWidth + l.small*1.5
	}
	labels := l.categoryLabels(m, width-2*pad-right)
	pointRoom := l.pointLabelRoom(m)

	bottomHeight := l.bottom.tick
	if l.bottom.showLabel {
		bottomHeight += gap + l.small
		if !s.horizontal && m.x.categories != nil {
			for _, label := range labels {
				bottomHeight = max(bottomHeight, l.bottom.tick+gap+label.height)
			}
		}
	}
	if l.bottom.title.height > 0 {
		bottomHeight += l.bottom.title.height + gap
	}

	top := pad + l.small/2
	if l.title.height > 0 {
		top += l.title.height + gap
	}
	l.sideTitle = s.document && l.left.title.width > 0 && l.left.title.width+gap < width*.18
	if l.left.title.height > 0 && !l.sideTitle {
		top += l.left.title.height + gap
	}
	if !s.horizontal && (s.showValues || pointRoom > 0) {
		top += l.tiny + gap
	}
	if s.horizontal && pointRoom > 0 {
		right += min(width*0.23, pointRoom+gap)
	}
	l.height = max(l.height, top+l.small*2+pad+bottomHeight)
	plotHeight := l.height - top - pad - bottomHeight
	whole, exact := m.valueRange(l.bars)
	if s.horizontal {
		l.left.marks = l.categoryMarks(m, labels, plotHeight, l.left)
	} else {
		l.left.marks = l.valueMarks(whole, exact, plotHeight, max(56, 4*l.small))
	}

	x := pad + l.left.tick
	if l.left.showLabel {
		for _, mark := range l.left.marks {
			x = max(x, pad+l.left.tick+gap+mark.label.width)
		}
	}
	if l.sideTitle {
		x += l.left.title.width + 2*gap
	}
	w := max(width/20, width-x-right)
	if s.horizontal {
		l.bottom.marks = l.valueMarks(whole, exact, w, max(80, 5*l.small))
	} else {
		l.bottom.marks = l.categoryMarks(m, labels, w, l.bottom)
	}

	// Make room for the part of an end label that extends past the axis.
	if l.bottom.showLabel {
		var under, over float64
		for _, mark := range l.bottom.marks {
			under = max(under, mark.label.width/2-mark.at*w-(x-pad))
			over = max(over, mark.label.width/2-(1-mark.at)*w-(right-pad))
		}
		leftRoom := min(under, w/3)
		x += leftRoom
		w = max(width/20, w-leftRoom-min(over, w/3))
	}
	l.area = plotArea{x: x, y: top, w: w, h: plotHeight, horizontal: s.horizontal}
}

func (l layout) axis(settings axisSettings, title string) axisLayout {
	a := axisLayout{axisSettings: settings}
	if settings.showTick && settings.tickWidth > 0 {
		a.tick = min(settings.tickLength, l.width/16)
	}
	if a.showTitle {
		a.title = measureLabel(l.opts, title, l.small, l.width-2*l.padding)
	}
	return a
}

func (l layout) categoryLabels(m chart, width float64) []label {
	if m.x.categories == nil || !m.settings.x.showLabel {
		return nil
	}
	room := l.width * 0.3
	if !m.settings.horizontal {
		room = min(room, max(48, (width-48)/float64(l.slots)-8))
	}
	labels := make([]label, len(m.x.categories))
	for i, category := range m.x.categories {
		labels[i] = measureLabel(l.opts, category, l.small, room)
	}
	return labels
}

func (l layout) categoryMarks(m chart, labels []label, length float64, side axisLayout) []mark {
	if !side.showLabel && side.tick == 0 {
		return nil
	}
	var marks []mark
	if m.x.categories != nil {
		need := l.small
		for _, label := range labels {
			if m.settings.horizontal {
				need = max(need, label.height+l.small*0.25)
			} else {
				need = max(need, label.width+l.small*0.75)
			}
		}
		every := int(min(float64(l.slots), max(1, math.Ceil(need*float64(l.slots)/length))))
		for i := 0; i < l.slots; i += every {
			p := mark{at: (float64(i) + 0.5) / float64(l.slots)}
			if i < len(labels) {
				p.label = labels[i]
			}
			marks = append(marks, p)
		}
		return marks
	}

	spacing := max(80, 5*l.small)
	if m.settings.horizontal {
		spacing = max(32, 2*l.small)
	}
	r := m.x.domain
	for _, value := range r.ticks(tickStep(r, tickCount(length, spacing))) {
		at := 0.5
		if r.first != r.last {
			at = l.inset + r.fraction(value)*(1-2*l.inset)
		}
		m := mark{at: at}
		if side.showLabel {
			m.label = measureLabel(l.opts, valueLabel(value), l.small, l.width*0.3)
		}
		marks = append(marks, m)
	}
	return marks
}

func (l *layout) valueMarks(r interval, exact bool, length, spacing float64) []mark {
	step := tickStep(r, tickCount(length, spacing))
	if !exact {
		r = r.rounded(step)
	}
	l.values = r
	var marks []mark
	for _, value := range r.ticks(step) {
		label := measureLabel(l.opts, valueLabel(value), l.small, l.width*0.3)
		marks = append(marks, mark{at: r.fraction(value), label: label})
	}
	return marks
}

func (l layout) pointLabelRoom(m chart) float64 {
	var widest float64
	opts := l.opts
	opts.FontSize = l.tiny
	for _, s := range m.series {
		for _, point := range s.data[:m.visibleCount(s)] {
			if s.bar {
				if m.settings.horizontal && m.settings.showValues {
					widest = max(widest, opts.Measure(valueLabel(point.value)))
				}
			} else {
				widest = max(widest, opts.Measure(point.label))
			}
		}
	}
	return widest
}

func (l layout) drawGrid(d *scene.Drawing, document bool) {
	if document {
		// One dashed path per grid row keeps scene size linear in height.
		a := l.area
		dots := scene.Style{Class: "pele-grid", Stroke: "border", Width: 1.5, Dash: []float64{1, 19}, RoundCap: true}
		for y := a.y; y <= a.y+a.h; y += 20 {
			line(d, scene.Point{X: a.x, Y: y}, scene.Point{X: a.x + a.w, Y: y}, dots)
		}
		return
	}
	marks := l.left.marks
	if l.area.horizontal {
		marks = l.bottom.marks
	}
	for _, mark := range marks {
		l.area.rule(d, mark.at, scene.Style{Stroke: "surface-alt", Width: 1, Class: "pele-grid"})
	}
}

func (l layout) drawAxes(d *scene.Drawing) {
	a := l.area
	bottom := a.y + a.h
	gap := l.small * 0.4
	if l.left.showLine && l.left.lineWidth > 0 {
		line(d, scene.Point{X: a.x, Y: a.y}, scene.Point{X: a.x, Y: bottom}, scene.Style{Stroke: l.left.lineColor, Width: l.left.lineWidth, Class: "pele-axis"})
	}
	if l.bottom.showLine && l.bottom.lineWidth > 0 {
		line(d, scene.Point{X: a.x, Y: bottom}, scene.Point{X: a.x + a.w, Y: bottom}, scene.Style{Stroke: l.bottom.lineColor, Width: l.bottom.lineWidth, Class: "pele-axis"})
	}
	if zero := l.values.fraction(l.values.clamp(0)); l.bars > 0 && zero > 0 && zero < 1 {
		l.area.rule(d, zero, scene.Style{Stroke: "border", Width: 1, Class: "pele-zero-line"})
	}
	for _, mark := range l.left.marks {
		y := bottom - mark.at*a.h
		if a.horizontal {
			y = a.y + mark.at*a.h
		}
		if l.left.tick > 0 {
			line(d, scene.Point{X: a.x - l.left.tick, Y: y}, scene.Point{X: a.x, Y: y}, scene.Style{Stroke: l.left.tickColor, Width: l.left.tickWidth, Class: "pele-axis-tick"})
		}
		if l.left.showLabel {
			mark.label.draw(d, a.x-l.left.tick-gap, y, "end", scene.Style{Fill: l.left.labelColor, Class: "pele-axis-label"})
		}
	}
	for _, mark := range l.bottom.marks {
		x := a.x + mark.at*a.w
		if l.bottom.tick > 0 {
			line(d, scene.Point{X: x, Y: bottom}, scene.Point{X: x, Y: bottom + l.bottom.tick}, scene.Style{Stroke: l.bottom.tickColor, Width: l.bottom.tickWidth, Class: "pele-axis-tick"})
		}
		if l.bottom.showLabel {
			mark.label.draw(d, x, bottom+l.bottom.tick+gap+mark.label.height/2, "middle", scene.Style{Fill: l.bottom.labelColor, Class: "pele-axis-label"})
		}
	}
	titleX, titleY := l.padding, a.y-gap-l.left.title.height/2
	if l.sideTitle {
		titleY = a.y + a.h/2
	}
	l.left.title.draw(d, titleX, titleY, "start", scene.Style{Fill: l.left.titleColor, Class: "pele-axis-title"})
	y := l.height - l.padding - l.bottom.title.height/2
	if l.legendBelow {
		y -= l.legendHeight + l.padding
	}
	l.bottom.title.draw(d, a.x+a.w/2, y, "middle", scene.Style{Fill: l.bottom.titleColor, Class: "pele-axis-title"})
}

func (l layout) drawLegend(d *scene.Drawing, m chart) {
	if len(l.legend) == 0 {
		return
	}
	x := l.width - l.padding - l.legendWidth
	y := l.area.y + max(0, (l.area.h-l.legendHeight)/2)
	if l.legendBelow {
		x = (l.width - l.legendWidth) / 2
		y = l.height - l.padding - l.legendHeight
	}
	for _, item := range l.legend {
		row := l.legendRow(item.label)
		mid := y + row/2
		color := m.settings.seriesColor(item.index)
		size := l.swatchSize()
		if m.series[item.index].bar {
			d.Rect(x, mid-size/2, size, size, 2, scene.Style{Fill: color, Stroke: "none", Class: "pele-legend-item"})
		} else {
			line(d, scene.Point{X: x, Y: mid}, scene.Point{X: x + size, Y: mid}, scene.Style{Stroke: color, Width: 2, Class: "pele-legend-item"})
		}
		item.label.draw(d, x+size+l.small*0.6, mid, "start", scene.Style{Fill: "fg", Class: "pele-legend-label"})
		y += row
	}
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
