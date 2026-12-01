package block

import (
	"html"
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type box struct{ x, y, w, h float64 }

func (b box) center() scene.Point { return scene.Point{X: b.x + b.w/2, Y: b.y + b.h/2} }

type textBlock struct {
	lines      []string
	rich       *scene.TextLayout
	w, h, size float64
}

var breaks = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

func labelText(opts scene.Options, value string, size, width float64) textBlock {
	opts.FontSize = size
	if layout, ok := opts.LayoutText(value, width, size*1.25, false); ok {
		return textBlock{rich: &layout, w: layout.Width, h: layout.Height, size: size}
	} else {
		value = layout.PlainText(value)
	}
	return literalText(opts, value, size, width)
}

func literalText(opts scene.Options, value string, size, width float64) textBlock {
	if strings.TrimSpace(html.UnescapeString(value)) == "" {
		return textBlock{}
	}
	opts.FontSize = size
	b := textBlock{size: size}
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

func (b textBlock) draw(d *scene.Drawing, x, top float64, style scene.Style) {
	if b.rich != nil {
		b.rich.Draw(d, x, top, "middle", style)
		return
	}
	for i, line := range b.lines {
		if line != "" {
			d.Label(x, top+b.size*(1+1.25*float64(i)), line, b.size, "middle", style)
		}
	}
}

type cell struct {
	box
	label                 textBlock
	style                 appearance
	needW, needH, heading float64
	rows                  []float64
	cols                  int
	col, row              int
	span                  int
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
	maxLabel, gap := 200.0, m.gap
	titleWidth := 480.0
	if opts.MaxWidth > 0 && !math.IsInf(opts.MaxWidth, 0) {
		maxLabel = max(80, min(maxLabel, opts.MaxWidth/2))
		titleWidth = max(80, opts.MaxWidth-2*pad)
		gap = min(gap, 6)
	}
	title := literalText(opts, m.title, font*1.1, titleWidth)
	cells := m.makeGrid(opts, font, gap, maxLabel)
	d := scene.Drawing{Title: m.title}
	shapes := make([]box, len(cells))
	for i, n := range m.blocks[1:] {
		i++
		if n.shape != "space" {
			shapes[i] = shapeBox(cells[i], n.shape)
		}
		if n.shape == "composite" {
			p := cells[i]
			d.Rect(p.x, p.y, p.w, p.h, 6, p.style.shape)
			p.label.draw(&d, p.x+p.w/2, p.y+gap, scene.Style{Fill: p.style.text, Class: "pele-cluster-label"})
		}
	}
	bounds := box{w: cells[0].w, h: cells[0].h}
	labels := scene.Drawing{}
	m.drawEdges(&d, &labels, &bounds, shapes, opts, font*.875)
	for i, n := range m.blocks[1:] {
		i++
		if n.shape == "space" || n.shape == "composite" {
			continue
		}
		p, b := cells[i], shapes[i]
		if p.span > 1 && !fixed(n.shape) && b.w > p.label.w+30 {
			p.label = labelText(opts, n.label, p.style.font, b.w-30)
		}
		position := drawShape(&d, n, b, p.style.shape)
		p.label.draw(&d, position.X, position.Y-p.label.h/2, scene.Style{Fill: p.style.text, Class: "pele-label"})
	}
	d.Elements = append(d.Elements, labels.Elements...)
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
	title.draw(&d, d.Width/2, pad, scene.Style{Fill: "fg", Class: "pele-title"})
	return d, nil
}

func (m *model) makeGrid(opts scene.Options, font, gap, wrap float64) []cell {
	cells := make([]cell, len(m.blocks))
	for i, n := range m.blocks[1:] {
		if n.shape == "space" {
			continue
		}
		style := m.style(n, font)
		width := wrap
		if n.shape == "composite" {
			width = max(width, 260)
		}
		label := labelText(opts, n.label, style.font, width)
		p := &cells[i+1]
		p.label, p.style = label, style
		if n.shape != "composite" {
			p.needW, p.needH = shapeSize(n, label)
			continue
		}
		if label.h != 0 {
			p.heading = label.h + 4
		}
		p.needW, p.needH = label.w+2*gap, p.heading+2*gap
	}
	for i := len(cells) - 1; i >= 0; i-- {
		if n := m.blocks[i]; n.shape == "composite" {
			inset := gap
			if i == 0 {
				inset = 0
			}
			m.measureGrid(cells, i, n, gap, inset)
		}
	}
	root := &cells[0]
	root.w, root.h = root.needW, root.needH
	for i, n := range m.blocks {
		if n.shape == "composite" {
			inset := gap
			if i == 0 {
				inset = 0
			}
			arrange(cells, i, n.children, gap, inset)
		}
	}
	return cells
}

// Empty cells advance the cursor like individual spaces, including across rows,
// without allocating an object for each gap.
func (m *model) measureGrid(cells []cell, parent int, n block, gap, inset float64) {
	p := &cells[parent]
	var position int
	var columnWidth, tallest float64
	for _, id := range n.children {
		child, c := m.blocks[id], &cells[id]
		col, row := position, 0
		if n.columns > 0 {
			col, row = position%n.columns, position/n.columns
		}
		if child.shape == "space" {
			position += child.span
			endCol, endRow := position, 0
			if n.columns > 0 {
				endCol, endRow = (position-1)%n.columns+1, (position-1)/n.columns
				if endRow > row {
					endCol = n.columns
				}
			}
			p.cols = max(p.cols, endCol)
			for len(p.rows) <= endRow {
				p.rows = append(p.rows, 0)
			}
			for i := row; i <= endRow; i++ {
				p.rows[i] = -1
			}
			continue
		}
		span := child.span
		if n.columns > 0 {
			span = min(span, n.columns-col)
		}
		c.col, c.row, c.span = col, row, span
		position += span
		p.cols = max(p.cols, col+span)
		if row == len(p.rows) {
			p.rows = append(p.rows, 0)
		}
		if child.shape != "composite" {
			p.rows[row] = -1
		} else if p.rows[row] >= 0 {
			p.rows[row] = max(p.rows[row], c.needH)
		}
		columnWidth = max(columnWidth, (c.needW-gap*float64(span-1))/float64(span))
		tallest = max(tallest, c.needH)
	}
	if p.cols == 0 {
		return
	}
	h := gap*float64(len(p.rows)-1) + 2*inset + p.heading
	for i, row := range p.rows {
		if row < 0 {
			row = tallest
			p.rows[i] = row
		}
		h += row
	}
	p.needW = max(p.needW, float64(p.cols)*columnWidth+float64(p.cols-1)*gap+2*inset)
	p.needH = max(p.needH, h)
}

func arrange(cells []cell, parent int, children []int, gap, inset float64) {
	p := &cells[parent]
	if p.cols == 0 {
		return
	}
	cols, rows := float64(p.cols), float64(len(p.rows))
	cw := max(0, (p.w-2*inset-(cols-1)*gap)/cols)
	extraY := max(0, p.h-p.needH) / rows
	tops := make([]float64, len(p.rows))
	y := p.y + inset + p.heading
	for i, h := range p.rows {
		tops[i] = y
		y += h + extraY + gap
	}
	for _, id := range children {
		c := &cells[id]
		if c.span == 0 {
			continue
		}
		c.w, c.h = cw*float64(c.span)+gap*float64(c.span-1), p.rows[c.row]+extraY
		c.x, c.y = p.x+inset+float64(c.col)*(cw+gap), tops[c.row]
	}
}
