package wardley

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	nodeRadius  = 6.0
	parentSize  = 10.0
	labelOffset = 8.0
	arrowLength = 8.0
	arrowTrim   = arrowLength - 1
)

type mapLayout struct {
	drawing    scene.Drawing
	options    scene.Options
	width      float64
	height     float64
	small      float64
	tiny       float64
	labelRoom  float64
	anchorRoom float64
	minX, minY float64
	maxX, maxY float64
}

func (m *model) Layout(opts scene.Options) (scene.Drawing, error) {
	if !(opts.FontSize > 0) || math.IsInf(opts.FontSize, 0) {
		opts.FontSize = 16
	}
	if !(opts.Padding > 0) || math.IsInf(opts.Padding, 0) {
		opts.Padding = 8
	}
	opts.FontSize = min(256, max(1, opts.FontSize))
	opts.Padding = min(opts.Padding, 1e6)

	full := m.draw(opts, m.width, false)
	if !(opts.MaxWidth > 0) || full.Width <= opts.MaxWidth {
		return full, nil
	}
	floor := min(160, m.width)
	width := m.width
	drawing := m.draw(opts, width, true)
	for attempt := 0; attempt < 3 && drawing.Width > opts.MaxWidth && width > floor; attempt++ {
		width = max(floor, width-(drawing.Width-opts.MaxWidth))
		drawing = m.draw(opts, width, true)
	}
	if drawing.Width > full.Width {
		return full, nil
	}
	return drawing, nil
}

func (m *model) draw(opts scene.Options, width float64, tight bool) scene.Drawing {
	height := m.height * max(0.75, width/m.width)
	l := mapLayout{
		drawing: scene.Drawing{Title: m.accTitle, Description: m.description},
		options: opts, width: width, height: height, maxX: width, maxY: height,
		small: max(1, math.Round(opts.FontSize*0.8125)), tiny: max(1, math.Round(opts.FontSize*0.6875)),
		labelRoom: 4000, anchorRoom: 4000,
	}
	titleRoom, noteListRoom := 4000.0, 320.0
	if tight {
		l.labelRoom = max(64, min(120, width/2))
		l.anchorRoom = max(64, width/2)
		titleRoom = max(80, width)
		noteListRoom = max(80, width-20)
	}
	legendTop := l.drawFrame(m.stages, m.showGrid)
	positions := l.placeNodes(m.nodes)
	l.drawPipelines(positions, m.pipelines)
	l.drawLinks(positions, m.links)
	l.drawTrends(positions, m.trends)
	l.drawNodes(positions)
	l.drawAnnotations(m.annotations, m.annotationBox, legendTop, noteListRoom)
	l.drawNotes(m.notes)
	l.drawForces(m.accelerators, true)
	l.drawForces(m.deaccelerators, false)
	return l.finish(l.measure(m.title, opts.FontSize, titleRoom))
}

func (l *mapLayout) drawFrame(stages []stage, grid bool) float64 {
	if len(stages) == 0 {
		stages = []stage{{name: "Genesis"}, {name: "Custom Built"}, {name: "Product"}, {name: "Commodity"}}
	}
	custom := true
	for _, s := range stages {
		custom = custom && s.hasBoundary
	}
	var previous float64
	bottom := l.height
	stageStyle := scene.Style{Fill: "none", Stroke: "border", Dash: []float64{4, 4}, Class: "pele-wardley-stage"}
	for i, s := range stages {
		start, end := float64(i)/float64(len(stages)), float64(i+1)/float64(len(stages))
		if custom {
			start, end = previous, min(1, max(0, s.boundary))
			previous = end
		}
		if i > 0 {
			x := start * l.width
			l.drawing.Polyline([]scene.Point{{X: x}, {X: x, Y: l.height}}, stageStyle)
		}
		label := l.measure(s.name, l.small, max(48, math.Abs(end-start)*l.width-12))
		l.centered(label, (start+end)/2*l.width, l.height+8+label.height/2, scene.Style{Fill: "muted", Class: "pele-wardley-stage-label"})
		bottom = max(bottom, l.height+8+label.height)
	}
	if grid {
		style := scene.Style{Fill: "none", Stroke: "border", Dash: []float64{2, 6}, Class: "pele-wardley-grid"}
		for i := 1; i < 4; i++ {
			x, y := l.width*float64(i)/4, l.height*float64(i)/4
			l.drawing.Polyline([]scene.Point{{X: x}, {X: x, Y: l.height}}, style)
			l.drawing.Polyline([]scene.Point{{Y: y}, {X: l.width, Y: y}}, style)
		}
	}
	l.drawing.Polyline([]scene.Point{{}, {Y: l.height}, {X: l.width, Y: l.height}}, scene.Style{Fill: "none", Stroke: "line", Class: "pele-wardley-axis"})
	axisStyle := scene.Style{Fill: "fg", Class: "pele-wardley-axis-label"}
	xTitle := l.measure("Evolution", l.small, l.labelRoom)
	yTitle := l.measure("Visibility", l.small, l.labelRoom)
	l.centered(xTitle, l.width/2, bottom+6+xTitle.height/2, axisStyle)
	l.centered(yTitle, -8-yTitle.width/2, l.height/2, axisStyle)
	return bottom + 6 + xTitle.height + 10
}

