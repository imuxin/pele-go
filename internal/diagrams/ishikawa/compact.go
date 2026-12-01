package ishikawa

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type causeRow struct {
	text       textBlock
	x, y, w, h float64
}

func (m *fishbone) drawCompact(opts scene.Options, pad, room float64) scene.Drawing {
	const gap = 12
	room = max(100, room)
	title := measureText(opts, m.title, room)
	depth := 1
	for _, n := range m.nodes {
		depth = max(depth, n.depth)
	}
	indent := min(22, max(2, (room-88)/float64(depth)))
	rows := make([]causeRow, len(m.nodes))
	width, height := 0.0, 0.0
	for i, n := range m.nodes {
		rowOpts := opts
		if n.depth > 1 {
			rowOpts.FontSize *= .875
		}
		x := float64(n.depth) * indent
		label := measureText(rowOpts, n.text, max(40, room-x-20))
		r := causeRow{text: label, x: x, y: height, w: label.width + 20, h: label.height + 12}
		rows[i] = r
		height += r.h + gap
		width = max(width, r.x+r.w)
	}
	d, top := frame(m.title, title, width, height-gap, pad)
	left := d.Width/2 - width/2
	for i, n := range m.nodes {
		if n.parent < 0 {
			continue
		}
		p, r := rows[n.parent], rows[i]
		x := left + p.x + indent/2
		y := top + r.y + r.h/2
		d.Polyline([]scene.Point{{X: x, Y: top + p.y + p.h}, {X: x, Y: y}, {X: left + r.x, Y: y}},
			scene.Style{Stroke: "line", Width: 1.4, Class: "pele-edge"})
	}
	for i, n := range m.nodes {
		r := rows[i]
		fill, class := "fg", "pele-label pele-ishikawa-cause"
		if n.depth > 2 {
			fill = "muted"
		}
		style := scene.Style{Fill: fill, Class: class, ID: n.text}
		if n.depth < 2 {
			shape := "pele-ishikawa-category"
			radius := 5.0
			if n.depth == 0 {
				shape, radius = "pele-ishikawa-head", 12
			}
			d.Rect(left+r.x, top+r.y, r.w, r.h, radius,
				scene.Style{Fill: "surface", Stroke: "border", Width: 1.4, Class: "pele-node " + shape, ID: n.text})
			style.ID, style.Class = "", "pele-label"
		}
		r.text.draw(&d, left+r.x+10, top+r.y+r.h/2, "start", style)
	}
	return d
}

type textBlock struct {
	text                          string
	width, height, size, baseline float64
}

func (t textBlock) draw(d *scene.Drawing, x, center float64, anchor string, style scene.Style) {
	if t.text != "" {
		d.Label(x, center+t.baseline, t.text, t.size, anchor, style)
	}
}

var lineBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)
var labelAtom = regexp.MustCompile(`(?:&#[xX][0-9A-Fa-f]+|[&]?#(?:[0-9]+|[A-Za-z][A-Za-z0-9]*)|&[A-Za-z][A-Za-z0-9]*);|.\p{M}*`)

func measureText(opts scene.Options, text string, width float64) textBlock {
	if text == "" {
		return textBlock{}
	}
	var lines []string
	for _, line := range lineBreak.Split(text, -1) {
		if opts.Measure(line) <= width || strings.TrimSpace(line) == "" {
			lines = append(lines, line)
			continue
		}
		lines = append(lines, wrapLine(opts, line, width)...)
	}
	value := strings.Join(lines, "\n")
	step := max(opts.FontSize, math.Round(opts.FontSize*1.3))
	return textBlock{
		text: value, width: min(opts.Measure(value), 1e6), height: step * float64(len(lines)),
		size: opts.FontSize, baseline: opts.FontSize*.35 - step*float64(len(lines)-1)/2,
	}
}

func wrapLine(opts scene.Options, line string, width float64) []string {
	var lines []string
	var used, beforeSpace, afterSpace float64
	start, spaceStart, spaceEnd := 0, 0, 0
	for _, atom := range labelAtom.FindAllStringIndex(line, -1) {
		part := line[atom[0]:atom[1]]
		w := opts.Measure(part)
		if strings.TrimSpace(part) == "" {
			if spaceEnd != atom[0] || spaceEnd == 0 {
				spaceStart, beforeSpace = atom[0], used
			}
			used += w
			spaceEnd, afterSpace = atom[1], used
			continue
		}
		if used+w > width && spaceEnd > start {
			if spaceStart > start {
				lines = append(lines, line[start:spaceStart])
			}
			start, used = spaceEnd, max(0, used-afterSpace)
			beforeSpace = 0
		}
		if used+w > width && atom[0] > start {
			lines = append(lines, line[start:atom[0]])
			start, used = atom[0], 0
		}
		used += w
	}
	// A line ending in spaces should not make its rendered row wider.
	if spaceEnd == len(line) && beforeSpace > 0 {
		line = line[:spaceStart]
	}
	return append(lines, line[start:])
}
