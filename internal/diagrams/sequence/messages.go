package sequence

import (
	"math"
	"sort"

	"github.com/imuxin/pele-go/scene"
)

const headLength = 8.0

type pathX struct {
	from, to, turn, number float64
	sender, receiver       float64
	direction              float64
}

func messagePath(e event, row eventLayout, x0, x1 float64) pathX {
	dir := 1.0
	if x1 < x0 {
		dir = -1
	}
	arrival := -dir
	if e.from == e.to {
		arrival = 1
	}
	p := pathX{from: x0 + row.fromOffset, to: x1 + row.toOffset, direction: dir}
	p.sender, p.receiver = p.from-dir*centralRadius, p.to-arrival*centralRadius
	if row.numberWidth > 0 {
		tail, inward, connected := &p.from, dir, e.marks&connectSender != 0
		if e.arrow.atStart && !e.arrow.atEnd {
			tail, inward, connected = &p.to, arrival, e.marks&connectReceiver != 0
		}
		p.number = *tail
		if connected {
			p.number += inward * (row.numberWidth/2 + 2)
		}
		*tail = p.number + inward*row.numberWidth/2
	}
	p.turn = max(p.from, p.to) + selfWidth
	return p
}

func (p *timeline) message(index int, e event) {
	l := p.layout
	r := l.rows[index]
	a, b := &l.columns[e.from], &l.columns[e.to]
	g := messagePath(e, r, a.x, b.x)
	id := eventID(index)
	fill := p.background(between(a.x, b.x))
	if e.from == e.to {
		fill = p.background(between(a.x, g.turn))
	}
	ink := scene.InkOn(fill, "line")
	depart, arrive := p.messageLine(index, e, r, g, ink, id)
	if e.marks&connectSender != 0 {
		p.foreground.Ellipse(g.sender, depart, centralRadius, centralRadius, scene.Style{Fill: ink, Stroke: "none", Class: "pele-central", ID: id + "-sender"})
	}
	if e.marks&connectReceiver != 0 {
		p.foreground.Ellipse(g.receiver, arrive, centralRadius, centralRadius, scene.Style{Fill: ink, Stroke: "none", Class: "pele-central", ID: id + "-receiver"})
	}
	if e.number != "" {
		badgeY := depart
		if e.arrow.atStart && !e.arrow.atEnd {
			badgeY = arrive
		}
		p.badge(e.number, g.number, badgeY, r.numberWidth, ink, fill, id)
		p.y = max(p.y, badgeY+p.numberHeight()/2)
	}
	if e.marks&deactivateSender != 0 {
		p.y = max(p.y, p.closeBar(e.from, arrive, activationMin))
	}
	if e.marks&activateReceiver != 0 {
		p.startBar(e.to, arrive)
	}
	if l.model.participants[e.from].destroyedAt == index {
		p.destroy(e.from, arrive)
	} else if l.model.participants[e.to].destroyedAt == index {
		p.destroy(e.to, arrive)
	}
}

func (p *timeline) messageLine(index int, e event, r eventLayout, g pathX, ink, id string) (depart, arrive float64) {
	l := p.layout
	if l.model.settings.document && !e.arrow.atEnd && !e.arrow.atStart && e.arrow.head == noHead {
		e.arrow.atEnd, e.arrow.head = true, openHead
	}
	style := scene.Style{Class: "pele-edge pele-message", ID: id, Fill: "none", Stroke: ink, Width: l.lineWidth}
	if e.arrow.dashed {
		style.Dash = l.dashes()
	}
	label := r.label
	marker := scene.Style{Class: "pele-marker", Fill: "none", Stroke: ink, Width: l.lineWidth}
	if l.model.settings.document && ink == "line" {
		marker.Stroke = "muted"
	}
	if e.from == e.to {
		style.Class += " pele-self-message"
		lead := max(0, (label.height-l.selfHeight)/2)
		if e.number != "" {
			lead = max(lead, p.numberHeight()/2)
		}
		top := p.y + lead
		bottom := top + l.selfHeight
		mid := (top + bottom) / 2
		labelX := g.turn + selfLabelGap
		p.foreground.Polyline(selfPath(g, e.arrow, top, bottom, l.model.settings.rightAngles), style)
		e.arrow.drawHeads(&p.foreground, g, top, bottom, true, marker, id)
		label.draw(&p.foreground, labelX, mid-label.height/2, "start", scene.Style{
			Fill: scene.InkOn(p.background(interval{labelX, labelX + label.width}), l.messageInk), Class: "pele-edge-label", ID: id + "-label",
		})
		p.y = max(bottom, mid+label.height/2)
		return top, bottom
	}
	b := &l.columns[e.to]
	creating := l.model.participants[e.to].createdAt == index
	lead := label.height + 4
	if e.number != "" {
		lead = max(lead, p.numberHeight()/2)
	}
	if creating {
		lead = max(lead, creationCenter(l.model.participants[e.to].kind, b.h))
	}
	y := p.y + lead
	from := g.from + g.direction*e.arrow.startTrim()
	to := g.to - g.direction*e.arrow.endTrim()
	p.foreground.Polyline([]scene.Point{{X: from, Y: y}, {X: to, Y: y}}, style)
	e.arrow.drawHeads(&p.foreground, g, y, y, false, marker, id)
	p.messageLabel(r.label, between(g.from, g.to), y-r.label.height-4, id)
	p.y = y
	if creating {
		b.top = y - creationCenter(l.model.participants[e.to].kind, b.h)
		b.lifeline = b.top + b.h
		p.y = max(p.y, b.lifeline)
	}
	return y, y
}

