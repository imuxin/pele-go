package graph

import "github.com/imuxin/pele-go/scene"

type lane struct {
	group                  int
	start, breadth         float64
	contentStart, contentW float64
}

func (l *layout) isLane(id int) bool {
	return len(l.lanes) > 0 && l.lanes[l.vertices[id].laneSlot].group == id
}

// Children of top-level lanes share the root ranks. The lane frame stays in
// the drawing hierarchy. An edge naming a lane uses a port beside its cells.
func (l *layout) collectLanes(edges []Edge, ids map[string]int) map[int]int {
	root := &l.levels[0]
	if len(l.levels) == 1 {
		return nil
	}
	used := make(map[int]bool)
	for _, e := range edges {
		for _, id := range []int{ids[e.From], ids[e.To]} {
			if id > 0 && id < len(l.levels) && l.vertices[id].parent == 0 {
				used[id] = true
			}
		}
	}
	endpoints := make(map[int]int, len(used))
	var items, ungrouped []int
	for _, id := range root.children {
		if id >= len(l.levels) {
			ungrouped = append(ungrouped, id)
			continue
		}
		slot := len(l.lanes)
		l.lanes = append(l.lanes, lane{group: id})
		l.vertices[id].laneSlot = slot
		for _, child := range l.levels[id].children {
			v := &l.vertices[child]
			v.parent, v.laneSlot = 0, slot
			items = append(items, child)
		}
		l.levels[id].children = nil
		if used[id] {
			port := len(l.vertices)
			l.vertices = append(l.vertices, vertex{frame: frame{w: 16, h: 16}, laneSlot: slot, laneEndpoint: id})
			endpoints[id] = port
			items = append(items, port)
		}
	}
	if len(ungrouped) > 0 {
		slot := len(l.lanes)
		l.lanes = append(l.lanes, lane{})
		for _, id := range ungrouped {
			l.vertices[id].laneSlot = slot
		}
	}
	root.children = append(items, ungrouped...)
	for _, id := range l.order {
		for _, child := range l.levels[id].children {
			l.vertices[child].depth = l.vertices[id].depth + 1
		}
	}
	return endpoints
}

func (l *layout) positionLanes(d direction, cells []cell, rows []rankRow) (breadth, head, foot, minimumLength float64) {
	// The rank order keeps each lane's run contiguous. Scan the runs rather
	// than reserving a cell for every lane in every rank.
	var runs [][]int
	for i := range rows {
		row := &rows[i]
		for start := 0; start < len(row.cells); {
			slot := cells[row.cells[start]].lane
			end := start
			var u float64
			for end < len(row.cells) && cells[row.cells[end]].lane == slot {
				c := &cells[row.cells[end]]
				c.u = u + c.breadth/2
				u += c.breadth + c.loopSpace + nodeGap
				row.depth = max(row.depth, c.length, c.loopDepth)
				end++
			}
			l.lanes[slot].contentW = max(l.lanes[slot].contentW, u-nodeGap)
			runs = append(runs, row.cells[start:end])
			start = end
		}
	}
	head, foot = groupPad, groupPad
	for i := range l.lanes {
		lane := &l.lanes[i]
		lane.start, lane.contentStart, lane.breadth = breadth, breadth, lane.contentW
		if lane.group != 0 {
			title := l.vertices[lane.group].title
			before := groupPad
			lane.contentW = max(lane.contentW, 28)
			header := 0.0
			if title.h > 0 {
				header = title.h + 8
			}
			if d.horizontal {
				before += header
				minimumLength = max(minimumLength, title.w+2*groupPad)
			} else {
				lane.contentW = max(lane.contentW, title.w)
				if d.reverse {
					foot = max(foot, groupPad+header)
				} else {
					head = max(head, groupPad+header)
				}
			}
			lane.contentStart += before
			lane.breadth = before + lane.contentW + groupPad
		}
		breadth += lane.breadth + nodeGap
	}
	for _, run := range runs {
		last := cells[run[len(run)-1]]
		lane := l.lanes[last.lane]
		shift := lane.contentStart + (lane.contentW-last.u-last.breadth/2-last.loopSpace)/2
		for _, id := range run {
			cells[id].u += shift
		}
	}
	return breadth - nodeGap, head, foot, minimumLength
}

func (l *layout) placeLaneFrames(d direction, length, shift float64) {
	for _, lane := range l.lanes {
		if lane.group == 0 {
			continue
		}
		w, h := d.size(lane.breadth, length)
		mid := d.point(lane.start+lane.breadth/2+shift, length/2, length)
		l.vertices[lane.group].frame = frame{x: mid.X - w/2, y: mid.Y - h/2, w: w, h: h}
	}
}

func (l *layout) bridgeLaneEndpoint(d direction, p *piece) {
	// Lane ports are the last cells across a lane, leaving the way to the
	// outer side of the frame clear of all other cells in that rank.
	port := func(group int, from scene.Point) scene.Point {
		b := l.vertices[group].frame
		if d.horizontal {
			return b.onSide(from, 2)
		}
		return b.onSide(from, 1)
	}
	loop := p.from == p.to
	if group := l.vertices[p.from].laneEndpoint; group != 0 {
		border := port(group, p.points[0])
		if loop {
			p.points[0] = border
		} else {
			p.points = append([]scene.Point{border}, p.points...)
		}
	}
	if group := l.vertices[p.to].laneEndpoint; group != 0 {
		last := len(p.points) - 1
		border := port(group, p.points[last])
		if loop {
			p.points[last] = border
		} else {
			p.points = append(p.points, border)
		}
	}
}
