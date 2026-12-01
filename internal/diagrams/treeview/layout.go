package treeview

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	descriptionGap    = 16
	iconGap           = 6
	highlightOverhang = 4
)

type row struct {
	name, description      label
	x, labelX, top, height float64
}

type treeLayout struct {
	rows                []row
	step, width, height float64
	descX               float64
	compact             bool
}

func (m *tree) Layout(opts scene.Options) (scene.Drawing, error) {
	font, pad := opts.FontSize, opts.Padding
	if font <= 0 || math.IsNaN(font) || math.IsInf(font, 0) {
		font = 16
	}
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	opts.FontSize, pad = min(font, 256), min(pad, 2000)
	titleText := labelBreak.ReplaceAllString(m.title, "\n")
	title := measureLabel(opts, titleText, 0)
	bodyOpts := opts
	if m.settings.labelSize > 0 {
		bodyOpts.FontSize = m.settings.labelSize
	}
	inset := pad + highlightOverhang
	layout := m.measureRows(bodyOpts, 0)
	if room := opts.MaxWidth - 2*inset; room > 0 && !math.IsInf(room, 0) && max(layout.width, title.width) > room {
		title = measureLabel(opts, titleText, room)
		layout = m.measureRows(bodyOpts, room)
	}
	width := max(layout.width, title.width)
	top := pad
	if title.text != "" {
		top += title.height + 12
	}
	d := scene.Drawing{
		Width: math.Ceil(width + 2*inset), Height: math.Ceil(top + layout.height + pad),
		Title: m.accTitle, Description: m.description,
	}
	if d.Title == "" {
		d.Title = m.title
	}
	if title.text != "" {
		title.draw(&d, d.Width/2, pad, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
	}
	for i, n := range m.entries {
		if highlighted(n.classes) {
			r := layout.rows[i]
			gap := min(.5, r.height*.2)
			d.Rect(inset+r.x-highlightOverhang, top+r.top+gap, width-r.x+2*highlightOverhang, r.height-2*gap, 4,
				scene.Style{Fill: "surface-alt", Stroke: "none", Class: "pele-tree-highlight"})
		}
	}
	m.drawGuides(&d, layout, inset, top)
	for i, n := range m.entries {
		m.drawEntry(&d, n, layout.rows[i], layout, inset, top, bodyOpts.FontSize)
	}
	return d, nil
}

func (m *tree) measureRows(opts scene.Options, room float64) treeLayout {
	step := m.settings.indent + m.settings.paddingX
	compact := room > 0
	if compact {
		depth := 1
		for _, n := range m.entries {
			depth = max(depth, n.depth)
		}
		step = min(step, max(2, (room-100)/float64(depth)))
	}
	slots := make([]bool, len(m.entries)+1)
	for _, n := range m.entries {
		if n.icon != "" {
			slots[n.parent+1] = true
		}
	}
	layout := treeLayout{rows: make([]row, len(m.entries)), step: step, compact: compact}
	baseHeight := opts.FontSize * 1.45
	for i, n := range m.entries {
		x := float64(n.depth) * step
		labelX := x
		if slots[n.parent+1] {
			labelX += opts.FontSize + iconGap
		}
		wrap := 0.0
		if compact {
			wrap = max(32, room-labelX)
		}
		name := measureLabel(opts, literalText(n.name), wrap)
		description := measureLabel(opts, literalText(n.description), wrap)
		height := max(name.height, baseHeight)
		width := labelX + name.width
		if compact {
			height += description.height
			width = max(width, labelX+description.width)
		} else {
			height = max(height, description.height)
		}
		height += 2 * m.settings.paddingY
		layout.rows[i] = row{name: name, description: description, x: x, labelX: labelX, top: layout.height, height: height}
		layout.height += height
		layout.width = max(layout.width, width)
	}
	if !compact {
		layout.descX = layout.width + descriptionGap
		for _, r := range layout.rows {
			if r.description.text != "" {
				layout.width = max(layout.width, layout.descX+r.description.width)
			}
		}
	}
	return layout
}

func (m *tree) drawGuides(d *scene.Drawing, layout treeLayout, inset, top float64) {
	style := scene.Style{Stroke: m.settings.lineColor, Width: m.settings.lineWidth, Class: "pele-tree-guides"}
	lastChild := make([]int, len(m.entries))
	for i, n := range m.entries {
		if n.parent >= 0 {
			lastChild[n.parent] = i
		}
	}
	for i, n := range m.entries {
		if n.parent < 0 {
			continue
		}
		parent, child := layout.rows[n.parent], layout.rows[i]
		left := inset + parent.x + min(7, layout.step*.38)
		right := inset + child.x - min(m.settings.paddingX/2, layout.step*.22)
		y := top + child.top + m.settings.paddingY + child.name.size*.65
		var points []scene.Point
		if i == lastChild[n.parent] {
			base := parent.top + parent.height - min(1, parent.height*.2)
			points = append(points, scene.Point{X: left, Y: top + base})
		}
		points = append(points, scene.Point{X: left, Y: y})
		if right > left {
			points = append(points, scene.Point{X: right, Y: y})
		}
		if len(points) >= 2 {
			d.Polyline(points, style)
		}
	}
}

func (m *tree) drawEntry(d *scene.Drawing, n entry, r row, layout treeLayout, inset, top, font float64) {
	x, y := inset+r.labelX, top+r.top+m.settings.paddingY
	class := "pele-node pele-label pele-tree-file"
	if n.directory {
		class = "pele-node pele-label pele-tree-dir"
	}
	if n.classes != "" {
		class += " " + n.classes
	}
	if n.icon != "" {
		drawIcon(d, n.icon, n.directory, inset+r.x, y+font*.13, font*.85)
	}
	r.name.draw(d, x, y, "start", scene.Style{Fill: m.settings.labelColor, Class: class, ID: strings.TrimSuffix(n.name, "/")})
	if layout.compact {
		y += max(r.name.height, font*1.45)
	} else {
		x = inset + layout.descX
	}
	r.description.draw(d, x, y, "start", scene.Style{Fill: "muted", Class: "pele-tree-description"})
}

func highlighted(classes string) bool {
	for class := range strings.FieldsSeq(classes) {
		if class == "highlight" {
			return true
		}
	}
	return false
}

func drawIcon(d *scene.Drawing, icon string, directory bool, x, y, size float64) {
	style := scene.Style{Fill: "none", Stroke: "muted", Width: 1.3, Class: "pele-icon", ID: icon}
	point := func(px, py float64) scene.Point { return scene.Point{X: x + size*px, Y: y + size*py} }
	folder := icon == builtinPack+":folder" || directory && icon != builtinPack+":file"
	if folder {
		d.Polygon([]scene.Point{point(.08, .2), point(.39, .2), point(.52, .33), point(.94, .33), point(.94, .83), point(.08, .83)}, style)
		return
	}
	d.Polygon([]scene.Point{point(.19, .09), point(.60, .09), point(.83, .32), point(.83, .91), point(.19, .91)}, style)
	style.ID, style.Class = "", "pele-icon-detail"
	d.Polyline([]scene.Point{point(.60, .09), point(.60, .32), point(.83, .32)}, style)
}

type label struct {
	text                string
	width, height, size float64
}

func (l label) draw(d *scene.Drawing, x, top float64, anchor string, style scene.Style) {
	if l.text != "" {
		d.Label(x, top+l.size, l.text, l.size, anchor, style)
	}
}

var physicalBreak = regexp.MustCompile(`\r\n?|\n`)
var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)
var labelAtom = regexp.MustCompile(`(?:&#[xX][0-9A-Fa-f]+|[&]?#(?:[0-9]+|[A-Za-z][A-Za-z0-9]*)|&[A-Za-z][A-Za-z0-9]*);|.\p{M}*`)

