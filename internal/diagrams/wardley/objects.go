package wardley

import (
	"cmp"
	"math"
	"slices"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type placedNode struct {
	node
	at       scene.Point
	caption  label
	occupied uint8
}

func (l *mapLayout) placeNodes(nodes []node) []placedNode {
	positions := make([]placedNode, len(nodes))
	for i, n := range nodes {
		room := l.labelRoom
		if n.anchor {
			room = l.anchorRoom
		}
		positions[i] = placedNode{node: n, at: l.project(n.point), caption: l.measure(n.label, l.small, room)}
	}
	return positions
}

func (l *mapLayout) drawPipelines(nodes []placedNode, pipelines []pipeline) {
	const padding = 15.0
	for _, p := range pipelines {
		first := nodes[p.members[0]].at
		left, right, y := first.X, first.X, first.Y
		for _, index := range p.members[1:] {
			at := nodes[index].at
			if at.X < left {
				left, y = at.X, at.Y
			}
			right = max(right, at.X)
		}
		top := y - 2*nodeRadius
		parent := &nodes[p.parent]
		parent.at = scene.Point{X: (left + right) / 2, Y: top - parentSize/6}
		l.grow(left-padding, top, right+padding, top+4*nodeRadius)
		style := scene.Style{Fill: "surface", Stroke: "border", Class: "pele-wardley-pipeline", ID: syntax.DecodeEntities(parent.id)}
		l.drawing.Rect(left-padding, top, right-left+2*padding, 4*nodeRadius, 4, style)
		if len(p.members) > 1 && left < right {
			l.drawing.Polyline([]scene.Point{{X: left, Y: y}, {X: right, Y: y}}, scene.Style{
				Fill: "none", Stroke: "line", Dash: []float64{4, 4}, Class: "pele-wardley-pipeline-line",
			})
		}
	}
}

// reach is the distance from the center to the boundary along a link's direction.
func (n placedNode) reach(ux, uy float64) float64 {
	switch {
	case n.anchor:
		return 1 / math.Hypot(ux/(n.caption.width/2+5), uy/(n.caption.size*0.8))
	case n.parent:
		return parentSize / math.Sqrt2
	case n.strategy != "":
		return 2 * nodeRadius
	default:
		return nodeRadius
	}
}

const (
	upperRight uint8 = 1 << iota
	lowerRight
	upperLeft
	lowerLeft
)

func (n *placedNode) occupy(ux, uy float64) {
	if math.Abs(ux) < 0.25 || math.Abs(uy) < 0.25 {
		return
	}
	switch {
	case ux > 0 && uy < 0:
		n.occupied |= upperRight
	case ux > 0:
		n.occupied |= lowerRight
	case uy < 0:
		n.occupied |= upperLeft
	default:
		n.occupied |= lowerLeft
	}
}

func (l *mapLayout) drawLinks(nodes []placedNode, links []link) {
	for _, edge := range links {
		from, to := &nodes[edge.from], &nodes[edge.to]
		dx, dy := to.at.X-from.at.X, to.at.Y-from.at.Y
		distance := math.Hypot(dx, dy)
		if distance < 0.01 {
			continue
		}
		ux, uy := dx/distance, dy/distance
		start, end := from.reach(ux, uy), to.reach(ux, uy)
		if start+end >= distance {
			continue
		}
		from.occupy(ux, uy)
		to.occupy(-ux, -uy)
		startTip, endTip := offset(from.at, ux, uy, start), offset(to.at, ux, uy, -end)
		a, b := startTip, endTip
		if edge.flow&backward != 0 {
			a = offset(a, ux, uy, arrowTrim)
		}
		if edge.flow&forward != 0 {
			b = offset(b, ux, uy, -arrowTrim)
		}
		style := scene.Style{Fill: "none", Stroke: "line", Class: "pele-edge", ID: syntax.DecodeEntities(from.id + "-" + to.id)}
		if edge.dashed {
			style.Class += " pele-wardley-dashed"
			style.Dash = []float64{6, 6}
		}
		l.drawing.Polyline([]scene.Point{a, b}, style)
		if edge.flow&forward != 0 {
			l.arrowhead(endTip, ux, uy, "line")
		}
		if edge.flow&backward != 0 {
			l.arrowhead(startTip, -ux, -uy, "line")
		}
		if edge.label != "" {
			label := l.measure(edge.label, l.tiny+1, 200)
			side := 1.0
			if ux < 0 {
				side = -1
			}
			px, py := uy*side, -ux*side
			away := 5 + (math.Abs(px)*label.width+math.Abs(py)*label.height)/2
			l.centered(label, (from.at.X+to.at.X)/2+px*away, (from.at.Y+to.at.Y)/2+py*away,
				scene.Style{Fill: "muted", Class: "pele-edge-label"})
		}
	}
}

func (l *mapLayout) drawTrends(nodes []placedNode, trends []trend) {
	for _, t := range trends {
		n := nodes[t.node]
		at := l.project(t.target)
		dx, dy := at.X-n.at.X, at.Y-n.at.Y
		distance := math.Hypot(dx, dy)
		if distance > 0 {
			ux, uy := dx/distance, dy/distance
			start := n.reach(ux, uy)
			if distance > start+nodeRadius+4 {
				tip := offset(at, ux, uy, -nodeRadius-2)
				l.drawing.Polyline([]scene.Point{offset(n.at, ux, uy, start), offset(tip, ux, uy, -arrowTrim)}, scene.Style{
					Fill: "none", Stroke: "accent", Dash: []float64{4, 4}, Class: "pele-wardley-trend-line",
				})
				l.arrowhead(tip, ux, uy, "accent")
			}
		}
		l.grow(at.X-nodeRadius, at.Y-nodeRadius, at.X+nodeRadius, at.Y+nodeRadius)
		l.drawing.Ellipse(at.X, at.Y, nodeRadius, nodeRadius, scene.Style{
			Fill: "bg", Stroke: "accent", Class: "pele-wardley-trend", ID: syntax.DecodeEntities(n.id),
		})
	}
}

func (l *mapLayout) arrowhead(tip scene.Point, ux, uy float64, fill string) {
	base := offset(tip, ux, uy, -arrowLength)
	half := arrowLength * 0.42
	points := []scene.Point{tip, offset(base, -uy, ux, half), offset(base, uy, -ux, half)}
	l.drawing.Polygon(points, scene.Style{Fill: fill, Stroke: "none", Class: "pele-marker"})
	for _, p := range points {
		l.grow(p.X, p.Y, p.X, p.Y)
	}
}

func offset(p scene.Point, ux, uy, distance float64) scene.Point {
	return scene.Point{X: p.X + ux*distance, Y: p.Y + uy*distance}
}

func (l *mapLayout) drawNodes(nodes []placedNode) {
	for _, at := range nodes {
		x, y := at.at.X, at.at.Y
		kind := "component"
		switch {
		case at.anchor:
			kind = "anchor"
		case at.parent:
			kind = "pipeline-parent"
		case at.inPipeline:
			kind = "pipeline-component"
		}
		shape := scene.Style{Fill: "bg", Stroke: "line", Class: "pele-node pele-wardley-" + kind, ID: syntax.DecodeEntities(at.id)}
		if at.strategy != "" {
			strategy := scene.Style{Fill: strategyFill(at.strategy), Stroke: "line", Class: "pele-wardley-" + at.strategy}
			if at.strategy == "market" {
				strategy.Class = shape.Class + " " + strategy.Class
				strategy.ID = shape.ID
			}
			l.drawing.Ellipse(x, y, 2*nodeRadius, 2*nodeRadius, strategy)
		}
		switch {
		case at.strategy == "market":
			l.drawMarket(x, y)
		case at.parent:
			l.drawing.Rect(x-parentSize/2, y-parentSize/2, parentSize, parentSize, 0, shape)
		case !at.anchor:
			l.drawing.Ellipse(x, y, nodeRadius, nodeRadius, shape)
		}
		if at.inertia {
			offset := nodeRadius + 10
			if at.parent {
				offset = parentSize/2 + 10
			}
			if at.strategy != "" {
				offset += nodeRadius + 4
			}
			l.drawing.Rect(x+offset, y-nodeRadius, 4, 2*nodeRadius, 0, scene.Style{Fill: "line", Stroke: "none", Class: "pele-wardley-inertia"})
		}
		l.drawNodeLabel(at, shape)
		l.grow(x-2*nodeRadius, y-2*nodeRadius, x+2*nodeRadius+20, y+2*nodeRadius)
	}
}

func strategyFill(strategy string) string {
	switch strategy {
	case "build":
		return "surface"
	case "buy":
		return "accent"
	case "outsource":
		return "muted"
	default:
		return "bg"
	}
}

func (l *mapLayout) drawMarket(x, y float64) {
	const radius = 1.2 * nodeRadius
	xStep, yStep := radius*math.Cos(math.Pi/6), radius*math.Sin(math.Pi/6)
	points := []scene.Point{{X: x, Y: y - radius}, {X: x - xStep, Y: y + yStep}, {X: x + xStep, Y: y + yStep}}
	l.drawing.Polygon(points, scene.Style{Fill: "none", Stroke: "line", Class: "pele-wardley-market-triangle"})
	for _, p := range points {
		l.drawing.Ellipse(p.X, p.Y, 0.7*nodeRadius, 0.7*nodeRadius, scene.Style{Fill: "bg", Stroke: "line"})
	}
}

func (l *mapLayout) drawNodeLabel(n placedNode, shape scene.Style) {
	x, y := n.at.X, n.at.Y
	style := scene.Style{Fill: "fg", Class: "pele-label"}
	if n.anchor {
		if n.parent {
			style.Class += " pele-wardley-anchor-label"
		} else {
			style.Class += " " + shape.Class
			style.ID = shape.ID
		}
		l.centered(n.caption, x, y-3, style)
		return
	}
	if n.offset != nil {
		l.starting(n.caption, x+min(5000, max(-5000, n.offset.X)), y+min(5000, max(-5000, n.offset.Y)), style)
		return
	}
	if n.inPipeline {
		l.centered(n.caption, x, y+2*nodeRadius+4+n.caption.height/2, style)
		return
	}
	lift := labelOffset
	if n.strategy != "" {
		lift += 10
	}
	corner := upperRight
	for _, candidate := range [...]uint8{upperRight, lowerRight, upperLeft, lowerLeft} {
		if n.occupied&candidate == 0 {
			corner = candidate
			break
		}
	}
	labelX, labelY := x+lift, y-lift
	if corner == upperLeft || corner == lowerLeft {
		labelX = x - lift - n.caption.width
	}
	if corner == lowerRight || corner == lowerLeft {
		labelY = y + lift + l.small*0.75
	}
	l.starting(n.caption, labelX, labelY, style)
}

func (l *mapLayout) drawNotes(notes []namedPoint) {
	for _, note := range notes {
		at := l.project(note.point)
		l.starting(l.measure(note.label, l.small, min(360, l.width*0.6)), at.X, at.Y,
			scene.Style{Fill: "fg", Class: "pele-wardley-note"})
	}
}

func (l *mapLayout) drawAnnotations(annotations []annotation, box *scene.Point, legendTop, room float64) {
	var listed []annotation
	for _, a := range annotations {
		text := numberText(a.number)
		label := l.measure(text, l.tiny, 4000)
		at := l.project(a.point)
		r := max(10, label.width/2+4)
		l.grow(at.X-r, at.Y-r, at.X+r, at.Y+r)
		l.drawing.Ellipse(at.X, at.Y, r, r, scene.Style{Fill: "bg", Stroke: "line", Class: "pele-wardley-annotation", ID: text})
		l.centered(label, at.X, at.Y, scene.Style{Fill: "fg", Class: "pele-wardley-annotation-number"})
		if a.label != "" {
			listed = append(listed, a)
		}
	}
	if len(listed) == 0 {
		return
	}
	slices.SortStableFunc(listed, func(a, b annotation) int { return cmp.Compare(a.number, b.number) })
	rows := make([]label, 0, len(listed))
	w, h := 0.0, 14.0
	for _, a := range listed {
		row := l.measure(numberText(a.number)+". "+a.label, l.small, room)
		w = max(w, row.width)
		h += row.height
		rows = append(rows, row)
	}
	w += 20
	x, y := 0.0, legendTop
	if box != nil {
		at := l.project(*box)
		x, y = min(max(0, l.width-w), at.X), min(max(0, l.height-h), at.Y)
	}
	l.grow(x, y, x+w, y+h)
	l.drawing.Rect(x, y, w, h, 4, scene.Style{Fill: "bg", Stroke: "border", Class: "pele-wardley-annotations"})
	y += 7
	for _, row := range rows {
		l.drawing.Label(x+10, y+row.lineHeight/2+l.small*0.35, row.text, row.size, "start", scene.Style{Fill: "fg", Class: "pele-wardley-annotation-label"})
		y += row.height
	}
}

func (l *mapLayout) drawForces(forces []namedPoint, forward bool) {
	const width, half, head = 60.0, 15.0, 20.0
	for _, a := range forces {
		at := l.project(a.point)
		x, y := at.X, at.Y
		kind := "accelerator"
		tail, neck, tip := x, x+width-head, x+width
		if !forward {
			kind = "deaccelerator"
			tail, neck, tip = x+width, x+head, x
		}
		l.drawing.Polygon([]scene.Point{
			{X: tail, Y: y - half}, {X: neck, Y: y - half}, {X: neck, Y: y - half - 8},
			{X: tip, Y: y}, {X: neck, Y: y + half + 8}, {X: neck, Y: y + half}, {X: tail, Y: y + half},
		}, scene.Style{Fill: "surface", Stroke: "line", Class: "pele-wardley-" + kind, ID: syntax.DecodeEntities(a.label)})
		l.grow(x, y-half-8, x+width, y+half+8)
		l.centered(l.measure(a.label, l.tiny+1, 160), x+width/2, y+half+20, scene.Style{Fill: "fg", Class: "pele-wardley-force-label"})
	}
}
