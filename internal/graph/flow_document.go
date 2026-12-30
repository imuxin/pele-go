package graph

import (
	"cmp"
	"math"
	"slices"
)

// cycleForks peels acyclic inputs before the DFS. Starting a loop at a fork
// lets parallel paths share one return edge instead of reversing each incoming
// path at a join. Acyclic graphs keep their original traversal order.
func cycleForks(nodes []lNode, start, out []int, edges []lEdge) []int {
	incoming := make([]int, len(start)-1)
	for _, i := range out {
		incoming[edges[i].head]++
	}
	pending := make([]int, 0, len(incoming))
	for i, n := range incoming {
		if n == 0 {
			pending = append(pending, i)
		}
	}
	for at := 0; at < len(pending); at++ {
		v := pending[at]
		for _, i := range out[start[v]:start[v+1]] {
			w := edges[i].head
			incoming[w]--
			if incoming[w] == 0 {
				pending = append(pending, w)
			}
		}
	}
	// With no acyclic entry, a terminal leaf should not rotate the loop.
	hasEntry := len(pending) > 0
	roots := pending[:0]
	for i, n := range incoming {
		if n == 0 || start[i+1]-start[i] < 2 {
			continue
		}
		// Cluster exit ports cannot lead back into the cycle. Counting
		// them as branches rotates simple feedback loops to their exit.
		paths := 0
		for _, k := range out[start[i]:start[i+1]] {
			w := edges[k].head
			if nodes[w].kind == kindNode && (start[w+1] > start[w] || hasEntry) {
				paths++
			}
		}
		if paths > 1 {
			roots = append(roots, i)
		}
	}
	if !slices.ContainsFunc(nodes, func(n lNode) bool { return n.kind == kindStartPort || n.kind == kindEndPort }) {
		slices.Reverse(roots)
	}
	return roots
}

// Start the crossing reducer with return paths outside the main flow,
// forward shortcuts beyond their intermediate nodes and group ports last.
func orderFlowTracks(order, starts []int, nodes []lNode, edges []lEdge, first, span []int, step int) {
	lane := make([]int8, len(order))
	for i, e := range edges {
		if first[i] < 0 || span[i] <= step {
			continue
		}
		side := int8(1)
		if nodes[e.head].kind != kindNode || nodes[e.tail].kind != kindNode {
			side = 2
		} else if e.reversed {
			side = -1
		}
		for d := first[i]; d < first[i]+span[i]-1; d++ {
			lane[d] = side
		}
	}
	for i, start := range starts[:len(starts)-1] {
		slices.SortStableFunc(order[start:starts[i+1]], func(a, b int) int { return cmp.Compare(lane[a], lane[b]) })
	}
}

// A port feeding a later rank can float far outside the cluster's contents.
// Keep its run straight in the common free corridor between its neighbours.
func alignFlowPorts(g *lGraph, xs []float64, edges []lEdge, first, span []int, opt layeredOptions) {
	for i, e := range edges {
		if first[i] < 0 || e.labelW != 0 {
			continue
		}
		target := xs[e.tail] + e.tailDx
		if g.kind[e.tail] != kindNode {
			target = xs[e.head] + e.headDx
		} else if g.kind[e.head] == kindNode {
			continue
		}
		lo, hi := math.Inf(-1), math.Inf(1)
		run := xs[first[i] : first[i]+span[i]-1]
		for k := range run {
			v := first[i] + k
			r := g.rank[v]
			at := g.layerStart[r] + g.pos[v]
			if at > g.layerStart[r] {
				left := g.order[at-1]
				lo = max(lo, xs[left]+halfRoom(g, opt, left)+halfRoom(g, opt, v))
			}
			if at+1 < g.layerStart[r+1] {
				right := g.order[at+1]
				hi = min(hi, xs[right]-halfRoom(g, opt, right)-halfRoom(g, opt, v))
			}
		}
		if lo <= hi {
			for k := range run {
				run[k] = min(max(lo, target), hi)
			}
		}
	}
}

// joinFlowInputs shares the final arrow of plain orthogonal inputs that
// already turn on the same track. Each branch keeps its own edge ID.
// Labelled, styled and cross-cluster connections keep independent ports.
func (l *layout) joinFlowInputs() {
	inputs := make(map[int][]*relation)
	for i := range l.relations {
		r := &l.relations[i]
		inputs[r.to] = append(inputs[r.to], r)
	}
	for id, group := range inputs {
		if len(group) < 2 || l.isGroup(id) {
			continue
		}
		l.joinTrack(id, group)
	}
}

