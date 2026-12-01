package sankey

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const (
	// linkFillTransparency yields FillOpacity() == 0.4, matching upstream pele-sankey-links.
	linkFillTransparency = 0.6
	minFlowSize          = 1.0
)

type bar struct {
	x, y, height float64
	in, out      float64
	positive     bool
}

func (b bar) flow() float64   { return max(b.in, b.out) }
func (b bar) center() float64 { return b.y + b.height/2 }

type band struct {
	width          float64
	source, target float64 // the top of the port at either end
}

func (m diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	columns, err := m.columns()
	if err != nil {
		return scene.Drawing{}, err
	}
	pad := setting(opts.Padding, 8, math.SmallestNonzeroFloat64, 2000)
	font := setting(opts.FontSize, 16, 1, 512)
	width := m.width
	if opts.MaxWidth > 0 {
		pad = min(pad, opts.MaxWidth/4)
		width = max(1, min(width, opts.MaxWidth-2*pad))
	}
	barWidth := min(m.nodeWidth, width/float64(2*len(columns)-1))
	step := (width - barWidth) / float64(len(columns)-1)

	var largest float64
	for _, edge := range m.links {
		largest = max(largest, edge.weight)
	}
	bars, bands, fullness := m.place(columns, largest, step, font)
	labelSize := min(font*0.875, max(1, m.height/float64(fullness)/1.4))
	if m.showValues {
		labelSize *= 0.85
	}

	titleSize := fittedSize(m.title, font, width, opts)
	titleHeight := 0.0
	if m.title != "" {
		titleHeight = titleSize*(1.3*float64(strings.Count(m.title, "\n"))+1.4) + 4
	}
	d := scene.Drawing{
		Width: math.Ceil(width + 2*pad), Height: math.Ceil(m.height + 2*pad + titleHeight + labelSize),
		Title: m.title,
	}
	if m.title != "" {
		d.Label(d.Width/2, pad+titleSize, m.title, titleSize, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
	}
	left, top := pad, pad+titleHeight+labelSize/2
	for i, edge := range m.links {
		b := bands[i]
		from, to := bars[edge.from], bars[edge.to]
		id := m.nodes[edge.from].name + " → " + m.nodes[edge.to].name
		tooltip := id + ": " + m.prefix + formatValue(edge.weight) + m.suffix
		d.Polygon(ribbon(left+from.x+barWidth, top+b.source, left+to.x, top+b.target, b.width),
			scene.Style{
				Fill:             m.bandColor(edge),
				FillTransparency: linkFillTransparency,
				Stroke:           "none",
				Class:            "pele-sankey-link",
				ID:               id,
				Tooltip:          tooltip,
			})
	}
	for i, b := range bars {
		style := scene.Style{Fill: m.nodes[i].color, Stroke: "none", Class: "pele-node pele-sankey-node", ID: m.nodes[i].name}
		d.Rect(left+b.x, top+b.y, barWidth, b.height, min(2, b.height/2, barWidth/2), style)
	}
	for i, b := range bars {
		m.drawLabel(&d, i, b, left, top, width, barWidth, step, labelSize, largest, opts)
	}
	return d, nil
}

// A topological walk provides the longest path to each node and identifies cycles.
func (m diagram) columns() ([][]int, error) {
	n := len(m.nodes)
	depth := make([]int, n)
	pending := make([]int, n)
	order := make([]int, 0, n)
	for i, node := range m.nodes {
		pending[i] = len(node.incoming)
		if pending[i] == 0 {
			order = append(order, i)
		}
	}
	last := 0
	for q := 0; q < len(order); q++ {
		from := order[q]
		for _, id := range m.nodes[from].outgoing {
			to := m.links[id].to
			depth[to] = max(depth[to], depth[from]+1)
			last = max(last, depth[to])
			pending[to]--
			if pending[to] == 0 {
				order = append(order, to)
			}
		}
	}
	if len(order) < n {
		return nil, m.cycleError(pending)
	}

	if m.alignment == "right" {
		reach := make([]int, n)
		for _, from := range slices.Backward(order) {
			for _, id := range m.nodes[from].outgoing {
				reach[from] = max(reach[from], reach[m.links[id].to]+1)
			}
		}
		for i := range depth {
			depth[i] = last - reach[i]
		}
	}
	columns := make([][]int, last+1)
	for i, node := range m.nodes {
		column := depth[i]
		switch m.alignment {
		case "right", "left":
		case "center":
			if len(node.incoming) == 0 {
				column = last
				for _, id := range node.outgoing {
					column = min(column, depth[m.links[id].to]-1)
				}
			}
		default:
			if len(node.outgoing) == 0 {
				column = last
			}
		}
		columns[column] = append(columns[column], i)
	}
	return columns, nil
}

func (m diagram) cycleError(pending []int) error {
	// Following unresolved predecessors must land on a cycle, even when
	// some of the remaining nodes are only downstream of it.
	node := slices.IndexFunc(pending, func(n int) bool { return n > 0 })
	seen := make([]bool, len(pending))
	for {
		seen[node] = true
		for _, id := range m.nodes[node].incoming {
			edge := m.links[id]
			if pending[edge.from] == 0 {
				continue
			}
			if seen[edge.from] {
				return edge.start.error(syntax.CodeSemantic, fmt.Sprintf("Sankey diagrams cannot have circular links, and %q is part of one.", m.nodes[edge.from].name))
			}
			node = edge.from
			break
		}
	}
}

func (m diagram) place(columns [][]int, largest, step, font float64) ([]bar, []band, int) {
	bars := make([]bar, len(m.nodes))
	bands := make([]band, len(m.links))
	for i, edge := range m.links {
		if edge.weight <= 0 {
			continue
		}
		bars[edge.from].positive = true
		bars[edge.to].positive = true
		if largest > 0 {
			weight := edge.weight / largest
			bands[i].width = weight
			bars[edge.from].out += weight
			bars[edge.to].in += weight
		}
	}
	fullest := 1
	for _, column := range columns {
		fullest = max(fullest, len(column))
	}
	gap := m.gap
	if m.showValues {
		gap += min(15, font)
	}
	gap = min(gap, m.height/(2*float64(fullest)))
	scale := math.Inf(1)
	for _, column := range columns {
		var sum float64
		for _, i := range column {
			sum += bars[i].flow()
		}
		if sum > 0 {
			scale = min(scale, (m.height-float64(len(column)-1)*gap)/sum)
		}
	}
	if math.IsInf(scale, 1) {
		scale = 0
	}
	for i := range bands {
		bands[i].width *= scale
	}
	for col, nodes := range columns {
		if len(nodes) == 0 {
			continue
		}
		used := float64(len(nodes)-1) * gap
		for _, i := range nodes {
			bars[i].x = float64(col) * step
			bars[i].height = bars[i].flow() * scale
			used += bars[i].height
		}
		spare := max(0, m.height-used) / float64(len(nodes)+1)
		y := spare
		for _, i := range nodes {
			bars[i].y = y
			y += bars[i].height + gap + spare
		}
	}
	m.stackPorts(bars, bands, scale)
	m.enforceMinimumFlows(bars, bands)
	return bars, bands, fullest
}

// enforceMinimumFlows ensures positive-weight nodes and bands below minFlowSize
// remain visible (1px), while leaving normal flows proportionally exact and
// zero/negative flows at zero area.
func (m diagram) enforceMinimumFlows(bars []bar, bands []band) {
	maxY := max(0, m.height-minFlowSize)
	for i := range bars {
		if !bars[i].positive || bars[i].height >= minFlowSize {
			continue
		}
		center := bars[i].center()
		bars[i].height = minFlowSize
		bars[i].y = max(0, min(center-minFlowSize/2, maxY))
	}
	for i, edge := range m.links {
		b := &bands[i]
		from, to := bars[edge.from], bars[edge.to]
		if edge.weight <= 0 {
			b.source = max(from.y, min(b.source, from.y+from.height))
			b.target = max(to.y, min(b.target, to.y+to.height))
			continue
		}
		if b.width >= minFlowSize {
			continue
		}
		srcCenter := b.source + b.width/2
		dstCenter := b.target + b.width/2
		b.width = minFlowSize
		b.source = max(from.y, min(srcCenter-minFlowSize/2, from.y+max(0, from.height-minFlowSize)))
		b.target = max(to.y, min(dstCenter-minFlowSize/2, to.y+max(0, to.height-minFlowSize)))
	}
}

func (m diagram) stackPorts(bars []bar, bands []band, scale float64) {
	for i, node := range m.nodes {
		b := bars[i]
		in := slices.Clone(node.incoming)
		out := slices.Clone(node.outgoing)
		// Sort each side by the other end to avoid crossings at the bar.
		slices.SortStableFunc(in, func(a, b int) int {
			return cmp.Compare(bars[m.links[a].from].center(), bars[m.links[b].from].center())
		})
		slices.SortStableFunc(out, func(a, b int) int {
			return cmp.Compare(bars[m.links[a].to].center(), bars[m.links[b].to].center())
		})
		y := b.y + (b.height-b.in*scale)/2
		for _, id := range in {
			bands[id].target = y
			y += bands[id].width
		}
		y = b.y + (b.height-b.out*scale)/2
		for _, id := range out {
			bands[id].source = y
			y += bands[id].width
		}
	}
}

func ribbon(x1, y1, x2, y2, width float64) []scene.Point {
	const steps = 16
	points := make([]scene.Point, (steps+1)*2)
	for i := 0; i <= steps; i++ {
		t := float64(i) / steps
		y := y1 + (y2-y1)*t*t*(3-2*t)
		x := x1 + (x2-x1)*t
		points[i] = scene.Point{X: x, Y: y}
		points[len(points)-1-i] = scene.Point{X: x, Y: y + width}
	}
	return points
}

func (m diagram) bandColor(edge link) string {
	if m.linkColor == "target" {
		return m.nodes[edge.to].color
	}
	if m.linkColor != "" {
		return m.linkColor
	}
	return m.nodes[edge.from].color
}

func (m diagram) drawLabel(d *scene.Drawing, id int, b bar, left, top, width, barWidth, step, size, largest float64, opts scene.Options) {
	gap := min(6, step/6)
	x, room, anchor := b.x+barWidth+gap, width-b.x-barWidth-gap, "start"
	if b.x >= width/2 {
		x, room, anchor = b.x-gap, b.x-gap, "end"
	}
	node := m.nodes[id]
	room = max(0.25, min(room, max(step*0.8, width*0.3)))
	size = fittedSize(node.name, size, room, opts)
	style := scene.Style{Fill: "fg", Class: "pele-sankey-label"}
	if m.outlined {
		style.Stroke, style.Width = "bg", min(size/16, 1)
	}
	lines := float64(strings.Count(node.name, "\n"))
	y := top + b.center() + size*(0.35-0.65*lines)
	if m.showValues {
		y -= size * 0.45
	}
	d.Label(left+x, y, node.name, size, anchor, style)
	if m.showValues {
		value := m.prefix + flowValue(b.flow(), largest) + m.suffix
		d.Label(left+x, y+size*(1.2+1.3*lines), value, fittedSize(value, size*0.85, room, opts), anchor,
			scene.Style{Fill: "muted", Class: "pele-sankey-value"})
	}
}

func fittedSize(text string, size, room float64, opts scene.Options) float64 {
	opts.FontSize = size
	if measured := opts.Measure(text); measured > room {
		size *= room / measured
	}
	return max(0.01, size)
}

func flowValue(normalized, largest float64) string {
	value := normalized * largest
	if math.IsInf(value, 1) {
		log := math.Log10(normalized) + math.Log10(largest)
		exponent := math.Floor(log)
		return fmt.Sprintf("%.2fe+%d", math.Pow(10, log-exponent), int(exponent))
	}
	return formatValue(value)
}

func formatValue(value float64) string {
	if value <= 0 {
		return "0"
	}
	if value < 1e15 {
		value = math.Round(value*100) / 100
	}
	return strconv.FormatFloat(value, 'g', -1, 64)
}
