package ishikawa

import (
	"math"
	"strconv"

	"github.com/imuxin/pele-go/scene"
)

const (
	slant     = .5
	axisGap   = 34
	pairGap   = 28
	rowGap    = 8
	textGap   = 6
	twigSpace = 20
)

type bone struct {
	label         textBlock
	parent, depth int
	slot, kids    int
	rise, offset  float64
	length        float64
}

type rib struct {
	name                    string
	label                   textBlock
	bones                   []bone
	side, axisX, rise       float64
	boxW, boxH, left, right float64
}

type skeleton struct {
	head                     textBlock
	headW, headH, tail       float64
	left, top, right, bottom float64
	ribs                     []rib
}

func (m *fishbone) Layout(opts scene.Options) (scene.Drawing, error) {
	font, pad := opts.FontSize, opts.Padding
	if font <= 0 || math.IsNaN(font) || math.IsInf(font, 0) {
		font = 16
	}
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	opts.FontSize, pad = min(font, 256), min(pad, 2000)
	title := measureText(opts, m.title, 480)
	s := m.arrange(opts)
	if room := opts.MaxWidth - 2*pad; room > 0 && !math.IsInf(room, 0) && max(title.width, s.right-s.left) > room {
		return m.drawCompact(opts, pad, room), nil
	}
	d, top := frame(m.title, title, s.right-s.left, s.bottom-s.top, pad)
	origin := scene.Point{X: d.Width/2 - (s.right+s.left)/2, Y: top - s.top}
	s.draw(&d, origin, m.nodes[0].text)
	return d, nil
}

func (m *fishbone) arrange(opts scene.Options) skeleton {
	head := measureText(opts, m.nodes[0].text, 200)
	h := max(head.height+24, 48)
	w := head.width + 24 + h*.45
	s := skeleton{head: head, headW: w, headH: h, tail: -axisGap, right: w, top: -h / 2, bottom: h / 2}
	for i, id := range m.nodes[0].children {
		side := -1.0
		if i%2 != 0 {
			side = 1
		}
		s.ribs = append(s.ribs, m.arrangeRib(id, side, h/2+14, opts))
	}
	// Each pair occupies its own horizontal interval including its outer labels.
	before := float64(-axisGap + pairGap)
	for i := 0; i < len(s.ribs); i += 2 {
		pair := s.ribs[i:min(i+2, len(s.ribs))]
		left, right := 0.0, 0.0
		for _, r := range pair {
			left, right = min(left, r.left), max(right, r.right)
		}
		x := before - pairGap - right
		for j := range pair {
			r := &pair[j]
			r.axisX = x
			outer := r.side * (r.rise + r.boxH)
			s.top, s.bottom = min(s.top, outer), max(s.bottom, outer)
		}
		before = x + left
		s.left, s.tail = min(s.left, before), x-26
	}
	s.left = min(s.tail, s.left)
	return s
}

func (m *fishbone) arrangeRib(id int, side, minRise float64, opts scene.Options) rib {
	node := m.nodes[id]
	label := measureText(opts, node.text, 180)
	r := rib{name: node.text, label: label, side: side, boxW: label.width + 20, boxH: label.height + 12}
	opts.FontSize *= .875
	var rows []int
	var visit func(children []int, parent int)
	visit = func(children []int, parent int) {
		for slot := range children {
			child := children[slot]
			if side < 0 {
				child = children[len(children)-1-slot]
			}
			n := m.nodes[child]
			i := len(r.bones)
			r.bones = append(r.bones, bone{
				label: measureText(opts, n.text, 200), parent: parent, depth: n.depth, slot: slot, kids: len(n.children),
			})
			if n.depth%2 == 0 {
				rows = append(rows, i)
			}
			visit(n.children, i)
			if n.depth%2 != 0 {
				rows = append(rows, i)
			}
		}
	}
	visit(node.children, -1)
	// A horizontal bone gets the row closest to the spine. A slanted twig ends
	// beyond its descendants so their horizontal bones can meet it on the segment.
	rise := 14.0
	for _, i := range rows {
		b := &r.bones[i]
		h := max(b.label.height, opts.FontSize*1.35) + rowGap
		b.rise = rise + h/2
		rise += h
	}
	r.rise = max(rise+8, minRise)
	boxX := -slant * r.rise
	r.left, r.right = boxX-r.boxW/2, boxX+r.boxW/2
	for i := range r.bones {
		b := &r.bones[i]
		switch {
		case b.depth%2 != 0:
			p := r.bones[b.parent]
			b.offset = p.offset - float64(p.kids-b.slot)*twigSpace
		case b.parent >= 0:
			b.offset = r.bones[b.parent].offset
		}
		if b.depth%2 == 0 {
			b.length = 18
			if b.kids > 0 {
				b.length = float64(b.kids+1) * twigSpace
			}
		}
		left := b.offset - slant*b.rise - b.length - textGap - b.label.width
		r.left = min(r.left, left)
	}
	return r
}

