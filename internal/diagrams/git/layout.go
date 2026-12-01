package git

import (
	"math"
	"regexp"
	"slices"
	"strconv"

	"github.com/imuxin/pele-go/scene"
)

const (
	dotRadius = 7.0
	laneGap   = 12.0
	step      = 44.0
	labelGap  = 6.0
	laneTail  = 20.0
	tagNotch  = 6.0
)

type laneView struct {
	index                 int
	center, before, after float64
	name                  label
	color                 string
}

type commitView struct {
	lane           int
	column         int
	position, half float64
	name           label
	tags           []label
}

type projection struct {
	direction string
	x, y      float64
}

func (p projection) point(along, across float64) scene.Point {
	switch p.direction {
	case "TB":
		return scene.Point{X: p.x + across, Y: p.y + along}
	case "BT":
		return scene.Point{X: p.x + across, Y: p.y - along}
	default:
		return scene.Point{X: p.x + along, Y: p.y + across}
	}
}

func (p projection) vertical() bool { return p.direction != "LR" }

func (m history) Layout(opts scene.Options) (scene.Drawing, error) {
	if opts.FontSize <= 0 || math.IsNaN(opts.FontSize) || math.IsInf(opts.FontSize, 0) {
		opts.FontSize = 16
	}
	if opts.Padding <= 0 || math.IsNaN(opts.Padding) || math.IsInf(opts.Padding, 0) {
		opts.Padding = 8
	}
	direction := m.direction
	if direction == "" {
		direction = "LR"
	}
	d := m.draw(opts, direction)
	if m.direction == "" && opts.MaxWidth > 0 && d.Width > opts.MaxWidth {
		if vertical := m.draw(opts, "TB"); vertical.Width < d.Width {
			d = vertical
		}
	}
	return d, nil
}

func (m history) draw(opts scene.Options, direction string) scene.Drawing {
	title := measureLabel(m.title, opts, opts.FontSize)
	p := projection{direction: direction}
	lanes, laneOf := m.lanes(opts, p.vertical())
	commits := m.measureCommits(lanes, laneOf, opts, p.vertical())
	for i := 1; i < len(lanes); i++ {
		previous := lanes[i-1]
		lanes[i].center = previous.center + max(step, previous.after+lanes[i].before+laneGap)
	}

	left, right, last := 0.0, 0.0, 0.0
	for _, c := range commits {
		left, right = min(left, c.position-c.half), max(right, c.position+c.half)
		last = max(last, c.position)
	}
	if m.showBranches {
		left, right = min(left, -laneTail), max(right, last+laneTail)
		for _, lane := range lanes {
			reach := lane.name.width + 16
			if p.vertical() {
				reach = lane.name.height + 4
			}
			left = min(left, -laneTail-reach)
		}
	}
	crossLow, crossHigh := -lanes[0].before, lanes[len(lanes)-1].center+lanes[len(lanes)-1].after
	minX, maxX, minY, maxY := left, right, crossLow, crossHigh
	if p.vertical() {
		minX, maxX, minY, maxY = crossLow, crossHigh, left, right
	}
	if direction == "BT" {
		minY, maxY = -right, -left
	}
	inner := max(maxX-minX, title.width, 1)
	top := opts.Padding
	if title.text != "" {
		top += title.height + 12
	}
	p.x = opts.Padding - minX + (inner-(maxX-minX))/2
	p.y = top - minY
	d := scene.Drawing{
		Width: math.Ceil(inner + 2*opts.Padding), Height: math.Ceil(maxY - minY + top + opts.Padding),
		Title: m.accTitle, Description: m.description,
	}
	if d.Title == "" {
		d.Title = m.title
	}
	if title.text != "" {
		title.draw(&d, scene.Point{X: d.Width / 2, Y: opts.Padding + title.height/2}, "fg", "pele-title")
	}
	if m.showBranches {
		for _, lane := range lanes {
			lane.draw(&d, p, m.branches[lane.index].name, last)
		}
	}
	for i, c := range m.commits {
		for j, parent := range c.parents {
			class, color := "pele-edge", lanes[commits[i].lane].color
			if j == 1 {
				class += " pele-edge-merge"
				color = lanes[commits[parent].lane].color
			}
			drawEdge(&d, p, lanes, commits[parent], commits[i], scene.Style{Class: class, Stroke: color, Width: 2})
		}
		if c.kind == cherryPick {
			drawEdge(&d, p, lanes, commits[c.picked], commits[i], scene.Style{
				Class: "pele-edge pele-edge-cherry-pick", Stroke: lanes[commits[i].lane].color, Width: 2, Dash: []float64{4, 3},
			})
		}
	}
	for i, c := range m.commits {
		view := commits[i]
		color, across := lanes[view.lane].color, lanes[view.lane].center
		at := p.point(view.position, across)
		c.draw(&d, at, color)
		view.annotate(&d, at, p.vertical())
	}
	return d
}

