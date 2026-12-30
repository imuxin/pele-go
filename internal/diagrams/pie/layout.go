package pie

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	defaultRadius = 120.0
	minRadius     = 70.0
	swatch        = 12.0
	legendGap     = 32.0
	outsideGap    = 14.0
	turn          = 2 * math.Pi
)

type entryLayout struct {
	share, percentWidth float64
	percent, color      string
	legend              label
	rowHeight           float64
}

type chartLayout struct {
	document                  bool
	title                     label
	entries                   []entryLayout
	legendWidth, legendHeight float64
	width, height, diameter   float64
	radius, padding, small    float64
	legendPosition            string
}

func (m chart) Layout(opts scene.Options) (scene.Drawing, error) {
	if opts.FontSize <= 0 || math.IsNaN(opts.FontSize) || math.IsInf(opts.FontSize, 0) {
		opts.FontSize = 16
	}
	if opts.Padding <= 0 || math.IsNaN(opts.Padding) || math.IsInf(opts.Padding, 0) {
		opts.Padding = 8
	}
	room := 4000.0
	if opts.MaxWidth > 0 {
		room = max(80, opts.MaxWidth-2*opts.Padding)
	}
	l := chartLayout{
		title: layoutLiteralLabel(m.title, opts, room), padding: opts.Padding,
		small: max(1, math.Round(opts.FontSize*0.875)), legendPosition: m.legendPosition,
	}
	radius := defaultRadius
	if m.document {
		l.document = true
		l.small = max(1, math.Round(opts.FontSize*.75))
		radius = 110
	}
	l.measureEntries(m, opts, room)
	if m.document && l.legendHeight > 0 && opts.MaxWidth <= 0 {
		l.legendWidth = max(122, l.legendWidth)
	}
	l.size(radius, m.textPosition)
	if opts.MaxWidth > 0 && l.width > opts.MaxWidth {
		if l.legendPosition == "left" || l.legendPosition == "right" {
			l.legendPosition = "bottom"
			l.size(l.radius, m.textPosition)
		}
		for attempts := 0; attempts < 3 && l.width > opts.MaxWidth && l.radius > minRadius; attempts++ {
			l.size(max(minRadius, l.radius-(l.width-opts.MaxWidth)/2), m.textPosition)
		}
	}
	return l.draw(m), nil
}

func (l *chartLayout) measureEntries(m chart, opts scene.Options, room float64) {
	var largest, total float64
	for _, s := range m.sections {
		largest = max(largest, s.value)
		total += s.value
	}
	scale := 1.0
	if math.IsInf(total, 0) {
		// Scaling first keeps a finite total when several values approach MaxFloat64.
		scale, total = largest, 0
		for _, s := range m.sections {
			total += s.value / scale
		}
	}
	opts.FontSize = l.small
	for i, s := range m.sections {
		entry := entryLayout{color: "series-" + strconv.Itoa(i%8+1)}
		if total > 0 {
			entry.share = (s.value / scale) / total
		}
		if entry.share*100 >= 1 {
			entry.percent = strconv.Itoa(int(math.Round(entry.share*100))) + "%"
			entry.percentWidth = opts.Measure(entry.percent)

		}
		if l.legendPosition != "none" {
			text := s.label
			if m.showData {
				text += " [" + formatValue(s.value) + "]"
			}
			entry.legend = layoutLabel(text, opts, room-swatch-8)
			entry.rowHeight = max(26, entry.legend.height+8)
			if m.document {
				entry.rowHeight = max(24, entry.legend.height+4)
			}
			l.legendWidth = max(l.legendWidth, swatch+8+entry.legend.width)
			l.legendHeight += entry.rowHeight
		}
		l.entries = append(l.entries, entry)
	}
}

func (l *chartLayout) outside(e entryLayout, radius, textPosition float64) bool {
	padding := 6.0
	if l.document {
		padding = 0
	}
	chord := 2 * radius * textPosition * math.Sin(e.share*math.Pi)
	return e.percent != "" && e.share < 0.5 && chord < e.percentWidth+padding
}

