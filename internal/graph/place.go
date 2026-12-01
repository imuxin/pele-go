package graph

import "github.com/imuxin/pele-go/scene"

func (l *layout) place() {
	for i := len(l.order) - 1; i > 0; i-- {
		id := l.order[i]
		if l.isLane(id) {
			continue
		}
		level := &l.levels[id]
		level.width, level.height = l.placeRanks(id, level.children, level.pieces)
		v := &l.vertices[id]
		top := groupPad
		if v.title.h > 0 {
			top += v.title.h + 8
		}
		v.w = max(level.width, v.title.w, 28) + 2*groupPad
		v.h = max(level.height, 12) + top + groupPad
		level.inset = scene.Point{X: (v.w - level.width) / 2, Y: top}
	}
	root := &l.levels[0]
	root.width, root.height = l.placeRanks(0, root.children, root.pieces)
	if l.lanes == nil && l.opts.MaxWidth > 0 && root.width+2*l.opts.Padding > l.opts.MaxWidth {
		l.wrapComponents()
	}
	for _, id := range l.order {
		level := &l.levels[id]
		for _, child := range level.children {
			v := &l.vertices[child]
			v.x += level.origin.X
			v.y += level.origin.Y
			if child < len(l.levels) {
				inner := &l.levels[child]
				inner.origin = translated(inner.inset, scene.Point{X: v.x, Y: v.y})
			}
		}
		for _, pi := range level.pieces {
			p := &l.pieces[pi]
			for i, point := range p.points {
				p.points[i] = translated(point, level.origin)
			}
			p.labelAt = translated(p.labelAt, level.origin)
		}
	}
}

type component struct {
	items, pieces []int
}

// Wrap disconnected root components without changing directions inside them.
func (l *layout) wrapComponents() {
	root := &l.levels[0]
	parents := make(map[int]int, len(root.children))
	for _, id := range root.children {
		parents[id] = id
	}
	find := func(id int) int {
		for id != parents[id] {
			parents[id] = parents[parents[id]]
			id = parents[id]
		}
		return id
	}
	for _, pi := range root.pieces {
		p := l.pieces[pi]
		a, b := find(p.from), find(p.to)
		parents[max(a, b)] = min(a, b)
	}
	indices := make(map[int]int)
	var components []component
	for _, id := range root.children {
		rep := find(id)
		index, ok := indices[rep]
		if !ok {
			index = len(components)
			indices[rep] = index
			components = append(components, component{})
		}
		components[index].items = append(components[index].items, id)
	}
	if len(components) < 2 {
		return
	}
	for _, pi := range root.pieces {
		index := indices[find(l.pieces[pi].from)]
		components[index].pieces = append(components[index].pieces, pi)
	}
	limit := l.opts.MaxWidth - 2*l.opts.Padding
	var x, y, rowHeight, width float64
	for _, component := range components {
		w, h := l.placeRanks(0, component.items, component.pieces)
		if x > 0 && x+w > limit {
			x, y, rowHeight = 0, y+rowHeight+nodeGap, 0
		}
		offset := scene.Point{X: x, Y: y}
		for _, id := range component.items {
			l.vertices[id].x += x
			l.vertices[id].y += y
		}
		for _, pi := range component.pieces {
			p := &l.pieces[pi]
			for i, point := range p.points {
				p.points[i] = translated(point, offset)
			}
			p.labelAt = translated(p.labelAt, offset)
		}
		width = max(width, x+w)
		rowHeight = max(rowHeight, h)
		x += w + nodeGap
	}
	root.width, root.height = width, y+rowHeight
}
