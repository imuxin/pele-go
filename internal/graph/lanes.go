package graph

import (
	"cmp"
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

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
			l.vertices = append(l.vertices, vertex{
				frame:        frame{w: 16, h: 16},
				laneSlot:     slot,
				laneEndpoint: id,
				seq:          len(l.vertices),
			})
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

// placeSwimlanes lays out nested subgraphs inside lanes via compoundLayout,
// then ranks and aligns all lane items across shared root ranks so every lane
// spans the full length of the diagram.
func (l *layout) placeSwimlanes(opt layeredOptions) {
	d := l.levels[0].direction
	rootItems := l.levels[0].children
	if len(rootItems) == 0 {
		return
	}

	// Map every vertex inside a nested group to its top-level root item.
	rootOf := make([]int, len(l.vertices))
	for _, item := range rootItems {
		rootOf[item] = item
	}
	for _, id := range l.order[1:] {
		if l.isLane(id) {
			continue
		}
		for _, child := range l.levels[id].children {
			rootOf[child] = rootOf[id]
		}
	}

	// Lay out any nested groups inside lanes first so their sizes and internal
	// vertex positions are ready.
	nestedRoutes := make(map[int][]int)
	for _, item := range rootItems {
		if !l.isGroup(item) {
			continue
		}
		comp := l.subtreeComponent(item)
		w, h := l.placeComponent(comp, opt)
		l.vertices[item].w, l.vertices[item].h = w, h
		nestedRoutes[item] = comp.vertices
	}

	// Build root-level lNodes and lEdges using the shared Sugiyama ranker.
	itemIndex := make(map[int]int, len(rootItems))
	lnodes := make([]lNode, len(rootItems))
	laneOf := make([]int, len(rootItems))
	laneParent := make([]int, len(l.lanes))
	for i := range laneParent {
		laneParent[i] = -1
	}
	for i, vid := range rootItems {
		itemIndex[vid] = i
		v := l.vertices[vid]
		breadth, length := d.size(v.w, v.h)
		ln := makeLNode(breadth, length, kindNode)
		if !l.isGroup(vid) && v.laneEndpoint == 0 {
			ln.span = v.shape.span(v.w, v.h, d.horizontal)
		} else {
			ln.span = max(0, breadth-2*v.padX)
		}
		lnodes[i] = ln
		laneOf[i] = v.laneSlot
	}

	var ledges []lEdge
	var relForEdge []int
	for ri, r := range l.relations {
		a, b := rootOf[r.from], rootOf[r.to]
		if a == 0 || b == 0 || a == b {
			continue
		}
		ia, okA := itemIndex[a]
		ib, okB := itemIndex[b]
		if !okA || !okB {
			continue
		}
		lw, lh := 0.0, 0.0
		if r.label.h > 0 {
			lw, lh = d.size(r.label.w+12, r.label.h+4)
		}
		le := makeLEdge(ia, ib, r.minLen, lw, lh)
		ledges = append(ledges, le)
		relForEdge = append(relForEdge, ri)
	}

	orient(lnodes, ledges, 0)
	rankSwimlaneRoots(lnodes, ledges)

	maxRank := 0
	for i := range lnodes {
		if lnodes[i].rank > maxRank {
			maxRank = lnodes[i].rank
		}
	}
	// Group root items by rank, ordered by lane slot (and laneEndpoint last in its lane).
	rows := make([][]int, maxRank+1)
	for i := range lnodes {
		rows[lnodes[i].rank] = append(rows[lnodes[i].rank], i)
	}
	for r := range rows {
		slices.SortStableFunc(rows[r], func(a, b int) int {
			va, vb := l.vertices[rootItems[a]], l.vertices[rootItems[b]]
			if va.laneSlot != vb.laneSlot {
				return cmp.Compare(va.laneSlot, vb.laneSlot)
			}
			return cmp.Compare(va.laneEndpoint, vb.laneEndpoint)
		})
	}

	// Position each lane band across the flow so items stay strictly inside
	// their own lane and every lane shares equal flow length.
	for i := range l.lanes {
		l.lanes[i].contentW = 0
	}
	rowDepth := make([]float64, maxRank+1)
	cellU := make([]float64, len(rootItems))
	type laneRun struct {
		lane  int
		items []int
		endU  float64
	}
	var runs []laneRun
	for r, row := range rows {
		for start := 0; start < len(row); {
			slot := laneOf[row[start]]
			end := start
			u := 0.0
			for end < len(row) && laneOf[row[end]] == slot {
				idx := row[end]
				cellU[idx] = u + lnodes[idx].w/2
				u += lnodes[idx].w + opt.nodeSep
				rowDepth[r] = max(rowDepth[r], lnodes[idx].h)
				end++
			}
			runW := u - opt.nodeSep
			l.lanes[slot].contentW = max(l.lanes[slot].contentW, runW)
			runs = append(runs, laneRun{lane: slot, items: row[start:end], endU: runW})
			start = end
		}
	}

	lanePad := tintedGroupPad
	if l.opts.HeaderClusters() {
		lanePad = headerGroupPad
	}
	var breadth, minimumLength float64
	head, foot := lanePad, lanePad
	for i := range l.lanes {
		ln := &l.lanes[i]
		ln.start, ln.contentStart, ln.breadth = breadth, breadth, ln.contentW
		if ln.group != 0 {
			title := l.vertices[ln.group].title
			before := lanePad
			ln.contentW = max(ln.contentW, 28)
			header := 0.0
			if title.h > 0 {
				header = title.h + 14
			}
			if d.horizontal {
				before += header
				minimumLength = max(minimumLength, title.w+2*lanePad)
			} else {
				ln.contentW = max(ln.contentW, title.w)
				if d.reverse {
					foot = max(foot, lanePad+header)
				} else {
					head = max(head, lanePad+header)
				}
			}
			ln.contentStart += before
			ln.breadth = before + ln.contentW + lanePad
		}
		breadth += ln.breadth + opt.nodeSep
	}
	if len(l.lanes) > 0 {
		breadth -= opt.nodeSep
	}
	for _, run := range runs {
		ln := l.lanes[run.lane]
		shift := ln.contentStart + (ln.contentW-run.endU)/2
		for _, idx := range run.items {
			cellU[idx] += shift
		}
	}

	// Compute vertical bands with track spacing across rank gaps.
	bandTop := make([]float64, maxRank+1)
	bandBottom := make([]float64, maxRank+1)
	pieces := &lPieces{}
	edgePiece := make([]int, len(ledges))
	for i := range edgePiece {
		edgePiece[i] = -1
	}
	for ei, le := range ledges {
		a, b := le.tail, le.head
		if le.reversed {
			a, b = b, a
		}
		edgePiece[ei] = len(pieces.from)
		pieces.from = append(pieces.from, cellU[a])
		pieces.to = append(pieces.to, cellU[b])
		pieces.rank = append(pieces.rank, lnodes[a].rank)
		pieces.lower = append(pieces.lower, -1)
	}
	pieces.wide = make([]uint8, len(pieces.from))
	room := make([]float64, maxRank+1)
	for r := range maxRank {
		room[r] = opt.rankSep
	}
	for k := range pieces.from {
		if math.Abs(pieces.from[k]-pieces.to[k]) > levelWide*room[pieces.rank[k]] {
			pieces.wide[k] = 1
		}
	}
	trackCount := make([]int, maxRank+1)
	tall := make([]float64, maxRank+1)
	assignTracks(pieces, trackCount, !opt.tracks, room, tall)

	margin, leastPitch, mostPitch := levelMargin, levelPitch, levelPitch
	if opt.tracks {
		margin, leastPitch, mostPitch = trackMargin, trackPitch, trackSpread
	}
	gapUnder := make([]float64, maxRank+1)
	for r := range maxRank {
		gapUnder[r] = opt.rankSep
		if trackCount[r] > 0 {
			gapUnder[r] = max(gapUnder[r], 2*margin+float64(trackCount[r]-1)*leastPitch)
		} else if tall[r] > 0 {
			gapUnder[r] = max(gapUnder[r], min(maxGapMult*opt.rankSep, tall[r]))
		}
	}
	vPos := head
	for r := 0; r <= maxRank; r++ {
		bandTop[r] = vPos
		bandBottom[r] = vPos + rowDepth[r]
		vPos += rowDepth[r]
		if r < maxRank {
			vPos += gapUnder[r]
		}
	}
	length := max(vPos+foot, minimumLength)

	for i, vid := range rootItems {
		r := lnodes[i].rank
		cv := (bandTop[r] + bandBottom[r]) / 2
		mid := d.point(cellU[i], cv, length)
		v := &l.vertices[vid]
		oldX, oldY := v.x, v.y
		v.x, v.y = mid.X-v.w/2, mid.Y-v.h/2
		if members, ok := nestedRoutes[vid]; ok {
			dx, dy := v.x-oldX, v.y-oldY
			for _, mvid := range members {
				if mvid == vid {
					continue
				}
				l.vertices[mvid].x += dx
				l.vertices[mvid].y += dy
			}
			for ri := range l.relations {
				rel := &l.relations[ri]
				if rootOf[rel.from] == vid && rootOf[rel.to] == vid {
					for k := 0; k < len(rel.route); k += 3 {
						rel.route[k] += dx
						rel.route[k+1] += dy
					}
					rel.labelAt.X += dx
					rel.labelAt.Y += dy
				}
			}
		}
	}

	// Place top-level lane frames with equal length along the flow.
	for _, ln := range l.lanes {
		if ln.group == 0 {
			continue
		}
		w, h := d.size(ln.breadth, length)
		mid := d.point(ln.start+ln.breadth/2, length/2, length)
		l.vertices[ln.group].frame = frame{x: mid.X - w/2, y: mid.Y - h/2, w: w, h: h}
	}

	axis := 0.0
	if d.horizontal {
		axis = 1.0
	}
	trackY := func(pieceIdx int) float64 {
		r := pieces.rank[pieceIdx]
		top := bandBottom[r]
		bottom := bandTop[min(maxRank, r+1)]
		cnt := pieces.levels[pieceIdx]
		if opt.tracks {
			cnt = trackCount[r]
		}
		pitch := 0.0
		if cnt > 1 {
			pitch = min(mostPitch, max(0, bottom-top-2*margin)/float64(cnt-1))
		}
		return (top+bottom)/2 + (float64(pieces.track[pieceIdx])-float64(cnt-1)/2)*pitch
	}

	// Route each cross-lane / root-lane relation into (x, y, axis) triples.
	for ei, le := range ledges {
		ri := relForEdge[ei]
		rel := &l.relations[ri]
		aIdx, bIdx := le.tail, le.head
		if le.reversed {
			aIdx, bIdx = bIdx, aIdx
		}
		aRank, bRank := lnodes[aIdx].rank, lnodes[bIdx].rank
		au := cellU[aIdx]
		bu := cellU[bIdx]
		av := (bandTop[aRank]+bandBottom[aRank])/2 + lnodes[aIdx].h/2
		bv := (bandTop[bRank]+bandBottom[bRank])/2 - lnodes[bIdx].h/2

		// If the true endpoint is inside a nested group, aim for its real position.
		fromVert := l.vertices[rel.from]
		toVert := l.vertices[rel.to]
		if rel.from != rootItems[le.tail] {
			c := fromVert.center()
			if d.horizontal {
				au = c.Y
			} else {
				au = c.X
			}
		}
		if rel.to != rootItems[le.head] {
			c := toVert.center()
			if d.horizontal {
				bu = c.Y
			} else {
				bu = c.X
			}
		}

		ptsUV := [][2]float64{{au, av}}
		if k := edgePiece[ei]; k >= 0 && pieces.track[k] >= 0 && (opt.tracks || pieces.wide[k] == 1) {
			ty := trackY(k)
			ptsUV = append(ptsUV, [2]float64{au, ty}, [2]float64{bu, ty})
		}
		ptsUV = append(ptsUV, [2]float64{bu, bv})
		if le.reversed {
			slices.Reverse(ptsUV)
		}
		route := make([]float64, 0, len(ptsUV)*3+6)
		for _, uv := range ptsUV {
			p := d.point(uv[0], uv[1], length)
			route = append(route, p.X, p.Y, axis)
		}
		// Bridge synthetic lane endpoints onto the lane's actual outer border,
		// and bridge nested endpoints directly to the real inner node border.
		if group := l.vertices[rel.from].laneEndpoint; group != 0 {
			b := l.vertices[group].frame
			side := 1
			if d.horizontal {
				side = 2
			}
			border := onFrameSide(b, scene.Point{X: route[0], Y: route[1]}, side)
			route = append([]float64{border.X, border.Y, axis}, route...)
		} else if rel.from != rootItems[le.tail] {
			p := connectToInnerNode(fromVert, scene.Point{X: route[0], Y: route[1]}, d)
			route = append([]float64{p.X, p.Y, axis}, route...)
		}
		if group := l.vertices[rel.to].laneEndpoint; group != 0 {
			b := l.vertices[group].frame
			side := 1
			if d.horizontal {
				side = 2
			}
			last := len(route) - 3
			border := onFrameSide(b, scene.Point{X: route[last], Y: route[last+1]}, side)
			route = append(route, border.X, border.Y, axis)
		} else if rel.to != rootItems[le.head] {
			last := len(route) - 3
			p := connectToInnerNode(toVert, scene.Point{X: route[last], Y: route[last+1]}, d)
			route = append(route, p.X, p.Y, axis)
		}
		rel.route = route
		if rel.label.h > 0 && len(route) >= 6 {
			mid := (len(route) / 3) / 2 * 3
			rel.labelAt = scene.Point{X: route[mid], Y: route[mid+1]}
		}
	}

	l.width, l.height = d.size(breadth, length)
}

func (l *layout) subtreeComponent(rootGroup int) graphComponent {
	var verts []int
	inSet := make(map[int]bool)
	queue := []int{rootGroup}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		verts = append(verts, cur)
		inSet[cur] = true
		if cur < len(l.levels) {
			queue = append(queue, l.levels[cur].children...)
		}
	}
	var rels []int
	for ri, r := range l.relations {
		if inSet[r.from] && inSet[r.to] {
			rels = append(rels, ri)
		}
	}
	return graphComponent{vertices: verts, relations: rels}
}

