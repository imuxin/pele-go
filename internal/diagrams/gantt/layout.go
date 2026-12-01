package gantt

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const (
	defaultWidth = 800.0
	minPlotWidth = 240.0
	labelGap     = 8.0
)

type layoutSettings struct {
	width, left, right, top, gridStart float64
	font, sectionFont, bar, gap        float64
	sectionStyles                      int
	compact                            bool
}

func newLayoutSettings(config map[string]any) layoutSettings {
	mode, _ := config["displayMode"].(string)
	return layoutSettings{
		width: setting(config, "useWidth", 100, 20_000, defaultWidth),
		left:  setting(config, "leftPadding", 0, 2000, -1), right: setting(config, "rightPadding", 0, 2000, -1),
		top: setting(config, "topPadding", 0, 2000, 0), gridStart: setting(config, "gridLineStartPadding", 0, 2000, -1),
		font: setting(config, "fontSize", 4, 72, 0), sectionFont: setting(config, "sectionFontSize", 4, 72, 0),
		bar: setting(config, "barHeight", 4, 400, 0), gap: setting(config, "barGap", 0, 400, -1),
		sectionStyles: int(math.Round(setting(config, "numberSectionStyles", 1, 1000, 4))), compact: mode == "compact",
	}
}

func setting(config map[string]any, key string, low, high, fallback float64) float64 {
	var n float64
	switch value := config[key].(type) {
	case float64:
		n = value
	case int:
		n = float64(value)
	default:
		return fallback
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return min(max(low, n), high)
}

func (m chart) Layout(opts scene.Options) (scene.Drawing, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if !validTime(now) {
		return scene.Drawing{}, &syntax.Error{Code: syntax.CodeSemantic, Message: "Gantt clock is outside the supported calendar."}
	}
	days := m.calendar()
	spans, err := m.schedule(now, days)
	if err != nil {
		return scene.Drawing{}, err
	}
	if opts.FontSize <= 0 || math.IsNaN(opts.FontSize) || math.IsInf(opts.FontSize, 0) {
		opts.FontSize = 16
	}
	if opts.Padding <= 0 || math.IsNaN(opts.Padding) || math.IsInf(opts.Padding, 0) {
		opts.Padding = 8
	}
	return m.draw(opts, now, spans, days), nil
}

type dateAxis struct {
	start, end  time.Time
	left, right float64
	ready       bool
}

func axisRange(spans []span) dateAxis {
	var axis dateAxis
	for _, s := range spans {
		if !s.ready {
			continue
		}
		if !axis.ready || s.start.Before(axis.start) {
			axis.start = s.start
		}
		if end := s.visualEnd(); !axis.ready || end.After(axis.end) {
			axis.end = end
		}
		axis.ready = true
	}
	return axis
}

func (a dateAxis) x(t time.Time) float64 {
	start, end := a.start.UnixMilli(), a.end.UnixMilli()
	if end == start {
		return (a.left + a.right) / 2
	}
	fraction := float64(t.UnixMilli()-start) / float64(end-start)
	return a.left + fraction*(a.right-a.left)
}

type plot struct {
	axis              dateAxis
	top, bottom, grid float64
	bar, gap          float64
	tickHeight        float64
	tasks, labels     scene.Options
}

func (m chart) draw(opts scene.Options, now time.Time, spans []span, days calendar) scene.Drawing {
	pad := opts.Padding
	d := scene.Drawing{Title: m.accTitle, Description: m.description}
	if d.Title == "" {
		d.Title = m.title
	}
	if len(m.tasks) == 0 {
		d.Width = math.Ceil(max(1, opts.Measure(m.title)) + 2*pad)
		d.Height = math.Ceil(max(1, labelHeight(m.title, opts.FontSize)) + 2*pad)
		m.drawTitle(&d, opts)
		return d
	}

	p := plot{axis: axisRange(spans), tasks: opts, labels: opts, bar: m.settings.bar, gap: m.settings.gap}
	p.tasks.FontSize = m.settings.font
	if p.tasks.FontSize == 0 {
		p.tasks.FontSize = max(1, math.Round(opts.FontSize*0.8125))
	}
	p.labels.FontSize = m.settings.sectionFont
	if p.labels.FontSize == 0 {
		p.labels.FontSize = p.tasks.FontSize
	}
	if p.bar == 0 {
		p.bar = math.Round(p.tasks.FontSize * 1.85)
	}
	if p.gap < 0 {
		p.gap = math.Round(p.bar / 4)
	}
	axisFormat := m.axisFormat
	if axisFormat == "" {
		axisFormat = "%Y-%m-%d"
		if m.format.template == "D" {
			axisFormat = "%d"
		}
	}
	tickOpts := opts
	tickOpts.FontSize = max(1, math.Round(opts.FontSize*0.75))
	p.tickHeight = math.Round(tickOpts.FontSize * 1.75)
	sampleWidth := 0.0
	if p.axis.ready {
		sampleWidth = max(tickOpts.Measure(formatAxis(axisFormat, p.axis.start)), tickOpts.Measure(formatAxis(axisFormat, p.axis.end)))
	}
	left, right := m.settings.left, m.settings.right
	if left < 0 {
		left = sampleWidth / 2
		for _, section := range m.sections {
			if section != "" {
				left = max(left, p.labels.Measure(section)+2*labelGap)
			}
		}
	}
	if right < 0 {
		right = max(16, sampleWidth/2)
	}
	if slices.ContainsFunc(m.tasks, func(t task) bool { return t.has(milestone) }) {
		left, right = max(left, p.bar/2), max(right, p.bar/2)
	}
	target := m.settings.width
	if opts.MaxWidth > 0 {
		target = min(target, max(280, opts.MaxWidth))
	}
	p.axis.left = pad + left
	p.axis.right = p.axis.left + max(minPlotWidth, target-p.axis.left-right-pad)

	head := pad
	if m.title != "" {
		head += labelHeight(m.title, opts.FontSize) + 12
	}
	if m.topAxis {
		head += p.tickHeight
	}
	p.top = max(head, m.settings.top)
	p.grid = p.top
	if m.settings.gridStart >= 0 {
		p.grid = min(p.top, max(head, m.settings.gridStart))
	}
	bands, centers, bottom := m.rows(spans, p)
	p.bottom = bottom
	var content, ticks scene.Drawing
	extent := p.axis.right + right
	if p.axis.ready {
		p.drawExcluded(&d, days)
		count := int(max(2, min(10, (p.axis.right-p.axis.left)/(sampleWidth+24))))
		limit := int(min(1000, math.Ceil((p.axis.right-p.axis.left)/3)))
		p.drawAxis(&ticks, axisTicks(p.axis.start, p.axis.end, m.interval, m.weekday, count, limit), axisFormat, tickOpts, m.topAxis, &extent)
		if !m.today.off && p.axis.end.After(p.axis.start) && !now.Before(p.axis.start) && !now.After(p.axis.end) {
			x := p.axis.x(now)
			line(&ticks, x, p.grid, x, p.bottom, m.today.style)
		}
	}
	levels := p.drawTasks(&content, m.tasks, spans, centers, &extent)
	d.Width = math.Ceil(max(extent+pad, opts.Measure(m.title)+2*pad))
	d.Height = math.Ceil(p.bottom + p.tickHeight + float64(levels)*labelHeight("X", p.tasks.FontSize) + 4 + pad)
	background := m.drawBands(bands, p, d.Width, pad)
	d.Elements = append(background, d.Elements...)
	d.Elements = append(d.Elements, ticks.Elements...)
	d.Elements = append(d.Elements, content.Elements...)
	m.drawTitle(&d, opts)
	return d
}

type band struct {
	label  string
	top, h float64
}

func (m chart) rows(spans []span, p plot) ([]band, []float64, float64) {
	sections := make([][]int, len(m.sections))
	firstByName := make(map[string]int)
	for i, t := range m.tasks {
		if t.has(vertical) {
			continue
		}
		section := t.section
		if m.settings.compact {
			name := m.sections[section]
			if first, ok := firstByName[name]; ok {
				section = first
			} else {
				firstByName[name] = section
			}
		}
		sections[section] = append(sections[section], i)
	}
	var bands []band
	centers := make([]float64, len(m.tasks))
	y, rowHeight := p.top, p.bar+p.gap
	for section, group := range sections {
		if len(group) == 0 {
			continue
		}
		rows := len(group)
		for row, i := range group {
			centers[i] = float64(row)
		}
		if m.settings.compact {
			rows = packRows(group, spans, centers)
		}
		name := m.sections[section]
		height := max(float64(rows)*rowHeight, labelHeight(name, p.labels.FontSize)+p.gap)
		bands = append(bands, band{label: name, top: y, h: height})
		offset := y + (height-float64(rows-1)*rowHeight)/2
		for _, i := range group {
			centers[i] = offset + centers[i]*rowHeight
		}
		y += height
	}
	return bands, centers, max(y, p.top+rowHeight)
}

func packRows(group []int, spans []span, rows []float64) int {
	slices.SortStableFunc(group, func(i, j int) int {
		a, b := spans[i], spans[j]
		if a.ready && b.ready {
			return a.start.Compare(b.start)
		}
		if a.ready != b.ready {
			if a.ready {
				return -1
			}
			return 1
		}
		return 0
	})
	var free []time.Time
	count := 0
	for _, i := range group {
		s := spans[i]
		if !s.ready {
			rows[i] = float64(len(free) + count)
			count++
			continue
		}
		row := 0
		for row < len(free) && s.start.Before(free[row]) {
			row++
		}
		end := s.visualEnd()
		if row == len(free) {
			free = append(free, end)
		} else {
			free[row] = end
		}
		rows[i] = float64(row)
	}
	return len(free) + count
}

func (m chart) drawBands(bands []band, p plot, width, pad float64) []scene.Element {
	var d scene.Drawing
	for i, band := range bands {
		style := i % m.settings.sectionStyles
		if band.label != "" || len(bands) > 1 {
			fill := "none"
			if style%2 == 0 {
				fill = "surface"
			}
			d.Rect(0, band.top, width, band.h, 0, scene.Style{Fill: fill, Stroke: "none", Class: "pele-section pele-section-" + strconv.Itoa(style)})
		}
		if band.label != "" {
			size := p.labels.FontSize
			y := band.top + (band.h-labelHeight(band.label, size))/2 + size
			d.Label(pad, y, band.label, size, "start", scene.Style{Class: "pele-section-label", Fill: "fg"})
		}
	}
	return d.Elements
}

func (p plot) drawExcluded(d *scene.Drawing, calendar calendar) {
	a := p.axis
	if !calendar.hasExclusions() || !a.start.AddDate(6, 0, 0).After(a.end) || !a.start.Before(a.end) {
		return
	}
	var from time.Time
	open := false
	for date := a.start; ; date = date.AddDate(0, 0, 1) {
		day := midnight(date)
		inPlot := day.Before(a.end)
		excluded := inPlot && calendar.excluded(date)
		if excluded && !open {
			from, open = day, true
		}
		if !excluded && open {
			x0, x1 := max(a.left, a.x(from)), min(a.right, a.x(day))
			if x1 > x0 {
				d.Rect(x0, p.top, x1-x0, p.bottom-p.top, 0, scene.Style{Class: "pele-excluded", Fill: "surface-alt", Stroke: "none"})
			}
			open = false
		}
		if !inPlot {
			break
		}
	}
}

func (p plot) drawAxis(d *scene.Drawing, ticks []time.Time, format string, opts scene.Options, top bool, extent *float64) {
	a := p.axis
	grid := scene.Style{Class: "pele-grid", Stroke: "border", Dash: []float64{1, 3}, Width: 1}
	axis := scene.Style{Class: "pele-axis-line", Stroke: "border", Width: 1}
	label := scene.Style{Class: "pele-axis", Fill: "muted"}
	line(d, a.left, p.bottom, a.right, p.bottom, axis)
	if top {
		line(d, a.left, p.grid, a.right, p.grid, axis)
	}
	lastRight := math.Inf(-1)
	previous := ""
	for _, date := range ticks {
		x := a.x(date)
		line(d, x, p.grid, x, p.bottom, grid)
		text := formatAxis(format, date)
		width := opts.Measure(text)
		x = max(x, opts.Padding+width/2)
		if text == previous || x-width/2 < lastRight+labelGap {
			continue
		}
		lastRight, previous = x+width/2, text
		*extent = max(*extent, lastRight)
		d.Label(x, p.bottom+opts.FontSize+4, text, opts.FontSize, "middle", label)
		if top {
			d.Label(x, p.grid-5, text, opts.FontSize, "middle", label)
		}
	}
}

func (p plot) drawTasks(d *scene.Drawing, tasks []task, spans []span, centers []float64, extent *float64) int {
	var markers []int
	for i, t := range tasks {
		if t.has(vertical) && spans[i].ready {
			markers = append(markers, i)
		}
	}
	slices.SortStableFunc(markers, func(i, j int) int { return spans[i].start.Compare(spans[j].start) })
	var levels []float64
	for _, i := range markers {
		t := tasks[i]
		x := p.axis.x(spans[i].start)
		style := scene.Style{Class: "pele-vert", ID: t.id, Href: p.tasks.Resources.Link(t.href), Stroke: "line", Width: 1.5, Dash: []float64{4, 3}}
		if t.has(clickable) {
			style.Class += " pele-clickable"
		}
		line(d, x, p.grid, x, p.bottom, style)
		label := taskLabel(t.label)
		w := p.tasks.Measure(label)
		cx := max(p.tasks.Padding+w/2, x)
		level := 0
		for level < len(levels) && cx-w/2 < levels[level]+labelGap {
			level++
		}
		if level == len(levels) {
			levels = append(levels, 0)
		}
		levels[level] = cx + w/2
		*extent = max(*extent, levels[level])
		y := p.bottom + p.tickHeight + 4 + float64(level)*labelHeight(label, p.tasks.FontSize) + p.tasks.FontSize
		d.Label(cx, y, label, p.tasks.FontSize, "middle", scene.Style{Class: "pele-vert-label", Fill: "fg"})
	}
	for i, t := range tasks {
		if !t.has(vertical) {
			p.drawTask(d, t, spans[i], centers[i], extent)
		}
	}
	return len(levels)
}

func (p plot) drawTask(d *scene.Drawing, t task, s span, y float64, extent *float64) {
	style := t.style(p.tasks.Resources)
	label := taskLabel(t.label)
	width := p.tasks.Measure(label)
	size := p.tasks.FontSize
	baseline := y + size*0.35
	if !s.ready {
		x := p.axis.left + labelGap
		*extent = max(*extent, x+width)
		style.Fill, style.Stroke = "muted", "none"
		style.Class += " pele-unscheduled"
		d.Label(x, baseline, label, size, "start", style)
		return
	}
	x0, x1 := p.axis.x(s.start), p.axis.x(s.barEnd)
	x1 = max(x1, x0+2)
	if t.has(milestone) {
		mid := (x0 + p.axis.x(s.visualEnd())) / 2
		r := p.bar / 2
		x0, x1 = mid-r, mid+r
		d.Polygon([]scene.Point{{X: mid, Y: y - r}, {X: x1, Y: y}, {X: mid, Y: y + r}, {X: x0, Y: y}}, style)
	} else {
		d.Rect(x0, y-p.bar/2, x1-x0, p.bar, 3, style)
	}
	ink, anchor := "fg", "middle"
	x := (x0 + x1) / 2
	if !t.has(milestone) && width+2*labelGap <= x1-x0 {
		if !t.has(active) && !t.has(done) {
			ink = "bg"
		}
	} else {
		x, anchor = x1+labelGap, "start"
		if x+width > p.axis.right && x0-labelGap-width >= p.axis.left {
			x, anchor = x0-labelGap, "end"
		} else {
			*extent = max(*extent, x+width)
		}
	}
	d.Label(x, baseline, label, size, anchor, scene.Style{Class: "pele-label", Fill: ink})
}

func (t task) style(resources scene.ResourcePolicy) scene.Style {
	style := scene.Style{ID: t.id, Href: resources.Link(t.href), Fill: "accent", Stroke: "accent", Width: 1.5, Class: "pele-task"}
	if t.has(critical) {
		style.Fill, style.Stroke = "critical", "critical"
		style.Class += " pele-crit"
	}
	switch {
	case t.has(active):
		style.Fill = "surface"
		style.Class += " pele-active"
	case t.has(done):
		style.Fill = "surface-alt"
		if !t.has(critical) {
			style.Stroke = "border"
		}
		style.Class += " pele-done"
	}
	if t.has(milestone) {
		style.Class += " pele-milestone"
	}
	if t.has(clickable) {
		style.Class += " pele-clickable"
	}
	return style
}

func line(d *scene.Drawing, x0, y0, x1, y1 float64, style scene.Style) {
	d.Polyline([]scene.Point{{X: x0, Y: y0}, {X: x1, Y: y1}}, style)
}

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func taskLabel(text string) string {
	return strings.Join(strings.Fields(labelBreak.ReplaceAllString(text, " ")), " ")
}

func labelHeight(text string, size float64) float64 {
	if text == "" {
		return 0
	}
	return float64(len(labelBreak.FindAllStringIndex(text, -1))+1) * max(size, math.Round(size*1.3))
}

func (m chart) drawTitle(d *scene.Drawing, opts scene.Options) {
	if m.title != "" {
		d.Label(d.Width/2, opts.Padding+opts.FontSize, m.title, opts.FontSize, "middle", scene.Style{Class: "pele-title", Fill: "fg"})
	}
}
