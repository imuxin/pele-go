package venn

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const defaultSetFillTransparency = 0.8

type placedRegion struct {
	region       region
	label        spot
	fill         string
	stroke       string
	ink          string
	transparency float64
}

func (m diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	font := sizeOption(opts.FontSize, 16, 512)
	pad := sizeOption(opts.Padding, 12, 2000)
	if opts.MaxWidth > 0 {
		pad = min(pad, opts.MaxWidth/4)
	}
	cs, bodyWidth, bodyHeight := m.placeCircles()
	regions := m.placeRegions(cs)
	scale := labelScale(regions, font, opts)
	if opts.MaxWidth > 0 && bodyWidth > 0 {
		scale = min(scale, max(1, opts.MaxWidth-2*pad)/bodyWidth)
	}

	titleSize := font
	opts.FontSize = font
	titleWidth := min(100000, opts.Measure(m.title))
	if opts.MaxWidth > 0 {
		room := max(1, opts.MaxWidth-2*pad)
		titleSize = fitText(m.title, font, room, opts)
		titleWidth = min(titleWidth, room)
	}
	width := max(1, titleWidth, bodyWidth*scale)
	d := scene.Drawing{Width: math.Ceil(width + 2*pad), Title: m.title}
	top := pad
	if m.title != "" {
		d.Label(d.Width/2, top+titleSize, m.title, titleSize, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
		top += titleSize*lineUnits(m.title) + 8
	}
	left := (d.Width - bodyWidth*scale) / 2
	d.Height = math.Ceil(max(1, top+bodyHeight*scale+pad))

	for i, c := range cs {
		cs[i] = circle{left + c.x*scale, top + c.y*scale, c.radius * scale}
		r := regions[i]
		style := r.shape("pele-venn-set")
		d.Ellipse(cs[i].x, cs[i].y, cs[i].radius, cs[i].radius, style)
	}
	for _, r := range regions[len(cs):] {
		if r.region.size <= 0 {
			continue
		}
		p := r.label.transform(scale, left, top)
		if p.margin <= 1e-10 {
			p = bestSpot(cs, r.region.members, nil)
		}
		if p.margin > 1e-10 {
			d.Polygon(intersectionPolygon(cs, r.region.members, p), r.shape("pele-venn-overlap"))
		}
	}
	for _, r := range regions {
		r.drawLabel(&d, r.label.transform(scale, left, top), font, opts)
	}
	return d, nil
}

func (m diagram) placeRegions(cs []circle) []placedRegion {
	regions := make([]placedRegion, 0, len(m.sets)+len(m.overlaps))
	for i, r := range m.sets {
		series := "series-" + strconv.Itoa(1+i%8)
		regions = append(regions, placeRegion(cs, r, series, series, defaultSetFillTransparency))
	}
	overlaps := slices.Clone(m.overlaps)
	slices.SortStableFunc(overlaps, func(a, b region) int { return cmp.Compare(len(a.members), len(b.members)) })
	for _, r := range overlaps {
		regions = append(regions, placeRegion(cs, r, "none", "none", 0))
	}
	painted := regions[len(m.sets):]
	for i := range regions {
		regions[i].ink = regionInk(regions[i], painted)
	}
	return regions
}

func placeRegion(cs []circle, r region, fill, stroke string, transparency float64) placedRegion {
	if r.style.fill != "" {
		fill = r.style.fill
	}
	if r.style.stroke != "" {
		stroke = r.style.stroke
	}
	if r.style.hasFillOpacity {
		transparency = 1 - r.style.fillOpacity
	}
	return placedRegion{
		region:       r,
		label:        regionSpot(cs, r.members),
		fill:         fill,
		stroke:       stroke,
		transparency: transparency,
	}
}

func regionInk(p placedRegion, overlaps []placedRegion) string {
	if p.region.style.ink != "" {
		return p.region.style.ink
	}
	var underFill string
	if len(p.region.members) == 1 && p.region.style.fill != "" && p.region.style.fill != "none" && 1-p.transparency >= 0.5 {
		underFill = p.region.style.fill
	}
	for _, o := range overlaps {
		if o.region.size > 0 && o.fill != "none" && 1-o.transparency >= 0.5 && subsetOf(o.region.members, p.region.members) {
			underFill = o.fill
		}
	}
	return scene.InkOn(underFill, "fg")
}

func subsetOf(sub, super []int) bool {
	if len(sub) > len(super) {
		return false
	}
	for _, member := range sub {
		if _, ok := slices.BinarySearch(super, member); !ok {
			return false
		}
	}
	return true
}

func (p placedRegion) shape(class string) scene.Style {
	return scene.Style{
		Fill:             p.fill,
		FillTransparency: p.transparency,
		Stroke:           p.stroke,
		Width:            p.region.style.line,
		Class:            class,
		ID:               p.region.id,
	}
}

func labelScale(regions []placedRegion, font float64, opts scene.Options) float64 {
	scale := 112.0
	opts.FontSize = font
	for _, p := range regions {
		if p.label.margin <= 0 {
			continue
		}
		width := min(1000, opts.Measure(p.region.label))
		var height float64
		if p.region.label != "" {
			height = lineUnits(p.region.label) * font
		}
		for _, note := range p.region.notes {
			width = max(width, min(1000, opts.Measure(note.label)*0.8))
			height += lineUnits(note.label) * font * 0.8
		}
		scale = max(scale, min(205, math.Hypot(width, height)/(1.7*p.label.margin)))
	}
	return scale
}

func (p placedRegion) drawLabel(d *scene.Drawing, pos spot, size float64, opts scene.Options) {
	r := p.region
	if r.label == "" && len(r.notes) == 0 {
		return
	}
	room := max(10, pos.margin*1.7)
	if pos.margin <= 0 {
		// A zero-sized region can carry a label at its nearest point.
		room = min(65, d.Width*0.4)
	}
	room = min(room, max(1, 2*min(pos.x, d.Width-pos.x)))
	type line struct {
		text, id, ink, class string
		size                 float64
	}
	lines := make([]line, 0, 1+len(r.notes))
	if r.label != "" {
		labelSize := size
		if len(r.members) > 1 {
			labelSize *= 0.875
		}
		if r.style.font > 0 {
			labelSize = r.style.font
		}
		lines = append(lines, line{r.label, "", p.ink, "pele-venn-label", fitText(r.label, labelSize, room, opts)})
	}
	for _, note := range r.notes {
		noteSize, ink := size*0.8, p.ink
		if note.style.font > 0 {
			noteSize = note.style.font
		}
		if note.style.ink != "" {
			ink = note.style.ink
		}
		lines = append(lines, line{note.label, note.id, ink, "pele-venn-text", fitText(note.label, noteSize, room, opts)})
	}
	var height float64
	for _, line := range lines {
		height += line.size * lineUnits(line.text)
	}
	verticalRoom := max(1, 2*min(pos.y, d.Height-pos.y))
	if pos.margin > 0 {
		verticalRoom = min(verticalRoom, max(10, 1.6*pos.margin))
	}
	scale := min(1, verticalRoom/height)
	y := pos.y - height*scale/2
	for _, line := range lines {
		size := line.size * scale
		d.Label(pos.x, y+size, line.text, size, "middle", scene.Style{Fill: line.ink, Class: line.class, ID: line.id})
		y += size * lineUnits(line.text)
	}
}

func lineUnits(text string) float64 {
	return 1.3 * float64(1+strings.Count(text, "\n")+strings.Count(text, `\n`))
}

func fitText(text string, size, width float64, opts scene.Options) float64 {
	opts.FontSize = size
	if measured := opts.Measure(text); measured > width {
		size *= width / measured
	}
	return max(0.01, size)
}

func sizeOption(n, fallback, ceiling float64) float64 {
	if n <= 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return min(n, ceiling)
}