func (l *layout) joinTrack(id int, group []*relation) {
	to := l.vertices[id]
	// Routes use (x,y,axis) triples. In a vertical layout the track
	// runs across x, in a horizontal one it runs across y.
	cross, along := 0, 1
	center := to.center().X
	if l.vertexDirection(id).horizontal {
		cross, along = 1, 0
		center = to.center().Y
	}
	var left, right *relation
	var track, tip float64
	for _, r := range group {
		p := r.route
		if !r.plainInput() || l.vertices[r.from].parent != to.parent || l.isGroup(r.from) {
			return
		}
		if len(p) == 6 && p[cross] == p[3+cross] {
			continue
		}
		if len(p) != 12 || p[cross] != p[3+cross] || p[3+along] != p[6+along] || p[6+cross] != p[9+cross] {
			return
		}
		if left == nil {
			left, right = r, r
			track, tip = p[3+along], p[9+along]
		} else if track != p[3+along] || tip != p[9+along] {
			return
		}
		if p[cross] < left.route[cross] {
			left = r
		}
		if p[cross] > right.route[cross] {
			right = r
		}
	}
	if left == nil || left.route[cross] >= center || right.route[cross] <= center {
		return
	}
	for _, r := range group {
		p := r.route
		if p[len(p)-3+along] != tip || (track-p[along])*(tip-track) <= 0 ||
			p[cross] < left.route[cross] || p[cross] > right.route[cross] {
			return
		}
	}
	// The outer arms meet in the centre. Paint the stem exactly once
	// and terminate any intermediate inputs on the shared bar.
	for _, r := range group {
		p := r.route
		switch r {
		case left:
			p[6+cross], p[9+cross] = center, center
			continue
		case right:
			p[6+cross] = center
			r.route = p[:9]
		default:
			p[3+along] = track
			r.route = p[:6]
		}
		r.end = noMarker
	}
}

func (r *relation) plainInput() bool {
	return !r.loop && r.curve == curveOrthogonal && r.start == noMarker && r.end == arrow &&
		r.label.h == 0 && r.startLabel.h == 0 && r.endLabel.h == 0 &&
		len(r.style.Dash) == 0 && r.style.Stroke == "" && r.style.Width == 0
}

// Only reconsider a join and its immediate upstream group. A lone input
// can be placed between two branches without disturbing other port orders.
func flowJoinLevels(levels []*cLevel, nodes []cNode, edges []cEdge) map[int]bool {
	var selected map[int]bool
	for _, level := range levels {
		if len(level.ports) != 1 || level.ports[0].out {
			continue
		}
		port := level.ports[0]
		inputs := 0
		for _, e := range level.edges {
			if e.b == port.inner {
				inputs++
			}
		}
		if inputs < 2 {
			continue
		}
		if selected == nil {
			selected = make(map[int]bool)
		}
		selected[level.id] = true
		if src := nodes[edges[port.e].src].parent; src >= 0 {
			selected[src] = true
		}
	}
	return selected
}

// Give a long incoming connector a place between the branches before
// crossing reduction. Move its waypoint at every rank, including labels.
func (g *lGraph) balanceFlowInputs(edges []lEdge, first, span []int, step int, external bool) {
	for i, e := range edges {
		if g.kind[e.tail] != kindStartPort || first[i] < 0 || span[i] <= step || g.predStart[e.head+1]-g.predStart[e.head] < 3 {
			continue
		}
		for d := first[i]; d < first[i]+span[i]-1; d++ {
			r := g.rank[d]
			row := g.order[g.layerStart[r]:g.layerStart[r+1]]
			at := g.pos[d]
			mid := (len(row) - 1) / 2
			if external {
				mid = len(row) - 1
			}
			if at < mid {
				copy(row[at:mid], row[at+1:mid+1])
			} else {
				copy(row[mid+1:at+1], row[mid:at])
			}
			row[mid] = d
			for i, v := range row {
				g.pos[v] = i
			}
		}
		for v := range g.real {
			g.centerBranch(v, step)
		}
		return
	}
}

