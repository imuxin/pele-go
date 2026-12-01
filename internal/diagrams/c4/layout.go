package c4

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	shapeWidth = 216.0
	groupPad   = 22
	groupGap   = 46
)

type box struct{ x, y, w, h float64 }

func (b box) center() scene.Point { return scene.Point{X: b.x + b.w/2, Y: b.y + b.h/2} }

type textBlock struct {
	lines      []string
	w, h, size float64
	rich       *scene.TextLayout
}

var breaks = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func wrapText(opts scene.Options, value string, size, width float64) textBlock {
	opts.FontSize = size
	if rich, ok := opts.LayoutText(value, width, size*1.25, false); ok {
		return textBlock{size: size, w: rich.Width, h: rich.Height, rich: &rich}
	} else {
		value = rich.PlainText(value)
	}
	return wrapLiteral(opts, value, size, width)
}

func wrapLiteral(opts scene.Options, value string, size, width float64) textBlock {
	if strings.TrimSpace(value) == "" {
		return textBlock{}
	}
	label := textBlock{size: size}
	opts.FontSize = size
	for _, line := range breaks.Split(value, -1) {
		if opts.Measure(line) <= width {
			label.lines = append(label.lines, line)
			continue
		}
		var current string
		for _, word := range strings.Fields(line) {
			if current == "" {
				current = word
			} else if next := current + " " + word; opts.Measure(next) <= width {
				current = next
			} else {
				label.lines = append(label.lines, current)
				current = word
			}
		}
		label.lines = append(label.lines, current)
	}
	for _, line := range label.lines {
		label.w = max(label.w, min(opts.Measure(line), 1e6))
	}
	label.h = float64(len(label.lines)) * size * 1.25
	return label
}

func (label textBlock) draw(d *scene.Drawing, x, top float64, anchor string, style scene.Style) {
	if label.rich != nil {
		label.rich.Draw(d, x, top, anchor, style)
		return
	}
	for i, line := range label.lines {
		if line != "" {
			d.Label(x, top+label.size*(1+1.25*float64(i)), line, label.size, anchor, style)
		}
	}
}

type panel struct {
	box
	form            string
	labels          []textBlock
	header, heading float64
	shapes, groups  []int
}

func (m *model) Layout(opts scene.Options) (scene.Drawing, error) {
	font, pad := opts.FontSize, opts.Padding
	if font <= 0 || math.IsNaN(font) || math.IsInf(font, 0) {
		font = 16
	}
	font = min(font, 256)
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	room := 0.0
	if opts.MaxWidth > 0 && !math.IsInf(opts.MaxWidth, 0) {
		room = max(80, opts.MaxWidth-2*pad)
	}
	titleWidth := 480.0
	if room > 0 {
		titleWidth = room
	}
	title := wrapLiteral(opts, m.title, font*1.15, titleWidth)
	panels, order := m.place(opts, font, room)
	d := scene.Drawing{Title: m.title, Description: m.description}
	for _, id := range order[1:] {
		m.elements[id].drawBoundary(&d, panels[id], opts.Resources)
	}
	edgeLabels := scene.Drawing{}
	bounds := box{w: panels[0].w, h: panels[0].h}
	m.drawRelations(&d, &edgeLabels, &bounds, panels, order, opts, font*.85)
	for _, id := range order {
		for _, child := range panels[id].shapes {
			m.elements[child].drawShape(&d, panels[child], child, opts.Resources)
		}
	}
	d.Elements = append(d.Elements, edgeLabels.Elements...)
	titleRoom := 0.0
	if title.h > 0 {
		titleRoom = title.h + 12
	}
	d.Width = math.Ceil(max(bounds.w, title.w) + 2*pad)
	d.Height = math.Ceil(bounds.h + titleRoom + 2*pad)
	dx, dy := (d.Width-bounds.w)/2-bounds.x, pad+titleRoom-bounds.y
	for i := range d.Elements {
		e := &d.Elements[i]
		e.X, e.Y = e.X+dx, e.Y+dy
		for j := range e.Points {
			e.Points[j].X += dx
			e.Points[j].Y += dy
		}
	}
	title.draw(&d, d.Width/2, pad, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
	return d, nil
}

func (m *model) place(opts scene.Options, font, room float64) ([]panel, []int) {
	panels := make([]panel, len(m.elements))
	for id, e := range m.elements[1:] {
		id++
		parent := &panels[e.parent]
		if e.boundary {
			parent.groups = append(parent.groups, id)
		} else {
			parent.shapes = append(parent.shapes, id)
		}
	}
	// Reusing a boundary alias can disconnect it from the top level.
	order := []int{0}
	depth := make([]int, len(panels))
	for i := 0; i < len(order); i++ {
		id := order[i]
		p := &panels[id]
		for _, child := range p.groups {
			depth[child] = depth[id] + 1
			order = append(order, child)
		}
		available := 350.0
		if room > 0 {
			available = max(96, room-2*groupPad*float64(depth[id]))
		}
		if id != 0 {
			e := m.elements[id]
			p.labels = []textBlock{
				wrapText(opts, e.fields["label"], font, available),
				wrapText(opts, bracket(e.fields["type"]), font*.85, available),
				wrapText(opts, e.fields["descr"], font*.85, available),
			}
			for _, label := range p.labels {
				p.header += label.h
				p.heading = max(p.heading, label.w)
			}
			p.header += groupPad + 8
		}
		for _, child := range p.shapes {
			width := shapeWidth
			if room > 0 {
				width = min(width, available)
			}
			panels[child] = measureShape(opts, m.elements[child], font, width)
		}
	}
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		p := &panels[id]
		frame, gap := 0.0, 142.0
		if id != 0 {
			frame = groupPad
		}
		width := 0.0
		if room > 0 {
			gap = 64
			width = max(80, room-2*groupPad*float64(depth[id]))
		}
		w1, h1 := placeRows(panels, p.shapes, m.shapesPerRow, gap, 78, width, true)
		w2, h2 := placeRows(panels, p.groups, m.groupsPerRow, groupGap, groupGap, width, false)
		between := 0.0
		if h1 > 0 && h2 > 0 {
			between = groupGap
		}
		for _, child := range p.groups {
			panels[child].y += h1 + between
		}
		p.w, p.h = max(w1, w2, p.heading)+2*frame, p.header+h1+between+h2+frame
	}
	for _, id := range order {
		p := &panels[id]
		left, top := p.x, p.y+p.header
		if id != 0 {
			left += groupPad
		}
		for _, children := range [][]int{p.shapes, p.groups} {
			for _, child := range children {
				panels[child].x += left
				panels[child].y += top
			}
		}
	}
	return panels, order
}

