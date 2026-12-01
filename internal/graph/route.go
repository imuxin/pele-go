package graph

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type curveStyle uint8

const (
	curveSmooth curveStyle = iota
	curveOrthogonal
	curveStep
	curveStepBefore
	curveStepAfter
	curveLinear
)

const (
	stepCornerRadius = 12.0
	smoothLead       = 6.0
	loopBaseReach    = 26.0
)

func parseCurveStyle(raw string) (curveStyle, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "linear":
		return curveLinear, true
	case "orthogonal":
		return curveOrthogonal, true
	case "step":
		return curveStep, true
	case "stepbefore":
		return curveStepBefore, true
	case "stepafter":
		return curveStepAfter, true
	case "smooth", "basis", "cardinal", "catmullrom", "monotonex", "monotoney", "natural", "bumpx", "bumpy":
		return curveSmooth, true
	default:
		return curveSmooth, false
	}
}

func resolveCurve(explicit, defaultStyle string) curveStyle {
	if explicit != "" {
		if style, ok := parseCurveStyle(explicit); ok {
			return style
		}
	}
	if style, ok := parseCurveStyle(defaultStyle); ok {
		return style
	}
	return curveSmooth
}

func (c curveStyle) usesTracks() bool {
	return c == curveOrthogonal || c == curveStep || c == curveStepBefore || c == curveStepAfter
}

func (c curveStyle) isStepped() bool {
	return c == curveStep || c == curveStepBefore || c == curveStepAfter
}

func (c curveStyle) roundCap() bool {
	return c != curveOrthogonal
}

// sideReach tracks how far from each side of each node edges start turning so
// neighboring edges on the same side turn at a consistent distance.
type sideReach struct {
	reach map[[2]int]float64
}

func newSideReach() sideReach {
	return sideReach{reach: make(map[[2]int]float64)}
}

func (sr sideReach) add(node, side int, m marker) {
	if side < 0 {
		return
	}
	trim := m.trim()
	if trim <= 0 {
		return
	}
	key := [2]int{node, side}
	if trim+smoothLead > sr.reach[key] {
		sr.reach[key] = trim + smoothLead
	}
}

func (sr sideReach) of(node, side int) float64 {
	if side < 0 {
		return 0
	}
	return sr.reach[[2]int{node, side}]
}

// edgePath holds the rendered vector path commands alongside endpoint tangents
// and straight-run metadata used by markers and end-label placement.
type edgePath struct {
	cmds          []scene.PathCmd
	hasCurve      bool
	sx, sy        float64
	sdx, sdy      float64 // unit vector pointing into start node (for start marker)
	ex, ey        float64
	edx, edy      float64 // unit vector pointing into end node (for end marker)
	startRun      float64
	endRun        float64
	startBendSide float64
	endBendSide   float64
	startStraight bool
	endStraight   bool
}

func (p edgePath) points() []scene.Point {
	pts := make([]scene.Point, 0, len(p.cmds))
	for _, cmd := range p.cmds {
		switch cmd.Op {
		case scene.PathMove, scene.PathLine:
			pts = append(pts, scene.Point{X: cmd.X, Y: cmd.Y})
		}
	}
	return pts
}

func nearPoint(ax, ay, bx, by float64) bool {
	return math.Abs(ax-bx) < 0.01 && math.Abs(ay-by) < 0.01
}