// Put the continuing arm on the side closest to the shared destination.
// Only move independent siblings and move their labels in the same order.
func (g *lGraph) centerBranch(v, step int) {
	arms := g.succE[g.succStart[v]:g.succStart[v+1]]
	if len(arms) < 2 || g.kind[v] != kindNode {
		return
	}
	type arm struct{ first, child int }
	branches := make([]arm, len(arms))
	through := -1
	firstLo, firstHi, childLo, childHi := g.n, -1, g.n, -1
	for i, e := range arms {
		first := g.et[e]
		child := first
		if step == 2 {
			if !isDummy(g.kind[first]) || g.succStart[first] == g.succStart[first+1] {
				return
			}
			child = g.et[g.succE[g.succStart[first]]]
		}
		if g.kind[child] != kindNode || g.predStart[child+1]-g.predStart[child] != 1 {
			return
		}
		if g.succStart[child+1] != g.succStart[child] {
			if through >= 0 {
				return
			}
			through = i
		}
		if g.rank[first] != g.rank[v]+1 || g.rank[child] != g.rank[v]+step {
			return
		}
		branches[i] = arm{first, child}
		firstLo, firstHi = min(firstLo, g.pos[first]), max(firstHi, g.pos[first])
		childLo, childHi = min(childLo, g.pos[child]), max(childHi, g.pos[child])
	}
	if through < 0 || firstHi-firstLo+1 != len(arms) || childHi-childLo+1 != len(arms) {
		return
	}
	mid := 0
	if g.pos[v] == 0 && len(arms) > 2 {
		mid = len(arms) - 1
	}
	main := branches[through]
	copy(branches[through:], branches[through+1:])
	copy(branches[mid+1:], branches[mid:len(branches)-1])
	branches[mid] = main
	if mid > 0 && len(arms) <= 5 {
		slices.Reverse(branches[:mid])
	}
	if mid == 0 && g.pos[v] > 0 && len(arms) > 3 && len(arms) < 7 {
		next := branches[2]
		copy(branches[2:], branches[3:])
		branches[len(arms)-1] = next
	}
	a := g.layerStart[g.rank[v]+1] + firstLo
	b := g.layerStart[g.rank[v]+step] + childLo
	for i := range branches {
		arm := branches[i]
		g.order[a+i], g.order[b+i] = arm.first, arm.child
	}
}

// Reserve distinct ports before assigning tracks. A held port belongs to
// its parent cluster and must retain that exact coordinate.
func (g *lGraph) spreadDocumentExits(nodes []lNode, kinds []endKind) {
	for i, n := range nodes {
		if n.kind != kindNode || n.pin != 0 {
			continue
		}
		arms := g.succE[g.succStart[i]:g.succStart[i+1]]
		if len(arms) < 2 || slices.ContainsFunc(arms, func(e int) bool { return kinds[e] != endLeaves }) {
			continue
		}
		width := n.w
		if !n.decision {
			width = min(n.w, n.span)
			if width <= 0 {
				continue
			}
		}
		for k, e := range arms {
			g.efd[e] = width * (float64(k+1)/float64(len(arms)+1) - .5)
		}
	}
}

func hasSplitExits(levels []*cLevel) bool {
	for _, lv := range levels {
		if slices.ContainsFunc(lv.ports, func(p *portEdge) bool { return !p.out }) {
			continue
		}
		first := -1
		for _, p := range lv.ports {
			if first >= 0 && first != p.inner {
				return true
			}
			first = p.inner
		}
	}
	return false
}

// A group entry needs an inside lane. A simple return over one intermediate
// layer can use the outside edge opposite the terminal branch.
func (g *lGraph) rightReturn(edges []lEdge, step int) bool {
	if slices.Contains(g.kind, kindStartPort) {
		return true
	}
	if slices.Contains(g.kind, kindEndPort) {
		return false
	}
	return slices.ContainsFunc(edges, func(e lEdge) bool { return e.reversed && g.rank[e.tail]-g.rank[e.head] == 2*step })
}

// Separate a long input from the local return. Walk back along forward
// edges from the join, then place each waypoint between the local paths
// and the unrelated branches. Never move a label across its own branch.
func (g *lGraph) routeLoopInput(edges []lEdge, first, span []int) {
	for i, e := range edges {
		if g.kind[e.tail] != kindStartPort || first[i] < 0 || span[i] < 2 || g.predStart[e.head+1]-g.predStart[e.head] < 3 {
			continue
		}
		// Treat each incoming segment as local, a shortcut, the entry
		// itself, or part of the outer path. Exclude feedback dummies
		// before walking the predecessor lists.
		const (
			other = iota
			local
			shortcut
			outside
			entry
		)
		lane := make([]uint8, g.n)
		for j, b := range edges {
			if b.reversed && first[j] >= 0 {
				for x := first[j]; x < first[j]+span[j]-1; x++ {
					lane[x] = outside
				}
			}
		}
		for d := first[i]; d < first[i]+span[i]-1; d++ {
			lane[d] = entry
		}
		stack := []int{e.head}
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, p := range g.predE[g.predStart[v]:g.predStart[v+1]] {
				u := g.ef[p]
				if lane[u] == other {
					lane[u] = local
					stack = append(stack, u)
				}
			}
		}
		for j, b := range edges {
			if !b.reversed && first[j] >= 0 && b.head == e.head && g.kind[b.tail] == kindNode && g.succStart[b.tail+1]-g.succStart[b.tail] > 1 {
				for x := first[j]; x < first[j]+span[j]-1; x++ {
					lane[x] = shortcut
				}
			}
		}
		var buf []int
		for d := first[i]; d < first[i]+span[i]-1; d++ {
			row := g.band(g.rank[d])
			buf = buf[:0]
			for _, k := range []uint8{local, shortcut, entry, other, outside} {
				for _, x := range row {
					if lane[x] == k {
						buf = append(buf, x)
					}
				}
			}
			copy(row, buf)
		}
		return
	}
}