func (m history) lanes(opts scene.Options, vertical bool) ([]laneView, []int) {
	order := make([]int, len(m.branches))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case m.branches[a].order < m.branches[b].order:
			return -1
		case m.branches[a].order > m.branches[b].order:
			return 1
		default:
			return 0
		}
	})
	lanes := make([]laneView, len(order))
	laneOf := make([]int, len(order))
	for i, index := range order {
		view := laneView{index: index, color: "series-" + strconv.Itoa(i%8+1)}
		reach := dotRadius + 1
		if m.showBranches {
			view.name = measureLabel(m.branches[index].name, opts, opts.FontSize*0.875)
			if vertical {
				reach = max(reach, view.name.width/2+8)
			} else {
				reach = max(reach, view.name.height/2+2)
			}
		}
		view.before, view.after = reach, reach
		lanes[i], laneOf[index] = view, i
	}
	return lanes, laneOf
}

func (m history) measureCommits(lanes []laneView, laneOf []int, opts scene.Options, vertical bool) []commitView {
	views := make([]commitView, len(m.commits))
	columns := make([]float64, 0, len(views))
	size := max(1, math.Round(opts.FontSize*0.75))
	for i, c := range m.commits {
		view := commitView{lane: laneOf[c.branch], column: i, half: dotRadius + 1}
		if m.parallel {
			view.column = 0
			for _, j := range c.parents {
				view.column = max(view.column, views[j].column+1)
			}
			if c.kind == cherryPick {
				view.column = max(view.column, views[c.picked].column+1)
			}
		}
		lane := &lanes[view.lane]
		if m.showLabels && c.kind != cherryPick && (c.kind != merged || c.customID) {
			view.name = measureLabel(c.id, opts, size)
			if vertical {
				view.half = max(view.half, view.name.height/2)
				lane.before = max(lane.before, dotRadius+labelGap+view.name.width+4)
			} else {
				view.half = max(view.half, view.name.width/2+2)
				lane.after = max(lane.after, dotRadius+labelGap+view.name.height+4)
			}
		}
		tagReach := dotRadius + labelGap
		for _, text := range c.tags {
			if text == "" {
				continue
			}
			tag := measureLabel(text, opts, size)
			view.tags = append(view.tags, tag)
			boxW, boxH := tag.width+tagNotch+12, tag.height+4
			if vertical {
				view.half = max(view.half, boxH/2)
				tagReach += boxW + 4
			} else {
				view.half = max(view.half, boxW/2)
				tagReach += boxH + 4
			}
		}
		if len(view.tags) > 0 {
			if vertical {
				lane.after = max(lane.after, tagReach)
			} else {
				lane.before = max(lane.before, tagReach)
			}
		}
		if view.column == len(columns) {
			columns = append(columns, 0)
		}
		columns[view.column] = max(columns[view.column], view.half)
		views[i] = view
	}
	positions := make([]float64, len(columns))
	for i := 1; i < len(positions); i++ {
		positions[i] = positions[i-1] + max(step, columns[i-1]+columns[i]+laneGap)
	}
	for i := range views {
		views[i].position = positions[views[i].column]
	}
	return views
}

func (l laneView) draw(d *scene.Drawing, p projection, id string, last float64) {
	d.Polyline([]scene.Point{p.point(-laneTail, l.center), p.point(last+laneTail, l.center)}, scene.Style{
		Class: "pele-lane", Stroke: l.color, Dash: []float64{2, 4}, Width: 1.5,
	})
	w, h := l.name.width+16, l.name.height+4
	reach := w
	if p.vertical() {
		reach = h
	}
	at := p.point(-laneTail-reach/2, l.center)
	d.Rect(at.X-w/2, at.Y-h/2, w, h, 4, scene.Style{ID: id, Class: "pele-branch", Fill: "surface", Stroke: l.color, Width: 1.5})
	l.name.draw(d, at, "fg", "pele-branch-label")
}