func placeRows(panels []panel, ids []int, count int, gapX, gapY, room float64, stretch bool) (float64, float64) {
	var width, y float64
	for from := 0; from < len(ids); {
		var x, h float64
		to := from
		for to < len(ids) && to-from < count {
			p := &panels[ids[to]]
			if room > 0 && to > from && x+p.w > room {
				break
			}
			p.x, p.y = x, y
			x += p.w + gapX
			h = max(h, p.h)
			to++
		}
		if stretch {
			for _, id := range ids[from:to] {
				panels[id].h = h
			}
		}
		width = max(width, x-gapX)
		y += h + gapY
		from = to
	}
	return width, max(0, y-gapY)
}

func measureShape(opts scene.Options, e element, size, width float64) panel {
	form := e.form()
	var horizontal, vertical float64
	switch form {
	case "person":
		vertical = 30
	case "cylinder":
		vertical = 24
	case "queue":
		horizontal = 36
	}
	available := max(50, width-28-horizontal)
	kind := strings.TrimSuffix(e.kind, "_Ext")
	kind = strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(kind), "db", " db"), "queue", " queue")
	if strings.HasSuffix(e.kind, "_Ext") {
		kind = "external " + kind
	}
	p := panel{form: form, labels: []textBlock{
		wrapText(opts, "«"+kind+"»", size*.72, available),
		wrapText(opts, e.fields["label"], size, available),
		wrapText(opts, bracket(e.fields["techn"]), size*.84, available),
		wrapText(opts, e.fields["descr"], size*.84, available),
	}}
	var w, h float64
	for _, label := range p.labels {
		w = max(w, label.w)
		h += label.h
	}
	if p.labels[3].h > 0 {
		h += 4
	}
	p.w, p.h = max(width, w+28+horizontal), max(64, h+vertical+24)
	return p
}

func bracket(s string) string {
	if s == "" {
		return ""
	}
	return "[" + s + "]"
}

func (e element) form() string {
	fields := e.fields
	for _, s := range append([]string{fields["shape"], fields["sprite"]}, strings.Split(fields["tags"], ",")...) {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "person":
			return "person"
		case "box", "rounded", "component":
			return "rect"
		case "cylinder", "database", "db":
			return "cylinder"
		case "queue", "pipe":
			return "queue"
		}
	}
	kind := strings.TrimSuffix(e.kind, "_Ext")
	switch {
	case kind == "Person":
		return "person"
	case strings.HasSuffix(kind, "Db"):
		return "cylinder"
	case strings.HasSuffix(kind, "Queue"):
		return "queue"
	default:
		return "rect"
	}
}

func paint(value, fallback string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return fallback
}
