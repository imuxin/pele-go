package mindmap

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type nodeBox struct {
	label                      textBlock
	icon                       float64
	shape                      string
	x, y, w, h                 float64 // x and y are the center of the node.
	band, offset, center, kids float64 // Vertical space occupied by the subtree.
	side                       float64
}

func (m *mindMap) Layout(opts scene.Options) (scene.Drawing, error) {
	font, pad := opts.FontSize, opts.Padding
	if font <= 0 || math.IsNaN(font) || math.IsInf(font, 0) {
		font = 16
	}
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	opts.FontSize, pad = min(font, 256), min(pad, 2000)
	title := measureLiteralBlock(opts, m.title, 480)
	boxes := m.measureNodes(opts, 0, 0)
	m.spread(boxes)
	left, top, width, height := bounds(boxes)
	var margin float64
	if room := opts.MaxWidth - 2*pad; room > 0 && !math.IsInf(room, 0) && max(width, title.width) > room {
		compact, gutter := m.placeOutline(opts, room)
		compactTitle := measureLiteralBlock(opts, m.title, room)
		x, y, w, h := bounds(compact)
		if max(w+gutter, compactTitle.width) <= max(width, title.width) {
			boxes, title, margin = compact, compactTitle, gutter
			left, top, width, height = x, y, w, h
		}
	}
	inner := max(width+margin, title.width)
	titleHeight := 0.0
	if title.text != "" {
		titleHeight = title.height + 12
	}
	d := scene.Drawing{Width: math.Ceil(inner + 2*pad), Height: math.Ceil(height + titleHeight + 2*pad), Title: m.title}
	if title.text != "" {
		d.Label(d.Width/2, pad+title.height/2+title.baseline, title.text, opts.FontSize, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
	}
	for i := range boxes {
		boxes[i].x += pad + margin - left + (inner-width-margin)/2
		boxes[i].y += pad + titleHeight - top
	}
	m.drawEdges(&d, boxes, margin)
	for i, n := range m.nodes {
		drawNode(&d, n, boxes[i], opts)
	}
	return d, nil
}

func (m *mindMap) placeOutline(opts scene.Options, room float64) ([]nodeBox, float64) {
	depth := 1
	for _, n := range m.nodes {
		depth = max(depth, n.depth)
	}
	indent := min(28, max(2, (room-90)/float64(depth)))
	gutter := 0.0
	if len(m.nodes) > 1 {
		gutter = min(indent/2, 8)
	}
	boxes := m.measureNodes(opts, max(1, room-gutter), indent)
	row := 0.0
	for i, n := range m.nodes {
		b := &boxes[i]
		b.side = 1
		b.x = float64(n.depth)*indent + b.w/2
		b.y = row + b.h/2
		row += b.h + 10
	}
	return boxes, gutter
}

func (m *mindMap) measureNodes(opts scene.Options, room, indent float64) []nodeBox {
	boxes := make([]nodeBox, len(m.nodes))
	for i, n := range m.nodes {
		shape := n.shape
		if shape == "" {
			switch {
			case n.parent < 0:
				shape = "stadium"
			case len(n.children) > 0:
				shape = "branch"
			default:
				shape = "text"
			}
		}
		wrap := m.wrap
		var icon float64
		if n.icon != "none" && opts.HasIcon(n.icon) {
			icon = opts.FontSize + 5
		}
		if room > 0 {
			wrap = min(wrap, max(16, (room-float64(n.depth)*indent-8)/shapeScale(shape)-24-icon))
		}
		label := measureBlock(opts, n.label, wrap)
		w, h := label.width+icon+24, max(label.height, opts.FontSize*1.35)+12
		switch shape {
		case "circle":
			w = math.Hypot(w, h)
			h = w
		case "cloud", "bang", "hexagon":
			w *= shapeScale(shape)
			h *= shapeScale(shape)
		case "text":
			h -= 8
		case "stadium", "branch":
			w = max(w, h)
		}
		boxes[i] = nodeBox{label: label, icon: icon, shape: shape, w: w, h: h}
	}
	return boxes
}

func shapeScale(shape string) float64 {
	switch shape {
	case "cloud", "bang":
		return 1.55
	case "hexagon":
		return 1.28
	}
	return 1
}

// A subtree owns a vertical band. Measuring the bands from the leaves up keeps
// sibling branches apart even when their labels or descendant counts differ.
func (m *mindMap) spread(boxes []nodeBox) {
	if len(boxes) == 0 {
		return
	}
	for i := len(boxes) - 1; i > 0; i-- {
		b := &boxes[i]
		b.band, b.center = b.h, b.h/2
		if children := m.nodes[i].children; len(children) > 0 {
			height, middle := stackBands(boxes, children, 10)
			top := middle - b.h/2
			b.kids = -min(0, top)
			b.band = max(height, top+b.h) + b.kids
			b.center = middle + b.kids
		}
	}
	branches := m.nodes[0].children
	split := balancedSplit(boxes, branches)
	positionBranches(boxes, branches[:split], 1)
	positionBranches(boxes, branches[split:], -1)
	for i, b := range boxes {
		for _, child := range m.nodes[i].children {
			c := &boxes[child]
			gap := 36.0
			if i == 0 {
				gap = 48
			} else {
				c.side = b.side
				c.y = b.y - b.center + b.kids + c.offset + c.center
			}
			c.x = b.x + c.side*(b.w/2+gap+c.w/2)
		}
	}
}

func stackBands(boxes []nodeBox, children []int, gap float64) (height, middle float64) {
	for _, i := range children {
		boxes[i].offset = height
		height += boxes[i].band + gap
	}
	first, last := boxes[children[0]], boxes[children[len(children)-1]]
	return height - gap, (first.center + last.offset + last.center) / 2
}

const branchGap = 26

func balancedSplit(boxes []nodeBox, branches []int) int {
	var total, right float64
	for _, i := range branches {
		total += boxes[i].band + branchGap
	}
	split, best := len(branches), math.Inf(1)
	for k := 1; k < len(branches); k++ {
		right += boxes[branches[k-1]].band + branchGap
		if diff := math.Abs(2*right - total); diff < best {
			split, best = k, diff
		}
	}
	return split
}

func positionBranches(boxes []nodeBox, branches []int, side float64) {
	if len(branches) == 0 {
		return
	}
	_, middle := stackBands(boxes, branches, branchGap)
	for _, i := range branches {
		b := &boxes[i]
		b.side, b.y = side, b.offset+b.center-middle
	}
}

func bounds(boxes []nodeBox) (left, top, width, height float64) {
	var right, bottom float64
	for _, b := range boxes {
		left, right = min(left, b.x-b.w/2), max(right, b.x+b.w/2)
		top, bottom = min(top, b.y-b.h/2), max(bottom, b.y+b.h/2)
	}
	return left, top, right - left, bottom - top
}

func (m *mindMap) drawEdges(d *scene.Drawing, boxes []nodeBox, margin float64) {
	trunks := make([]float64, len(boxes))
	for i, n := range m.nodes {
		if n.parent < 0 {
			continue
		}
		b, p := boxes[i], boxes[n.parent]
		end := scene.Point{X: b.x - b.side*b.w/2, Y: b.y}
		start := scene.Point{X: p.x + b.side*p.w/2, Y: p.y}
		var points []scene.Point
		if margin > 0 {
			start.X = p.x - p.w/2
			x := start.X - margin
			if y := trunks[n.parent]; y != 0 {
				points = []scene.Point{{X: x, Y: y}, {X: x, Y: end.Y}, end}
			} else {
				points = []scene.Point{start, {X: x, Y: start.Y}, {X: x, Y: end.Y}, end}
			}
			trunks[n.parent] = end.Y
		} else {
			points = bend(start, end)
		}
		d.Polyline(points, scene.Style{Stroke: branchColor(n.section), Width: 1.6, Class: "pele-edge " + branchClass(n.section)})
	}
}

// The two middle control points share an x coordinate, yielding horizontal ports.
func bend(from, to scene.Point) []scene.Point {
	if from.Y == to.Y {
		return []scene.Point{from, to}
	}
	mid := (from.X + to.X) / 2
	points := make([]scene.Point, 9)
	points[0], points[8] = from, to
	for i := 1; i < 8; i++ {
		t := float64(i) / 8
		u := 1 - t
		points[i] = scene.Point{
			X: u*u*u*from.X + 3*u*t*mid + t*t*t*to.X,
			Y: u*u*(u+3*t)*from.Y + t*t*(3*u+t)*to.Y,
		}
	}
	return points
}

func drawNode(d *scene.Drawing, n node, b nodeBox, opts scene.Options) {
	font := opts.FontSize
	class := "pele-node pele-shape-" + b.shape
	fill, stroke := "surface", "border"
	if n.parent < 0 {
		class += " pele-root"
	} else {
		class += " " + branchClass(n.section)
		fill, stroke = "surface-alt", branchColor(n.section)
	}
	if n.classes != "" {
		class += " " + n.classes
	}
	style := scene.Style{Fill: fill, Stroke: stroke, Width: 1.4, Class: class, ID: n.id}
	x, y := b.x-b.w/2, b.y-b.h/2
	switch b.shape {
	case "text":
		style.Fill, style.Stroke = stroke, "none"
		d.Ellipse(b.x-b.side*b.w/2, b.y, 2.5, 2.5, style)
	case "circle":
		d.Ellipse(b.x, b.y, b.w/2, b.h/2, style)
	case "hexagon":
		inset := b.w * .15
		d.Polygon([]scene.Point{
			{X: x, Y: b.y}, {X: x + inset, Y: y}, {X: x + b.w - inset, Y: y},
			{X: x + b.w, Y: b.y}, {X: x + b.w - inset, Y: y + b.h}, {X: x + inset, Y: y + b.h},
		}, style)
	case "cloud", "bang":
		d.Polygon(outlinePoints(b), style)
	default:
		radius := 0.0
		switch b.shape {
		case "rounded":
			radius = min(8, b.h/2)
		case "stadium", "branch":
			radius = b.h / 2
		}
		d.Rect(x, y, b.w, b.h, radius, style)
	}
	space := b.icon
	if space > 0 {
		x := b.x - (b.label.width+space)/2
		opts.DrawIcon(d, n.icon, x, b.y-font/2, font, font, scene.Style{Fill: stroke})
	}
	style = scene.Style{Fill: "fg", Class: "pele-label"}
	if b.label.rich != nil {
		b.label.rich.Draw(d, b.x+space/2, b.y-b.label.height/2, "middle", style)
	} else {
		d.Label(b.x+space/2, b.y+b.label.baseline, b.label.text, font, "middle", style)
	}
}

func outlinePoints(b nodeBox) []scene.Point {
	const samples = 48
	points := make([]scene.Point, samples)
	for i := range points {
		angle := 2 * math.Pi * float64(i) / samples
		radius := 1.0
		if b.shape == "cloud" {
			radius = .91 + .09*math.Cos(8*angle)
		} else if i%2 != 0 {
			radius = .75
		}
		points[i] = scene.Point{X: b.x + b.w/2*radius*math.Cos(angle), Y: b.y + b.h/2*radius*math.Sin(angle)}
	}
	return points
}

func branchColor(section int) string { return "series-" + strconv.Itoa(section%8+1) }
func branchClass(section int) string { return "pele-branch pele-section-" + strconv.Itoa(section) }

type textBlock struct {
	text                    string
	width, height, baseline float64
	rich                    *scene.TextLayout
}

var lineBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)
var labelAtom = regexp.MustCompile(`(?:&#[xX][0-9A-Fa-f]+|[&]?#(?:[0-9]+|[A-Za-z][A-Za-z0-9]*)|&[A-Za-z][A-Za-z0-9]*);|.\p{M}*`)

