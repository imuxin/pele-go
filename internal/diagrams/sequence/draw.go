package sequence

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const defaultShadeTransparency = 0.5

type timeline struct {
	layout                                *layout
	y                                     float64
	backgrounds, bars, frames, foreground scene.Drawing
	open                                  []framePosition
	shade                                 string
}

type framePosition struct {
	top      float64
	shade    string
	dividers []dividerPosition
}

type dividerPosition struct {
	index int
	y     float64
}

func (l *layout) draw() scene.Drawing {
	d := scene.Drawing{Width: l.width(), Title: l.model.accTitle, Description: l.model.description}
	if d.Title == "" {
		d.Title = l.model.title.text
	}
	boxTop := l.opts.Padding
	l.title.draw(&d, l.bounds.center(), boxTop, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
	if l.title.text != "" {
		boxTop += l.title.height + 12
	}
	headTop := boxTop
	if len(l.boxes) != 0 {
		headTop += l.boxInset + l.boxTitleHeight()
	}
	headBottom := l.positionHeaders(headTop)
	p := timeline{layout: l, y: headBottom}
	if !l.model.settings.document {
		p.y += 6
	}
	p.place()
	footer := p.y + l.footerGap()
	bottom := l.finish(&p, footer)

	l.drawBoxes(&d, boxTop, bottom)
	slices.Reverse(p.backgrounds.Elements)
	d.Elements = append(d.Elements, p.backgrounds.Elements...)
	l.drawLifelines(&d, footer)
	slices.Reverse(p.bars.Elements)
	d.Elements = append(d.Elements, p.bars.Elements...)
	d.Elements = append(d.Elements, p.frames.Elements...)
	d.Elements = append(d.Elements, p.foreground.Elements...)
	for _, i := range l.visible {
		c := l.columns[i]
		l.drawParticipant(&d, i, c.top, false)
		if l.model.settings.mirror && c.death < 0 {
			l.drawParticipant(&d, i, footer, true)
		}
	}
	shift := l.opts.Padding - l.bounds.left
	for i := range d.Elements {
		e := &d.Elements[i]
		if len(e.Points) == 0 {
			e.X += shift
		}
		for j := range e.Points {
			e.Points[j].X += shift
		}
	}
	d.Height = math.Ceil(bottom + l.opts.Padding)
	return d
}

func (l *layout) positionHeaders(top float64) float64 {
	bottom := top
	for _, i := range l.visible {
		if l.model.participants[i].createdAt < 0 {
			bottom = max(bottom, top+l.columns[i].h)
		}
	}
	for _, i := range l.visible {
		c := &l.columns[i]
		c.top, c.lifeline = bottom-c.h, bottom
	}
	return bottom
}

func (l *layout) boxTitleHeight() float64 {
	var height float64
	for _, box := range l.boxes {
		height = max(height, box.label.height)
	}
	if height > 0 {
		height += 6
	}
	return height
}

func (l *layout) finish(p *timeline, footer float64) float64 {
	bottom := footer
	for _, i := range l.visible {
		c := &l.columns[i]
		for len(c.bars) > 0 {
			p.closeBar(i, footer, 0)
		}
		if l.model.settings.mirror && c.death < 0 {
			bottom = max(bottom, footer+c.h)
		}
	}
	if len(l.boxes) > 0 {
		bottom += l.boxInset
	}
	return bottom
}

func (l *layout) drawBoxes(d *scene.Drawing, top, bottom float64) {
	for _, box := range l.boxes {
		style := scene.Style{Fill: box.fill, Stroke: "border", Class: "pele-cluster pele-box"}
		if style.Fill == "" || strings.EqualFold(style.Fill, "transparent") {
			style.Fill = "surface-alt"
			style.FillTransparency = defaultShadeTransparency
		}
		d.Rect(box.span.left, top, box.span.width(), bottom-top, 4, style)
		box.label.draw(d, box.span.center(), top+l.boxInset/2+2, "middle", scene.Style{Fill: scene.InkOn(box.fill, "muted"), Class: "pele-box-label"})
	}
}

func (l *layout) drawLifelines(d *scene.Drawing, footer float64) {
	for _, i := range l.visible {
		c := l.columns[i]
		end := footer
		if c.death >= 0 {
			end = c.death
		}
		line := l.guide("pele-lifeline", 1)
		line.ID = l.model.participants[i].name
		d.Polyline([]scene.Point{{X: c.x, Y: c.lifeline}, {X: c.x, Y: end}}, line)
	}
}

func (p *timeline) place() {
	for i, e := range p.layout.model.events {
		p.y += p.layout.eventGap(i, e)
		switch e.kind {
		case messageEvent:
			p.message(i, e)
		case noteEvent:
			p.note(i)
		case activateEvent:
			p.startBar(e.from, p.y)
		case deactivateEvent:
			p.y = max(p.y, p.closeBar(e.from, p.y, activationMin))
		case openEvent:
			p.openFrame(i, e)
		case branchEvent:
			p.section(i)
		case closeEvent:
			p.endFrame(e.opening)
		}
	}
}

func (p *timeline) startBar(index int, y float64) {
	c := &p.layout.columns[index]
	c.bars = append(c.bars, activationBar{top: max(y, c.lifeline), level: len(c.bars)})
}

func (p *timeline) closeBar(index int, y, minHeight float64) float64 {
	c := &p.layout.columns[index]
	bar := c.bars[len(c.bars)-1]
	c.bars = c.bars[:len(c.bars)-1]
	bottom := max(y, bar.top+minHeight)
	x := c.x - activationWidth/2 + float64(bar.level)*activationStep
	style := scene.Style{Fill: "surface", Stroke: "border", Class: "pele-activation", ID: p.layout.model.participants[index].name + "-activation"}
	p.bars.Rect(x, bar.top, activationWidth, bottom-bar.top, 2, style)
	return bottom
}

func (p *timeline) destroy(index int, y float64) {
	c := &p.layout.columns[index]
	c.death = y + 16
	for len(c.bars) > 0 {
		p.closeBar(index, c.death, 0)
	}
	style := stroke("pele-destroy", scene.InkOn(p.background(interval{c.x - 6, c.x + 6}), "line"))
	style.ID = p.layout.model.participants[index].name + "-destroy"
	drawCross(&p.foreground, c.x, c.death, 6, style)
	p.y = max(p.y, c.death+6)
}

func (p *timeline) note(index int) {
	l := p.layout
	r := l.rows[index]
	if l.model.settings.document {
		p.documentNote(index, r)
		return
	}
	inset := max(4, l.noteInset-4)
	y := p.y
	h := max(14, r.label.height+2*inset)
	id := eventID(index)
	p.foreground.Rect(r.span.left, y, r.span.width(), h, 4, scene.Style{Fill: "surface-alt", Stroke: "border", Class: "pele-note", ID: id})
	r.label.draw(&p.foreground, r.span.center(), y+inset, "middle", scene.Style{Fill: "fg", Class: "pele-note-label", ID: id + "-label"})
	p.y = y + h
}

func (p *timeline) openFrame(index int, e event) {
	row := p.layout.rows[index]
	p.open = append(p.open, framePosition{top: p.y, shade: p.shade})
	if e.block == "rect" {
		p.shade = e.fill
	} else {
		p.y += max(row.frameTabHeight(), row.label.height+4)
	}
}

func (p *timeline) section(index int) {
	frame := &p.open[len(p.open)-1]
	frame.dividers = append(frame.dividers, dividerPosition{index, p.y})
	p.y += p.layout.rows[index].label.height + 4
}

func (p *timeline) endFrame(index int) {
	frame := p.open[len(p.open)-1]
	p.open = p.open[:len(p.open)-1]
	e, row := p.layout.model.events[index], p.layout.rows[index]
	span := row.span
	h := p.y - frame.top
	if e.block == "rect" {
		style := scene.Style{Fill: e.fill, Stroke: "none", Class: "pele-rect", ID: eventID(index)}
		if style.Fill == "" {
			style.Fill = "surface-alt"
			style.FillTransparency = defaultShadeTransparency
		}
		radius := 4.0
		if p.layout.model.settings.document {
			// A document rect is a tint over the page, not an opaque panel.
			radius, style.FillTransparency = 0, .7
		}
		p.backgrounds.Rect(span.left, frame.top, span.width(), h, radius, style)
		p.shade = frame.shade
		return
	}
	p.frames.Rect(span.left, frame.top, span.width(), h, p.layout.frameRadius, scene.Style{
		Fill: "none", Stroke: "border", Class: "pele-frame pele-frame-" + e.block, ID: eventID(index),
	})
	if p.layout.model.settings.document {
		p.documentTab(row, frame.top)
	} else {
		tabWidth, tabHeight := row.tabLabel.width+14, row.frameTabHeight()
		p.frames.Rect(span.left, frame.top, tabWidth, tabHeight, 3, scene.Style{Fill: "surface", Stroke: "border", Class: "pele-frame-tab"})
		row.tabLabel.draw(&p.frames, span.left+tabWidth/2, frame.top+(tabHeight-row.tabLabel.height)/2, "middle", scene.Style{Fill: "fg", Class: "pele-frame-kind"})
		p.frameLabel(row.label, span.left+tabWidth+8, frame.top+2)
	}
	for _, divider := range frame.dividers {
		style := p.layout.guide("pele-frame-divider", 1.5)
		p.frames.Polyline([]scene.Point{{X: span.left, Y: divider.y}, {X: span.right, Y: divider.y}}, style)
		p.frameLabel(p.layout.rows[divider.index].label, span.left+8, divider.y+2)
	}
}

func (r eventLayout) frameTabHeight() float64 { return max(fragmentTab, r.tabLabel.height+4) }

func (p *timeline) frameLabel(label measuredLabel, x, y float64) {
	span := interval{x, x + label.width}
	fill := p.background(span)
	ink := scene.InkOn(fill, "muted")
	if label.text != "" && p.crossesLifeline(span) {
		back := fill
		if ink == "muted" {
			back = "bg"
		}
		p.frames.Rect(x-2, y, label.width+4, label.height, 2, scene.Style{Fill: back, Stroke: "none", Class: "pele-label-background"})
	}
	label.draw(&p.frames, x, y, "start", scene.Style{Fill: ink, Class: "pele-frame-label"})
}

func (p *timeline) background(span interval) string {
	// Label contrast is set by the underlying page or participant box
	// when the document draws the rect at 30% opacity.
	if p.shade != "" && !p.layout.model.settings.document {
		return p.shade
	}
	boxes := p.layout.boxes
	i := sort.Search(len(boxes), func(i int) bool { return boxes[i].span.right >= span.right })
	if i < len(boxes) && span.left >= boxes[i].span.left {
		return boxes[i].fill
	}
	return ""
}

func eventID(index int) string { return "i" + strconv.Itoa(index) }
