package timeline

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	boxInset   = 12.0
	paddingY   = 8.0
	periodGap  = 20.0
	sectionGap = 8.0
	eventGap   = 8.0
	axisGap    = 20.0
	spineGap   = 14.0
	axisTail   = 20.0
)

type periodGroup struct{ section, start, end int }

func (g periodGroup) slots() int { return max(1, g.end-g.start) }

type periodCards struct {
	label  label
	events []label
}

type cardMeasurements struct {
	periodWidth, eventWidth float64
	periods                 []periodCards
	hasEvents               bool
}

func (m timeline) Layout(opts scene.Options) (scene.Drawing, error) {
	opts = layoutOptions(opts)
	groups := m.groups()
	d := m.draw(opts, groups, m.vertical)
	if !m.vertical && opts.MaxWidth > 0 && opts.MaxWidth < 640 && d.Width > opts.MaxWidth {
		if down := m.draw(opts, groups, true); down.Width < d.Width {
			d = down
		}
	}
	return d, nil
}

func (m timeline) groups() []periodGroup {
	var groups []periodGroup
	p := 0
	for section := -1; section < len(m.sections); section++ {
		start := p
		for p < len(m.periods) && m.periods[p].section == section {
			p++
		}
		if section >= 0 || start < p {
			groups = append(groups, periodGroup{section: section, start: start, end: p})
		}
	}
	return groups
}

func (m timeline) draw(opts scene.Options, groups []periodGroup, vertical bool) scene.Drawing {
	cards := m.measureCards(opts, vertical)
	var bodyWidth float64
	if len(groups) > 0 {
		bodyWidth = cards.periodWidth
		switch {
		case !vertical:
			var slots int
			for _, g := range groups {
				slots += g.slots()
			}
			bodyWidth = float64(slots)*(cards.periodWidth+periodGap) - periodGap
			if len(m.periods) > 0 {
				bodyWidth += axisTail
			}
		case cards.hasEvents:
			bodyWidth += axisGap + 2*spineGap + cards.eventWidth
		case len(m.periods) > 0:
			bodyWidth += axisGap + axisTail
		}
	}
	titleRoom := max(320, bodyWidth)
	if vertical && opts.MaxWidth > 0 {
		titleRoom = min(titleRoom, max(80, opts.MaxWidth-2*opts.Padding))
	}
	title := fitLabel(opts, m.title, opts.FontSize, titleRoom)
	pad := opts.Padding
	width := max(bodyWidth, title.w)
	left, top := pad+(width-bodyWidth)/2, pad
	d := scene.Drawing{Title: m.accTitle, Description: m.description, Width: math.Ceil(width + 2*pad)}
	if d.Title == "" {
		d.Title = m.title
	}
	if title.h > 0 {
		title.draw(&d, d.Width/2, top, title.h, "middle", scene.Style{Class: "pele-title"})
		top += title.h + 16
	}
	bottom := top
	if len(groups) > 0 {
		if vertical {
			bottom = m.drawDown(&d, opts, groups, cards, left, top, bodyWidth)
		} else {
			bottom = m.drawAcross(&d, opts, groups, cards, left, top, bodyWidth)
		}
	}
	d.Height = math.Ceil(bottom + pad)
	return d
}

func (m timeline) measureCards(opts scene.Options, vertical bool) cardMeasurements {
	const baseWidth, widestPeriod, widestEvent = 152.0, 216.0, 264.0
	small := max(1, math.Round(opts.FontSize*.875))
	periodRoom, eventRoom := baseWidth, widestEvent
	eventOpts := opts
	eventOpts.FontSize = small
	if vertical && opts.MaxWidth > 0 {
		room := opts.MaxWidth - 2*opts.Padding - axisGap - 2*spineGap - 4*boxInset
		periodRoom = min(baseWidth, max(80, math.Round(room*.38)))
		eventRoom = min(widestEvent, max(110, room-periodRoom))
	} else {
		for _, p := range m.periods {
			periodRoom = max(periodRoom, longestWord(opts, p.text, widestPeriod))
			if !vertical {
				for _, event := range p.events {
					periodRoom = max(periodRoom, longestWord(eventOpts, event, widestPeriod))
				}
			}
			if periodRoom >= widestPeriod {
				break
			}
		}
		if !vertical {
			eventRoom = periodRoom
		}
	}
	periodRoom = max(periodRoom, opts.FontSize)
	eventRoom = max(eventRoom, small)
	l := cardMeasurements{
		periodWidth: math.Ceil(periodRoom) + 2*boxInset,
		eventWidth:  math.Ceil(eventRoom) + 2*boxInset,
		periods:     make([]periodCards, len(m.periods)),
	}
	for i, p := range m.periods {
		l.periods[i].label = fitLabel(opts, p.text, opts.FontSize, periodRoom)
		for _, event := range p.events {
			l.periods[i].events = append(l.periods[i].events, fitLabel(opts, event, small, eventRoom))
		}
		l.hasEvents = l.hasEvents || len(p.events) > 0
	}
	return l
}