func drawEdge(d *scene.Drawing, p projection, lanes []laneView, from, to commitView, style scene.Style) {
	a, b := from.position, to.position
	c1, c2 := lanes[from.lane].center, lanes[to.lane].center
	start, end := p.point(a, c1), p.point(b, c2)
	if c1 == c2 {
		d.Polyline([]scene.Point{start, end}, style)
		return
	}
	// Route the long portion beside the target lane, between its labels and those of its neighbor.
	channel := c2 - lanes[to.lane].before - laneGap/2
	if c1 > c2 {
		channel = c2 + lanes[to.lane].after + laneGap/2
	}
	bend := min(18, (b-a)/4)
	d.Polyline([]scene.Point{
		start, p.point(a+bend, c1), p.point(a+2*bend, channel),
		p.point(b-2*bend, channel), p.point(b-bend, c2), end,
	}, style)
}

func (c commit) draw(d *scene.Drawing, at scene.Point, color string) {
	x, y := at.X, at.Y
	class := "pele-commit pele-commit-" + string(c.shape)
	if c.kind == merged && c.shape != merged {
		class += " pele-commit-merge"
	}
	style := scene.Style{ID: c.id, Class: class, Fill: color, Stroke: "none"}
	switch c.shape {
	case highlight:
		r := dotRadius + 1
		d.Rect(x-r, y-r, 2*r, 2*r, 2, style)
	case merged:
		style.Fill, style.Stroke, style.Width = "bg", color, 2
		d.Ellipse(x, y, dotRadius-1, dotRadius-1, style)
		d.Ellipse(x, y, 2.5, 2.5, scene.Style{Fill: color, Stroke: "none"})
	default:
		d.Ellipse(x, y, dotRadius, dotRadius, style)
		ink := scene.Style{Stroke: "bg", Width: 1.5}
		switch c.shape {
		case reverse:
			d.Polyline([]scene.Point{{X: x - 3, Y: y - 3}, {X: x + 3, Y: y + 3}}, ink)
			d.Polyline([]scene.Point{{X: x - 3, Y: y + 3}, {X: x + 3, Y: y - 3}}, ink)
		case cherryPick:
			d.Polyline([]scene.Point{{X: x - 3, Y: y + 1}, {X: x + 1, Y: y - 4}, {X: x + 3, Y: y + 1}}, ink)
			d.Ellipse(x-3, y+2, 1.5, 1.5, scene.Style{Fill: "bg", Stroke: "none"})
			d.Ellipse(x+3, y+2, 1.5, 1.5, scene.Style{Fill: "bg", Stroke: "none"})
		}
	}
}

func (v commitView) annotate(d *scene.Drawing, at scene.Point, vertical bool) {
	if v.name.text != "" {
		w, h := v.name.width+4, v.name.height+4
		center := scene.Point{X: at.X, Y: at.Y + dotRadius + labelGap + h/2}
		if vertical {
			center.X, center.Y = at.X-dotRadius-labelGap-w/2, at.Y
		}
		d.Rect(center.X-w/2, center.Y-h/2, w, h, 2, scene.Style{Fill: "bg", Stroke: "none"})
		v.name.draw(d, center, "muted", "pele-commit-label")
	}
	offset := dotRadius + labelGap
	for _, tag := range v.tags {
		w, h := tag.width+tagNotch+12, tag.height+4
		x, y := at.X-w/2, at.Y-offset-h/2
		if vertical {
			x, y = at.X+offset, at.Y
			offset += w + 4
		} else {
			offset += h + 4
		}
		d.Polygon([]scene.Point{
			{X: x, Y: y}, {X: x + tagNotch, Y: y - h/2}, {X: x + w, Y: y - h/2},
			{X: x + w, Y: y + h/2}, {X: x + tagNotch, Y: y + h/2},
		}, scene.Style{Fill: "surface", Stroke: "border", Class: "pele-tag", Width: 1})
		d.Ellipse(x+tagNotch, y, 1.25, 1.25, scene.Style{Fill: "border", Stroke: "none"})
		tag.draw(d, scene.Point{X: x + tagNotch + 6 + tag.width/2, Y: y}, "fg", "pele-tag-label")
	}
}

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

type label struct {
	text                string
	width, height, size float64
}

func measureLabel(text string, opts scene.Options, size float64) label {
	opts.FontSize = size
	lines := len(labelBreak.FindAllStringIndex(text, -1)) + 1
	return label{text: text, width: opts.Measure(text), height: float64(lines) * max(size, math.Round(size*1.3)), size: size}
}

func (l label) draw(d *scene.Drawing, at scene.Point, color, class string) {
	d.Label(at.X, at.Y-l.height/2+l.size, l.text, l.size, "middle", scene.Style{Fill: color, Class: class})
}
