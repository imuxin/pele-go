package railroad

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	lead       = 12.0
	headingGap = 6.0
	ruleGap    = 18.0
	countSize  = 12.0
	arrowSize  = 7.0
)

type settings struct {
	font, nodePadding, gap, separation, arc, marker, stroke float64
}

func readSettings(config map[string]any) settings {
	section, _ := config["railroad"].(map[string]any)
	s := settings{
		font:        setting(section, "fontSize", 0, 200),
		nodePadding: setting(section, "padding", -1, 200),
		gap:         setting(section, "horizontalSeparation", 16, 500),
		separation:  setting(section, "verticalSeparation", 10, 500),
		arc:         setting(section, "arcRadius", 10, 200),
		marker:      setting(section, "markerRadius", 4, 50),
		stroke:      setting(section, "strokeWidth", 0, 20),
	}
	if show, ok := section["showMarkers"].(bool); ok && !show {
		s.marker = 0
	}
	return s
}

func setting(section map[string]any, name string, fallback, ceiling float64) float64 {
	var value float64
	switch n := section[name].(type) {
	case float64:
		value = n
	case int:
		value = float64(n)
	default:
		return fallback
	}
	if value < 0 || !finite(value) {
		return fallback
	}
	return min(value, ceiling)
}

type metrics struct {
	settings
	options                       scene.Options
	size, headingSize, nodeHeight float64
	turn                          float64
}

type positionedRule struct {
	name string
	body box
}

type diagramLayout struct {
	metrics
	width, padding float64
	title          []string
	rules          []positionedRule
}

func (m *model) Layout(opts scene.Options) (scene.Drawing, error) {
	natural := m.measure(opts, math.Inf(1))
	if finite(opts.MaxWidth) && opts.MaxWidth > 0 && natural.width > opts.MaxWidth {
		if compact := m.measure(opts, opts.MaxWidth); compact.width < natural.width {
			natural = compact
		}
	}
	return natural.draw(m), nil
}

func (m *model) measure(opts scene.Options, maxWidth float64) diagramLayout {
	style := m.settings
	headingSize := positive(opts.FontSize, 16, 256)
	size := max(1, math.Round(headingSize*0.875))
	if style.font > 0 {
		size = max(1, style.font)
		headingSize = size
	}
	height := math.Round(1.5 * size)
	if style.nodePadding < 0 {
		style.nodePadding = 12
		height += 9
	} else {
		height += 2 * style.nodePadding
	}
	if !math.IsInf(maxWidth, 1) {
		style.arc = min(style.arc, 6)
		style.gap = min(style.gap, 12)
	}
	pad := max(positive(opts.Padding, 8, 1e6), style.stroke/2)
	layout := diagramLayout{
		metrics: metrics{
			settings: style, options: opts, size: size, headingSize: headingSize,
			nodeHeight: even(height), turn: max(4, style.arc),
		},
		padding: pad,
		rules:   make([]positionedRule, 0, len(m.rules)),
	}
	layout.title = layout.titleLines(m.title, max(0, min(4000, maxWidth-2*pad)))
	var width float64
	for _, line := range layout.title {
		width = max(width, layout.textWidth(line, headingSize))
	}
	leads := 2*lead + 4*style.marker
	room := max(0, maxWidth-(2*pad+leads))
	for _, r := range m.rules {
		body := layout.measureExpression(r.definition, room)
		name := literalText(r.name)
		width = max(width, body.width+leads, layout.textWidth(name, headingSize))
		layout.rules = append(layout.rules, positionedRule{name: r.name, body: body})
	}
	layout.width = math.Ceil(width + 2*pad)
	return layout
}

func (l *diagramLayout) draw(m *model) scene.Drawing {
	d := scene.Drawing{Width: l.width, Title: m.accTitle, Description: m.description}
	if d.Title == "" {
		d.Title = m.title
	}
	pad := l.padding
	headingHeight := math.Round(l.headingSize * 1.5)
	for i, line := range l.title {
		d.Label(l.width/2, pad+float64(i)*headingHeight+l.headingSize, line, l.headingSize, "middle", scene.Style{Class: "pele-title"})
	}
	bottom := pad + float64(len(l.title))*headingHeight
	top := bottom
	if len(l.title) > 0 {
		top += 16
	}
	p := painter{metrics: &l.metrics, drawing: &d}
	for _, r := range l.rules {
		d.Label(pad, top+headingHeight/2+l.headingSize*0.35, literalText(r.name), l.headingSize, "start", scene.Style{Class: "pele-rule-name", ID: r.name})
		y := top + headingHeight + headingGap + r.body.up
		start := pad + 2*l.marker
		left := start + lead
		right := left + r.body.width
		end := right + lead
		p.horizontal(start, left, y)
		p.horizontal(right, end, y)
		p.draw(r.body, left, y)
		if l.marker > 0 {
			d.Ellipse(pad+l.marker, y, l.marker, l.marker, scene.Style{Fill: "line", Stroke: "none", Class: "pele-marker pele-start"})
			d.Ellipse(end+l.marker, y, l.marker, l.marker, scene.Style{Fill: "line", Stroke: "none", Class: "pele-marker pele-end"})
		}
		bottom = y + max(r.body.down, l.marker)
		top = bottom + l.separation + ruleGap
	}
	d.Height = math.Ceil(bottom + pad)
	return d
}

var titleBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func (m *metrics) titleLines(title string, room float64) []string {
	if strings.TrimSpace(title) == "" {
		return nil
	}
	var lines []string
	for _, line := range titleBreak.Split(title, -1) {
		line = strings.TrimSpace(line)
		if m.textWidth(line, m.headingSize) <= room {
			lines = append(lines, line)
			continue
		}
		var row string
		for _, word := range strings.Fields(line) {
			if row == "" {
				row = word
			} else if joined := row + " " + word; m.textWidth(joined, m.headingSize) <= room {
				row = joined
			} else {
				lines = append(lines, row)
				row = word
			}
		}
		lines = append(lines, row)
	}
	return lines
}

func (m *metrics) textWidth(text string, size float64) float64 {
	opts := m.options
	opts.FontSize = size
	return min(opts.Measure(text), 1e9)
}

func even(value float64) float64 { return 2 * math.Ceil(value/2) }

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func positive(value, fallback, ceiling float64) float64 {
	if value <= 0 || !finite(value) {
		return fallback
	}
	return min(value, ceiling)
}