func (m timeline) drawAcross(d *scene.Drawing, opts scene.Options, groups []periodGroup, cards cardMeasurements, left, top, bodyWidth float64) float64 {
	pitch := cards.periodWidth + periodGap
	sectionLabels := make([]label, len(groups))
	var headerHeight, periodHeight float64
	for i, g := range groups {
		if g.section >= 0 {
			room := float64(g.slots())*pitch - periodGap - 2*boxInset
			sectionLabels[i] = fitLabel(opts, m.sections[g.section], opts.FontSize, room)
			headerHeight = max(headerHeight, cardHeight(sectionLabels[i], opts.FontSize))
		}
	}
	for _, p := range cards.periods {
		periodHeight = max(periodHeight, cardHeight(p.label, opts.FontSize))
	}
	periodY := top
	if headerHeight > 0 {
		periodY += headerHeight + sectionGap
	}
	axisY := periodY + periodHeight + axisGap
	bottom := top + headerHeight
	if len(m.periods) > 0 {
		axis(d, scene.Point{X: left, Y: axisY}, scene.Point{X: left + bodyWidth, Y: axisY}, false)
		bottom = axisY + 12
	}
	for i, g := range groups {
		if g.section >= 0 {
			m.sectionCard(d, g.section, sectionLabels[i], left, top, float64(g.slots())*pitch-periodGap, headerHeight)
		}
		for p := g.start; p < g.end; p++ {
			card := cards.periods[p]
			x := left + float64(p-g.start)*pitch
			cx := x + cards.periodWidth/2
			color := m.periodPaint(p)
			m.periodCard(d, p, card.label, x, periodY, cards.periodWidth, periodHeight, color)
			y := axisY
			if len(card.events) > 0 {
				y += axisGap
			}
			connector(d, scene.Point{X: cx, Y: periodY + periodHeight}, scene.Point{X: cx, Y: y})
			dot(d, cx, axisY, color.fill)
			for j, event := range card.events {
				h := cardHeight(event, max(1, math.Round(opts.FontSize*.875)))
				if j > 0 {
					connector(d, scene.Point{X: cx, Y: y - eventGap}, scene.Point{X: cx, Y: y})
				}
				eventCard(d, event, x, y, cards.eventWidth, h, color.fill)
				bottom = max(bottom, y+h)
				y += h + eventGap
			}
		}
		left += float64(g.slots()) * pitch
	}
	return bottom
}

