package quadrant

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type box struct{ left, top, right, bottom float64 }

func (b box) width() float64  { return b.right - b.left }
func (b box) height() float64 { return b.bottom - b.top }

func (b box) intersects(other box) bool {
	return b.width() > 0 && b.height() > 0 && b.left < other.right && b.right > other.left && b.top < other.bottom && b.bottom > other.top
}

func (b box) contains(other box) bool {
	return b.left <= other.left && b.right >= other.right && b.top <= other.top && b.bottom >= other.bottom
}

type layout struct {
	opts                                 scene.Options
	width, height, padding               float64
	title                                label
	x, y                                 [2]label
	xBelow, yRight                       bool
	xPadding, yPadding, pointPadding     float64
	quadrantSize, pointSize, radiusLimit float64
	area                                 box
}

func (m chart) Layout(opts scene.Options) (scene.Drawing, error) {
	l := m.measure(opts)
	d := scene.Drawing{Width: l.width, Height: l.height, Title: m.accTitle, Description: m.description}
	if d.Title == "" {
		d.Title = m.title
	}
	l.title.draw(&d, l.width/2, l.padding+l.title.height/2, "middle", scene.Style{Fill: m.settings.titleColor, Class: "pele-title"})
	taken := l.drawQuadrants(&d, m)
	l.drawAxes(&d, m.settings)
	l.drawPoints(&d, m, taken)
	return d, nil
}

func (m chart) measure(opts scene.Options) layout {
	s := m.settings
	width := s.width
	if opts.MaxWidth > 0 {
		width = max(1, min(width, opts.MaxWidth))
	}
	height := max(1, math.Round(s.height*width/s.width))
	short := min(width, height)
	pad := s.padding
	if pad < 0 {
		pad = positive(opts.Padding, 8)
	}
	pad = min(pad, short*0.20)
	size := positive(opts.FontSize, 16)
	fontLimit := min(width*0.14, height*0.20)
	font := func(configured, fallback float64) float64 {
		return min(fontLimit, positive(configured, fallback))
	}
	l := layout{
		opts: opts, width: width, height: height, padding: pad,
		xBelow: s.xBelow || len(m.points) > 0, yRight: s.yRight,
		xPadding: min(s.xPadding, height*0.10), yPadding: min(s.yPadding, width*0.10),
		pointPadding: min(s.pointPadding, short*0.10), radiusLimit: short / 4,
		quadrantSize: font(s.quadrantSize, size), pointSize: font(s.pointSize, size*0.75),
	}
	l.reserveBoundaryMarks(m)
	pad = l.padding
	l.title = measureLabel(opts, m.title, font(s.titleSize, size), width-2*pad)

	ySpace := 0.0
	for i, name := range m.y {
		l.y[i] = measureLabel(opts, name, font(s.ySize, size*0.875), width*0.3)
		if l.y[i].height > 0 {
			ySpace = max(ySpace, l.y[i].width+l.yPadding)
		}
	}
	plotWidth := width - 2*pad - ySpace
	room := plotWidth
	if m.x[0] != "" && m.x[1] != "" {
		room = plotWidth * 0.45
	}
	for i, name := range m.x {
		l.x[i] = measureLabel(opts, name, font(s.xSize, size*0.875), room)
	}
	xSpace := max(l.x[0].height, l.x[1].height)
	if xSpace > 0 {
		xSpace += l.xPadding
	}
	titleSpace := l.title.height
	if titleSpace > 0 {
		titleSpace += min(s.titlePadding, height*0.12)
	}
	left, top := pad, pad+titleSpace
	if !l.yRight {
		left += ySpace
	}
	if !l.xBelow {
		top += xSpace
	}
	minHeight := max(short/8, 2*max(l.y[0].height, l.y[1].height)+l.yPadding)
	l.height = max(height, 2*pad+titleSpace+xSpace+minHeight)
	plotHeight := l.height - 2*pad - titleSpace - xSpace
	l.area = box{left, top, left + plotWidth, top + plotHeight}
	return l
}

func (l *layout) reserveBoundaryMarks(m chart) {
	for _, p := range m.points {
		if p.visible() && (p.x == 0 || p.x == 1 || p.y == 0 || p.y == 1) {
			_, reach, _ := l.pointStyle(p, m.settings)
			l.padding = max(l.padding, min(reach, min(l.width, l.height)*0.20))
		}
	}
}

func (l layout) drawQuadrants(d *scene.Drawing, m chart) []box {
	a := l.area
	gap := min(4, a.width()/4, a.height()/4)
	w, h := (a.width()-gap)/2, (a.height()-gap)/2
	taken := []box{
		{a.left + w, a.top, a.right - w, a.bottom},
		{a.left, a.top + h, a.right, a.bottom - h},
	}
	for i, name := range m.quadrants {
		x, y := a.left, a.top
		if i == 0 || i == 3 {
			x = a.right - w
		}
		if i >= 2 {
			y = a.bottom - h
		}
		fill := scene.Style{Fill: m.settings.quadrantFill[i], Stroke: m.settings.borderColor, Width: 1, Class: "pele-quadrant", ID: strconv.Itoa(i + 1)}
		d.Rect(x, y, w, h, min(4, w/4, h/4), fill)
		text := measureLabel(l.opts, name, l.quadrantSize, w*0.9)
		cx, cy := x+w/2, y+h/2
		if len(m.points) > 0 {
			cy = y + min(m.settings.quadrantTextPadding, h/5) + text.height/2
		}
		text.draw(d, cx, cy, "middle", scene.Style{Fill: m.settings.quadrantText[i], Class: "pele-quadrant-label"})
		taken = append(taken, text.bounds(cx, cy))
	}
	return taken
}

func (l layout) drawAxes(d *scene.Drawing, s settings) {
	a := l.area
	xHeight := max(l.x[0].height, l.x[1].height)
	y := a.top - l.xPadding - xHeight/2
	if l.xBelow {
		y = a.bottom + l.xPadding + xHeight/2
	}
	xPaint := scene.Style{Fill: s.xColor, Class: "pele-axis-label pele-x-axis-label"}
	if l.x[1].height > 0 {
		l.x[0].draw(d, a.left+a.width()/4, y, "middle", xPaint)
		l.x[1].draw(d, a.right-a.width()/4, y, "middle", xPaint)
	} else {
		l.x[0].draw(d, a.left, y, "start", xPaint)
	}

	x, anchor := a.left-l.yPadding, "end"
	if l.yRight {
		x, anchor = a.right+l.yPadding, "start"
	}
	yPaint := scene.Style{Fill: s.yColor, Class: "pele-axis-label pele-y-axis-label"}
	if l.y[1].height > 0 {
		l.y[0].draw(d, x, a.bottom-a.height()/4, anchor, yPaint)
		l.y[1].draw(d, x, a.top+a.height()/4, anchor, yPaint)
	} else {
		l.y[0].draw(d, x, a.bottom-l.y[0].height/2, anchor, yPaint)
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

func (l label) bounds(x, y float64) box {
	return box{x - l.width/2, y - l.height/2, x + l.width/2, y + l.height/2}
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