func literalText(text string) string {
	// File names and descriptions may contain literal markup or backslashes.
	return labelBreak.ReplaceAllStringFunc(text, func(part string) string {
		switch part[0] {
		case '<':
			return "&lt;" + part[1:]
		case '\\':
			return "&#92;" + part[1:]
		}
		return part
	})
}

func measureLabel(opts scene.Options, text string, width float64) label {
	if text == "" {
		return label{size: opts.FontSize}
	}
	var lines []string
	for _, line := range physicalBreak.Split(text, -1) {
		if width > 0 && opts.Measure(line) > width {
			lines = append(lines, wrapLine(opts, line, width)...)
		} else {
			lines = append(lines, line)
		}
	}
	value := strings.Join(lines, "\n")
	lineHeight := max(opts.FontSize, math.Round(opts.FontSize*1.3))
	return label{text: value, width: min(opts.Measure(value), 1e6), height: lineHeight * float64(len(lines)), size: opts.FontSize}
}

func wrapLine(opts scene.Options, line string, width float64) []string {
	var lines []string
	var used, widthAtSpace float64
	start, spaceEnd := 0, 0
	for _, atom := range labelAtom.FindAllStringIndex(line, -1) {
		part := line[atom[0]:atom[1]]
		w := opts.Measure(part)
		if used+w > width && spaceEnd > start {
			lines = append(lines, line[start:spaceEnd])
			start, used = spaceEnd, used-widthAtSpace
		}
		if used+w > width && atom[0] > start {
			lines = append(lines, line[start:atom[0]])
			start, used = atom[0], 0
		}
		used += w
		if strings.TrimSpace(part) == "" {
			spaceEnd, widthAtSpace = atom[1], used
		}
	}
	return append(lines, line[start:])
}