func (m timeline) drawDown(d *scene.Drawing, opts scene.Options, groups []periodGroup, cards cardMeasurements, left, top, bodyWidth float64) float64 {
	axisX := left + cards.periodWidth + axisGap
	spineX, eventX := axisX+spineGap, axisX+2*spineGap
	var body scene.Drawing
	y := top
	small := max(1, math.Round(opts.FontSize*.875))
	for _, g := range groups {
		if g.section >= 0 {
			header := fitLabel(opts, m.sections[g.section], opts.FontSize, bodyWidth-2*boxInset)
			h := cardHeight(header, opts.FontSize)
			m.sectionCard(&body, g.section, header, left, y, bodyWidth, h)
			y += h + 12
			if g.start == g.end {
				y += periodGap - 12
			}
		}
		for p := g.start; p < g.end; p++ {
			card := cards.periods[p]
			h := cardHeight(card.label, opts.FontSize)
			first := h
			if len(card.events) > 0 {
				first = cardHeight(card.events[0], small)
			}
			cy := y + max(first, h)/2
			color := m.periodPaint(p)
			m.periodCard(&body, p, card.label, left, cy-h/2, cards.periodWidth, h, color)
			reach := axisX
			if len(card.events) > 0 {
				reach = spineX
			}
			connector(&body, scene.Point{X: left + cards.periodWidth, Y: cy}, scene.Point{X: reach, Y: cy})
			eventY, last := cy-first/2, cy
			for _, event := range card.events {
				eh := cardHeight(event, small)
				last = eventY + eh/2
				connector(&body, scene.Point{X: spineX, Y: last}, scene.Point{X: eventX, Y: last})
				eventCard(&body, event, eventX, eventY, cards.eventWidth, eh, color.fill)
				eventY += eh + eventGap
			}
			if last > cy {
				connector(&body, scene.Point{X: spineX, Y: cy}, scene.Point{X: spineX, Y: last})
			}
			dot(&body, axisX, cy, color.fill)
			y = max(cy+h/2, eventY-eventGap) + periodGap
		}
	}
	bottom := y - periodGap
	if len(m.periods) > 0 {
		bottom += axisTail
		axis(d, scene.Point{X: axisX, Y: top}, scene.Point{X: axisX, Y: bottom}, true)
	}
	d.Elements = append(d.Elements, body.Elements...)
	return bottom
}

func cardHeight(text label, size float64) float64 {
	return max(text.h, math.Round(size*1.5)) + 2*paddingY
}

func (m timeline) sectionCard(d *scene.Drawing, section int, text label, x, y, w, h float64) {
	color := m.series(section)
	d.Rect(x, y, w, h, 5, scene.Style{Class: "pele-cluster pele-section", ID: strings.TrimSpace(m.sections[section]), Fill: color.fill, Stroke: "none"})
	text.draw(d, x+w/2, y, h, "middle", scene.Style{Class: "pele-section-label", Fill: color.text})
}

func (m timeline) periodCard(d *scene.Drawing, period int, text label, x, y, w, h float64, color seriesPaint) {
	d.Rect(x, y, w, h, 5, scene.Style{Class: "pele-node pele-period", ID: strings.TrimSpace(m.periods[period].text), Fill: color.fill, Stroke: "none"})
	text.draw(d, x+w/2, y, h, "middle", scene.Style{Class: "pele-period-label", Fill: color.text})
}

func eventCard(d *scene.Drawing, text label, x, y, w, h float64, color string) {
	d.Rect(x, y, w, h, 5, scene.Style{Class: "pele-node pele-event", Fill: "surface", Stroke: color})
	text.draw(d, x+w/2, y, h, "middle", scene.Style{Class: "pele-event-label"})
}

func (m timeline) periodPaint(period int) seriesPaint {
	if section := m.periods[period].section; section >= 0 {
		return m.series(section)
	}
	if len(m.sections) > 0 {
		return seriesPaint{fill: "muted", text: "bg"}
	}
	if m.singleColor {
		return m.series(0)
	}
	return m.series(period)
}

func (m timeline) series(i int) seriesPaint {
	i %= len(m.palette)
	if color := m.palette[i]; color.fill != "" {
		return color
	}
	return seriesPaint{fill: "series-" + strconv.Itoa(i+1), text: "bg"}
}

func connector(d *scene.Drawing, a, b scene.Point) {
	d.Polyline([]scene.Point{a, b}, scene.Style{Class: "pele-edge", Stroke: "border"})
}

func dot(d *scene.Drawing, x, y float64, color string) {
	d.Ellipse(x, y, 4, 4, scene.Style{Class: "pele-dot", Fill: color, Stroke: "bg", Width: 2})
}

func axis(d *scene.Drawing, from, tip scene.Point, vertical bool) {
	base, a, b := tip, tip, tip
	if vertical {
		base.Y -= 8
		a.X, a.Y = base.X-4, base.Y
		b.X, b.Y = base.X+4, base.Y
	} else {
		base.X -= 8
		a.X, a.Y = base.X, base.Y-4
		b.X, b.Y = base.X, base.Y+4
	}
	d.Polyline([]scene.Point{from, base}, scene.Style{Class: "pele-axis", Stroke: "line"})
	d.Polygon([]scene.Point{tip, a, b}, scene.Style{Class: "pele-marker", Fill: "line", Stroke: "none"})
}
