package graph

import (
	"cmp"
	"math"
	"slices"
)

const maxSweeps = 24

// orient reverses DFS back edges for ranking only. Routing restores the original direction.
func orient(nodes []lNode, edges []lEdge, style DocumentStyle) {
	n := len(nodes)
	m := len(edges)
	start := make([]int, n+1)
	for i := range m {
		e := &edges[i]
		e.reversed = nodes[e.head].kind == kindStartPort || nodes[e.tail].kind == kindEndPort
		if !e.reversed {
			start[e.tail+1]++
		}
	}
	for i := range n {
		start[i+1] += start[i]
	}
	out := make([]int, start[n])
	fill := slices.Clone(start[:n])
	for i := range m {
		if !edges[i].reversed {
			out[fill[edges[i].tail]] = i
			fill[edges[i].tail]++
		}
	}
	state := make([]uint8, n)
	cursor := fill
	copy(cursor, start)
	stack := make([]int, 0, n)
	visit := func(root int) {
		if state[root] != 0 {
			return
		}
		stack = append(stack, root)
		state[root] = 1
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			if cursor[v] < start[v+1] {
				e := &edges[out[cursor[v]]]
				cursor[v]++
				w := e.head
				if state[w] == 1 {
					e.reversed = true
				} else if state[w] == 0 {
					state[w] = 1
					stack = append(stack, w)
				}
			} else {
				state[v] = 2
				stack = stack[:len(stack)-1]
			}
		}
	}
	// Start a reciprocal pair at the later endpoint so its incoming
	// transition and the entry arrow can share a rank.
	if style == StateDocument || style == FlowDocument {
		for v := range n {
			if start[v+1]-start[v] != 1 {
				continue
			}
			dest := edges[out[start[v]]].head
			if v > dest && start[dest+1]-start[dest] == 1 && edges[out[start[dest]]].head == v {
				visit(v)
			}
		}
	}
	if style == FlowDocument && len(out) > 0 {
		for _, root := range cycleForks(nodes, start, out, edges) {
			visit(root)
		}
		// In compound diagrams, declaration order may be skewed by a
		// forward reference from outside a group. Prefer the first local
		// transition when selecting the entry into a simple cycle.
		if slices.ContainsFunc(nodes, func(n lNode) bool { return n.kind == kindStartPort }) {
			for _, e := range edges {
				if nodes[e.tail].kind == kindNode && nodes[e.head].kind == kindNode {
					visit(e.tail)
				}
			}
		}
	}
	for root := range n {
		visit(root)
	}
}

