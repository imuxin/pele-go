package cynefin

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const (
	maxConfusionItems = 3
	itemRoom          = 200.0
	itemPadX          = 10.0
	itemPadY          = 4.0
	itemGap           = 6.0
	headingGap        = 10.0
	domainMargin      = 20.0
	ovalClearance     = 10.0
)

type domainDetails struct {
	title, method, practice, fill string
}

func (d domain) details() domainDetails {
	return [...]domainDetails{
		{"Complex", "Probe → Sense → Respond", "Emergent Practices", "rgb(76 120 168 / 0.14)"},
		{"Complicated", "Sense → Analyse → Respond", "Good Practices", "rgb(245 133 24 / 0.14)"},
		{"Chaotic", "Act → Sense → Respond", "Novel Practices", "rgb(228 87 86 / 0.14)"},
		{"Clear", "Sense → Categorise → Respond", "Best Practices", "rgb(84 162 75 / 0.14)"},
		{"Confusion", "", "Disorder", "rgb(114 183 178 / 0.18)"},
	}[d]
}

type badge struct {
	id       string
	label    label
	w, h     float64
	overflow bool
}

type domainBlock struct {
	center, radius scene.Point
	w, h           float64
	title          label
	subtitles      []label
	badges         []badge
}

type frameworkLayout struct {
	drawing         scene.Drawing
	options         scene.Options
	width, height   float64
	minX, minY      float64
	maxX, maxY      float64
	small, itemSize float64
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
	l := frameworkLayout{
		drawing:  scene.Drawing{Title: m.accTitle, Description: m.description},
		options:  opts,
		small:    max(1, math.Round(opts.FontSize*0.8125)),
		itemSize: max(1, math.Round(opts.FontSize*0.875)),
	}
	blocks := l.placeDomains(m)
	l.drawRegions(blocks[confusionDomain], m.seed, m.amplitude)
	for kind := range domainCount {
		l.drawDomain(kind, blocks[kind])
	}
	l.drawTransitions(&blocks, m.transitions)
	return l.finish(measureLabel(opts, m.title, opts.FontSize, 4000)), nil
}

// The framework uses intrinsic quadrants, growing them around the domain content.
func (l *frameworkLayout) placeDomains(m *model) [domainCount]domainBlock {
	var blocks [domainCount]domainBlock
	quadW, quadH := m.width/2, m.height/2
	for kind := range domainCount {
		b := l.measureDomain(kind, m.domains[kind], m.showDescriptions)
		blocks[kind] = b
		if kind != confusionDomain {
			quadW = max(quadW, b.w+2*domainMargin)
			quadH = max(quadH, b.h+2*domainMargin)
		}
	}
	confusion := &blocks[confusionDomain]
	rx, ry := max(88, confusion.w*0.71+8), max(64, confusion.h*0.71+6)
	confusion.radius = scene.Point{X: rx, Y: ry}
	// Keep the inner corner of each centered block clear of the confusion oval.
	for _, b := range blocks[:confusionDomain] {
		dx := (quadW - b.w) / (2 * (rx + ovalClearance))
		dy := (quadH - b.h) / (2 * (ry + ovalClearance))
		if dx*dx+dy*dy < 1 {
			wider, taller := b.w+2*(rx+ovalClearance), b.h+2*(ry+ovalClearance)
			if wider*quadH <= quadW*taller {
				quadW = max(quadW, wider)
			} else {
				quadH = max(quadH, taller)
			}
		}
	}
	for i := range blocks[:confusionDomain] {
		blocks[i].center = scene.Point{X: quadW * (float64(i%2) + 0.5), Y: quadH * (float64(i/2) + 0.5)}
	}
	confusion.center = scene.Point{X: quadW, Y: quadH}
	l.width, l.height = 2*quadW, 2*quadH
	l.maxX, l.maxY = l.width, l.height
	return blocks
}

func (l *frameworkLayout) measureDomain(kind domain, items []string, showDescriptions bool) domainBlock {
	meta := kind.details()
	title := measureLabel(l.options, meta.title, l.options.FontSize, 4000)
	b := domainBlock{title: title, w: title.width, h: title.height}
	if showDescriptions {
		for _, text := range []string{meta.method, meta.practice} {
			if text == "" {
				continue
			}
			subtitle := measureLabel(l.options, text, l.small, 4000)
			b.subtitles = append(b.subtitles, subtitle)
			b.w = max(b.w, subtitle.width)
			b.h += subtitle.height
		}
	}
	shown := len(items)
	if kind == confusionDomain {
		shown = min(shown, maxConfusionItems)
	}
	for _, item := range items[:shown] {
		b.badges = append(b.badges, l.measureBadge(item, false))
	}
	if shown < len(items) {
		b.badges = append(b.badges, l.measureBadge(fmt.Sprintf("+%d more", len(items)-shown), true))
	}
	if len(b.badges) > 0 {
		b.h += headingGap - itemGap
	}
	for _, item := range b.badges {
		b.w = max(b.w, item.w)
		b.h += item.h + itemGap
	}
	return b
}