func signOrOne(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// routePath builds vector path commands for a route of (x, y, axis) triples,
// trimming both ends for markers and applying smooth S-curves / wide turns,
// rounded steps, crisp 90-degree polylines, or linear segments.
func routePath(
	route []float64,
	curve curveStyle,
	startTrim, endTrim float64,
	startReach, endReach float64,
	startLabelLead, endLabelLead float64,
) edgePath {
	if len(route) < 6 {
		return edgePath{}
	}
	linear := curve == curveLinear
	orthogonal := curve == curveOrthogonal
	stepped := curve.isStepped()
	stepAll := stepped || orthogonal

	xs := make([]float64, 0, len(route)/3*2)
	ys := make([]float64, 0, len(route)/3*2)
	axes := make([]int, 0, len(route)/3*2)
	for i := 0; i < len(route); i += 3 {
		x, y, axis := route[i], route[i+1], int(route[i+2])
		last := len(xs) - 1
		if stepAll && last >= 0 && math.Abs(x-xs[last]) >= 0.01 && math.Abs(y-ys[last]) >= 0.01 {
			px, py := xs[last], ys[last]
			var my, mx float64
			switch curve {
			case curveStepBefore:
				mx, my = px, py
			case curveStepAfter:
				mx, my = x, y
			default:
				mx, my = (px+x)/2, (py+y)/2
			}
			var turns [4]float64
			if axis == 0 {
				turns = [4]float64{px, my, x, my}
			} else {
				turns = [4]float64{mx, py, mx, y}
			}
			for k := 0; k < 4; k += 2 {
				if nearPoint(turns[k], turns[k+1], px, py) || nearPoint(turns[k], turns[k+1], x, y) {
					continue
				}
				xs = append(xs, turns[k])
				ys = append(ys, turns[k+1])
				axes = append(axes, axis)
			}
		}
		if last >= 0 && nearPoint(x, y, xs[last], ys[last]) {
			continue
		}
		xs = append(xs, x)
		ys = append(ys, y)
		axes = append(axes, axis)
	}
	if len(xs) < 2 {
		return edgePath{}
	}

	last := len(xs) - 1
	aligned := func(i int) bool {
		return math.Abs(xs[i]-xs[i-1]) < 0.01 || math.Abs(ys[i]-ys[i-1]) < 0.01
	}
	straight := func(i int) bool { return linear || aligned(i) }
	unit := func(i, j, axis int) (float64, float64) {
		if !straight(max(i, j)) {
			if axis == 0 {
				return 0, signOrOne(ys[j] - ys[i])
			}
			return signOrOne(xs[j] - xs[i]), 0
		}
		dx, dy := xs[j]-xs[i], ys[j]-ys[i]
		l := math.Hypot(dx, dy)
		if l == 0 {
			l = 1
		}
		return dx / l, dy / l
	}
	sdx, sdy := unit(0, 1, axes[1])
	edx, edy := unit(last-1, last, axes[last])
	sx, sy := xs[0], ys[0]
	ex, ey := xs[last], ys[last]

	// Guard trims so very short single-segment edges never invert.
	segLen := func(i int) float64 {
		return math.Abs(xs[i]-xs[i-1]) + math.Abs(ys[i]-ys[i-1])
	}
	firstDist := math.Hypot(xs[1]-xs[0], ys[1]-ys[0])
	lastDist := math.Hypot(xs[last]-xs[last-1], ys[last]-ys[last-1])
	if last == 1 {
		if total := startTrim + endTrim; total > firstDist*0.9 && total > 0 {
			scale := firstDist * 0.9 / total
			startTrim *= scale
			endTrim *= scale
		}
	} else {
		startTrim = min(startTrim, firstDist*0.9)
		endTrim = min(endTrim, lastDist*0.9)
	}

	xs[0] += sdx * startTrim
	ys[0] += sdy * startTrim
	xs[last] -= edx * endTrim
	ys[last] -= edy * endTrim

	turns := func(i int) bool {
		return !linear && !orthogonal && i > 0 && i < last &&
			aligned(i) && aligned(i+1) &&
			segLen(i) >= 0.01 && segLen(i+1) >= 0.01 &&
			(math.Abs(xs[i]-xs[i-1]) < 0.01) != (math.Abs(xs[i+1]-xs[i]) < 0.01)
	}
	along := func(i int, ux, uy float64) float64 {
		return math.Abs(xs[i]-xs[i-1])*math.Abs(ux) + math.Abs(ys[i]-ys[i-1])*math.Abs(uy)
	}
	markerLead := func(reach, trim, run float64) float64 {
		room := min(max(0, reach-smoothLead-trim), run/4)
		return room + min(max(0, reach-trim-room), max(0, run-room)/4)
	}
	endLead := func(reach, trim, run, labelLead float64) float64 {
		base := markerLead(reach, trim, run)
		if labelLead > trim {
			keep := min(12.0, run*0.2)
			want := min(labelLead-trim, max(0, run-keep))
			base = max(base, want)
		}
		return base
	}

	arrives := 0.0
	if !orthogonal && (endReach > endTrim || endLabelLead > endTrim) && (!straight(last) || turns(last-1)) {
		arrives = endLead(endReach, endTrim, along(last, edx, edy), endLabelLead)
	}
	leaves := 0.0
	if !orthogonal && (startReach > startTrim || startLabelLead > startTrim) && (!straight(1) || turns(1)) {
		leaves = endLead(startReach, startTrim, along(1, sdx, sdy), startLabelLead)
	}
	if last == 1 && leaves > 0 && arrives > 0 {
		run := along(1, sdx, sdy)
		budget := max(0, run-min(12.0, run*0.125))
		if total := leaves + arrives; total > budget && total > 0 {
			scale := budget / total
			leaves *= scale
			arrives *= scale
		}
	}
	if arrives >= 1 {
		xs = append(xs[:last], append([]float64{xs[last] - edx*arrives}, xs[last:]...)...)
		ys = append(ys[:last], append([]float64{ys[last] - edy*arrives}, ys[last:]...)...)
		axes = append(axes[:last], append([]int{axes[last]}, axes[last:]...)...)
		last++
	}
	if leaves >= 1 {
		xs = append(xs[:1], append([]float64{xs[0] + sdx*leaves}, xs[1:]...)...)
		ys = append(ys[:1], append([]float64{ys[0] + sdy*leaves}, ys[1:]...)...)
		axes = append(axes[:1], append([]int{axes[1]}, axes[1:]...)...)
		last++
	}

	// Compute straight departure/arrival runs and bend directions for end-labels
	// from the post-lead waypoints.
	startRun, startBendSide, startStraight := endpointRun(sx, sy, sdx, sdy, xs, ys, true)
	endRun, endBendSide, endStraight := endpointRun(ex, ey, -edx, -edy, xs, ys, false)

	cmds := make([]scene.PathCmd, 0, last*2+1)
	cmds = append(cmds, scene.PathCmd{Op: scene.PathMove, X: xs[0], Y: ys[0]})
	atX, atY := xs[0], ys[0]
	hasCurve := false
	lineTo := func(x, y float64) {
		if nearPoint(x, y, atX, atY) {
			return
		}
		cmds = append(cmds, scene.PathCmd{Op: scene.PathLine, X: x, Y: y})
		atX, atY = x, y
	}

	for i := 1; i <= last; i++ {
		x, y := xs[i], ys[i]
		if !straight(i) {
			down := axes[i] == 0
			var alongDist, acrossDist float64
			if down {
				alongDist, acrossDist = y-atY, x-atX
			} else {
				alongDist, acrossDist = x-atX, y-atY
			}
			k := math.Abs(alongDist) * ease(acrossDist, alongDist)
			ux, uy := 0.0, 0.0
			if down {
				uy = signOrOne(alongDist) * k
			} else {
				ux = signOrOne(alongDist) * k
			}
			cmds = append(cmds, scene.PathCmd{
				Op: scene.PathCube,
				X1: atX + ux, Y1: atY + uy,
				X2: x - ux, Y2: y - uy,
				X: x, Y: y,
			})
			hasCurve = true
			atX, atY = x, y
			continue
		}
		if !turns(i) {
			if i < last && aligned(i) && aligned(i+1) {
				sameAxis := (math.Abs(x-xs[i-1]) < 0.01) == (math.Abs(xs[i+1]-x) < 0.01) &&
					(math.Abs(y-ys[i-1]) < 0.01) == (math.Abs(ys[i+1]-y) < 0.01)
				if sameAxis && (x-xs[i-1])*(xs[i+1]-x)+(y-ys[i-1])*(ys[i+1]-y) > 0 {
					continue
				}
			}
			lineTo(x, y)
			continue
		}
		before := segLen(i)
		if turns(i - 1) {
			before /= 2
		}
		after := segLen(i + 1)
		if turns(i + 1) {
			after /= 2
		}
		if stepped {
			r := min(stepCornerRadius, before, after)
			before, after = r, r
		}
		ux, uy := unit(i-1, i, axes[i])
		vx, vy := unit(i, i+1, axes[i+1])
		lineTo(x-ux*before, y-uy*before)
		atX = x + vx*after
		atY = y + vy*after
		if stepped {
			cmds = append(cmds, scene.PathCmd{Op: scene.PathQuad, X1: x, Y1: y, X: atX, Y: atY})
		} else {
			cmds = append(cmds, scene.PathCmd{
				Op: scene.PathCube,
				X1: x - ux*before*(1-turnHandle), Y1: y - uy*before*(1-turnHandle),
				X2: x + vx*after*(1-turnHandle), Y2: y + vy*after*(1-turnHandle),
				X: atX, Y: atY,
			})
		}
		hasCurve = true
	}

	return edgePath{
		cmds: cmds, hasCurve: hasCurve,
		sx: sx, sy: sy, sdx: -sdx, sdy: -sdy,
		ex: ex, ey: ey, edx: edx, edy: edy,
		startRun: startRun, endRun: endRun,
		startBendSide: startBendSide, endBendSide: endBendSide,
		startStraight: startStraight, endStraight: endStraight,
	}
}

// endpointRun measures the straight tangent run from an edge tip and detects
// which side the route turns toward after that straight run.
func endpointRun(tipX, tipY, tx, ty float64, xs, ys []float64, start bool) (run, bendSide float64, straight bool) {
	bendSide = 1.0
	if !start {
		bendSide = -1.0
	}
	straight = true
	px, py := tipX, tipY
	n := len(xs)
	for step := range n {
		idx := step
		if !start {
			idx = n - 1 - step
		}
		dx, dy := xs[idx]-px, ys[idx]-py
		if math.Abs(dx) < 1e-6 && math.Abs(dy) < 1e-6 {
			continue
		}
		cross := tx*dy - ty*dx
		dot := tx*dx + ty*dy
		if math.Abs(cross) > 0.5 {
			bendSide = math.Copysign(1, cross)
			straight = false
			break
		}
		if dot < -1e-6 {
			straight = false
			break
		}
		run += dot
		px, py = xs[idx], ys[idx]
	}
	return run, bendSide, straight
}

// buildLoopPath constructs a self-loop beside node v (to the right in TB/BT,
// below in LR/RL), clipped onto v's visible shape outline.
func buildLoopPath(
	v vertex,
	k int,
	sideways bool,
	curve curveStyle,
	startTrim, endTrim float64,
	extraReach float64,
	hasEndLabel bool,
	labelW, labelH float64,
) (edgePath, scene.Point) {
	c := v.center()
	half := v.h / 2
	if sideways {
		half = v.w / 2
	}
	spread := min(max(4, half-4), 8+float64(k)*6)
	reach := max(loopBaseReach+float64(k)*8, extraReach)
	if hasEndLabel {
		reach = max(reach, 36+float64(k)*10)
	}
	side := 1 // right side in TB/BT
	if sideways {
		side = 2 // bottom side in LR/RL
	}
	var rawStart, rawEnd scene.Point
	if sideways {
		rawStart = scene.Point{X: c.X - spread, Y: c.Y + v.h/2}
		rawEnd = scene.Point{X: c.X + spread, Y: c.Y + v.h/2}
	} else {
		rawStart = scene.Point{X: c.X + v.w/2, Y: c.Y - spread}
		rawEnd = scene.Point{X: c.X + v.w/2, Y: c.Y + spread}
	}
	startPt := v.clipSide(rawStart, side)
	endPt := v.clipSide(rawEnd, side)

	var labelAt scene.Point
	if sideways {
		labelAt = scene.Point{X: c.X, Y: c.Y + v.h/2 + reach + 4 + labelH/2}
	} else {
		labelAt = scene.Point{X: c.X + v.w/2 + reach + 4 + labelW/2, Y: c.Y}
	}

	// Orthogonal, stepped, or end-labeled loops use straight outward legs so
	// 90-degree themes stay crisp and cardinality labels sit cleanly outside the legs.
	if curve == curveOrthogonal || curve.isStepped() || hasEndLabel {
		var p1, p2 scene.Point
		if sideways {
			rail := c.Y + v.h/2 + reach
			p1 = scene.Point{X: startPt.X, Y: rail}
			p2 = scene.Point{X: endPt.X, Y: rail}
		} else {
			rail := c.X + v.w/2 + reach
			p1 = scene.Point{X: rail, Y: startPt.Y}
			p2 = scene.Point{X: rail, Y: endPt.Y}
		}
		axis := 1.0
		if sideways {
			axis = 0.0
		}
		route := []float64{
			startPt.X, startPt.Y, axis,
			p1.X, p1.Y, axis,
			p2.X, p2.Y, axis,
			endPt.X, endPt.Y, axis,
		}
		ep := routePath(route, curve, startTrim, endTrim, 0, 0, 0, 0)
		// For smooth end-labeled loops, keep the outer leg clear for labels.
		if curve == curveSmooth && hasEndLabel {
			// Replace wide turn with clean C1 U-loop keeping straight outward legs.
			ep = buildSmoothULoop(startPt, endPt, p1, p2, sideways, startTrim, endTrim)
		}
		return ep, labelAt
	}

	// Pure upstream smooth teardrop cubic Bézier loop.
	l := math.Hypot(reach, spread)
	if l == 0 {
		l = 1
	}
	var pStart, cp1, cp2, pEnd scene.Point
	var sdx, sdy, edx, edy float64
	if sideways {
		sdx, sdy = 0, -1
		edx, edy = -spread/l, -reach/l
		pStart = scene.Point{X: startPt.X, Y: startPt.Y + startTrim}
		pEnd = scene.Point{X: endPt.X - edx*endTrim, Y: endPt.Y - edy*endTrim}
		cp1 = scene.Point{X: c.X - spread*2, Y: c.Y + v.h/2 + reach}
		cp2 = scene.Point{X: c.X + spread*2, Y: c.Y + v.h/2 + reach}
	} else {
		sdx, sdy = -1, 0
		edx, edy = -reach/l, -spread/l
		pStart = scene.Point{X: startPt.X + startTrim, Y: startPt.Y}
		pEnd = scene.Point{X: endPt.X - edx*endTrim, Y: endPt.Y - edy*endTrim}
		cp1 = scene.Point{X: c.X + v.w/2 + reach, Y: c.Y - spread*2}
		cp2 = scene.Point{X: c.X + v.w/2 + reach, Y: c.Y + spread*2}
	}
	cmds := []scene.PathCmd{
		{Op: scene.PathMove, X: pStart.X, Y: pStart.Y},
		{Op: scene.PathCube, X1: cp1.X, Y1: cp1.Y, X2: cp2.X, Y2: cp2.Y, X: pEnd.X, Y: pEnd.Y},
	}
	return edgePath{
		cmds: cmds, hasCurve: true,
		sx: startPt.X, sy: startPt.Y, sdx: sdx, sdy: sdy,
		ex: endPt.X, ey: endPt.Y, edx: edx, edy: edy,
		startRun: reach, endRun: reach,
		startBendSide: 1, endBendSide: -1,
	}, labelAt
}

func buildSmoothULoop(startPt, endPt, p1, p2 scene.Point, sideways bool, startTrim, endTrim float64) edgePath {
	var ux, uy float64
	var run float64
	if sideways {
		ux, uy = 0, 1
		run = p1.Y - startPt.Y
	} else {
		ux, uy = 1, 0
		run = p1.X - startPt.X
	}
	r := min(10.0, run*0.25, distance(p1, p2)/2)
	s0 := scene.Point{X: startPt.X + ux*startTrim, Y: startPt.Y + uy*startTrim}
	e0 := scene.Point{X: endPt.X + ux*endTrim, Y: endPt.Y + uy*endTrim}
	var a1, a2, b1, b2 scene.Point
	if sideways {
		a1 = scene.Point{X: p1.X, Y: p1.Y - r}
		a2 = scene.Point{X: p1.X + r, Y: p1.Y}
		b1 = scene.Point{X: p2.X - r, Y: p2.Y}
		b2 = scene.Point{X: p2.X, Y: p2.Y - r}
	} else {
		a1 = scene.Point{X: p1.X - r, Y: p1.Y}
		a2 = scene.Point{X: p1.X, Y: p1.Y + r}
		b1 = scene.Point{X: p2.X, Y: p2.Y - r}
		b2 = scene.Point{X: p2.X - r, Y: p2.Y}
	}
	cmds := []scene.PathCmd{
		{Op: scene.PathMove, X: s0.X, Y: s0.Y},
		{Op: scene.PathLine, X: a1.X, Y: a1.Y},
		{Op: scene.PathQuad, X1: p1.X, Y1: p1.Y, X: a2.X, Y: a2.Y},
		{Op: scene.PathLine, X: b1.X, Y: b1.Y},
		{Op: scene.PathQuad, X1: p2.X, Y1: p2.Y, X: b2.X, Y: b2.Y},
		{Op: scene.PathLine, X: e0.X, Y: e0.Y},
	}
	bendS, bendE := 1.0, -1.0
	if sideways {
		bendS, bendE = -1.0, 1.0
	}
	return edgePath{
		cmds: cmds, hasCurve: true,
		sx: startPt.X, sy: startPt.Y, sdx: -ux, sdy: -uy,
		ex: endPt.X, ey: endPt.Y, edx: -ux, edy: -uy,
		startRun: run, endRun: run,
		startBendSide: bendS, endBendSide: bendE,
	}
}

// samplePath flattens vector path commands into polyline points using 8-step
// De Casteljau subdivision on quadratic and cubic curves.
func samplePath(cmds []scene.PathCmd) []scene.Point {
	const steps = 8
	var out []scene.Point
	var x, y float64
	for _, cmd := range cmds {
		switch cmd.Op {
		case scene.PathMove, scene.PathLine:
			x, y = cmd.X, cmd.Y
			out = append(out, scene.Point{X: x, Y: y})
		case scene.PathQuad:
			for i := 1; i <= steps; i++ {
				t := float64(i) / steps
				ax := x + (cmd.X1-x)*t
				ay := y + (cmd.Y1-y)*t
				bx := cmd.X1 + (cmd.X-cmd.X1)*t
				by := cmd.Y1 + (cmd.Y-cmd.Y1)*t
				out = append(out, scene.Point{X: ax + (bx-ax)*t, Y: ay + (by-ay)*t})
			}
			x, y = cmd.X, cmd.Y
		case scene.PathCube:
			for i := 1; i <= steps; i++ {
				t := float64(i) / steps
				ax := x + (cmd.X1-x)*t
				ay := y + (cmd.Y1-y)*t
				bx := cmd.X1 + (cmd.X2-cmd.X1)*t
				by := cmd.Y1 + (cmd.Y2-cmd.Y1)*t
				cx := cmd.X2 + (cmd.X-cmd.X2)*t
				cy := cmd.Y2 + (cmd.Y-cmd.Y2)*t
				ax += (bx - ax) * t
				ay += (by - ay) * t
				bx += (cx - bx) * t
				by += (cy - by) * t
				out = append(out, scene.Point{X: ax + (bx-ax)*t, Y: ay + (by-ay)*t})
			}
			x, y = cmd.X, cmd.Y
		}
	}
	return out
}

// polylinesCross reports whether two sampled edge polylines properly intersect
// away from shared endpoint fan zones.
func polylinesCross(a, b []scene.Point) bool {
	if len(a) < 2 || len(b) < 2 {
		return false
	}
	// Quick AABB check.
	aBox := polyBounds(a)
	bBox := polyBounds(b)
	if !aBox.intersects(bBox) {
		return false
	}
	const endClear = 10.0
	nearEnd := func(p scene.Point, pts []scene.Point) bool {
		return distance(p, pts[0]) < endClear || distance(p, pts[len(pts)-1]) < endClear
	}
	for i := 0; i+1 < len(a); i++ {
		p1, p2 := a[i], a[i+1]
		dx, dy := p2.X-p1.X, p2.Y-p1.Y
		for j := 0; j+1 < len(b); j++ {
			q1, q2 := b[j], b[j+1]
			if max(p1.X, p2.X) < min(q1.X, q2.X) || max(q1.X, q2.X) < min(p1.X, p2.X) ||
				max(p1.Y, p2.Y) < min(q1.Y, q2.Y) || max(q1.Y, q2.Y) < min(p1.Y, p2.Y) {
				continue
			}
			d1 := dx*(q1.Y-p1.Y) - dy*(q1.X-p1.X)
			d2 := dx*(q2.Y-p1.Y) - dy*(q2.X-p1.X)
			if (d1 > 0) == (d2 > 0) {
				continue
			}
			ex, ey := q2.X-q1.X, q2.Y-q1.Y
			d3 := ex*(p1.Y-q1.Y) - ey*(p1.X-q1.X)
			d4 := ex*(p2.Y-q1.Y) - ey*(p2.X-q1.X)
			if (d3 > 0) == (d4 > 0) || d3 == d4 {
				continue
			}
			t := d3 / (d3 - d4)
			hit := scene.Point{X: p1.X + t*dx, Y: p1.Y + t*dy}
			if nearEnd(hit, a) && nearEnd(hit, b) {
				continue
			}
			return true
		}
	}
	return false
}

func polyBounds(pts []scene.Point) frame {
	minX, minY := pts[0].X, pts[0].Y
	maxX, maxY := minX, minY
	for _, p := range pts[1:] {
		minX = min(minX, p.X)
		minY = min(minY, p.Y)
		maxX = max(maxX, p.X)
		maxY = max(maxY, p.Y)
	}
	return frame{x: minX, y: minY, w: maxX - minX, h: maxY - minY}
}

func distance(a, b scene.Point) float64 { return math.Hypot(b.X-a.X, b.Y-a.Y) }