func measureBlock(opts scene.Options, text string, width float64) textBlock {
	if rich, ok := opts.LayoutText(text, width, max(opts.FontSize, math.Round(opts.FontSize*1.3)), true); ok {
		return textBlock{text: text, width: rich.Width, height: rich.Height, rich: &rich}
	} else {
		text = rich.PlainText(text)
	}
	return measureLiteralBlock(opts, text, width)
}

func measureLiteralBlock(opts scene.Options, text string, width float64) textBlock {
	if text == "" {
		return textBlock{}
	}
	var lines []string
	for _, line := range lineBreak.Split(text, -1) {
		if opts.Measure(line) <= width || strings.TrimSpace(line) == "" {
			lines = append(lines, line)
			continue
		}
		var current string
		for word := range strings.FieldsSeq(line) {
			if current != "" {
				if next := current + " " + word; opts.Measure(next) <= width {
					current = next
					continue
				}
				lines = append(lines, current)
			}
			from := 0
			if opts.Measure(word) > width {
				var used float64
				for _, atom := range labelAtom.FindAllStringIndex(word, -1) {
					w := opts.Measure(word[atom[0]:atom[1]])
					if atom[0] > from && used+w > width {
						lines = append(lines, word[from:atom[0]])
						from, used = atom[0], 0
					}
					used += w
				}
			}
			current = word[from:]
		}
		lines = append(lines, current)
	}
	lineHeight := max(opts.FontSize, math.Round(opts.FontSize*1.3))
	label := textBlock{
		text: strings.Join(lines, "\n"), height: lineHeight * float64(len(lines)),
		baseline: opts.FontSize*.35 - lineHeight*float64(len(lines)-1)/2,
	}
	label.width = min(opts.Measure(label.text), 1e6)
	return label
}