func (l *chartLayout) size(radius, textPosition float64) {
	l.radius = radius
	var margin float64
	for _, e := range l.entries {
		if l.outside(e, radius, textPosition) {
			margin = max(margin, outsideGap+max(e.percentWidth, l.small)/2)
		}
	}
	l.diameter = 2 * (radius + margin)
	width, height := l.diameter, l.diameter
	if l.legendHeight > 0 {
		switch l.legendPosition {
		case "left", "right":
			width += legendGap + l.legendWidth
			height = max(height, l.legendHeight)
		case "top", "bottom":
			width = max(width, l.legendWidth)
			height += 20 + l.legendHeight
		case "center":
			width = max(width, l.legendWidth)
			height = max(height, l.legendHeight)
		}
	}
	l.width = math.Ceil(max(width, l.title.width) + 2*l.padding)
	l.height = math.Ceil(height + l.titleHeight() + 2*l.padding)
}

func (l chartLayout) titleHeight() float64 {
	if l.title.height > 0 {
		if l.document {
			return max(36, l.title.height+10)
		}
		return l.title.height + 16
	}
	return 0
}

func (l chartLayout) draw(m chart) scene.Drawing {
	d := scene.Drawing{Width: l.width, Height: l.height, Title: m.accTitle, Description: m.description}
	if d.Title == "" {
		d.Title = m.title
	}
	l.title.draw(&d, l.width/2, l.padding, "middle", scene.Style{Fill: "fg", Class: "pele-title", Bold: l.document})
	cx, cy, lx, ly := l.positions()
	l.drawSlices(&d, cx, cy, m.textPosition, m.donutHole*l.radius)
	if l.legendHeight > 0 {
		for _, e := range l.entries {
			y := ly + e.rowHeight/2
			d.Rect(lx, y-swatch/2, swatch, swatch, 2, scene.Style{Fill: e.color, Class: "pele-legend-item"})
			e.legend.draw(&d, lx+swatch+8, y-e.legend.height/2, "start", scene.Style{Fill: "fg", Class: "pele-legend-label"})
			ly += e.rowHeight
		}
	}
	return d
}

func (l chartLayout) positions() (cx, cy, lx, ly float64) {
	half := l.diameter / 2
	top := l.padding + l.titleHeight()
	cx = l.width / 2
	cy = top + (l.height-top-l.padding)/2
	lx = cx - l.legendWidth/2
	ly = cy - l.legendHeight/2
	if l.legendHeight == 0 {
		return
	}
	switch l.legendPosition {
	case "left":
		lx = cx - (l.diameter+legendGap+l.legendWidth)/2
		cx = lx + l.legendWidth + legendGap + half
	case "right":
		cx -= (legendGap + l.legendWidth) / 2
		lx = cx + half + legendGap
	case "top":
		ly = top
		cy = ly + l.legendHeight + 20 + half
	case "bottom":
		cy = top + half
		ly = top + l.diameter + 20
	}
	return
}