// rank assigns integer ranks via longest-path followed by an edge-balancing
// tightening pass and start/end port boundary placement.
func rank(nodes []lNode, edges []lEdge, step int, style DocumentStyle) {
	n := len(nodes)
	m := len(edges)
	from := make([]int, m)
	to := make([]int, m)
	length := make([]int, m)
	outStart := make([]int, n+1)
	inStart := make([]int, n+1)
	for i := range m {
		e := edges[i]
		a, b := e.tail, e.head
		if e.reversed {
			a, b = b, a
		}
		from[i] = a
		to[i] = b
		length[i] = max(1, e.minlen) * step
		outStart[a+1]++
		inStart[b+1]++
	}
	for i := range n {
		outStart[i+1] += outStart[i]
		inStart[i+1] += inStart[i]
	}
	outE := make([]int, m)
	inE := make([]int, m)
	of := slices.Clone(outStart[:n])
	inf := slices.Clone(inStart[:n])
	for i := range m {
		outE[of[from[i]]] = i
		of[from[i]]++
		inE[inf[to[i]]] = i
		inf[to[i]]++
	}

	r := make([]int, n)
	for i := range n {
		if nodes[i].kind == kindStartPort {
			r[i] = -step
		}
	}
	indeg := make([]int, n)
	for i := range n {
		indeg[i] = inStart[i+1] - inStart[i]
	}
	topo := make([]int, 0, n)
	for i := range n {
		if indeg[i] == 0 {
			topo = append(topo, i)
		}
	}
	for q := 0; q < len(topo); q++ {
		v := topo[q]
		for k := outStart[v]; k < outStart[v+1]; k++ {
			ei := outE[k]
			w := to[ei]
			if r[v]+length[ei] > r[w] {
				r[w] = r[v] + length[ei]
			}
			indeg[w]--
			if indeg[w] == 0 {
				topo = append(topo, w)
			}
		}
	}

	if style == FlowDocument {
		// Work backwards from the last real rank, shortening the inputs
		// of late joins rather than stretching one edge across the group.
		last := 0
		for i, node := range nodes {
			if node.kind == kindNode {
				last = max(last, r[i])
			}
		}
		for k := len(topo) - 1; k >= 0; k-- {
			v := topo[k]
			if nodes[v].kind == kindStartPort {
				continue
			}
			if nodes[v].kind == kindEndPort {
				r[v] = last + step
				continue
			}
			if inStart[v] == inStart[v+1] && outStart[v] == outStart[v+1] {
				continue
			}
			r[v] = last
			for _, ei := range outE[outStart[v]:outStart[v+1]] {
				r[v] = min(r[v], r[to[ei]]-length[ei])
			}
		}
	}

	// Pull loosely attached nodes toward the side with more incident edges.
	for range 8 {
		changed := false
		for q := len(topo) - 1; q >= 0; q-- {
			v := topo[q]
			ins := inStart[v+1] - inStart[v]
			outs := outStart[v+1] - outStart[v]
			if ins == 0 && outs == 0 {
				continue
			}
			hasLo, hasHi := false, false
			lo, hi := 0, 0
			for k := inStart[v]; k < inStart[v+1]; k++ {
				ei := inE[k]
				cand := r[from[ei]] + length[ei]
				if !hasLo || cand > lo {
					lo, hasLo = cand, true
				}
			}
			for k := outStart[v]; k < outStart[v+1]; k++ {
				ei := outE[k]
				cand := r[to[ei]] - length[ei]
				if !hasHi || cand < hi {
					hi, hasHi = cand, true
				}
			}
			next := r[v]
			if outs > ins && hasHi {
				next = hi
			} else if (ins > outs || style == FlowDocument && ins == outs) && hasLo {
				next = lo
			}
			if next != r[v] {
				r[v] = next
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// A terminal alternative can stay beside a longer path until that
	// path rejoins. Reserve a lane for it instead of crowding the split.
	if style == StateDocument {
		join := make([]int, n)
		for k := len(topo) - 1; k >= 0; k-- {
			v := topo[k]
			join[v] = math.MinInt
			if inStart[v+1]-inStart[v] >= 2 {
				join[v] = r[v]
			}
			for _, i := range outE[outStart[v]:outStart[v+1]] {
				join[v] = max(join[v], join[to[i]])
			}
		}
		for i, edge := range edges {
			v, parent := to[i], from[i]
			leaf := nodes[v].kind == kindNode && inStart[v+1]-inStart[v] == 1 && outStart[v+1] == outStart[v]
			if leaf && edge.labelW > 0 && !edge.reversed && outStart[parent+1]-outStart[parent] > 1 {
				r[v] = max(r[v], join[parent])
			}
		}
	}

	hasBound := false
	minR, maxR := 0, 0
	startPorts := false
	for i := range n {
		k := nodes[i].kind
		if k == kindStartPort {
			startPorts = true
		}
		if k == kindStartPort || k == kindEndPort {
			continue
		}
		if !hasBound {
			minR, maxR, hasBound = r[i], r[i], true
		} else {
			minR = min(minR, r[i])
			maxR = max(maxR, r[i])
		}
	}
	for i := range n {
		if nodes[i].kind == kindStartPort {
			r[i] = minR - step
		} else if nodes[i].kind == kindEndPort {
			r[i] = maxR + step
		}
	}
	if startPorts {
		minR -= step
	}
	for i := range n {
		nodes[i].rank = r[i] - minR
	}
}

func sortRangeInt(list []int, from, to int, key []int) {
	for i := from + 1; i < to; i++ {
		item := list[i]
		k := key[item]
		j := i - 1
		for j >= from && (key[list[j]] > k || (key[list[j]] == k && list[j] > item)) {
			list[j+1] = list[j]
			j--
		}
		list[j+1] = item
	}
}

func sortByBary(list []int, count int, bary []float64, pos []int, right bool, spare []int) {
	before := func(a, b int) bool {
		if bary[a] != bary[b] {
			return bary[a] < bary[b]
		}
		if right {
			return pos[a] > pos[b]
		}
		return pos[a] < pos[b]
	}
	const run = 8
	for s := 0; s < count; s += run {
		end := min(count, s+run)
		for i := s + 1; i < end; i++ {
			item := list[i]
			j := i - 1
			for j >= s && before(item, list[j]) {
				list[j+1] = list[j]
				j--
			}
			list[j+1] = item
		}
	}
	from, to := list, spare
	for width := run; width < count; width *= 2 {
		for s := 0; s < count; s += 2 * width {
			mid := min(count, s+width)
			end := min(count, s+2*width)
			i, j, k := s, mid, s
			for i < mid && j < end {
				if before(from[j], from[i]) {
					to[k] = from[j]
					j++
				} else {
					to[k] = from[i]
					i++
				}
				k++
			}
			for i < mid {
				to[k] = from[i]
				i++
				k++
			}
			for j < end {
				to[k] = from[j]
				j++
				k++
			}
		}
		from, to = to, from
	}
	if &from[0] != &list[0] {
		copy(list[:count], from[:count])
	}
}

// reduceCrossings minimizes crossings via barycenter sweeps and adjacent swaps
// while respecting pinned nodes, fixed port ranks, contiguous groups, and
// declaration order on ties. Returns (finalCrossings, declaredCrossings).
func reduceCrossings(g *lGraph, nodes []lNode) (int, int) {
	n, real, maxRank := g.n, g.real, g.maxRank
	widest := 0
	for r := 0; r <= maxRank; r++ {
		widest = max(widest, g.layerStart[r+1]-g.layerStart[r])
	}
	if widest < 2 {
		return 0, 0
	}

	var place, placeIn, places []int
	leaving := g.succE
	var mixed []uint8
	if g.offsets {
		place = make([]int, len(g.ef))
		placeIn = make([]int, len(g.ef))
		places = make([]int, n)
		leaving = slices.Clone(g.succE)
		arriving := slices.Clone(g.predE)
		mixed = make([]uint8, n)
		byOffset := func(list []int, from, to int, dx []float64) bool {
			for k := from + 1; k < to; k++ {
				if dx[list[k]] == dx[list[from]] {
					continue
				}
				slices.SortFunc(list[from:to], func(a, b int) int {
					if c := cmp.Compare(dx[a], dx[b]); c != 0 {
						return c
					}
					return cmp.Compare(a, b)
				})
				return true
			}
			return false
		}
		for v := range n {
			places[v] = 1
			if byOffset(arriving, g.predStart[v], g.predStart[v+1], g.etd) {
				for k := g.predStart[v] + 1; k < g.predStart[v+1]; k++ {
					if g.etd[arriving[k]] != g.etd[arriving[k-1]] {
						places[v]++
					}
					placeIn[arriving[k]] = places[v] - 1
				}
			}
			if byOffset(leaving, g.succStart[v], g.succStart[v+1], g.efd) {
				mixed[v] = 1
			}
		}
	}

	size := 1
	limit := widest
	if place != nil {
		limit = widest + len(g.ef)
	}
	for size < limit {
		size <<= 1
	}
	tree := make([]int, 2*size)
	targets := make([]int, len(g.ef))

	count := func() int {
		total := 0
		for r := range maxRank {
			southLen := g.layerStart[r+2] - g.layerStart[r+1]
			if place != nil {
				next := 0
				for i := g.layerStart[r+1]; i < g.layerStart[r+2]; i++ {
					v := g.order[i]
					for k := g.predStart[v]; k < g.predStart[v+1]; k++ {
						place[g.predE[k]] = next + placeIn[g.predE[k]]
					}
					next += places[v]
				}
				southLen = next
			}
			if southLen < 2 {
				continue
			}
			t := 0
			for i := g.layerStart[r]; i < g.layerStart[r+1]; i++ {
				v := g.order[i]
				from, to := g.succStart[v], g.succStart[v+1]
				t0 := t
				for k := from; k < to; k++ {
					if place != nil {
						targets[t] = place[leaving[k]]
					} else {
						targets[t] = g.pos[g.et[g.succE[k]]]
					}
					t++
				}
				d := t - t0
				if d < 2 {
					continue
				}
				if place != nil && mixed[v] != 0 {
					for a := t0 + 1; a < t; a++ {
						item := targets[a]
						dx := g.efd[leaving[from+a-t0]]
						b := a - 1
						for b >= t0 && g.efd[leaving[from+b-t0]] == dx && targets[b] > item {
							targets[b+1] = targets[b]
							b--
						}
						targets[b+1] = item
					}
				} else if d <= 12 {
					for a := t0 + 1; a < t; a++ {
						item := targets[a]
						b := a - 1
						for b >= t0 && targets[b] > item {
							targets[b+1] = targets[b]
							b--
						}
						targets[b+1] = item
					}
				} else {
					slices.Sort(targets[t0:t])
				}
			}
			if t < 2 {
				continue
			}
			leaves := 1
			for leaves < southLen {
				leaves <<= 1
			}
			clear(tree[:2*leaves])
			for k := range t {
				i := targets[k] + leaves
				tree[i]++
				for i > 1 {
					if (i & 1) == 0 {
						total += tree[i+1]
					}
					i >>= 1
					tree[i]++
				}
			}
		}
		return total
	}

	declared := count()
	bary := make([]float64, n)
	moving := make([]int, widest)
	spare := make([]int, widest)

	groups := len(g.groupParent)
	depth := make([]int, groups)
	for gr := range groups {
		for p := gr; p >= 0; p = g.groupParent[p] {
			depth[gr]++
		}
	}
	groupSum := make([]float64, groups)
	groupCount := make([]int, groups)
	groupFirst := make([]int, groups)
	arrange := func(r int, key []float64) {
		s, e := g.layerStart[r], g.layerStart[r+1]
		for i := s; i < e; i++ {
			for gr := g.grp[g.order[i]]; gr >= 0; gr = g.groupParent[gr] {
				groupSum[gr] = 0
				groupCount[gr] = 0
			}
		}
		for i := s; i < e; i++ {
			v := g.order[i]
			for gr := g.grp[v]; gr >= 0; gr = g.groupParent[gr] {
				if groupCount[gr] == 0 {
					groupFirst[gr] = i
				}
				groupSum[gr] += key[v]
				groupCount[gr]++
			}
		}
		value := func(item int) float64 {
			if item >= n {
				return groupSum[item-n] / float64(groupCount[item-n])
			}
			return key[item]
		}
		first := func(item int) int {
			if item >= n {
				return groupFirst[item-n]
			}
			return s + g.pos[item]
		}
		row := slices.Clone(g.order[s:e])
		slices.SortFunc(row, func(a, b int) int {
			ia, ib := a, b
			ca, cb := g.grp[a], g.grp[b]
			da, db := 0, 0
			if ca >= 0 {
				da = depth[ca]
			}
			if cb >= 0 {
				db = depth[cb]
			}
			for ; da > db; da-- {
				ia = n + ca
				ca = g.groupParent[ca]
			}
			for ; db > da; db-- {
				ib = n + cb
				cb = g.groupParent[cb]
			}
			for ca != cb {
				ia = n + ca
				ca = g.groupParent[ca]
				ib = n + cb
				cb = g.groupParent[cb]
			}
			if c := cmp.Compare(value(ia), value(ib)); c != 0 {
				return c
			}
			return cmp.Compare(first(ia), first(ib))
		})
		copy(g.order[s:e], row)
		for i := s; i < e; i++ {
			g.pos[g.order[i]] = i - s
		}
	}

	if g.grp != nil {
		at := make([]float64, n)
		for r := 0; r <= maxRank; r++ {
			for i := g.layerStart[r]; i < g.layerStart[r+1]; i++ {
				at[g.order[i]] = float64(i - g.layerStart[r])
			}
			arrange(r, at)
		}
	}
	best := declared
	if g.grp != nil {
		best = count()
	}
	if best == 0 {
		return 0, declared
	}
	bestOrder := slices.Clone(g.order)
	startCross := min(best, declared)

	sweep := func(down, biasRight bool) {
		adjStart, list, other, otherDx := g.succStart, g.succE, g.et, g.etd
		if down {
			adjStart, list, other, otherDx = g.predStart, g.predE, g.ef, g.efd
		}
		for step := 1; step <= maxRank; step++ {
			r := maxRank - step
			if down {
				r = step
			}
			if g.fixed[r] != 0 {
				continue
			}
			s, e := g.layerStart[r], g.layerStart[r+1]
			movable := 0
			for i := s; i < e; i++ {
				v := g.order[i]
				pin := 0
				if v < real {
					pin = nodes[v].pin
				}
				if pin != 0 {
					bary[v] = float64(pin) * 1e9
					moving[movable] = v
					movable++
					continue
				}
				from, to := adjStart[v], adjStart[v+1]
				if from == to {
					if g.grp != nil {
						var across int
						if down {
							across = g.layerStart[r] - g.layerStart[r-1]
						} else {
							across = g.layerStart[r+2] - g.layerStart[r+1]
						}
						bary[v] = float64((i-s)*across) / float64(e-s)
						continue
					}
					bary[v] = -1
					continue
				}
				var sum float64
				for k := from; k < to; k++ {
					u := other[list[k]]
					sum += float64(g.pos[u])
					if g.offsets && g.w[u] > 0 {
						sum += otherDx[list[k]] / g.w[u]
					}
				}
				bary[v] = sum / float64(to-from)
				moving[movable] = v
				movable++
			}
			if g.grp != nil {
				arrange(r, bary)
				continue
			}
			if movable < 2 {
				continue
			}
			sortByBary(moving, movable, bary, g.pos, biasRight, spare)
			k := 0
			for i := s; i < e; i++ {
				if bary[g.order[i]] != -1 {
					g.order[i] = moving[k]
					k++
				}
			}
			for i := s; i < e; i++ {
				g.pos[g.order[i]] = i - s
			}
		}
	}

	outOfOrder := func() int {
		total := 0
		for r := 0; r <= maxRank; r++ {
			for i := g.layerStart[r]; i < g.layerStart[r+1]; i++ {
				if g.order[i] >= real {
					continue
				}
				for j := i + 1; j < g.layerStart[r+1]; j++ {
					if g.order[j] < g.order[i] {
						total++
					}
				}
			}
		}
		return total
	}
	settlePositions := func() {
		for r := 0; r <= maxRank; r++ {
			for i := g.layerStart[r]; i < g.layerStart[r+1]; i++ {
				g.pos[g.order[i]] = i - g.layerStart[r]
			}
		}
	}
	pinOf := func(v int) int {
		if v < real {
			return nodes[v].pin
		}
		return 0
	}
	atPos := func(e int, up bool) float64 {
		u := g.et[e]
		dx := g.etd[e]
		if up {
			u = g.ef[e]
			dx = g.efd[e]
		}
		if g.offsets && g.w[u] > 0 {
			return float64(g.pos[u]) + dx/g.w[u]
		}
		return float64(g.pos[u])
	}
	between := func(a, b int) int {
		c := 0
		for k := g.predStart[a]; k < g.predStart[a+1]; k++ {
			x := atPos(g.predE[k], true)
			for j := g.predStart[b]; j < g.predStart[b+1]; j++ {
				if x > atPos(g.predE[j], true) {
					c++
				}
			}
		}
		for k := g.succStart[a]; k < g.succStart[a+1]; k++ {
			x := atPos(g.succE[k], false)
			for j := g.succStart[b]; j < g.succStart[b+1]; j++ {
				if x > atPos(g.succE[j], false) {
					c++
				}
			}
		}
		return c
	}
	transpose := func() {
		for range 8 {
			improved := false
			for r := 0; r <= maxRank; r++ {
				if g.fixed[r] != 0 {
					continue
				}
				s := g.layerStart[r]
				for i := s; i+1 < g.layerStart[r+1]; i++ {
					a, b := g.order[i], g.order[i+1]
					if pinOf(a) != pinOf(b) || (g.grp != nil && g.grp[a] != g.grp[b]) {
						continue
					}
					if between(b, a) >= between(a, b) {
						continue
					}
					g.order[i], g.order[i+1] = b, a
					g.pos[b], g.pos[a] = i-s, i+1-s
					improved = true
				}
			}
			if !improved {
				break
			}
		}
	}

	initial := slices.Clone(g.order)
	small := n <= 600
	attempts := 1
	if small {
		attempts = 2
	}
	chosen := bestOrder
	chosenOut := math.MaxInt
	for attempt := range attempts {
		if attempt > 0 {
			copy(g.order, initial)
			settlePositions()
		}
		found := startCross
		foundOrder := slices.Clone(initial)
		for i, stale := 0, 0; stale < 4 && i < maxSweeps; i, stale = i+1, stale+1 {
			sweep((i+attempt)%2 == 0, i%4 >= 2)
			c := count()
			if c < found {
				found = c
				copy(foundOrder, g.order)
				stale = 0
				if c == 0 {
					break
				}
			}
		}
		copy(g.order, foundOrder)
		if small && found > 0 {
			settlePositions()
			transpose()
			c := count()
			if c < found {
				found = c
				copy(foundOrder, g.order)
			}
		}
		out := 0
		if small {
			out = outOfOrder()
		}
		if attempt == 0 || found < best || (found == best && out < chosenOut) {
			best = found
			chosen = foundOrder
			chosenOut = out
		}
	}
	copy(g.order, chosen)
	settlePositions()
	copy(bestOrder, chosen)
	if g.grp != nil {
		best = count()
	}

	if !small {
		return best, declared
	}
	for i := range real {
		if nodes[i].pin != 0 {
			return best, declared
		}
	}
	if chosenOut == 0 || g.fixed[0] != 0 || g.fixed[maxRank] != 0 {
		return best, declared
	}
	for r := 0; r <= maxRank; r++ {
		slices.Reverse(g.order[g.layerStart[r]:g.layerStart[r+1]])
	}
	settlePositions()
	if count() > best || outOfOrder() >= chosenOut {
		copy(g.order, bestOrder)
	}
	return best, declared
}

func halfRoom(g *lGraph, opt layeredOptions, v int) float64 {
	sep := opt.edgeSep
	if g.kind[v] == kindNode {
		sep = opt.nodeSep
	}
	return g.w[v]/2 + sep/2
}

// position assigns balanced cross-flow coordinates using the four-variant
// Brandes-Köpf algorithm with type-1 conflict marking.
func position(g *lGraph, opt layeredOptions) []float64 {
	n, maxRank := g.n, g.maxRank
	segments := len(g.ef)
	gap := make([]float64, n)
	for i := range n {
		gap[i] = halfRoom(g, opt, i)
	}

	key := make([]int, segments)
	for e := range segments {
		key[e] = g.pos[g.et[e]]
	}
	for v := range n {
		if g.succStart[v+1]-g.succStart[v] > 1 {
			sortRangeInt(g.succE, g.succStart[v], g.succStart[v+1], key)
		}
	}
	for e := range segments {
		key[e] = g.pos[g.ef[e]]
	}
	for v := range n {
		if g.predStart[v+1]-g.predStart[v] > 1 {
			sortRangeInt(g.predE, g.predStart[v], g.predStart[v+1], key)
		}
	}

	conflict := make([]uint8, segments)
	for r := 1; r <= maxRank; r++ {
		prevLen := g.layerStart[r] - g.layerStart[r-1]
		s, end := g.layerStart[r], g.layerStart[r+1]
		k0 := 0
		scan := s
		for i := s; i < end; i++ {
			v := g.order[i]
			inner := -1
			if isDummy(g.kind[v]) {
				u := g.ef[g.predE[g.predStart[v]]]
				if isDummy(g.kind[u]) {
					inner = u
				}
			}
			k1 := prevLen
			if inner >= 0 {
				k1 = g.pos[inner]
			}
			if inner >= 0 || i == end-1 {
				for j := scan; j <= i; j++ {
					w := g.order[j]
					wDummy := isDummy(g.kind[w])
					for k := g.predStart[w]; k < g.predStart[w+1]; k++ {
						e := g.predE[k]
						up := g.pos[g.ef[e]]
						if (up < k0 || k1 < up) && !(wDummy && isDummy(g.kind[g.ef[e]])) {
							conflict[e] = 1
						}
					}
				}
				scan = i + 1
				k0 = k1
			}
		}
	}

	var results [4][]float64
	root := make([]int, n)
	align := make([]int, n)
	shift := make([]float64, n)
	eFrom := make([]int, n)
	eTo := make([]int, n)
	eW := make([]float64, n)
	indeg := make([]int, n)
	outStart := make([]int, n+1)
	outE := make([]int, n)
	fill := make([]int, n)
	topo := make([]int, n)
	x := make([]float64, n)

	for variant := range 4 {
		up := variant < 2
		right := (variant & 1) == 1
		start, list, other, ownDx, otherDx := g.succStart, g.succE, g.et, g.efd, g.etd
		if up {
			start, list, other, ownDx, otherDx = g.predStart, g.predE, g.ef, g.etd, g.efd
		}
		for i := range n {
			root[i] = i
			align[i] = i
			shift[i] = 0
			indeg[i] = 0
			outStart[i+1] = 0
			x[i] = 0
		}

		for step := 0; step <= maxRank; step++ {
			r := maxRank - step
			if up {
				r = step
			}
			s, end := g.layerStart[r], g.layerStart[r+1]
			adjacent := r + 1
			if up {
				adjacent = r - 1
			}
			adjacentLast := 0
			if adjacent >= 0 && adjacent <= maxRank {
				adjacentLast = g.layerStart[adjacent+1] - g.layerStart[adjacent] - 1
			}
			prevIdx := -1
			for idx := 0; idx < end-s; idx++ {
				i := s + idx
				if right {
					i = end - 1 - idx
				}
				v := g.order[i]
				from := start[v]
				d := start[v+1] - from
				if d == 0 {
					continue
				}
				lo := from + (d-1)/2
				hi := from + d/2
				for pass := range 2 {
					if pass == 1 && lo == hi {
						break
					}
					pick := hi
					if (pass == 0) != right {
						pick = lo
					}
					e := list[pick]
					w := other[e]
					wIdx := g.pos[w]
					if right {
						wIdx = adjacentLast - wIdx
					}
					if align[v] == v && prevIdx < wIdx && conflict[e] == 0 {
						align[w] = v
						root[v] = root[w]
						align[v] = root[v]
						shift[v] = shift[w] + otherDx[e] - ownDx[e]
						prevIdx = wIdx
					}
				}
			}
		}

		blockEdges := 0
		for r := 0; r <= maxRank; r++ {
			s, end := g.layerStart[r], g.layerStart[r+1]
			for i := s + 1; i < end; i++ {
				a, b := g.order[i-1], g.order[i]
				if right {
					a, b = b, a
				}
				sep := gap[a] + gap[b]
				eFrom[blockEdges] = root[a]
				eTo[blockEdges] = root[b]
				if right {
					eW[blockEdges] = sep - shift[a] + shift[b]
				} else {
					eW[blockEdges] = sep + shift[a] - shift[b]
				}
				indeg[root[b]]++
				outStart[root[a]+1]++
				blockEdges++
			}
		}
		for i := range n {
			outStart[i+1] += outStart[i]
		}
		copy(fill, outStart[:n])
		for e := range blockEdges {
			outE[fill[eFrom[e]]] = e
			fill[eFrom[e]]++
		}

		count := 0
		for i := range n {
			if root[i] == i && indeg[i] == 0 {
				topo[count] = i
				count++
			}
		}
		for q := 0; q < count; q++ {
			v := topo[q]
			for k := outStart[v]; k < outStart[v+1]; k++ {
				e := outE[k]
				w := eTo[e]
				if x[v]+eW[e] > x[w] {
					x[w] = x[v] + eW[e]
				}
				indeg[w]--
				if indeg[w] == 0 {
					topo[count] = w
					count++
				}
			}
		}
		for q := count - 1; q >= 0; q-- {
			v := topo[q]
			minVal := math.Inf(1)
			for k := outStart[v]; k < outStart[v+1]; k++ {
				e := outE[k]
				cand := x[eTo[e]] - eW[e]
				if cand < minVal {
					minVal = cand
				}
			}
			if !math.IsInf(minVal, 1) && minVal > x[v] {
				x[v] = minVal
			}
		}
		xs := make([]float64, n)
		for i := range n {
			if right {
				xs[i] = -x[root[i]] + shift[i]
			} else {
				xs[i] = x[root[i]] + shift[i]
			}
		}
		results[variant] = xs
	}

	narrowest := 0
	bestWidth := math.Inf(1)
	var mins, maxs [4]float64
	for k := range 4 {
		lo, hi := math.Inf(1), math.Inf(-1)
		xs := results[k]
		for i := range n {
			half := g.w[i] / 2
			if xs[i]-half < lo {
				lo = xs[i] - half
			}
			if xs[i]+half > hi {
				hi = xs[i] + half
			}
		}
		mins[k], maxs[k] = lo, hi
		if hi-lo < bestWidth {
			bestWidth = hi - lo
			narrowest = k
		}
	}
	for k := range 4 {
		var delta float64
		if (k & 1) == 0 {
			delta = mins[narrowest] - mins[k]
		} else {
			delta = maxs[narrowest] - maxs[k]
		}
		if delta != 0 {
			xs := results[k]
			for i := range n {
				xs[i] += delta
			}
		}
	}

	out := make([]float64, n)
	for i := range n {
		a, b, c, d := results[0][i], results[1][i], results[2][i], results[3][i]
		if a > b {
			a, b = b, a
		}
		if c > d {
			c, d = d, c
		}
		if a > c {
			a, c = c, a
		}
		if b > d {
			b, d = d, b
		}
		if b > c {
			b, c = c, b
		}
		out[i] = (b + c) / 2
	}
	return out
}
