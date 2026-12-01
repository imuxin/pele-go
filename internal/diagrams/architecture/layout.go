package architecture

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const junctionRadius = 3

type box struct{ x, y, w, h float64 }

func (b box) center() scene.Point {
	return scene.Point{X: b.x + b.w/2, Y: b.y + b.h/2}
}

type label struct {
	lines      []string
	w, h, size float64
	rich       *scene.TextLayout
}

var breaks = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func measureLabel(opts scene.Options, value string, size, width float64) label {
	opts.FontSize = size
	if rich, ok := opts.LayoutText(value, width, size*1.25, true); ok {
		return label{size: size, w: rich.Width, h: rich.Height, rich: &rich}
	} else {
		value = rich.PlainText(value)
	}
	return measureLiteralLabel(opts, value, size, width)
}

func measureLiteralLabel(opts scene.Options, value string, size, width float64) label {
	if strings.TrimSpace(value) == "" {
		return label{}
	}
	opts.FontSize = size
	b := label{size: size}
	for _, line := range breaks.Split(value, -1) {
		if opts.Measure(line) <= width {
			b.lines = append(b.lines, line)
			continue
		}
		var current string
		for _, word := range strings.Fields(line) {
			if current == "" {
				current = word
			} else if next := current + " " + word; opts.Measure(next) <= width {
				current = next
			} else {
				b.lines = append(b.lines, current)
				current = word
			}
		}
		b.lines = append(b.lines, current)
	}
	for _, line := range b.lines {
		b.w = max(b.w, min(opts.Measure(line), 1e6))
	}
	b.h = float64(len(b.lines)) * size * 1.25
	return b
}

func (l label) draw(d *scene.Drawing, x, y float64, anchor string, style scene.Style) {
	if l.rich != nil {
		l.rich.Draw(d, x, y, anchor, style)
		return
	}
	for i, line := range l.lines {
		if line != "" {
			d.Label(x, y+l.size*(1+float64(i)*1.25), line, l.size, anchor, style)
		}
	}
}

type track struct {
	start, size, before, after, gap float64
}

func setupTracks(positions []int, size, gap float64) ([]track, map[int]int) {
	slices.Sort(positions)
	positions = slices.Compact(positions)
	tracks := make([]track, len(positions))
	index := make(map[int]int, len(positions))
	for i, pos := range positions {
		index[pos] = i
		tracks[i] = track{size: size, gap: gap}
	}
	return tracks, index
}

func placeTracks(tracks []track) float64 {
	var end float64
	for i := range tracks {
		t := &tracks[i]
		t.start = end + t.before
		end = t.start + t.size + t.after
		if i+1 < len(tracks) {
			end += t.gap
		}
	}
	return end
}

type placementBox struct {
	box
	label  label
	height float64 // Service labels extend below the icon square.
}

type inset struct{ left, right, top, bottom float64 }

func (m *model) Layout(opts scene.Options) (scene.Drawing, error) {
	size := m.fontSize
	if size == 0 {
		size = opts.FontSize
	}
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		size = 16
	}
	size = min(size, 128)
	pad := opts.Padding
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	wrap := max(96, m.iconSize*2.25)
	gap := max(40, m.iconSize*.75)
	if opts.MaxWidth > 0 && !math.IsInf(opts.MaxWidth, 0) {
		wrap = min(wrap, max(64, opts.MaxWidth/3))
		gap = min(gap, 28)
	}
	titleWidth := 480.0
	if opts.MaxWidth > 0 && !math.IsInf(opts.MaxWidth, 0) {
		titleWidth = min(titleWidth, max(wrap, opts.MaxWidth-2*pad))
	}
	title := measureLiteralLabel(opts, m.title, size, titleWidth)
	d := scene.Drawing{Title: m.accTitle, Description: m.description}
	if d.Title == "" {
		d.Title = m.title
	}

	glyph := min(m.iconSize, size*1.25)
	places, width, height := m.project(opts, size, glyph, wrap, gap)
	for i, it := range m.items[1:] {
		if it.kind == group {
			it.drawGroup(&d, places[i+1], glyph, opts)
		}
	}
	edgeLabels := scene.Drawing{}
	bounds := extent{right: width, bottom: height}
	for _, e := range m.edges {
		m.drawEdge(&d, &edgeLabels, &bounds, places, e, opts, size*.875)
	}
	for i, it := range m.items[1:] {
		if it.kind != group {
			it.drawNode(&d, places[i+1], opts, size)
		}
	}
	d.Elements = append(d.Elements, edgeLabels.Elements...)

	titleRoom := 0.0
	if title.h > 0 {
		titleRoom = title.h + 12
	}
	contentW := bounds.right - bounds.left
	d.Width = math.Ceil(max(contentW, title.w) + 2*pad)
	d.Height = math.Ceil(bounds.bottom - bounds.top + titleRoom + 2*pad)
	dx, dy := (d.Width-contentW)/2-bounds.left, pad+titleRoom-bounds.top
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