func (l *frameworkLayout) measureBadge(value string, overflow bool) badge {
	label := measureLabel(l.options, value, l.itemSize, itemRoom)
	return badge{
		id: syntax.DecodeEntities(value), label: label, overflow: overflow,
		w: label.width + 2*itemPadX, h: max(label.height, math.Round(l.itemSize*1.5)) + 2*itemPadY,
	}
}

func (l *frameworkLayout) drawDomain(kind domain, b domainBlock) {
	x, y := b.center.X, b.center.Y-b.h/2
	b.title.center(&l.drawing, x, y+b.title.height/2, scene.Style{
		Fill: "fg", Class: "pele-label pele-cynefin-domain", ID: kind.name(),
	})
	y += b.title.height
	for _, s := range b.subtitles {
		s.center(&l.drawing, x, y+s.height/2, scene.Style{Fill: "muted", Class: "pele-cynefin-subtitle"})
		y += s.height
	}
	y += headingGap - itemGap
	for _, item := range b.badges {
		y += itemGap
		style := scene.Style{Fill: "bg", Stroke: "border", Class: "pele-node", ID: item.id}
		textStyle := scene.Style{Fill: "fg", Class: "pele-label"}
		if item.overflow {
			style.Class, style.ID, style.Dash = "pele-node pele-cynefin-overflow", "", []float64{3, 2}
			textStyle.Fill = "muted"
		}
		l.drawing.Rect(x-item.w/2, y, item.w, item.h, 4, style)
		item.label.center(&l.drawing, x, y+item.h/2, textStyle)
		y += item.h
	}
}

func (l *frameworkLayout) grow(x0, y0, x1, y1 float64) {
	l.minX, l.minY = min(l.minX, x0), min(l.minY, y0)
	l.maxX, l.maxY = max(l.maxX, x1), max(l.maxY, y1)
}

func (l *frameworkLayout) includePoints(points []scene.Point) {
	for _, p := range points {
		l.grow(p.X, p.Y, p.X, p.Y)
	}
}

func (l *frameworkLayout) finish(title label) scene.Drawing {
	pad := l.options.Padding
	titleSpace := 0.0
	if title.height > 0 {
		titleSpace = title.height + 12
		l.grow((l.width-title.width)/2, 0, (l.width+title.width)/2, 0)
	}
	dx, dy := pad-l.minX, pad+titleSpace-l.minY
	d := l.drawing
	d.Width = math.Ceil(l.maxX - l.minX + 2*pad)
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
	title.center(&d, dx+l.width/2, pad+title.height/2, scene.Style{Fill: "fg", Class: "pele-title"})
	return d
}

type label struct {
	text                            string
	width, height, size, lineHeight float64
}

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func measureLabel(opts scene.Options, value string, size, room float64) label {
	if value == "" {
		return label{}
	}
	opts.FontSize = size
	var lines []string
	for _, written := range labelBreak.Split(strings.TrimSpace(value), -1) {
		line := strings.TrimSpace(written)
		if opts.Measure(line) <= room {
			lines = append(lines, line)
			continue
		}
		var current string
		for word := range strings.FieldsSeq(line) {
			if current == "" {
				current = word
			} else if joined := current + " " + word; opts.Measure(joined) <= room {
				current = joined
			} else {
				lines = append(lines, current)
				current = word
			}
		}
		lines = append(lines, current)
	}
	leading := 1.5
	if len(lines) > 1 {
		leading = 1.3
	}
	lineHeight := max(1, math.Round(size*leading))
	text := strings.Join(lines, "\n")
	return label{
		text: text, width: min(opts.Measure(text), 1e6), size: size, lineHeight: lineHeight,
		height: float64(len(lines)) * lineHeight,
	}
}

func (b label) center(d *scene.Drawing, x, y float64, style scene.Style) {
	if b.text != "" {
		d.Label(x, y+(b.lineHeight-b.height)/2+b.size*0.35, b.text, b.size, "middle", style)
	}
}
