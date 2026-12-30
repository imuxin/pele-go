package graph

import (
	"fmt"
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

const (
	edgeCasingClass    = "pele-edge-casing"
	clusterHeaderClass = "pele-cluster-header"
	casingExtraWidth   = 4.0
)

func (l *layout) draw() (scene.Drawing, error) {
	d := scene.Drawing{Width: l.width, Height: l.height}
	headerMode := l.opts.HeaderClusters()

	// 1. Cluster containers (parent before child).
	for _, id := range l.order[1:] {
		v := l.vertices[id]
		drawThemeRect(&d, v.x, v.y, v.w, v.h, v.style)
	}
	// In header-cluster mode, emit top header bars right after containers.
	if headerMode {
		for _, id := range l.order[1:] {
			v := l.vertices[id]
			if v.title.h == 0 || l.isLane(id) || v.style.Stroke == "none" {
				continue
			}
			barStyle := scene.Style{
				Fill:   "surface-alt",
				Stroke: "border",
				Width:  1.0,
				Class:  clusterHeaderClass,
			}
			drawThemeRect(&d, v.x, v.y, v.w, v.headerH, barStyle)
		}
	}

	// Precompute per-side marker reach and cluster top-border crossings.
	reach := newSideReach()
	crossings := make(map[int][]float64)
	for _, r := range l.relations {
		if r.style.Stroke == "none" || r.loop || len(r.route) < 6 {
			continue
		}
		startPt := scene.Point{X: r.route[0], Y: r.route[1]}
		endPt := scene.Point{X: r.route[len(r.route)-3], Y: r.route[len(r.route)-2]}
		reach.add(r.from, endSide(startPt, l.vertices[r.from].frame), r.start)
		reach.add(r.to, endSide(endPt, l.vertices[r.to].frame), r.end)
		if len(l.order) > 1 && !headerMode {
			for k := 0; k < len(r.route); k += 3 {
				key := int(math.Round(r.route[k+1]))
				crossings[key] = append(crossings[key], r.route[k])
			}
		}
	}

	// 2. Edges (with crossing casings in smooth mode) + markers.
	firstEdge := len(d.Elements)
	var labels []relationLabel
	var drawnSamples [][]scene.Point
	loopSeen := make(map[int]int)
	adjacentLoopRoom := make(map[int]float64)
	for _, r := range l.relations {
		if r.loop || (r.startLabel.h == 0 && r.endLabel.h == 0) {
			continue
		}
		dir := l.vertexDirection(r.from)
		var room float64
		if r.startLabel.h > 0 {
			sr := r.startLabel.endLabelRoom(r.start.reach())
			cross, _ := dir.size(sr.X, sr.Y)
			room = max(room, cross+3)
		}
		if r.endLabel.h > 0 {
			er := r.endLabel.endLabelRoom(r.end.reach())
			cross, _ := dir.size(er.X, er.Y)
			room = max(room, cross+3)
		}
		if room > 0 {
			adjacentLoopRoom[r.from] = max(adjacentLoopRoom[r.from], room)
			adjacentLoopRoom[r.to] = max(adjacentLoopRoom[r.to], room)
		}
	}
	for _, r := range l.relations {
		labels, drawnSamples = l.drawRelation(&d, labels, drawnSamples, r, reach, loopSeen, adjacentLoopRoom)
	}
	edges := d.Elements[firstEdge:]

	// 3. Nodes (drawn on top of edges and casings).
	for _, v := range l.vertices[len(l.levels):] {
		if v.laneEndpoint == 0 {
			v.draw(&d, l.style)
		}
	}

	// Compute cluster title placements so end-labels avoid them.
	type titlePlacement struct {
		v      vertex
		x, y   float64
		anchor string
		box    frame
	}
	var titles []titlePlacement
	var titleBoxes []frame
	for _, id := range l.order[1:] {
		v := l.vertices[id]
		if v.title.h == 0 {
			continue
		}
		var tx, ty float64
		anchor := "start"
		if headerMode && !l.isLane(id) {
			tx = v.x + 12
			ty = v.y + (v.headerH-v.title.h)/2
		} else {
			cx := clusterTitleX(v, crossings)
			tx = cx - v.title.w/2
			ty = v.y + 8
		}
		box := frame{x: tx, y: ty, w: v.title.w, h: v.title.h}
		titles = append(titles, titlePlacement{v: v, x: tx, y: ty, anchor: anchor, box: box})
		titleBoxes = append(titleBoxes, box)
	}

	// 4. Edge mid-labels & end-labels.
	l.drawRelationLabels(&d, labels, edges, titleBoxes)

	// 5. Cluster titles (muted on default theme fills; fg on custom fills).
	for _, tp := range titles {
		titleStyle := scene.Style{Fill: "muted", Class: tp.v.style.Class, Bold: l.style != 0}
		if tp.v.style.InkAgainst != "" || !isDefaultClusterFill(tp.v.style.Fill) {
			titleStyle.Fill = "fg"
			titleStyle.InkAgainst = tp.v.style.InkAgainst
		}
		tp.v.title.draw(&d, tp.x, tp.y, tp.anchor, titleStyle)
	}

	if !l.padDrawing(&d) {
		return scene.Drawing{}, fmt.Errorf("graph: layout dimensions are not finite")
	}
	for i := range d.Elements {
		s := &d.Elements[i].Style
		if s.Href != "" || s.Note != "" {
			*s = l.opts.Resources.ResolveLink(*s)
		}
	}
	return d, nil
}

func isDefaultClusterFill(fill string) bool {
	switch fill {
	case "", "none", "bg", "surface-alt":
		return true
	default:
		return false
	}
}

// clusterTitleX chooses left, center, or right along a cluster's top border so
// edges entering at the top avoid striking the title.
func clusterTitleX(v vertex, crossings map[int][]float64) float64 {
	half := v.title.w / 2
	left := v.x + v.padX - 6 + half
	center := v.x + v.w/2
	right := v.x + v.w - v.padX + 6 - half
	if right < left {
		return center
	}
	xs := crossings[int(math.Round(v.y))]
	if len(xs) == 0 {
		return left
	}
	best := left
	bestGap := -1.0
	for _, cand := range [3]float64{left, center, right} {
		gap := math.Inf(1)
		for _, cx := range xs {
			if cx > v.x && cx < v.x+v.w {
				gap = min(gap, math.Abs(cx-cand)-half)
			}
		}
		if gap >= 6 {
			return cand
		}
		if gap > bestGap+0.5 {
			bestGap = gap
			best = cand
		}
	}
	return best
}

func (l *layout) drawRelation(
	d *scene.Drawing,
	labels []relationLabel,
	drawnSamples [][]scene.Point,
	r relation,
	reach sideReach,
	loopSeen map[int]int,
	adjacentLoopRoom map[int]float64,
) ([]relationLabel, [][]scene.Point) {
	style := r.style
	style.Fill = "none"
	if style.Stroke == "" {
		style.Stroke = "line"
	}
	if !positive(style.Width) {
		style.Width = 1.0
	}
	style.RoundCap = r.curve.roundCap()

	var ep edgePath
	labelAt := r.labelAt
	if r.loop {
		k := loopSeen[r.from]
		loopSeen[r.from] = k + 1
		v := l.vertices[r.from]
		sideways := l.vertexDirection(r.from).horizontal
		hasEndLabel := r.startLabel.h > 0 || r.endLabel.h > 0
		extraReach := 0.0
		if hasEndLabel {
			fromRoom := r.startLabel.endLabelRoom(r.start.reach())
			toRoom := r.endLabel.endLabelRoom(r.end.reach())
			extraReach = max(fromRoom.X, fromRoom.Y, toRoom.X, toRoom.Y) + adjacentLoopRoom[r.from]
		}
		if l.compactLoop(r) {
			x, y := v.x, v.center().Y
			spread := v.h / 6
			rail := x - 10 - 12*float64(k)
			labelAt = scene.Point{X: rail - r.label.w/2 - 10, Y: y}
			route := []float64{x, y - spread, 1, rail, y - spread, 1, rail, y + spread, 1, x, y + spread, 1}
			ep = routePath(route, r.curve, r.start.trim(), r.end.trim(), 0, 0, 0, 0)
		} else {
			ep, labelAt = buildLoopPath(v, k, sideways, r.curve, r.start.trim(), r.end.trim(), extraReach, hasEndLabel, r.label.w, r.label.h)
		}
	} else {
		if len(r.route) < 6 {
			return labels, drawnSamples
		}
		route := slices.Clone(r.route)
		fromVert, toVert := l.vertices[r.from], l.vertices[r.to]
		startPt := scene.Point{X: route[0], Y: route[1]}
		endIdx := len(route) - 3
		endPt := scene.Point{X: route[endIdx], Y: route[endIdx+1]}
		startSide := endSide(startPt, fromVert.frame)
		endSideVal := endSide(endPt, toVert.frame)

		startReach := reach.of(r.from, startSide)
		endReach := reach.of(r.to, endSideVal)
		if !l.isGroup(r.from) && fromVert.laneEndpoint == 0 && startSide >= 0 {
			clipped := fromVert.clipSide(startPt, startSide)
			route[0], route[1] = clipped.X, clipped.Y
		}
		if !l.isGroup(r.to) && toVert.laneEndpoint == 0 && endSideVal >= 0 {
			clipped := toVert.clipSide(endPt, endSideVal)
			route[endIdx], route[endIdx+1] = clipped.X, clipped.Y
		}

		var startLabelLead, endLabelLead float64
		if r.startLabel.h > 0 {
			room := r.startLabel.endLabelRoom(r.start.reach())
			if startSide == 1 || startSide == 3 {
				startLabelLead = room.X
			} else {
				startLabelLead = room.Y
			}
		}
		if r.endLabel.h > 0 {
			room := r.endLabel.endLabelRoom(r.end.reach())
			if endSideVal == 1 || endSideVal == 3 {
				endLabelLead = room.X
			} else {
				endLabelLead = room.Y
			}
		}
		ep = routePath(route, r.curve, r.start.trim(), r.end.trim(), startReach, endReach, startLabelLead, endLabelLead)
	}
	if len(ep.cmds) < 2 {
		return labels, drawnSamples
	}

	if r.label.h > 0 {
		labels = append(labels, relationLabel{text: r.label, at: labelAt})
	}
	labels = appendEndLabel(labels, ep, r.startLabel, r.start, style.Width, true, r.loop)
	labels = appendEndLabel(labels, ep, r.endLabel, r.end, style.Width, false, r.loop)

	samples := samplePath(ep.cmds)
	visible := style.Stroke != "none" && style.Stroke != "transparent"
	if visible && r.curve == curveSmooth && len(style.Dash) == 0 {
		crosses := false
		for _, prev := range drawnSamples {
			if polylinesCross(samples, prev) {
				crosses = true
				break
			}
		}
		if crosses {
			casingStyle := scene.Style{
				Fill:     "none",
				Stroke:   "bg",
				Width:    style.Width + casingExtraWidth,
				RoundCap: true,
				Class:    edgeCasingClass,
			}
			if ep.hasCurve {
				d.Path(ep.cmds, casingStyle)
			} else {
				d.Polyline(ep.points(), casingStyle)
			}
		}
	}
	if visible {
		drawnSamples = append(drawnSamples, samples)
	}

	if ep.hasCurve {
		d.Path(ep.cmds, style)
	} else {
		d.Polyline(ep.points(), style)
	}
	// Keep the marker legible against a fine line at preview scale.
	if l.style == FlowDocument && r.style.Stroke == "" {
		style.Stroke = "muted"
	}
	r.start.drawDir(d, scene.Point{X: ep.sx, Y: ep.sy}, ep.sdx, ep.sdy, style)
	r.end.drawDir(d, scene.Point{X: ep.ex, Y: ep.ey}, ep.edx, ep.edy, style)
	return labels, drawnSamples
}

type bounds struct{ minX, minY, maxX, maxY float64 }

func (b *bounds) include(x, y, w, h, stroke float64) {
	b.minX = min(b.minX, x-stroke)
	b.minY = min(b.minY, y-stroke)
	b.maxX = max(b.maxX, x+w+stroke)
	b.maxY = max(b.maxY, y+h+stroke)
}

// Include strokes, curves, and edge-end labels that extend beyond the rank layout.
func (l *layout) padDrawing(d *scene.Drawing) bool {
	b := bounds{maxX: d.Width, maxY: d.Height}
	for _, e := range d.Elements {
		if e.Style.Class == edgeCasingClass {
			continue
		}
		stroke := e.Style.Width / 2
		if e.Style.Stroke == "none" || l.style != 0 && stroke <= .5 && l.opts.Padding >= 1 {
			stroke = 0
		}
		switch e.Kind {
		case "rect":
			b.include(e.X, e.Y, e.W, e.H, stroke)
			// A document reserves a label track at the trailing edge.
			// Keep the full layout budget out of compact measurements.
			if e.Style.Class == "pele-edge-label-bg" && l.opts.MaxWidth == 0 && !l.levels[0].direction.horizontal &&
				(l.style == FlowDocument || l.style == StateDocument) {
				b.maxX = max(b.maxX, e.X+e.W/2+60)
			}
		case "ellipse":
			b.include(e.X-e.W, e.Y-e.H, 2*e.W, 2*e.H, stroke)
		case "polyline", "polygon":
			for _, p := range e.Points {
				b.include(p.X, p.Y, 0, 0, stroke)
			}
		case "path":
			for _, p := range samplePath(e.Path) {
				b.include(p.X, p.Y, 0, 0, stroke)
			}
		case "text":
			if x, y, w, h, ok := e.LabelBounds(); ok {
				b.include(x, y, w, h, 0)
				continue
			}
			var w float64
			if e.Literal {
				opts := l.opts
				opts.FontSize = e.Size
				w = opts.MeasureLiteral(e.Text)
			} else {
				w = l.measure(e.Text, e.Size)
			}
			x := e.X
			if e.Anchor == "middle" {
				x -= w / 2
			}
			b.include(x, e.Y-e.Size, w, 1.25*e.Size, 0)
		}
	}
	pad := l.opts.Padding
	d.Width, d.Height = math.Ceil(b.maxX-b.minX+2*pad), math.Ceil(b.maxY-b.minY+2*pad)
	if !positive(d.Width) || !positive(d.Height) {
		return false
	}
	offset := scene.Point{X: pad - b.minX, Y: pad - b.minY}
	for i := range d.Elements {
		e := &d.Elements[i]
		switch {
		case len(e.Points) > 0:
			for j, p := range e.Points {
				e.Points[j] = translated(p, offset)
			}
		case len(e.Path) > 0:
			for j := range e.Path {
				cmd := &e.Path[j]
				switch cmd.Op {
				case scene.PathMove, scene.PathLine:
					cmd.X += offset.X
					cmd.Y += offset.Y
				case scene.PathQuad:
					cmd.X1 += offset.X
					cmd.Y1 += offset.Y
					cmd.X += offset.X
					cmd.Y += offset.Y
				case scene.PathCube:
					cmd.X1 += offset.X
					cmd.Y1 += offset.Y
					cmd.X2 += offset.X
					cmd.Y2 += offset.Y
					cmd.X += offset.X
					cmd.Y += offset.Y
				}
			}
		default:
			e.X += offset.X
			e.Y += offset.Y
		}
	}
	return true
}

func (l *layout) compactLoop(r relation) bool {
	v := l.vertices[r.from]
	return (l.style == FlowDocument || l.style == StateDocument) && r.curve == curveOrthogonal && !l.vertexDirection(r.from).horizontal && (v.shape == "rect" || v.shape == "rounded") && r.startLabel.h == 0 && r.endLabel.h == 0
}