func (m *model) project(opts scene.Options, size, badge, wrap, gap float64) ([]placementBox, float64, float64) {
	boxes := m.grid()
	var xs, ys []int
	for _, b := range boxes[1:] {
		xs, ys = append(xs, b.x, b.x+b.w-1), append(ys, b.y, b.y+b.h-1)
	}
	cols, columnOf := setupTracks(xs, m.iconSize, gap)
	rows, rowOf := setupTracks(ys, m.iconSize/2, gap)
	places := make([]placementBox, len(m.items))
	insets := make([]inset, len(m.items))
	for i := len(m.items) - 1; i > 0; i-- {
		it, b := m.items[i], boxes[i]
		cx, cy := columnOf[b.x], rowOf[b.y]
		p := &places[i]
		if it.kind != group {
			p.w, p.h = m.iconSize, m.iconSize
			p.label = measureLabel(opts, it.label, size, wrap)
			p.height = p.h
			if p.label.h > 0 {
				p.height += 4 + p.label.h
			}
			cols[cx].size = max(cols[cx].size, p.w, p.label.w)
			rows[cy].size = max(rows[cy].size, p.height)
			continue
		}
		padding := m.padding
		if opts.MaxWidth > 0 {
			padding = min(padding, 12)
		}
		p.label = measureLabel(opts, it.label, size, max(wrap, 120))
		var iconW, iconH float64
		if it.icon != "" {
			iconW, iconH = badge+6, badge
		}
		heading := max(p.label.h, iconH)
		s := &insets[i]
		s.left, s.right = s.left+padding, s.right+padding
		s.bottom += padding
		s.top += max(padding, heading+8)
		lastX, lastY := columnOf[b.x+b.w-1], rowOf[b.y+b.h-1]
		cols[cx].before = max(cols[cx].before, s.left)
		cols[lastX].after = max(cols[lastX].after, s.right)
		rows[cy].before = max(rows[cy].before, s.top)
		rows[lastY].after = max(rows[lastY].after, s.bottom)
		// Reserve enough width for the heading across all cells of this group.
		need := p.label.w + iconW + 20 - s.left - s.right
		for k := cx; k <= lastX && need > 0; k++ {
			need -= cols[k].size
			if k < lastX {
				need -= cols[k].gap
			}
		}
		cols[cx].size += max(0, need)
		if parent := it.parent; parent != 0 {
			inner, outer := *s, boxes[parent]
			ps := &insets[parent]
			if b.x == outer.x {
				ps.left = max(ps.left, inner.left)
			}
			if b.x+b.w == outer.x+outer.w {
				ps.right = max(ps.right, inner.right)
			}
			if b.y == outer.y {
				ps.top = max(ps.top, inner.top)
			}
			if b.y+b.h == outer.y+outer.h {
				ps.bottom = max(ps.bottom, inner.bottom)
			}
		}
	}
	for _, e := range m.edges {
		if e.label == "" {
			continue
		}
		a, b := boxes[e.from.item], boxes[e.to.item]
		l := measureLabel(opts, e.label, size*.875, 160)
		if a.x != b.x {
			c := &cols[columnOf[min(a.x, b.x)]]
			c.gap = max(c.gap, l.w+24)
		} else if a.y != b.y {
			r := &rows[rowOf[min(a.y, b.y)]]
			r.gap = max(r.gap, l.h+20)
		}
	}
	width, height := placeTracks(cols), placeTracks(rows)
	for i, it := range m.items[1:] {
		i++
		b, p := boxes[i], &places[i]
		c, r := cols[columnOf[b.x]], rows[rowOf[b.y]]
		if it.kind != group {
			p.x, p.y = c.start+(c.size-p.w)/2, r.start
			continue
		}
		c1, r1 := cols[columnOf[b.x+b.w-1]], rows[rowOf[b.y+b.h-1]]
		s := insets[i]
		p.x, p.y = c.start-s.left, r.start-s.top
		p.w, p.h = c1.start+c1.size+s.right-p.x, r1.start+r1.size+s.bottom-p.y
	}
	return places, width, height
}

func (it item) drawGroup(d *scene.Drawing, p placementBox, badge float64, opts scene.Options) {
	d.Rect(p.x, p.y, p.w, p.h, 8, scene.Style{Fill: "surface-alt", Stroke: "border", Width: 1.3, ID: it.id, Class: "pele-cluster"})
	x, top := p.x+10, p.y+4
	if it.icon != "" {
		y := top + max(0, p.label.h-badge)/2
		drawIcon(d, opts, it.id, it.icon, x, y, badge)
		x += badge + 6
		top += max(0, badge-p.label.h) / 2
	}
	p.label.draw(d, x, top, "start", scene.Style{Fill: "muted", Class: "pele-cluster-label"})
}

func (it item) drawNode(d *scene.Drawing, p placementBox, opts scene.Options, size float64) {
	c := p.center()
	if it.kind == junction {
		d.Ellipse(c.X, c.Y, junctionRadius, junctionRadius, scene.Style{Fill: "line", ID: it.id, Class: "pele-node pele-junction"})
		return
	}
	d.Rect(p.x, p.y, p.w, p.h, 8, scene.Style{Fill: "surface", Stroke: "border", Width: 1.4, ID: it.id, Class: "pele-node pele-service"})
	if it.icon != "" {
		drawIcon(d, opts, it.id, it.icon, c.X-p.w/4, c.Y-p.h/4, p.w/2)
	} else if it.iconText != "" {
		icon := measureLiteralLabel(opts, it.iconText, min(size*.75, p.w*.65), max(4, p.w-8))
		if icon.size > 0 {
			n := min(len(icon.lines), max(1, int((p.h-4)/(icon.size*1.25))))
			icon.lines = icon.lines[:n]
			icon.h = float64(n) * icon.size * 1.25
		}
		icon.draw(d, c.X, c.Y-icon.h/2, "middle", scene.Style{Fill: "fg", Class: "pele-icon-text"})
	}
	p.label.draw(d, c.X, p.y+p.h+4, "middle", scene.Style{Fill: "fg", Class: "pele-label"})
}