func rankSwimlaneRoots(nodes []lNode, edges []lEdge) {
	n := len(nodes)
	out := make([][]lEdge, n)
	indeg := make([]int, n)
	for _, e := range edges {
		a, b := e.tail, e.head
		if e.reversed {
			a, b = b, a
		}
		out[a] = append(out[a], lEdge{tail: a, head: b, minlen: max(1, e.minlen)})
		indeg[b]++
	}
	queue := make([]int, 0, n)
	for i := range n {
		if indeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	for q := 0; q < len(queue); q++ {
		v := queue[q]
		for _, e := range out[v] {
			if nodes[v].rank+e.minlen > nodes[e.head].rank {
				nodes[e.head].rank = nodes[v].rank + e.minlen
			}
			indeg[e.head]--
			if indeg[e.head] == 0 {
				queue = append(queue, e.head)
			}
		}
	}
}

func onFrameSide(b frame, p scene.Point, side int) scene.Point {
	p.X = min(b.x+b.w, max(b.x, p.X))
	p.Y = min(b.y+b.h, max(b.y, p.Y))
	switch side {
	case 0:
		p.Y = b.y
	case 1:
		p.X = b.x + b.w
	case 2:
		p.Y = b.y + b.h
	case 3:
		p.X = b.x
	}
	return p
}

func connectToInnerNode(v vertex, outer scene.Point, d direction) scene.Point {
	c := v.center()
	if d.horizontal {
		if outer.X < c.X {
			return scene.Point{X: v.x, Y: c.Y}
		}
		return scene.Point{X: v.x + v.w, Y: c.Y}
	}
	if outer.Y < c.Y {
		return scene.Point{X: c.X, Y: v.y}
	}
	return scene.Point{X: c.X, Y: v.y + v.h}
}
