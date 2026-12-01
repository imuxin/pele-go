package graph

import (
	"cmp"
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

const (
	trackMargin = 25.0
	trackPitch  = 12.0
	labelPad    = 5.0
)

type localRoute struct {
	piece, from, to, minLen int
	fromGap, toGap          int
	fromU, toU, fromV, toV  float64
	railU                   float64
	labelU, labelV          float64
	fromLead, toLead        float64
	portRoom                float64
	loopOffset, loopReach   float64
	loopNumber              int
}

func (r localRoute) loop() bool         { return r.from == r.to }
func (r localRoute) crossesRanks() bool { return r.from >= 0 && r.to >= 0 && r.fromGap != r.toGap }
func (r localRoute) stub() bool         { return r.from < 0 || r.to < 0 }

func (l *layout) placeRanks(id int, items, pieces []int) (float64, float64) {
	d := l.levels[id].direction
	rootLanes := id == 0 && l.lanes != nil
	cells := make([]cell, len(items))
	index := make(map[int]int, len(items))
	for i, id := range items {
		index[id] = i
		b := l.vertices[id].frame
		breadth, length := d.size(b.w, b.h)
		cells[i] = cell{id: id, breadth: breadth, length: length}
		if rootLanes {
			cells[i].lane = l.vertices[id].laneSlot
			cells[i].laneEndpoint = l.vertices[id].laneEndpoint
		}
	}
	routes := make([]localRoute, len(pieces))
	for i, pi := range pieces {
		p := &l.pieces[pi]
		r := localRoute{piece: pi, from: -1, to: -1, minLen: p.minLen}
		if p.from != 0 {
			r.from = index[p.from]
		}
		if p.to != 0 {
			r.to = index[p.to]
		}
		if p.label.h > 0 {
			r.labelU, r.labelV = d.size(p.label.w+2*labelPad, p.label.h+2*labelPad)
		}
		var fromCross, toCross float64
		fromCross, r.fromLead = d.size(p.fromRoom.X, p.fromRoom.Y)
		toCross, r.toLead = d.size(p.toRoom.X, p.toRoom.Y)
		r.portRoom = max(fromCross, toCross)
		if r.portRoom > 0 {
			r.portRoom += 3
		}
		if r.loop() {
			r.loopReach = max(fromCross, toCross)
		}
		routes[i] = r
	}
	rows := makeRanks(cells, routes)
	ports := collectPorts(cells, routes)
	l.reservePortSpace(d, cells, ports)
	reserveLoops(cells, routes)
	var content, head, foot, minimumLength float64
	if rootLanes {
		content, head, foot, minimumLength = l.positionLanes(d, cells, rows)
	} else {
		if len(rows) == 0 {
			return 0, 0
		}
		content = positionAcross(cells, rows)
	}
	spreadPorts(cells, ports, content)
	breadth, length, shift := routeTracks(cells, rows, routes, content, head, foot)
	if rootLanes {
		length = max(length, minimumLength)
		l.placeLaneFrames(d, length, shift)
	}
	for _, c := range cells {
		v := &l.vertices[c.id]
		mid := d.point(c.u+shift, c.v, length)
		v.x, v.y = mid.X-v.w/2, mid.Y-v.h/2
	}
	for _, r := range routes {
		l.placeRoute(d, cells, r, length, shift)
		if rootLanes {
			l.bridgeLaneEndpoint(d, &l.pieces[r.piece])
		}
	}
	return d.size(breadth, length)
}

func reserveLoops(cells []cell, routes []localRoute) {
	var adjacent []float64
	for _, r := range routes {
		if r.loop() && r.loopReach > 0 {
			adjacent = make([]float64, len(cells))
			break
		}
	}
	if adjacent != nil {
		for _, r := range routes {
			if r.loop() || r.portRoom == 0 {
				continue
			}
			if r.from >= 0 {
				adjacent[r.from] = max(adjacent[r.from], r.portRoom)
			}
			if r.to >= 0 {
				adjacent[r.to] = max(adjacent[r.to], r.portRoom)
			}
		}
	}
	for i := range routes {
		r := &routes[i]
		if !r.loop() {
			continue
		}
		c := &cells[r.from]
		if r.loopReach > 0 {
			// A perpendicular port can have a label just beyond this loop's
			// leg. Leave enough straight run to put the loop label beside it.
			r.loopReach += adjacent[r.from]
		}
		r.loopOffset, r.loopNumber = c.loopSpace, c.loops
		r.loopReach = max(27, r.loopReach)
		c.loopSpace += r.loopReach + 7 + r.labelU
		c.loopDepth = max(c.loopDepth, r.labelV)
		c.loops++
	}
}

func positionAcross(cells []cell, rows []rankRow) float64 {
	var content float64
	for i := range rows {
		row := &rows[i]
		var u float64
		for _, id := range row.cells {
			c := &cells[id]
			c.u = u + c.breadth/2
			u += c.breadth + c.loopSpace + nodeGap
			row.depth = max(row.depth, c.length, c.loopDepth)
		}
		content = max(content, u-nodeGap)
	}
	for _, row := range rows {
		last := cells[row.cells[len(row.cells)-1]]
		shift := (content - last.u - last.breadth/2 - last.loopSpace) / 2
		for _, id := range row.cells {
			cells[id].u += shift
		}
	}
	return content
}

const portPitch = 12.0
const portSpan = .72

type portUse struct {
	toward   int // -1 for the outside rail
	position *float64
	room     float64
}

func collectPorts(cells []cell, routes []localRoute) [][2][]portUse {
	ports := make([][2][]portUse, len(cells))
	for i := range routes {
		r := &routes[i]
		if r.loop() {
			continue
		}
		add := func(id, other int, pos *float64, gap *int, forward bool) {
			if id < 0 {
				return
			}
			rank, toward := cells[id].rank, -1
			if other >= 0 {
				delta := cells[other].rank - rank
				forward = delta >= 0
				if delta >= -1 && delta <= 1 {
					toward = other
				}
			}
			side := 0
			if forward {
				side = 1
			}
			*gap = rank + side
			ports[id][side] = append(ports[id][side], portUse{toward: toward, position: pos, room: r.portRoom})
		}
		add(r.from, r.to, &r.fromU, &r.fromGap, true)
		add(r.to, r.from, &r.toU, &r.toGap, false)
	}
	return ports
}

func portGap(a, b portUse) float64 { return max(portPitch, a.room, b.room) }

// Reserve cross-flow room before centering the ranks. Parallel routes use the
// larger of their two label extents at both ends so their port spacing agrees.
func (l *layout) reservePortSpace(d direction, cells []cell, ports [][2][]portUse) {
	for i, sides := range ports {
		c := &cells[i]
		needed := c.breadth
		for _, side := range sides {
			if len(side) < 2 {
				continue
			}
			var extra float64
			for _, port := range side {
				extra += max(0, port.room-portPitch)
			}
			if extra == 0 {
				continue
			}
			// A port can increase the gap on each side of it. The final
			// order depends on the positions of the neighboring cells.
			span := portPitch*float64(len(side)-1) + 2*extra
			if len(side) == 2 {
				span = portGap(side[0], side[1])
			}
			needed = max(needed, span/portSpan)
		}
		if needed == c.breadth {
			continue
		}
		v := &l.vertices[c.id]
		c.breadth = needed
		if v.shape.elliptical() && v.shape != "ellipse" {
			c.length = needed
		}
		w, h := d.size(c.breadth, c.length)
		if c.id < len(l.levels) {
			inset := &l.levels[c.id].inset
			inset.X += (w - v.w) / 2
			inset.Y += (h - v.h) / 2
		}
		v.w, v.h = w, h
	}
}

func spreadPorts(cells []cell, ports [][2][]portUse, content float64) {
	target := func(p portUse) float64 {
		if p.toward < 0 {
			return content + nodeGap
		}
		return cells[p.toward].u
	}
	for i, sides := range ports {
		c := cells[i]
		for _, side := range sides {
			if len(side) == 0 {
				continue
			}
			slices.SortStableFunc(side, func(a, b portUse) int { return cmp.Compare(target(a), target(b)) })
			var span float64
			for k := 1; k < len(side); k++ {
				span += portGap(side[k-1], side[k])
			}
			scale := min(1, c.breadth*portSpan/max(1, span))
			at := c.u - span*scale/2
			*side[0].position = at
			for k := 1; k < len(side); k++ {
				at += portGap(side[k-1], side[k]) * scale
				*side[k].position = at
			}
		}
	}
}

func routeTracks(cells []cell, rows []rankRow, routes []localRoute, content, head, foot float64) (breadth, length, shift float64) {
	var rails []trackUse
	for i := range routes {
		r := &routes[i]
		if !r.stub() && !r.crossesRanks() {
			continue
		}
		a, b := r.fromGap, r.toGap
		if r.from < 0 {
			a = b
		}
		if r.to < 0 {
			b = a
		}
		rails = append(rails, trackUse{
			left: float64(min(a, b)), right: float64(max(a, b)),
			thickness: max(trackPitch, r.labelU+6), position: &r.railU,
		})
	}
	right := content
	if len(rails) > 0 {
		right = placeTracks(rails, content+10)
	}
	gaps := make([][]trackUse, len(rows)+1)
	clearance := make([][2]float64, len(gaps))
	reserve := func(id, gap int, lead float64) {
		if id < 0 || lead == 0 {
			return
		}
		side := 0
		if gap == cells[id].rank {
			side = 1
		}
		clearance[gap][side] = max(clearance[gap][side], lead)
	}
	left := 0.0
	add := func(gap int, a, b, labelU, labelV float64, at *float64) {
		middle := (a + b) / 2
		low, high := min(a, b, middle-labelU/2), max(a, b, middle+labelU/2)
		left, right = min(left, low), max(right, high)
		gaps[gap] = append(gaps[gap], trackUse{
			left: low - 5, right: high + 5, thickness: max(trackPitch, labelV+6), position: at,
		})
	}
	for i := range routes {
		r := &routes[i]
		if r.loop() {
			continue
		}
		reserve(r.from, r.fromGap, r.fromLead)
		reserve(r.to, r.toGap, r.toLead)
		switch {
		case r.from < 0:
			add(r.toGap, r.toU, r.railU, 0, r.labelV, &r.toV)
		case r.to < 0:
			add(r.fromGap, r.fromU, r.railU, 0, r.labelV, &r.fromV)
		case r.crossesRanks():
			add(r.fromGap, r.fromU, r.railU, 0, r.labelV, &r.fromV)
			add(r.toGap, r.railU, r.toU, 0, r.labelV, &r.toV)
		default:
			add(r.fromGap, r.fromU, r.toU, r.labelU, r.labelV, &r.fromV)
		}
	}
	v := head
	for i, gap := range gaps {
		middle := i > 0 && i < len(rows)
		if middle || len(gap) > 0 {
			before := max(trackMargin, clearance[i][0])
			after := max(trackMargin, clearance[i][1])
			if middle {
				// Empty ranks increase the gap without requiring placeholder cells.
				extra := 12 * float64(rows[i].key-rows[i-1].key-1)
				before += extra
				after += extra
			}
			v = placeTracks(gap, v+before) + after
		}
		if i == len(rows) {
			break
		}
		row := rows[i]
		for _, id := range row.cells {
			cells[id].v = v + row.depth/2
		}
		v += row.depth
	}
	return right - left, v + foot, -left
}

func (l *layout) placeRoute(d direction, cells []cell, r localRoute, length, shift float64) {
	p := &l.pieces[r.piece]
	point := func(u, v float64) scene.Point { return d.point(u+shift, v, length) }
	port := func(id int, u float64, gap int) scene.Point {
		c := cells[id]
		sign := -1.0
		if gap > c.rank {
			sign = 1
		}
		return point(u, c.v+sign*c.length/2)
	}
	var a, b scene.Point
	if r.from >= 0 {
		a = port(r.from, r.fromU, r.fromGap)
	}
	if r.to >= 0 {
		b = port(r.to, r.toU, r.toGap)
	}
	switch {
	case r.loop():
		c := cells[r.from]
		fraction := .18 + .17*float64(r.loopNumber+1)/float64(c.loops+1)
		u := c.u + c.breadth/2
		rail := u + r.loopOffset + r.loopReach + r.labelU/2
		end := c.v + c.length*fraction
		start := c.v - c.length*fraction
		p.points = []scene.Point{point(u, start), point(rail, start), point(rail, end), point(u, end)}
		p.labelAt = point(rail, c.v)
	case r.from < 0:
		p.points = []scene.Point{point(r.railU, r.toV), point(r.toU, r.toV), b}
		p.labelAt = p.points[0]
	case r.to < 0:
		p.points = []scene.Point{a, point(r.fromU, r.fromV), point(r.railU, r.fromV)}
		p.labelAt = p.points[2]
	case r.crossesRanks():
		p.points = []scene.Point{a, point(r.fromU, r.fromV), point(r.railU, r.fromV), point(r.railU, r.toV), point(r.toU, r.toV), b}
		p.labelAt = point(r.railU, (r.fromV+r.toV)/2)
	default:
		p.points = []scene.Point{a, point(r.fromU, r.fromV), point(r.toU, r.fromV), b}
		p.labelAt = point((r.fromU+r.toU)/2, r.fromV)
	}
	if p.from != 0 {
		p.points[0] = l.vertices[p.from].clip(p.points[0], p.points[1])
	}
	if p.to != 0 {
		n := len(p.points) - 1
		p.points[n] = l.vertices[p.to].clip(p.points[n], p.points[n-1])
	}
}

func distance(a, b scene.Point) float64 { return math.Hypot(b.X-a.X, b.Y-a.Y) }