func (s skeleton) draw(d *scene.Drawing, o scene.Point, effect string) {
	const spineColor = "line"
	d.Polyline([]scene.Point{{X: o.X + s.tail, Y: o.Y}, o}, scene.Style{Stroke: spineColor, Width: 2, Class: "pele-ishikawa-spine"})
	arrow(d, o, 1, 0, spineColor)
	for i, r := range s.ribs {
		r.draw(d, o, i)
	}
	style := scene.Style{Fill: "surface", Stroke: "border", Width: 1.5, Class: "pele-node pele-ishikawa-head", ID: effect}
	d.Polygon(headOutline(o, s.headW, s.headH), style)
	s.head.draw(d, o.X+12+s.head.width/2, o.Y, "middle", scene.Style{Fill: "fg", Class: "pele-label"})
}

func (r rib) draw(d *scene.Drawing, origin scene.Point, index int) {
	project := func(offset, rise float64) scene.Point {
		return scene.Point{X: origin.X + r.axisX + offset - slant*rise, Y: origin.Y + r.side*rise}
	}
	color := "series-" + strconv.Itoa(index%8+1)
	group := "pele-ishikawa-section-" + strconv.Itoa(index)
	at, tip := project(0, 0), project(0, r.rise)
	d.Polyline([]scene.Point{at, tip}, scene.Style{Stroke: color, Width: 1.5, Class: "pele-ishikawa-rib " + group})
	arrow(d, at, slant, -r.side, color)
	for _, b := range r.bones {
		end := project(b.offset-b.length, b.rise)
		from := project(b.offset, b.rise)
		class := "pele-ishikawa-cause"
		if b.depth%2 != 0 {
			from = project(b.offset, r.bones[b.parent].rise)
			class = "pele-ishikawa-twig"
		}
		d.Polyline([]scene.Point{from, end}, scene.Style{Stroke: color, Width: 1.3, Class: class + " " + group})
		fill := "fg"
		if b.depth > 2 {
			fill = "muted"
		}
		b.label.draw(d, end.X-textGap, end.Y, "end", scene.Style{Fill: fill, Class: "pele-label " + group})
	}
	cy := tip.Y + r.side*r.boxH/2
	d.Rect(tip.X-r.boxW/2, cy-r.boxH/2, r.boxW, r.boxH, 5,
		scene.Style{Fill: "surface-alt", Stroke: color, Width: 1.4, Class: "pele-node pele-ishikawa-category " + group, ID: r.name})
	r.label.draw(d, tip.X, cy, "middle", scene.Style{Fill: "fg", Class: "pele-label " + group})
}

func headOutline(o scene.Point, width, height float64) []scene.Point {
	r := height / 2
	xRadius := height * .45
	x := o.X + width - xRadius
	points := []scene.Point{{X: o.X, Y: o.Y - r}}
	for k := range 13 {
		a := math.Pi * (float64(k)/12 - .5)
		points = append(points, scene.Point{X: x + xRadius*math.Cos(a), Y: o.Y + r*math.Sin(a)})
	}
	return append(points, scene.Point{X: o.X, Y: o.Y + r})
}

func arrow(d *scene.Drawing, tip scene.Point, dx, dy float64, color string) {
	length := math.Hypot(dx, dy)
	dx, dy = dx/length, dy/length
	x, y := tip.X-7*dx, tip.Y-7*dy
	d.Polygon([]scene.Point{tip, {X: x - 3*dy, Y: y + 3*dx}, {X: x + 3*dy, Y: y - 3*dx}},
		scene.Style{Fill: color, Stroke: "none", Class: "pele-ishikawa-arrow"})
}

func frame(title string, label textBlock, width, height, pad float64) (scene.Drawing, float64) {
	bodyTop := pad
	if label.text != "" {
		bodyTop += label.height + 12
	}
	d := scene.Drawing{Title: title, Width: math.Ceil(max(width, label.width) + 2*pad), Height: math.Ceil(bodyTop + height + pad)}
	label.draw(&d, d.Width/2, pad+label.height/2, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
	return d, bodyTop
}