// A pair of independent inputs can exchange sides before the crossing
// sweep. Move any inline captions with them, never across a held port.
func (g *lGraph) orderPairedInputs(step int) {
	for r := 0; r+step <= g.maxRank; r++ {
		row := g.band(r)
		if len(row) != 2 || row[0] > row[1] || g.kind[row[0]] != kindNode || g.kind[row[1]] != kindNode {
			continue
		}
		a, b := row[0], row[1]
		for range step {
			if g.succStart[a+1]-g.succStart[a] != 1 || g.succStart[b+1]-g.succStart[b] != 1 {
				break
			}
			a, b = g.et[g.succE[g.succStart[a]]], g.et[g.succE[g.succStart[b]]]
		}
		if a != b || g.kind[a] != kindNode || g.rank[a] != r+step || g.predStart[a+1]-g.predStart[a] != 2 {
			continue
		}
		if g.succStart[a+1]-g.succStart[a] >= 2 && g.kind[g.et[g.succE[g.succStart[a]]]] == kindEndPort {
			continue
		}
		if step == 2 {
			next := g.band(r + 1)
			if len(next) != 2 || !isDummy(g.kind[next[0]]) || !isDummy(g.kind[next[1]]) {
				continue
			}
			next[0], next[1] = g.et[g.succE[g.succStart[row[1]]]], g.et[g.succE[g.succStart[row[0]]]]
		}
		row[0], row[1] = row[1], row[0]
	}
}

// Spread a large bundle before it crosses the frame, then fan it back out
// toward the destination nodes. Never compress past the nearest neighbour.
func (g *lGraph) spaceBoundaryPorts(xs []float64, empty []uint8, opt layeredOptions) {
	inputs := g.band(0)
	if len(inputs) >= 4 && !slices.ContainsFunc(inputs, func(v int) bool { return g.kind[v] != kindStartPort }) {
		shift := opt.nodeSep
		for i := 1; i < len(inputs); i++ {
			shift = min(shift, max(0, (xs[inputs[i]]-xs[inputs[i-1]])/3))
		}
		for i, v := range inputs {
			offset := float64(i) - float64(len(inputs)-1)/2
			xs[v] -= math.Copysign(max(0, math.Abs(offset)-.5)*shift, offset)
		}
	}
	outputs := g.band(g.maxRank)
	if len(outputs) < 8 {
		return
	}
	src := -1
	for _, p := range outputs {
		if g.kind[p] != kindEndPort || g.predStart[p+1]-g.predStart[p] != 1 {
			return
		}
		v := g.ef[follow(g, empty, g.predE[g.predStart[p]], 0)]
		if src >= 0 && v != src {
			return
		}
		src = v
	}
	pitch := max(trackPitch, g.w[src]/float64(len(outputs)+1))
	for i, v := range outputs {
		xs[v] = xs[src] + (float64(i)-float64(len(outputs)-1)/2)*pitch
	}
}

// Align the captions of parallel group-to-group edges with the destination
// ports only if every label fits and the ordering remains monotone.
func (g *lGraph) alignBoundaryLabels(xs []float64) {
	for r := 1; r < g.maxRank; r++ {
		row := g.band(r)
		if len(row) < 2 {
			continue
		}
		a, b := -1, -1
		end := math.Inf(-1)
		fits := true
		for _, v := range row {
			if g.kind[v] != kindLabel || g.predStart[v+1]-g.predStart[v] != 1 || g.succStart[v+1]-g.succStart[v] != 1 {
				fits = false
				break
			}
			e, f := g.predE[g.predStart[v]], g.succE[g.succStart[v]]
			src, dst := g.ef[e], g.et[f]
			x := xs[dst] + g.etd[f]
			if src >= g.real || dst >= g.real || (a >= 0 && (src != a || dst != b)) || x-g.w[v]/2 < end {
				fits = false
				break
			}
			a, b, end = src, dst, x+g.w[v]/2+2
		}
		if fits {
			for _, v := range row {
				f := g.succE[g.succStart[v]]
				xs[v] = xs[b] + g.etd[f]
			}
		}
	}
}

// Separate a return from any forward edge at the fork it leaves.
func (g *lGraph) spreadReturns(nodes []lNode, edges []lEdge, kinds []endKind) {
	for _, e := range edges {
		if !e.reversed {
			continue
		}
		v := e.tail
		n := nodes[v]
		arms := g.predE[g.predStart[v]:g.predStart[v+1]]
		if n.kind != kindNode || n.pin != 0 || len(arms) != 2 || slices.ContainsFunc(arms, func(k int) bool { return kinds[k] == endHeld }) {
			continue
		}
		for i, k := range arms {
			g.etd[k] = n.w * (float64(i+1)/3 - .5)
		}
	}
}