func (l *mapLayout) project(p scene.Point) scene.Point {
	return scene.Point{X: p.X * l.width, Y: l.height - p.Y*l.height}
}

func (l *mapLayout) grow(left, top, right, bottom float64) {
	l.minX, l.minY = min(l.minX, left), min(l.minY, top)
	l.maxX, l.maxY = max(l.maxX, right), max(l.maxY, bottom)
}

func (l *mapLayout) finish(title label) scene.Drawing {
	left := min(l.minX, (l.width-title.width)/2)
	right := max(l.maxX, (l.width+title.width)/2)
	pad := l.options.Padding
	titleSpace := 0.0
	if title.height > 0 {
		titleSpace = title.height + 12
	}
	dx, dy := pad-left, pad+titleSpace-l.minY
	d := l.drawing
	d.Width = math.Ceil(right - left + 2*pad)
	d.Height = math.Ceil(l.maxY - l.minY + titleSpace + 2*pad)
	for i := range d.Elements {
		e := &d.Elements[i]
		if len(e.Points) == 0 {
			e.X, e.Y = e.X+dx, e.Y+dy
		}
		for j := range e.Points {
			e.Points[j].X += dx
			e.Points[j].Y += dy
		}
	}
	if title.text != "" {
		title.center(&d, dx+l.width/2, pad+title.height/2, scene.Style{Fill: "fg", Class: "pele-title"})
	}
	return d
}

type label struct {
	text                            string
	width, height, size, lineHeight float64
}

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func (l *mapLayout) measure(text string, size, room float64) label {
	if text == "" {
		return label{size: size}
	}
	opts := l.options
	opts.FontSize = size
	var lines []string
	for _, written := range labelBreak.Split(strings.TrimSpace(text), -1) {
		line := strings.TrimSpace(written)
		if opts.Measure(line) > room {
			line = wrapLine(line, opts, room)
		}
		lines = append(lines, line)
	}
	text = strings.Join(lines, "\n")
	leading := 1.5
	if strings.ContainsRune(text, '\n') {
		leading = 1.3
	}
	lineHeight := max(1, math.Round(size*leading))
	return label{
		text: text, width: min(opts.Measure(text), 1e6), size: size, lineHeight: lineHeight,
		height: float64(strings.Count(text, "\n")+1) * lineHeight,
	}
}

func wrapLine(text string, opts scene.Options, room float64) string {
	var lines []string
	var line string
	for word := range strings.FieldsSeq(text) {
		if line == "" {
			line = word
		} else if joined := line + " " + word; opts.Measure(joined) <= room {
			line = joined
		} else {
			lines = append(lines, line)
			line = word
		}
	}
	return strings.Join(append(lines, line), "\n")
}

func (b label) center(d *scene.Drawing, x, y float64, style scene.Style) {
	if b.text != "" {
		d.Label(x, y+(b.lineHeight-b.height)/2+b.size*0.35, b.text, b.size, "middle", style)
	}
}

func (l *mapLayout) centered(b label, x, y float64, style scene.Style) {
	l.grow(x-b.width/2, y-b.height/2, x+b.width/2, y+b.height/2)
	b.center(&l.drawing, x, y, style)
}

func (l *mapLayout) starting(b label, x, y float64, style scene.Style) {
	l.grow(x, y-b.size, x+b.width, y-b.size+b.height+4)
	if b.text != "" {
		l.drawing.Label(x, y, b.text, b.size, "start", style)
	}
}
