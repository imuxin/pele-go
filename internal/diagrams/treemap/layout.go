package treemap

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type rectangle struct{ x, y, width, height float64 }

type tile struct {
	index int
	box   rectangle
}

func (m diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	font := setting(opts.FontSize, 16, 1, 512)
	pad := setting(opts.Padding, m.padding, math.SmallestNonzeroFloat64, 2000)
	width := m.width
	if opts.MaxWidth > 0 {
		pad = min(pad, opts.MaxWidth/4)
		width = max(1, min(width, opts.MaxWidth-2*pad))
	}
	d := scene.Drawing{Width: math.Ceil(width + 2*pad), Title: m.title, Description: m.description}
	if m.accTitle != "" {
		d.Title = m.accTitle
	}
	top := pad
	if m.title != "" {
		size := fit(m.title, font, width, opts)
		d.Label(d.Width/2, top+size, m.title, size, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
		top += size*(1.4+1.3*float64(lines(m.title)-1)) + 6
	}
	d.Height = math.Ceil(top + m.height + pad)

	tiles := m.addTiles(nil, m.roots, rectangle{pad, top, width, m.height})
	for i := 0; i < len(tiles); i++ {
		t := tiles[i]
		n := m.nodes[t.index]
		b := t.box
		style := m.classes[n.class]
		color := "series-" + strconv.Itoa(1+n.series%8)
		shape := scene.Style{ID: n.name, Width: style.line}
		if n.leaf {
			shape.Class, shape.Fill, shape.Stroke = "pele-node pele-leaf", color, "border"
		} else {
			shape.Class, shape.Fill, shape.Stroke = "pele-node pele-section", "surface-alt", color
		}
		if n.class != "" {
			shape.Class += " " + n.class
		}
		if style.fill != "" {
			shape.Fill = style.fill
		}
		if style.stroke != "" {
			shape.Stroke = style.stroke
		}
		d.Rect(b.x, b.y, b.width, b.height, min(4, b.width/4, b.height/4), shape)
		ink := "fg"
		if n.leaf && shape.Fill != "none" {
			ink = "bg"
		}
		ink = scene.InkOn(style.fill, ink)
		if style.ink != "" {
			ink = style.ink
		}
		size := font
		if style.font > 0 {
			size = style.font
		}
		value := ""
		if m.showValues && !math.IsInf(n.value, 0) {
			value = m.format.label(n.value)
		}
		if n.leaf {
			labelLeaf(&d, b, n.name, value, ink, size, opts)
			continue
		}
		header := min(28, max(12, size*1.6), b.height*0.3)
		side := min(5, b.width*0.08, b.height*0.08)
		labelSection(&d, b, header, n.name, value, ink, size, opts)
		children := rectangle{b.x + side, b.y + header, b.width - 2*side, b.height - header - side}
		tiles = m.addTiles(tiles, n.children, children)
	}
	return d, nil
}

// addTiles packs rows onto the short side, growing each row while its worst
// aspect ratio improves. Each row consumes its fraction of the remaining area.
func (m diagram) addTiles(tiles []tile, children []int, b rectangle) []tile {
	var shown []int
	for _, i := range children {
		if m.nodes[i].weight > 0 {
			shown = append(shown, i)
		}
	}
	if len(shown) == 0 {
		return tiles
	}
	slices.SortStableFunc(shown, func(a, b int) int { return cmp.Compare(m.nodes[b].weight, m.nodes[a].weight) })
	remaining := make([]float64, len(shown)+1)
	for i := len(shown) - 1; i >= 0; i-- {
		remaining[i] = remaining[i+1] + m.nodes[shown[i]].weight
	}

	for from := 0; from < len(shown); {
		short, long := min(b.width, b.height), max(b.width, b.height)
		largest := m.nodes[shown[from]].weight
		to, sum := from+1, largest
		worst := worstAspect(short, long, sum, remaining[from], largest, largest)
		for to < len(shown) {
			next := m.nodes[shown[to]].weight
			ratio := worstAspect(short, long, sum+next, remaining[from], largest, next)
			if ratio > worst {
				break
			}
			worst, sum = ratio, sum+next
			to++
		}
		thickness := long * min(1, sum/remaining[from])
		if to == len(shown) {
			thickness = long
		}
		wide := b.width >= b.height
		var offset float64
		for i := from; i < to; i++ {
			length := min(short-offset, short*(m.nodes[shown[i]].weight/sum))
			if i == to-1 {
				length = short - offset
			}
			cell := rectangle{b.x + offset, b.y, length, thickness}
			if wide {
				cell = rectangle{b.x, b.y + offset, thickness, length}
			}
			tiles = append(tiles, tile{shown[i], cell.inset(m.gap)})
			offset = min(short, offset+length)
		}
		if wide {
			b.x, b.width = b.x+thickness, max(0, b.width-thickness)
		} else {
			b.y, b.height = b.y+thickness, max(0, b.height-thickness)
		}
		from = to
	}
	return tiles
}

func worstAspect(short, long, sum, remaining, largest, smallest float64) float64 {
	thickness := long * (sum / remaining)
	if short <= 0 || thickness <= 0 {
		return math.Inf(1)
	}
	return max((short/thickness)*(largest/sum), (thickness/short)/(smallest/sum))
}

func (b rectangle) inset(gap float64) rectangle {
	if gap < b.width {
		b.x, b.width = b.x+gap/2, b.width-gap
	}
	if gap < b.height {
		b.y, b.height = b.y+gap/2, b.height-gap
	}
	return b
}

func labelSection(d *scene.Drawing, b rectangle, header float64, name, value, ink string, font float64, opts scene.Options) {
	margin := min(6, b.width*0.08)
	room := b.width - 2*margin
	size := min(font*0.875, header/(1.3*float64(lines(name)-1)+1.4))
	valueSize := min(size, font*0.75)
	opts.FontSize = max(1, valueSize)
	valueWidth := opts.Measure(value)
	if value != "" && header >= 16 && valueWidth+6 < room*0.45 {
		d.Label(b.x+b.width-margin, b.y+header/2+valueSize*0.35, value, valueSize, "end", scene.Style{Fill: ink, Class: "pele-value"})
		room -= valueWidth + 6
	}
	size = fit(name, size, room, opts)
	if name != "" && size >= 5 {
		baseline := b.y + header/2 + size*(0.35-0.65*float64(lines(name)-1))
		d.Label(b.x+margin, baseline, name, size, "start", scene.Style{Fill: ink, Class: "pele-treemap-section-label"})
	}
}

func labelLeaf(d *scene.Drawing, b rectangle, name, value, ink string, font float64, opts scene.Options) {
	room := b.width - min(8, b.width*0.15)
	breaks := float64(lines(name) - 1)
	size := fit(name, min(font, b.height/(1.3*breaks+1.4)), room, opts)
	if size < 5 {
		return
	}
	cx, cy := b.x+b.width/2, b.y+b.height/2
	valueSize := fit(value, size*0.8, room, opts)
	baseline := cy + size*(0.35-0.65*breaks)
	if value != "" && b.height >= (breaks+2.2)*size && valueSize >= 5 {
		baseline -= valueSize * 0.65
		d.Label(cx, baseline+size*(1.16+1.3*breaks), value, valueSize, "middle", scene.Style{Fill: ink, Class: "pele-value"})
	}
	if name != "" {
		d.Label(cx, baseline, name, size, "middle", scene.Style{Fill: ink, Class: "pele-treemap-leaf-label"})
	}
}

func fit(text string, size, width float64, opts scene.Options) float64 {
	opts.FontSize = size
	if measured := opts.Measure(text); measured > width {
		size *= width / measured
	}
	return max(0.01, size)
}

func lines(text string) int { return 1 + strings.Count(text, "\n") + strings.Count(text, `\n`) }