func (l chartLayout) drawSlices(d *scene.Drawing, cx, cy, textPosition, inner float64) {
	var angle float64
	for _, e := range l.entries {
		// A slice too small for a percentage still contributes its arc.
		if e.share <= 0 || (!l.document && e.percent == "") {
			continue
		}
		end := angle + e.share*turn
		style := scene.Style{Fill: e.color, Stroke: "bg", Width: 1, Class: "pele-slice"}
		if e.share == 1 && inner == 0 {
			d.Ellipse(cx, cy, l.radius, l.radius, style)
		} else {
			if e.share == 1 {
				// The polygon's seam closes the ring through the inner arc.
				style.Stroke = "none"
			}
			d.Polygon(sector(cx, cy, angle, end, l.radius, inner), style)
		}
		angle = end
	}
	if angle == 0 {
		d.Ellipse(cx, cy, l.radius, l.radius, scene.Style{Fill: "none", Stroke: "border", Width: 1, Class: "pele-slice"})
		return
	}

	type placedLabel struct{ x, y, width float64 }
	var placed []placedLabel
	angle = 0
	for _, e := range l.entries {
		if e.percent == "" {
			if l.document {
				angle += e.share * turn
			}
			continue
		}
		halfArc := e.share * math.Pi
		mid := angle + halfArc
		angle += 2 * halfArc
		position := point(cx, cy, mid, l.radius*textPosition)
		fill := "bg"
		if l.outside(e, l.radius, textPosition) {
			fill = "fg"
			rim := l.radius + outsideGap
			for attempt := 0; attempt < 360; attempt++ {
				position = point(cx, cy, mid+float64(attempt)*2/rim, rim)
				clear := true
				for _, previous := range placed {
					if math.Abs(position.X-previous.x) < (e.percentWidth+previous.width)/2+2 && math.Abs(position.Y-previous.y) < l.small+2 {
						clear = false
						break
					}
				}
				if clear {
					break
				}
			}
			placed = append(placed, placedLabel{position.X, position.Y, e.percentWidth})
		}
		d.Label(position.X, position.Y+l.small*0.35, e.percent, l.small, "middle", scene.Style{Fill: fill, Class: "pele-slice-label", Bold: l.document})
	}
}

// The outer and inner arcs wind in opposite directions, leaving the hole open.
func sector(cx, cy, start, end, outer, inner float64) []scene.Point {
	steps := max(1, int(math.Ceil((end-start)/(math.Pi/36))))
	points := make([]scene.Point, 0, 2*(steps+1))
	for i := 0; i <= steps; i++ {
		angle := start + (end-start)*float64(i)/float64(steps)
		points = append(points, point(cx, cy, angle, outer))
	}
	if inner == 0 {
		return append(points, scene.Point{X: cx, Y: cy})
	}
	for i := steps; i >= 0; i-- {
		angle := start + (end-start)*float64(i)/float64(steps)
		points = append(points, point(cx, cy, angle, inner))
	}
	return points
}

func point(cx, cy, angle, radius float64) scene.Point {
	return scene.Point{X: cx + math.Sin(angle)*radius, Y: cy - math.Cos(angle)*radius}
}

type label struct {
	lines               []string
	width, height, size float64
	rich                *scene.TextLayout
}

var labelBreak = regexp.MustCompile(`(?i)<br\s*/?>|\\n|\r\n?|\n`)

func layoutLabel(text string, opts scene.Options, maxWidth float64) label {
	if rich, ok := opts.LayoutText(text, maxWidth, opts.FontSize*1.5, false); ok {
		return label{width: rich.Width, height: rich.Height, size: opts.FontSize, rich: &rich}
	} else {
		text = rich.PlainText(text)
	}
	return layoutLiteralLabel(text, opts, maxWidth)
}

func layoutLiteralLabel(text string, opts scene.Options, maxWidth float64) label {
	l := label{size: opts.FontSize}
	if text == "" {
		return l
	}
	for _, line := range labelBreak.Split(text, -1) {
		if opts.Measure(line) <= maxWidth {
			l.lines = append(l.lines, line)
			continue
		}
		var current string
		for _, word := range strings.Fields(line) {
			if current == "" {
				current = word
			} else if joined := current + " " + word; opts.Measure(joined) <= maxWidth {
				current = joined
			} else {
				l.lines = append(l.lines, current)
				current = word
			}
		}
		l.lines = append(l.lines, current)
	}
	for _, line := range l.lines {
		l.width = max(l.width, opts.Measure(line))
	}
	l.height = float64(len(l.lines)) * l.size * 1.5
	return l
}

func (l label) draw(d *scene.Drawing, x, top float64, anchor string, style scene.Style) {
	if l.rich != nil {
		l.rich.Draw(d, x, top, anchor, style)
		return
	}
	for i, line := range l.lines {
		if line != "" {
			d.Label(x, top+(1.1+1.5*float64(i))*l.size, line, l.size, anchor, style)
		}
	}
}