func selfPath(g pathX, style arrow, top, bottom float64, square bool) []scene.Point {
	start := scene.Point{X: g.from + style.startTrim(), Y: top}
	end := scene.Point{X: g.to + style.endTrim(), Y: bottom}
	x := g.turn
	if square {
		return []scene.Point{start, {X: x, Y: top}, {X: x, Y: bottom}, end}
	}
	// Approximate each rounded corner with segments so SVG and native draw the same path.
	return []scene.Point{
		start, {X: x - 6, Y: top}, {X: x - 1.75, Y: top + 1.75}, {X: x, Y: top + 6},
		{X: x, Y: bottom - 6}, {X: x - 1.75, Y: bottom - 1.75}, {X: x - 6, Y: bottom}, end,
	}
}

func (a arrow) startTrim() float64 {
	if a.atStart {
		return a.head.trim()
	}
	return 0
}

func (a arrow) endTrim() float64 {
	if a.atEnd {
		return a.head.trim()
	}
	return 0
}

func (h arrowHead) trim() float64 {
	switch h {
	case filledHead:
		return headLength - 1
	case crossHead:
		return 4
	}
	return 0
}

func (a arrow) drawHeads(d *scene.Drawing, g pathX, depart, arrive float64, self bool, marker scene.Style, id string) {
	side := -g.direction
	if a.bottom {
		side = -side
	}
	if a.atStart {
		a.head.draw(d, g.from, depart, -g.direction, side, marker, id+"-start")
	}
	if a.atEnd {
		if self {
			a.head.draw(d, g.to, arrive, -1, -side, marker, id+"-end")
		} else {
			a.head.draw(d, g.to, arrive, g.direction, side, marker, id+"-end")
		}
	}
}

func (h arrowHead) draw(d *scene.Drawing, x, y, direction, side float64, style scene.Style, id string) {
	style.ID = id
	tip := scene.Point{X: x, Y: y}
	base := x - direction*headLength
	switch h {
	case filledHead, halfHead:
		style.Fill, style.Stroke = style.Stroke, "none"
		halfHeight := 3 * style.Width
		low := y + halfHeight
		if h == halfHead {
			low = y
		}
		top := y - halfHeight
		if h == halfHead {
			top = y + side*halfHeight
		}
		d.Polygon([]scene.Point{tip, {X: base, Y: top}, {X: base, Y: low}}, style)
	case openHead:
		d.Polyline([]scene.Point{{X: base, Y: y - 4.5}, tip, {X: base, Y: y + 4.5}}, style)
	case crossHead:
		drawCross(d, x, y, 4.5, style)
	case stickHead:
		d.Polyline([]scene.Point{tip, {X: base, Y: y + side*5}}, style)
	}
}

func drawCross(d *scene.Drawing, x, y, radius float64, style scene.Style) {
	d.Polyline([]scene.Point{{X: x - radius, Y: y - radius}, {X: x + radius, Y: y + radius}}, style)
	style.ID += "-stroke"
	d.Polyline([]scene.Point{{X: x - radius, Y: y + radius}, {X: x + radius, Y: y - radius}}, style)
}

func (p *timeline) messageLabel(label measuredLabel, span interval, y float64, id string) {
	if label.text == "" {
		return
	}
	x, anchor := span.center(), "middle"
	labelSpan := interval{x - label.width/2, x + label.width/2}
	switch p.layout.model.settings.messageAlign {
	case "left":
		x, anchor = span.left+p.layout.messageInset, "start"
		labelSpan = interval{x, x + label.width}
	case "right":
		x, anchor = span.right-p.layout.messageInset, "end"
		labelSpan = interval{x - label.width, x}
	}
	fill := p.background(labelSpan)
	ink := scene.InkOn(fill, p.layout.messageInk)
	if p.crossesLifeline(labelSpan) || (p.layout.model.settings.document && p.shade != "") {
		back := fill
		if ink == p.layout.messageInk {
			back = "bg"
		}
		p.foreground.Rect(labelSpan.left-2, y, labelSpan.width()+4, label.height, 2, scene.Style{Fill: back, Stroke: "none", Class: "pele-label-background"})
	}
	label.draw(&p.foreground, x, y, anchor, scene.Style{Fill: ink, Class: "pele-edge-label", ID: id + "-label"})
}

func (p *timeline) crossesLifeline(span interval) bool {
	l := p.layout
	i := sort.Search(len(l.visible), func(i int) bool { return l.columns[l.visible[i]].x > span.left })
	return i < len(l.visible) && l.columns[l.visible[i]].x < span.right
}

func (p *timeline) numberHeight() float64 { return max(numberHeight, p.layout.tiny+4) }

func (p *timeline) badge(number string, x, y, width float64, ink, fill, id string) {
	h := p.numberHeight()
	p.foreground.Rect(x-width/2, y-h/2, width, h, h/2, scene.Style{Class: "pele-number-badge", Fill: ink, Stroke: "none"})
	textFill := "bg"
	if ink != "line" {
		textFill = fill
	}
	p.foreground.Label(x, y+math.Round(p.layout.tiny*0.35), number, p.layout.tiny, "middle", scene.Style{
		Class: "pele-sequence-number", Fill: textFill, ID: id + "-number",
	})
}
