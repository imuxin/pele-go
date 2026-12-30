package graph

import (
	"cmp"
	"math"
	"slices"
)

type nodeKind uint8

const (
	kindNode nodeKind = iota
	kindDummy
	kindLabel
	kindStartPort
	kindEndPort
)

type endKind uint8

const (
	endHeld endKind = iota
	endLeaves
	endArrives
)

const (
	maxDummies = 20000
	portPitch  = 16.0
	minPitch   = 8.0
	minSlope   = 0.125
	maxGapMult = 3.0
	twinTol    = 1.0
	snapLimit  = 12.0
	bendSnap   = 24.0
	leanClear  = 40.0
)

type lNode struct {
	w, h     float64
	kind     nodeKind
	pin      int
	hint     float64
	key      float64
	span     float64
	x, y     float64
	rank     int
	grown    bool
	decision bool
}

type lEdge struct {
	tail, head           int
	minlen               int
	labelW, labelH       float64
	tailDx, headDx       float64
	tailFixed, headFixed bool
	tailCross, headCross float64
	tailLead, headLead   float64
	reversed             bool
	points               []float64
	labelX, labelY       float64
}

type layeredGroups struct {
	of     []int
	parent []int
}

type layeredOptions struct {
	style       DocumentStyle
	nodeSep     float64
	edgeSep     float64
	rankSep     float64
	portSep     float64
	tracks      bool
	straight    bool
	apart       bool
	headRoom    float64
	groups      *layeredGroups
	orderOnly   bool
	balance     bool
	mirrorPorts bool
}

type layeredResult struct {
	width, height float64
	crossings     int
	declared      int
}

type lGraph struct {
	n, real, maxRank int
	w                []float64
	kind             []nodeKind
	rank             []int
	ef, et           []int
	efd, etd         []float64
	efRoom, etRoom   []float64
	succStart, succE []int
	predStart, predE []int
	layerStart       []int
	order, pos       []int
	offsets          bool
	fixed            []uint8
	grp              []int
	groupParent      []int
}

func makeLNode(w, h float64, kind nodeKind) lNode {
	return lNode{w: w, h: h, kind: kind, hint: math.NaN(), key: math.NaN()}
}

func makeLEdge(tail, head, minlen int, labelW, labelH float64) lEdge {
	if minlen < 1 {
		minlen = 1
	}
	return lEdge{tail: tail, head: head, minlen: minlen, labelW: labelW, labelH: labelH}
}

func isDummy(k nodeKind) bool {
	return k == kindDummy || k == kindLabel
}

// layered executes Sugiyama layered layout with ranks running down +y.
// Callers rotate/flip the result for BT, LR, or RL directions.
func layered(nodes []lNode, edges []lEdge, opt layeredOptions) layeredResult {
	real := len(nodes)
	if real == 0 {
		return layeredResult{}
	}
	m := len(edges)
	if real == 1 && m == 0 && nodes[0].kind == kindNode {
		nodes[0].rank = 0
		nodes[0].x = nodes[0].w / 2
		nodes[0].y = nodes[0].h / 2
		return layeredResult{width: nodes[0].w, height: nodes[0].h}
	}

	step := 1
	if m > 0 {
		seen := make(map[[2]int]struct{}, m)
		for i := range m {
			e := edges[i]
			key := [2]int{min(e.tail, e.head), max(e.tail, e.head)}
			if e.labelW > 0 {
				step = 2
				break
			}
			if _, ok := seen[key]; ok {
				step = 2
				break
			}
			seen[key] = struct{}{}
		}
	}

	orient(nodes, edges, opt.style)
	rank(nodes, edges, step, opt.style)

	edgeSpan := make([]int, m)
	dummies := 0
	for ei := range m {
		e := edges[ei]
		diff := nodes[e.head].rank - nodes[e.tail].rank
		if diff < 0 {
			diff = -diff
		}
		edgeSpan[ei] = diff
		if diff > 1 {
			dummies += diff - 1
		}
	}
	direct := make([]uint8, m)
	if dummies > maxDummies {
		var longest []int
		for ei := range m {
			if edgeSpan[ei] > 1 {
				longest = append(longest, ei)
			}
		}
		slices.SortFunc(longest, func(a, b int) int {
			if c := cmp.Compare(edgeSpan[b], edgeSpan[a]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		for _, ei := range longest {
			if dummies <= maxDummies {
				break
			}
			direct[ei] = 1
			dummies -= edgeSpan[ei] - 1
		}
	}

	n := real + dummies
	w := make([]float64, n)
	h := make([]float64, n)
	kind := make([]nodeKind, n)
	rk := make([]int, n)
	maxRank := 0
	for i := range real {
		w[i] = nodes[i].w
		h[i] = nodes[i].h
		kind[i] = nodes[i].kind
		rk[i] = nodes[i].rank
		if rk[i] > maxRank {
			maxRank = rk[i]
		}
	}

	segments := 0
	for ei := range m {
		if direct[ei] == 0 {
			segments += edgeSpan[ei]
		}
	}
	ef := make([]int, segments)
	et := make([]int, segments)
	efd := make([]float64, segments)
	etd := make([]float64, segments)
	var efRoom, etRoom []float64
	hasEndRoom := false
	for ei := range m {
		if edges[ei].tailCross > 0 || edges[ei].headCross > 0 {
			hasEndRoom = true
			break
		}
	}
	if hasEndRoom {
		efRoom = make([]float64, segments)
		etRoom = make([]float64, segments)
	}
	firstDummy := make([]int, m)
	labelNode := make([]int, m)
	firstSeg := make([]int, m)
	lastSeg := make([]int, m)
	for ei := range m {
		firstDummy[ei] = -1
		labelNode[ei] = -1
		firstSeg[ei] = -1
		lastSeg[ei] = -1
	}
	heads := make([]uint8, maxRank+1)
	spans := false
	for i := range real {
		if nodes[i].span > 0 && nodes[i].kind == kindNode {
			spans = true
			break
		}
	}
	var efk, etk []endKind
	if spans {
		efk = make([]endKind, segments)
		etk = make([]endKind, segments)
	}
	key := make([]float64, n)
	for i := range n {
		key[i] = math.NaN()
	}
	for i := range real {
		key[i] = nodes[i].key
	}
	gapTopLead := make([]float64, maxRank+1)
	gapBotLead := make([]float64, maxRank+1)
	offsets := false
	{
		next := real
		ce := 0
		for ei := range m {
			if direct[ei] != 0 {
				continue
			}
			e := edges[ei]
			a, b := e.tail, e.head
			aDx, bDx := e.tailDx, e.headDx
			aFixed, bFixed := e.tailFixed, e.headFixed
			aCross, bCross := e.tailCross, e.headCross
			aLead, bLead := e.tailLead, e.headLead
			if e.reversed {
				a, b = b, a
				aDx, bDx = bDx, aDx
				aFixed, bFixed = bFixed, aFixed
				aCross, bCross = bCross, aCross
				aLead, bLead = bLead, aLead
			}
			if aDx != 0 || bDx != 0 {
				offsets = true
			}
			ra, rb := rk[a], rk[b]
			if aLead > gapTopLead[ra] {
				gapTopLead[ra] = aLead
			}
			if bLead > gapBotLead[rb] {
				gapBotLead[rb] = bLead
			}
			labelRank := -1
			if e.labelW > 0 {
				labelRank = ra + (rb-ra)/2
				if step == 2 && rb-ra >= 4 {
					// Put the caption near the receiving state on a long
					// transition, clear of intermediate composite states.
					if opt.style == StateDocument {
						labelRank = rb - step
						if e.reversed {
							labelRank = ra + step
						}
					} else if (labelRank & 1) == 1 {
						if e.reversed {
							labelRank++
						} else {
							labelRank--
						}
					}
				} else if step == 2 && (labelRank&1) == 0 {
					if e.reversed {
						labelRank++
					} else {
						labelRank--
					}
				}
			}
			prev := a
			if rb-ra > 1 {
				firstDummy[ei] = next
			}
			firstSeg[ei] = ce
			if efk != nil && !aFixed {
				if e.reversed {
					efk[ce] = endArrives
				} else {
					efk[ce] = endLeaves
				}
			}
			if hasEndRoom {
				efRoom[ce] = aCross
			}
			for r := ra + 1; r < rb; r++ {
				d := next
				next++
				rk[d] = r
				key[d] = key[a] + (key[b]-key[a])*float64(r-ra)/float64(rb-ra)
				if r == labelRank {
					w[d] = e.labelW
					h[d] = e.labelH
					kind[d] = kindLabel
					labelNode[ei] = d
					if e.reversed {
						heads[r] |= 2
					} else {
						heads[r] |= 1
					}
				} else {
					kind[d] = kindDummy
				}
				ef[ce] = prev
				et[ce] = d
				if prev == a {
					efd[ce] = aDx
				}
				ce++
				prev = d
			}
			ef[ce] = prev
			et[ce] = b
			if prev == a {
				efd[ce] = aDx
			}
			etd[ce] = bDx
			if hasEndRoom {
				etRoom[ce] = bCross
			}
			if etk != nil && !bFixed {
				if e.reversed {
					etk[ce] = endLeaves
				} else {
					etk[ce] = endArrives
				}
			}
			lastSeg[ei] = ce
			ce++
		}
	}

	var grp, groupParent []int
	if opt.groups != nil {
		of, parent := opt.groups.of, opt.groups.parent
		grp = make([]int, n)
		copy(grp[:real], of)
		groupParent = parent
		depthOf := func(gr int) int {
			d := 0
			for ; gr >= 0; gr = parent[gr] {
				d++
			}
			return d
		}
		lca := func(x, y int) int {
			dx, dy := depthOf(x), depthOf(y)
			for ; dx > dy; dx-- {
				x = parent[x]
			}
			for ; dy > dx; dy-- {
				y = parent[y]
			}
			for x != y {
				x = parent[x]
				y = parent[y]
			}
			return x
		}
		for ei := range m {
			if firstDummy[ei] < 0 {
				continue
			}
			gr := lca(of[edges[ei].tail], of[edges[ei].head])
			for d, end := firstDummy[ei], firstDummy[ei]+edgeSpan[ei]-1; d < end; d++ {
				grp[d] = gr
			}
		}
	}

	succStart := make([]int, n+1)
	predStart := make([]int, n+1)
	for e := range segments {
		succStart[ef[e]+1]++
		predStart[et[e]+1]++
	}
	for i := range n {
		succStart[i+1] += succStart[i]
		predStart[i+1] += predStart[i]
	}
	succE := make([]int, segments)
	predE := make([]int, segments)
	{
		sf := slices.Clone(succStart[:n])
		pf := slices.Clone(predStart[:n])
		for e := range segments {
			succE[sf[ef[e]]] = e
			sf[ef[e]]++
			predE[pf[et[e]]] = e
			pf[et[e]]++
		}
	}

	layerStart := make([]int, maxRank+2)
	for i := range n {
		layerStart[rk[i]+1]++
	}
	for r := 0; r <= maxRank; r++ {
		layerStart[r+1] += layerStart[r]
	}
	order := make([]int, n)
	pos := make([]int, n)

	// When a short branch shares a layer with a captioned edge, leave
	// room to align its last state nearer to the destination.
	var short []shortBranch
	if opt.style == StateDocument && step == 2 && opt.tracks {
		short = shortBranches(nodes, edges, firstDummy, heads, w)
	}

	// Initial order: depth-first from the top so subtrees start out contiguous.
	{
		byRank := make([]int, n)
		fill := slices.Clone(layerStart[:maxRank+1])
		for i := range n {
			byRank[fill[rk[i]]] = i
			fill[rk[i]]++
		}
		copy(fill, layerStart[:maxRank+1])
		visited := make([]uint8, n)
		stack := make([]int, 0, n)
		for k := range n {
			if visited[byRank[k]] != 0 {
				continue
			}
			stack = append(stack, byRank[k])
			for len(stack) > 0 {
				v := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if visited[v] != 0 {
					continue
				}
				visited[v] = 1
				order[fill[rk[v]]] = v
				fill[rk[v]]++
				for j := succStart[v+1] - 1; j >= succStart[v]; j-- {
					wNode := et[succE[j]]
					if visited[wNode] == 0 {
						stack = append(stack, wNode)
					}
				}
			}
		}
	}

	sortRank := func(r int, keyFn func(int) float64) bool {
		s, e := layerStart[r], layerStart[r+1]
		if e-s < 2 {
			return false
		}
		for i := s; i < e; i++ {
			if math.IsNaN(keyFn(order[i])) {
				return false
			}
		}
		layer := slices.Clone(order[s:e])
		index := make(map[int]int, len(layer))
		for i, v := range layer {
			index[v] = i
		}
		slices.SortFunc(layer, func(a, b int) int {
			if c := cmp.Compare(keyFn(a), keyFn(b)); c != 0 {
				return c
			}
			return cmp.Compare(index[a], index[b])
		})
		copy(order[s:e], layer)
		return true
	}
	loop := opt.style == FlowDocument && !opt.orderOnly && slices.ContainsFunc(edges, func(e lEdge) bool { return e.reversed })
	balance := opt.balance && !loop && slices.ContainsFunc(nodes, func(n lNode) bool { return n.kind == kindStartPort })
	wide, outer := false, false
	if balance {
		// At a two-way fork keep the spare channel outside both arms.
		// A high-degree decision also needs the full rank for its exits.
		for i, n := range nodes {
			if !n.decision {
				continue
			}
			degree := succStart[i+1] - succStart[i]
			wide = wide || degree >= 7
			outer = outer || degree == 2
		}
	}
	if loop {
		// Global hints cannot distinguish the two paths around a local loop.
		orderFlowTracks(order, layerStart, nodes, edges, firstDummy, edgeSpan, step)
	} else {
		for r := 0; r <= maxRank; r++ {
			sortRank(r, func(v int) float64 {
				if balance && !wide {
					return -key[v]
				}
				return key[v]
			})
		}
	}
	pinned := false
	for i := range real {
		if nodes[i].pin != 0 {
			pinned = true
			break
		}
	}
	if pinned {
		for r := 0; r <= maxRank; r++ {
			s, e := layerStart[r], layerStart[r+1]
			layer := slices.Clone(order[s:e])
			index := make(map[int]int, len(layer))
			for i, v := range layer {
				index[v] = i
			}
			pinOf := func(v int) int {
				if v < real {
					return nodes[v].pin
				}
				return 0
			}
			slices.SortFunc(layer, func(a, b int) int {
				if c := cmp.Compare(pinOf(a), pinOf(b)); c != 0 {
					return c
				}
				return cmp.Compare(index[a], index[b])
			})
			copy(order[s:e], layer)
		}
	}

	fixed := make([]uint8, maxRank+1)
	hintFn := func(v int) float64 {
		if v < real && (nodes[v].kind == kindStartPort || nodes[v].kind == kindEndPort) {
			return nodes[v].hint
		}
		return math.NaN()
	}
	if sortRank(0, hintFn) {
		fixed[0] = 1
	}
	if maxRank > 0 && sortRank(maxRank, hintFn) {
		fixed[maxRank] = 1
	}
	setPositions := func() {
		for r := 0; r <= maxRank; r++ {
			s := layerStart[r]
			for i := s; i < layerStart[r+1]; i++ {
				pos[order[i]] = i - s
			}
		}
	}
	setPositions()

	g := &lGraph{
		n: n, real: real, maxRank: maxRank,
		w: w, kind: kind, rank: rk,
		ef: ef, et: et, efd: efd, etd: etd,
		efRoom: efRoom, etRoom: etRoom,
		succStart: succStart, succE: succE,
		predStart: predStart, predE: predE,
		layerStart: layerStart, order: order, pos: pos,
		offsets: offsets, fixed: fixed,
		grp: grp, groupParent: groupParent,
	}

	if !pinned && !opt.orderOnly {
		switch opt.style {
		case FlowDocument:
			if balance {
				g.balanceFlowInputs(edges, firstDummy, edgeSpan, step, wide || outer)
			}
			if !loop && (slices.Contains(kind, kindStartPort) || slices.Contains(kind, kindEndPort)) {
				g.orderPairedInputs(step)
			}
		case ClassDocument, EntityDocument:
			g.orderTables(step, opt.style, edgeSpan)
		}
		setPositions()
	}
	crossings, declared := 0, 0
	if segments > 0 && maxRank > 0 {
		crossings, declared = reduceCrossings(g, nodes)
		setPositions()
	}
	if loop && !pinned && g.rightReturn(edges, step) && (step == 2 || !slices.Contains(kind, kindStartPort)) {
		// Reflect whole ranks, preserving the original boundary order.
		last := maxRank
		if slices.Contains(kind, kindEndPort) {
			last -= step
		}
		for r := 0; r <= last; r++ {
			if fixed[r] == 0 {
				slices.Reverse(g.band(r))
			}
		}
		g.routeLoopInput(edges, firstDummy, edgeSpan)
		setPositions()
	}
	if opt.orderOnly {
		at := position(g, opt)
		if opt.style == FlowDocument && opt.mirrorPorts {
			for i := range at {
				at[i] = -at[i]
			}
		}
		for i := range real {
			nodes[i].x = at[i]
		}
		for ei := range m {
			e := &edges[ei]
			a, b := e.tail, e.head
			if e.reversed {
				a, b = b, a
			}
			pts := []float64{float64(rk[a]), at[a]}
			if direct[ei] == 0 && firstDummy[ei] >= 0 {
				for d, end := firstDummy[ei], firstDummy[ei]+edgeSpan[ei]-1; d < end; d++ {
					pts = append(pts, float64(rk[d]), at[d])
				}
			}
			pts = append(pts, float64(rk[b]), at[b])
			e.points = pts
		}
		return layeredResult{crossings: crossings, declared: declared}
	}

	if hasEndRoom && efk != nil && etk != nil {
		widenForEndLabels(g, nodes, efk, etk)
	}
	if efk != nil && etk != nil {
		spread(g, nodes, efk, etk)
	}

	xs := position(g, opt)
	empty := emptyRanks(g)
	if efk != nil && etk != nil {
		free := freeEnds(g, efk, etk)
		alignLabels(g, nodes, xs, free, opt, empty)
		settle(g, nodes, xs, efk, etk, free, empty)
		snap(g, xs, empty, opt)
		if opt.style == FlowDocument && opt.tracks {
			g.spreadDocumentExits(nodes, efk)
			if loop {
				g.spreadReturns(nodes, edges, etk)
			}
		}
		for ei := range m {
			if direct[ei] != 0 {
				continue
			}
			e := &edges[ei]
			aDx := efd[firstSeg[ei]]
			bDx := etd[lastSeg[ei]]
			if e.reversed {
				e.tailDx, e.headDx = bDx, aDx
			} else {
				e.tailDx, e.headDx = aDx, bDx
			}
		}
	}

	if opt.style == FlowDocument && opt.tracks {
		alignFlowPorts(g, xs, edges, firstDummy, edgeSpan, opt)
	}
	alignPorts(g, xs, empty)
	if opt.style == FlowDocument && opt.tracks && !opt.orderOnly {
		g.spaceBoundaryPorts(xs, empty, opt)
		g.alignBoundaryLabels(xs)
	}
	if (opt.style == ClassDocument || opt.style == EntityDocument) && !pinned && !opt.orderOnly {
		g.anchorTables(xs, step)
	}

	onLine := make([]uint8, n)
	if empty != nil && !opt.tracks {
		sep := opt.edgeSep
		if opt.apart {
			sep = 0
		}
		straighten(g, xs, empty, firstDummy, edgeSpan, sep, onLine)
	}
	if !opt.tracks {
		pastLabels(g, xs, firstDummy, edgeSpan, opt.edgeSep, onLine)
	}

	pieceStart := make([]int, m+1)
	var pieces *lPieces
	if opt.tracks || (efk != nil && !opt.straight) {
		pieces = &lPieces{}
	}
	trackCount := make([]int, maxRank+1)
	if pieces != nil {
		for ei := range m {
			pieceStart[ei] = len(pieces.from)
			if direct[ei] != 0 {
				continue
			}
			d0 := firstDummy[ei]
			twin := false
			if d0 >= 0 {
				for d, end := d0, d0+edgeSpan[ei]-1; d < end; d++ {
					bare := empty != nil && empty[rk[d]] == 1
					if !opt.tracks && bare != (onLine[d] == 1) {
						twin = true
					}
				}
			}
			if twin {
				continue
			}
			xAt := xs[ef[firstSeg[ei]]] + efd[firstSeg[ei]]
			rAt := rk[ef[firstSeg[ei]]]
			if d0 >= 0 {
				for d, end := d0, d0+edgeSpan[ei]-1; d < end; d++ {
					if empty != nil && empty[rk[d]] != 0 {
						continue
					}
					pieces.from = append(pieces.from, xAt)
					pieces.to = append(pieces.to, xs[d])
					pieces.rank = append(pieces.rank, rAt)
					pieces.lower = append(pieces.lower, d)
					xAt = xs[d]
					rAt = rk[d]
				}
			}
			pieces.from = append(pieces.from, xAt)
			pieces.to = append(pieces.to, xs[et[lastSeg[ei]]]+etd[lastSeg[ei]])
			pieces.rank = append(pieces.rank, rAt)
			pieces.lower = append(pieces.lower, -1)
		}
		pieceStart[m] = len(pieces.from)
	}

	portOnly := func(r int, k nodeKind) bool {
		found := false
		for i := layerStart[r]; i < layerStart[r+1]; i++ {
			nk := kind[order[i]]
			if nk == k {
				found = true
			} else if nk != kindDummy {
				return false
			}
		}
		return found
	}
	startRanks, endRanks := 0, 0
	if portOnly(0, kindStartPort) {
		startRanks = step
	}
	if portOnly(maxRank, kindEndPort) {
		endRanks = step
	}

	run := make([]float64, maxRank+1)
	for e := range segments {
		across := math.Abs(xs[ef[e]] + efd[e] - xs[et[e]] - etd[e])
		if across > run[rk[ef[e]]] {
			run[rk[ef[e]]] = across
		}
	}
	bandTop := make([]float64, maxRank+1)
	bandBottom := make([]float64, maxRank+1)
	usual := func(r int) float64 {
		if r < startRanks || r >= maxRank-endRanks {
			return opt.portSep / float64(step)
		}
		if opt.style != 0 && step == 2 && heads[r|1] != 0 {
			// Leave space on both sides of a transition caption for its
			// incoming and outgoing tracks, without stretching plain edges.
			switch opt.style {
			case ClassDocument:
				return 55
			case EntityDocument:
				return 85
			}
			return 43
		}
		return opt.rankSep / float64(step)
	}
	gapUnder := make([]float64, maxRank+1)
	for r := range maxRank {
		if pieces != nil {
			gapUnder[r] = usual(r)
		} else {
			gapUnder[r] = max(usual(r), min((maxGapMult*opt.rankSep)/float64(step), run[r]*minSlope))
		}
	}
	between := make([]uint8, maxRank+1)
	for r := range between {
		between[r] = 1
	}
	for i := range real {
		between[rk[i]] = 0
	}
	for r := 1; r < maxRank; r++ {
		if opt.tracks || between[r] == 0 || (heads[r] != 1 && heads[r] != 2) {
			continue
		}
		targetGap := r
		if heads[r] == 1 {
			targetGap = r - 1
		}
		shift := min(opt.headRoom/2, gapUnder[targetGap]/2)
		if heads[r] == 1 {
			gapUnder[r-1] -= shift
			gapUnder[r] += shift
		} else {
			gapUnder[r-1] += shift
			gapUnder[r] -= shift
		}
	}
	inset := func(d int) float64 {
		if kind[d] == kindDummy && between[rk[d]] != 0 && !opt.tracks {
			return (bandBottom[rk[d]] - bandTop[rk[d]]) / 4
		}
		return 0
	}

	margin, leastPitch, mostPitch := levelMargin, levelPitch, levelPitch
	if opt.tracks {
		margin, leastPitch, mostPitch = trackMargin, trackPitch, trackSpread
		if opt.style == FlowDocument {
			margin, leastPitch, mostPitch = levelPitch, levelPitch, levelPitch
		}
	}
	below := make([]int, maxRank+1)
	for r := range maxRank {
		if empty != nil && empty[r] != 0 {
			continue
		}
		next := r + 1
		for next < maxRank && empty != nil && empty[next] != 0 {
			next++
		}
		below[r] = next
	}
	endMargin := func(lead float64) float64 {
		if !opt.tracks && lead > 0 {
			return max(margin, lead+12)
		}
		return max(margin, lead)
	}
	if pieces != nil {
		room := make([]float64, maxRank+1)
		for r := range maxRank {
			if empty != nil && empty[r] != 0 {
				continue
			}
			for rr := r; rr < below[r]; rr++ {
				room[r] += gapUnder[rr]
			}
		}
		pieces.wide = make([]uint8, len(pieces.from))
		for k := range pieces.from {
			if math.Abs(pieces.from[k]-pieces.to[k]) > levelWide*room[pieces.rank[k]] {
				pieces.wide[k] = 1
			}
		}
		tall := make([]float64, maxRank+1)
		assignTracks(pieces, trackCount, !opt.tracks, room, tall)
		for r := range maxRank {
			if empty != nil && empty[r] != 0 {
				continue
			}
			topM := endMargin(gapTopLead[r])
			botM := endMargin(gapBotLead[below[r]])
			need := 0.0
			if trackCount[r] > 0 {
				need = max(need, topM+botM+float64(trackCount[r]-1)*leastPitch)
			} else if tall[r] > 0 {
				need = max(need, min(maxGapMult*opt.rankSep, tall[r]))
			}
			if gapTopLead[r] > 0 || gapBotLead[below[r]] > 0 {
				need = max(need, gapTopLead[r]+gapBotLead[below[r]]+24)
			}
			if need > room[r] {
				gapUnder[r] += need - room[r]
			}
		}
	} else {
		for r := range maxRank {
			if empty != nil && empty[r] != 0 {
				continue
			}
			if gapTopLead[r] > 0 || gapBotLead[below[r]] > 0 {
				room := 0.0
				for rr := r; rr < below[r]; rr++ {
					room += gapUnder[rr]
				}
				need := gapTopLead[r] + gapBotLead[below[r]] + 24
				if need > room {
					gapUnder[r] += need - room
				}
			}
		}
	}

	y := 0.0
	for r := 0; r <= maxRank; r++ {
		bandH := 0.0
		for i := layerStart[r]; i < layerStart[r+1]; i++ {
			if h[order[i]] > bandH {
				bandH = h[order[i]]
			}
		}
		bandTop[r] = y
		bandBottom[r] = y + bandH
		y += bandH + gapUnder[r]
	}
	height := y

	trackY := func(pieceIdx, onTrack int) float64 {
		r := pieces.rank[pieceIdx]
		topM := endMargin(gapTopLead[r])
		botM := endMargin(gapBotLead[below[r]])
		top := bandBottom[r] + topM
		bottom := bandTop[below[r]] - botM
		count := pieces.levels[pieceIdx]
		if opt.tracks {
			count = trackCount[r]
		}
		pitch := 0.0
		if count > 1 {
			pitch = min(mostPitch, max(0, bottom-top)/float64(count-1))
		}
		return (top+bottom)/2 + (float64(onTrack)-float64(count-1)/2)*pitch
	}

	minX, maxX := math.Inf(1), math.Inf(-1)
	for i := range n {
		half := w[i] / 2
		if xs[i]-half < minX {
			minX = xs[i] - half
		}
		if xs[i]+half > maxX {
			maxX = xs[i] + half
		}
	}
	arrives := make([]uint8, maxRank+1)
	leaves := make([]uint8, maxRank+1)
	for i := range real {
		if kind[i] != kindNode || efk == nil {
			continue
		}
		if predStart[i+1] > predStart[i] {
			arrives[rk[i]] = 1
		}
		if succStart[i+1] > succStart[i] {
			leaves[rk[i]] = 1
		}
	}
	for i := range real {
		node := &nodes[i]
		r := node.rank
		node.x = xs[i] - minX
		if kind[i] == kindNode && leaves[r] != 0 && arrives[r] == 0 {
			node.y = bandBottom[r] - node.h/2
		} else if kind[i] == kindNode && arrives[r] != 0 && leaves[r] == 0 {
			node.y = bandTop[r] + node.h/2
		} else {
			node.y = (bandTop[r] + bandBottom[r]) / 2
		}
	}

	for ei := range m {
		e := &edges[ei]
		firstIdx, lastIdx := e.tail, e.head
		firstDx, lastDx := e.tailDx, e.headDx
		if e.reversed {
			firstIdx, lastIdx = lastIdx, firstIdx
			firstDx, lastDx = lastDx, firstDx
		}
		first, last := nodes[firstIdx], nodes[lastIdx]
		pts := []float64{first.x + firstDx, first.y + first.h/2}
		d0 := firstDummy[ei]
		if pieces != nil && pieceStart[ei+1] > pieceStart[ei] {
			for k := pieceStart[ei]; k < pieceStart[ei+1]; k++ {
				if pieces.track[k] >= 0 && (opt.tracks || pieces.wide[k] == 1) {
					across := trackY(k, pieces.track[k])
					pts = append(pts, pieces.from[k]-minX, across, pieces.to[k]-minX, across)
				} else if pieces.track[k] > 0 {
					pts = append(pts, pieces.from[k]-minX, trackY(k, pieces.track[k]-1))
				}
				d := pieces.lower[k]
				if d < 0 {
					continue
				}
				pts = append(pts, xs[d]-minX, bandTop[rk[d]]+inset(d))
				if bandBottom[rk[d]] > bandTop[rk[d]] {
					pts = append(pts, xs[d]-minX, bandBottom[rk[d]]-inset(d))
				}
			}
		} else if d0 >= 0 {
			for d, end := d0, d0+edgeSpan[ei]-1; d < end; d++ {
				if onLine[d] != 0 {
					continue
				}
				xAt := xs[d] - minX
				top := bandTop[rk[d]]
				bottom := bandBottom[rk[d]]
				pts = append(pts, xAt, top+inset(d))
				if bottom > top {
					pts = append(pts, xAt, bottom-inset(d))
				}
			}
		}
		pts = append(pts, last.x+lastDx, last.y-last.h/2)
		if e.reversed {
			for i, j := 0, len(pts)-2; i < j; i, j = i+2, j-2 {
				pts[i], pts[j] = pts[j], pts[i]
				pts[i+1], pts[j+1] = pts[j+1], pts[i+1]
			}
		}
		e.points = pts
		ln := labelNode[ei]
		if ln >= 0 {
			e.labelX = xs[ln] - minX
			e.labelY = (bandTop[rk[ln]] + bandBottom[rk[ln]]) / 2
		} else if e.labelW > 0 {
			e.labelX = (pts[0] + pts[len(pts)-2]) / 2
			e.labelY = (pts[1] + pts[len(pts)-1]) / 2
		}
	}

	for _, branch := range short {
		branch.align(nodes, edges, g, xs, opt)
	}
	return layeredResult{width: maxX - minX, height: height}
}

// widenForEndLabels grows a node's cross-flow size when multiple edges sharing
// one side carry cardinality end-labels that need room between parallel ports.
func widenForEndLabels(g *lGraph, nodes []lNode, efk, etk []endKind) {
	for v := range g.real {
		if nodes[v].kind != kindNode {
			continue
		}
		needSpan := 0.0
		for side := range 2 {
			start, list, kinds, segRoom := g.succStart, g.succE, efk, g.efRoom
			if side == 0 {
				start, list, kinds, segRoom = g.predStart, g.predE, etk, g.etRoom
			}
			if segRoom == nil {
				continue
			}
			var ids []int
			hasExtra := false
			for k := start[v]; k < start[v+1]; k++ {
				seg := list[k]
				if kinds[seg] == endHeld {
					continue
				}
				ids = append(ids, seg)
				if segRoom[seg] > portPitch {
					hasExtra = true
				}
			}
			if !hasExtra || len(ids) < 2 {
				continue
			}
			other := g.et
			if side == 0 {
				other = g.ef
			}
			slices.SortFunc(ids, func(a, b int) int {
				if c := cmp.Compare(g.pos[other[a]], g.pos[other[b]]); c != 0 {
					return c
				}
				return cmp.Compare(a, b)
			})
			total := 0.0
			for k := 1; k < len(ids); k++ {
				total += max(portPitch, segRoom[ids[k-1]], segRoom[ids[k]])
			}
			needSpan = max(needSpan, total)
		}
		if needSpan > nodes[v].span {
			delta := needSpan - nodes[v].span
			nodes[v].w += delta
			nodes[v].span += delta
			nodes[v].grown = true
			g.w[v] = nodes[v].w
		}
	}
}

func sideEnds(g *lGraph, v, side int, span float64, kinds []endKind, segRoom []float64) (ids []int, room []float64, total float64) {
	start, list, other := g.succStart, g.succE, g.et
	if side == 0 {
		start, list, other = g.predStart, g.predE, g.ef
	}
	for k := start[v]; k < start[v+1]; k++ {
		if kinds[list[k]] != endHeld {
			ids = append(ids, list[k])
		}
	}
	if len(ids) < 2 {
		if len(ids) == 1 {
			room = []float64{0}
		}
		return ids, room, 0
	}
	slices.SortFunc(ids, func(a, b int) int {
		if c := cmp.Compare(g.pos[other[a]], g.pos[other[b]]); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	room = make([]float64, len(ids))
	if segRoom != nil {
		hasExtra := false
		for _, id := range ids {
			if segRoom[id] > portPitch {
				hasExtra = true
				break
			}
		}
		if hasExtra {
			sum := 0.0
			for k := 1; k < len(ids); k++ {
				room[k] = max(portPitch, segRoom[ids[k-1]], segRoom[ids[k]])
				sum += room[k]
			}
			if sum > span && sum > 0 {
				scale := span / sum
				for k := 1; k < len(ids); k++ {
					room[k] *= scale
				}
				return ids, room, span
			}
			return ids, room, sum
		}
	}
	fill := func(share func(leaves, same bool) float64) float64 {
		sum := 0.0
		room[0] = 0
		for k := 1; k < len(ids); k++ {
			same := kinds[ids[k]] == kinds[ids[k-1]]
			room[k] = share(same && kinds[ids[k]] == endLeaves, same)
			sum += room[k]
		}
		return sum
	}
	units := fill(func(bool, bool) float64 { return 1 })
	if span/units < minPitch {
		units = fill(func(leaves, _ bool) float64 {
			if leaves {
				return 0.5
			}
			return 1
		})
	}
	if span/units < minPitch {
		units = fill(func(_, same bool) float64 {
			if same {
				return 0
			}
			return 1
		})
	}
	if units == 0 {
		return ids, room, 0
	}
	pitch := min(portPitch, span/units)
	for k := 1; k < len(ids); k++ {
		room[k] *= pitch
	}
	return ids, room, units * pitch
}

func spread(g *lGraph, nodes []lNode, efk, etk []endKind) {
	for v := range g.real {
		span := min(nodes[v].span, g.w[v])
		if span <= 0 || nodes[v].kind != kindNode {
			continue
		}
		for side := range 2 {
			kinds, dx, segRoom := efk, g.efd, g.efRoom
			if side == 0 {
				kinds, dx, segRoom = etk, g.etd, g.etRoom
			}
			ids, room, total := sideEnds(g, v, side, span, kinds, segRoom)
			if total == 0 {
				continue
			}
			at := -total / 2
			for k := range ids {
				at += room[k]
				dx[ids[k]] = at
			}
		}
	}
}

func follow(g *lGraph, empty []uint8, e, side int) int {
	if empty == nil {
		return e
	}
	for range 100000 {
		u := g.et[e]
		if side == 0 {
			u = g.ef[e]
		}
		if g.kind[u] != kindDummy || empty[g.rank[u]] == 0 {
			break
		}
		if side == 0 {
			e = g.predE[g.predStart[u]]
		} else {
			e = g.succE[g.succStart[u]]
		}
	}
	return e
}

func alignPorts(g *lGraph, xs []float64, empty []uint8) {
	for _, spec := range [2]struct {
		r    int
		kind nodeKind
	}{{0, kindStartPort}, {g.maxRank, kindEndPort}} {
		s, end := g.layerStart[spec.r], g.layerStart[spec.r+1]
		var to []float64
		for i := s; i < end; i++ {
			v := g.order[i]
			start := spec.kind == kindStartPort
			deg := g.predStart[v+1] - g.predStart[v]
			if start {
				deg = g.succStart[v+1] - g.succStart[v]
			}
			if g.kind[v] != spec.kind || deg != 1 {
				break
			}
			var e int
			var at float64
			if start {
				e = follow(g, empty, g.succE[g.succStart[v]], 1)
				at = xs[g.et[e]] + g.etd[e]
			} else {
				e = follow(g, empty, g.predE[g.predStart[v]], 0)
				at = xs[g.ef[e]] + g.efd[e]
			}
			if len(to) > 0 && at < to[len(to)-1]+twinTol {
				break
			}
			to = append(to, at)
		}
		if len(to) == 0 || len(to) != end-s {
			continue
		}
		for i := s; i < end; i++ {
			xs[g.order[i]] = to[i-s]
		}
	}
}

func freeEnds(g *lGraph, efk, etk []endKind) [2][]int {
	free := [2][]int{make([]int, g.n), make([]int, g.n)}
	for e := range g.ef {
		if etk[e] != endHeld {
			free[0][g.et[e]]++
		}
		if efk[e] != endHeld {
			free[1][g.ef[e]]++
		}
	}
	return free
}

func alignLabels(g *lGraph, nodes []lNode, xs []float64, free [2][]int, opt layeredOptions, empty []uint8) {
	sep := opt.edgeSep
	placed := func(v int) bool {
		return g.kind[v] == kindLabel || (g.kind[v] == kindDummy && !(empty != nil && empty[g.rank[v]] == 1))
	}
	endInfo := func(e, side int) (float64, int) {
		u := g.et[e]
		x := xs[u] + g.etd[e]
		if side == 0 {
			u = g.ef[e]
			x = xs[u] + g.efd[e]
		}
		deg := 0
		if u < g.real && nodes[u].kind == kindNode {
			deg = free[1-side][u]
		}
		return x, deg
	}
	roomOf := func(v int) (float64, float64) {
		s := g.layerStart[g.rank[v]]
		i := s + g.pos[v]
		clearDist := func(other int) float64 {
			gap := sep / 2
			if g.kind[other] == kindNode {
				gap = opt.nodeSep/2 + sep/2
			} else if g.kind[other] == g.kind[v] {
				gap = sep
			}
			return g.w[other]/2 + g.w[v]/2 + gap
		}
		lo, hi := math.Inf(-1), math.Inf(1)
		if i > s {
			lo = xs[g.order[i-1]] + clearDist(g.order[i-1])
		}
		if i+1 < g.layerStart[g.rank[v]+1] {
			hi = xs[g.order[i+1]] - clearDist(g.order[i+1])
		}
		return lo, hi
	}
	choose := func(x, upX float64, upDeg int, downX float64, downDeg int, lo, hi float64) float64 {
		upFirst := math.Abs(upX-x) <= math.Abs(downX-x)
		if upDeg != downDeg {
			upFirst = upDeg < downDeg
		}
		first, second := downX, upX
		if upFirst {
			first, second = upX, downX
		}
		if first >= lo && first <= hi {
			return first
		}
		if second >= lo && second <= hi {
			return second
		}
		return max(lo, min(hi, first))
	}

	done := make([]uint8, g.n)
	var chain []int
	for r := 1; r < g.maxRank; r++ {
		for i := g.layerStart[r]; i < g.layerStart[r+1]; i++ {
			if !placed(g.order[i]) || done[g.order[i]] != 0 {
				continue
			}
			top := g.order[i]
			for isDummy(g.kind[g.ef[g.predE[g.predStart[top]]]]) {
				top = g.ef[g.predE[g.predStart[top]]]
			}
			bottom := top
			lo, hi := math.Inf(-1), math.Inf(1)
			chain = chain[:0]
			for d := top; isDummy(g.kind[d]); d = g.et[g.succE[g.succStart[d]]] {
				bottom = d
				if !placed(d) {
					continue
				}
				done[d] = 1
				chain = append(chain, d)
				least, most := roomOf(d)
				if least > lo {
					lo = least
				}
				if most < hi {
					hi = most
				}
			}
			if lo <= hi {
				upX, upDeg := endInfo(g.predE[g.predStart[top]], 0)
				downX, downDeg := endInfo(g.succE[g.succStart[bottom]], 1)
				x := choose(xs[chain[0]], upX, upDeg, downX, downDeg, lo, hi)
				for _, d := range chain {
					xs[d] = x
				}
				continue
			}
			for _, d := range chain {
				least, most := roomOf(d)
				if least > most {
					continue
				}
				upX, upDeg := endInfo(follow(g, empty, g.predE[g.predStart[d]], 0), 0)
				downX, downDeg := endInfo(follow(g, empty, g.succE[g.succStart[d]], 1), 1)
				xs[d] = choose(xs[d], upX, upDeg, downX, downDeg, least, most)
			}
		}
	}
}

func settle(g *lGraph, nodes []lNode, xs []float64, efk, etk []endKind, free [2][]int, empty []uint8) {
	wanted := func(e, side, v int, span float64, again bool) float64 {
		if free[side][v] < 2 {
			return 0
		}
		e = follow(g, empty, e, side)
		u := g.et[e]
		point := xs[u] + g.etd[e]
		if side == 0 {
			u = g.ef[e]
			point = xs[u] + g.efd[e]
		}
		if again && math.Abs(point-xs[v]) <= span/2+inLine {
			return max(-span/2, min(span/2, point-xs[v]))
		}
		middle, width := point, 0.0
		otherKinds := etk
		if side == 0 {
			otherKinds = efk
		}
		if u < g.real && nodes[u].kind == kindNode && otherKinds[e] != endHeld && free[1-side][u] >= 2 {
			width = max(0, min(nodes[u].span, g.w[u]))
			if width > 0 {
				middle = xs[u]
			}
		}
		lo := max(xs[v]-span/2, middle-width/2)
		hi := min(xs[v]+span/2, middle+width/2)
		if lo > hi+inLine {
			lean := max(0, span/2-leanClear)
			return max(-lean, min(lean, point-xs[v]))
		}
		place := (xs[v]*width + middle*span) / (width + span)
		return max(lo, min(hi, place)) - xs[v]
	}

	type sideGroup struct {
		v, side  int
		span     float64
		ids, all []int
		room     []float64
	}
	var sides []sideGroup
	for v := range g.real {
		span := min(nodes[v].span, g.w[v])
		if span <= 0 || nodes[v].kind != kindNode {
			continue
		}
		for side := range 2 {
			other, start, list, kinds, segRoom := g.et, g.succStart, g.succE, efk, g.efRoom
			if side == 0 {
				other, start, list, kinds, segRoom = g.ef, g.predStart, g.predE, etk, g.etRoom
			}
			ids, room, _ := sideEnds(g, v, side, span, kinds, segRoom)
			if len(ids) == 0 {
				continue
			}
			all := make([]int, 0, start[v+1]-start[v])
			for k := start[v]; k < start[v+1]; k++ {
				all = append(all, list[k])
			}
			slices.SortFunc(all, func(a, b int) int {
				if c := cmp.Compare(g.pos[other[a]], g.pos[other[b]]); c != 0 {
					return c
				}
				return cmp.Compare(a, b)
			})
			sides = append(sides, sideGroup{v: v, side: side, span: span, ids: ids, room: room, all: all})
		}
	}

	for pass, moved := 0, true; moved && pass < 6; pass++ {
		moved = false
		for _, sg := range sides {
			kinds, dx := efk, g.efd
			if sg.side == 0 {
				kinds, dx = etk, g.etd
			}
			k := 0
			lo := -sg.span / 2
			for i := 0; i <= len(sg.all); i++ {
				held := i < len(sg.all) && kinds[sg.all[i]] == endHeld
				if i < len(sg.all) && !held {
					continue
				}
				size := 0
				for j := i - 1; j >= 0 && kinds[sg.all[j]] != endHeld; j-- {
					size++
				}
				hi := sg.span / 2
				if held {
					hi = dx[sg.all[i]] - portPitch
				}
				if size > 0 {
					var sum []float64
					var count []int
					before := 0.0
					for j := range size {
						if j > 0 {
							before += sg.room[k+j]
						}
						sum = append(sum, wanted(sg.ids[k+j], sg.side, sg.v, sg.span, pass > 0)-before)
						count = append(count, 1)
						together := j > 0 && sg.room[k+j] == 0
						for len(sum) > 1 && (together || sum[len(sum)-2]/float64(count[len(count)-2]) > sum[len(sum)-1]/float64(count[len(count)-1])) {
							together = false
							top := sum[len(sum)-1]
							pooled := count[len(count)-1]
							sum = sum[:len(sum)-1]
							count = count[:len(count)-1]
							sum[len(sum)-1] += top
							count[len(count)-1] += pooled
						}
					}
					total := before
					j := 0
					before = 0
					for b := range sum {
						var level float64
						if hi-total < lo {
							level = (lo + hi - total) / 2
						} else {
							level = max(lo, min(hi-total, sum[b]/float64(count[b])))
						}
						for range count[b] {
							if j > 0 {
								before += sg.room[k+j]
							}
							if math.Abs(dx[sg.ids[k+j]]-level-before) > 0.01 {
								moved = true
							}
							dx[sg.ids[k+j]] = level + before
							j++
						}
					}
					k += size
				}
				if held {
					lo = dx[sg.all[i]] + portPitch
				}
			}
		}
	}
}

func snap(g *lGraph, xs []float64, empty []uint8, opt layeredOptions) {
	passed := func(u int) bool {
		return empty != nil && g.kind[u] == kindDummy && empty[g.rank[u]] == 1
	}
	var a, b []int
	var da, db []float64
	for e := range g.ef {
		if passed(g.ef[e]) {
			continue
		}
		f := follow(g, empty, e, 1)
		a = append(a, g.ef[e])
		b = append(b, g.et[f])
		da = append(da, g.efd[e])
		db = append(db, g.etd[f])
	}
	off := func(k int) float64 { return xs[b[k]] + db[k] - xs[a[k]] - da[k] }
	block := make([]int, g.n)
	members := make([][]int, g.n)
	for i := range g.n {
		block[i] = i
		members[i] = []int{i}
	}
	join := func(x, y int) {
		keep, drop := block[x], block[y]
		if keep == drop {
			return
		}
		if len(members[keep]) < len(members[drop]) {
			keep, drop = drop, keep
		}
		for _, v := range members[drop] {
			block[v] = keep
			members[keep] = append(members[keep], v)
		}
		members[drop] = nil
	}
	var near []int
	for k := range a {
		d := math.Abs(off(k))
		if d < 0.01 {
			join(a[k], b[k])
		} else if d <= bendSnap {
			near = append(near, k)
		}
	}
	if len(near) == 0 {
		return
	}
	slices.SortFunc(near, func(x, y int) int {
		if c := cmp.Compare(math.Abs(off(x)), math.Abs(off(y))); c != 0 {
			return c
		}
		return cmp.Compare(x, y)
	})
	gap := func(v int) float64 { return halfRoom(g, opt, v) }
	free := func(id int, shift float64) bool {
		for _, v := range members[id] {
			s, end := g.layerStart[g.rank[v]], g.layerStart[g.rank[v]+1]
			i := s + g.pos[v]
			if i > s && block[g.order[i-1]] != id && xs[v]+shift-xs[g.order[i-1]] < gap(v)+gap(g.order[i-1])-0.01 {
				return false
			}
			if i+1 < end && block[g.order[i+1]] != id && xs[g.order[i+1]]-xs[v]-shift < gap(v)+gap(g.order[i+1])-0.01 {
				return false
			}
		}
		return true
	}
	for _, k := range near {
		d := off(k)
		if math.Abs(d) < 0.01 {
			join(a[k], b[k])
			continue
		}
		if math.Abs(d) > bendSnap || block[a[k]] == block[b[k]] {
			continue
		}
		upper, lower := block[a[k]], block[b[k]]
		first, second := lower, upper
		if len(members[upper]) <= len(members[lower]) {
			first, second = upper, lower
		}
		for _, id := range [2]int{first, second} {
			shift := -d
			if id == upper {
				shift = d
			}
			if math.Abs(d) > snapLimit {
				allDummy := true
				for _, v := range members[id] {
					if g.kind[v] != kindDummy {
						allDummy = false
						break
					}
				}
				if !allDummy {
					continue
				}
			}
			if !free(id, shift) {
				continue
			}
			for _, v := range members[id] {
				xs[v] += shift
			}
			join(a[k], b[k])
			break
		}
	}
}

func emptyRanks(g *lGraph) []uint8 {
	empty := make([]uint8, g.maxRank+1)
	anyEmpty := false
	for r := 1; r < g.maxRank; r++ {
		only := g.layerStart[r+1] > g.layerStart[r]
		for i := g.layerStart[r]; only && i < g.layerStart[r+1]; i++ {
			if g.kind[g.order[i]] != kindDummy {
				only = false
			}
		}
		if only {
			empty[r] = 1
			anyEmpty = true
		}
	}
	if !anyEmpty {
		return nil
	}
	return empty
}

func straighten(g *lGraph, xs []float64, empty []uint8, firstDummy, edgeSpan []int, sep float64, onLine []uint8) {
	want := make([]float64, len(xs))
	from := make([]float64, len(xs))
	to := make([]float64, len(xs))
	for ei := range firstDummy {
		d0 := firstDummy[ei]
		if d0 < 0 {
			continue
		}
		end := d0 + edgeSpan[ei] - 1
		base := g.rank[d0]
		for d := d0; d < end; d++ {
			if empty[base+d-d0] == 0 {
				continue
			}
			last := d
			for last+1 < end && empty[base+last+1-d0] != 0 {
				last++
			}
			above := g.predE[g.predStart[d]]
			below := g.succE[g.succStart[last]]
			x0 := xs[g.ef[above]] + g.efd[above]
			x1 := xs[g.et[below]] + g.etd[below]
			steps := float64(last - d + 2)
			for k := d; k <= last; k++ {
				want[k] = x0 + (x1-x0)*float64(k-d+1)/steps
				from[k] = x0
				to[k] = x1
			}
			d = last
		}
	}
	var twins []int
	for r := 1; r < g.maxRank; r++ {
		if empty[r] == 0 {
			continue
		}
		s, end := g.layerStart[r], g.layerStart[r+1]
		row := slices.Clone(g.order[s:end])
		slices.SortFunc(row, func(a, b int) int {
			if c := cmp.Compare(from[a], from[b]); c != 0 {
				return c
			}
			if c := cmp.Compare(to[a], to[b]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		for i := 0; i < len(row); {
			twins = twins[:0]
			j := i
			for ; j < len(row) && math.Abs(from[row[j]]-from[row[i]]) < twinTol && math.Abs(to[row[j]]-to[row[i]]) < twinTol; j++ {
				twins = append(twins, row[j])
			}
			slices.SortFunc(twins, func(a, b int) int { return cmp.Compare(g.pos[a], g.pos[b]) })
			for k, d := range twins {
				xs[d] = want[d] + (float64(k)-float64(len(twins)-1)/2)*sep
				if len(twins) == 1 || sep == 0 {
					onLine[d] = 1
				}
			}
			i = j
		}
	}
}

func pastLabels(g *lGraph, xs []float64, firstDummy, edgeSpan []int, clear float64, onLine []uint8) {
	labelled := make([]uint8, g.maxRank+1)
	anyLabelled := false
	for r := 1; r < g.maxRank; r++ {
		labels, others := false, false
		for i := g.layerStart[r]; i < g.layerStart[r+1]; i++ {
			k := g.kind[g.order[i]]
			if k == kindLabel {
				labels = true
			} else if k != kindDummy {
				others = true
			}
		}
		if labels && !others {
			labelled[r] = 1
			anyLabelled = true
		}
	}
	if !anyLabelled {
		return
	}
	for ei := range firstDummy {
		d0 := firstDummy[ei]
		if d0 < 0 {
			continue
		}
		for d, end := d0, d0+edgeSpan[ei]-1; d < end; d++ {
			if g.kind[d] != kindDummy || labelled[g.rank[d]] == 0 {
				continue
			}
			first, last := d, d
			for first > d0 && onLine[first-1] != 0 {
				first--
			}
			for last+1 < end && onLine[last+1] != 0 {
				last++
			}
			above := g.predE[g.predStart[first]]
			below := g.succE[g.succStart[last]]
			from := xs[g.ef[above]] + g.efd[above]
			to := xs[g.et[below]] + g.etd[below]
			lo := min(from, to) - clear
			hi := max(from, to) + clear
			free := true
			r := g.rank[d]
			for i := g.layerStart[r]; free && i < g.layerStart[r+1]; i++ {
				label := g.order[i]
				if g.kind[label] == kindLabel && xs[label]+g.w[label]/2 > lo && xs[label]-g.w[label]/2 < hi {
					free = false
				}
			}
			if !free {
				continue
			}
			onLine[d] = 1
			steps := float64(last - first + 2)
			for k := first; k <= last; k++ {
				xs[k] = from + (to-from)*float64(k-first+1)/steps
			}
		}
	}
}

func (g *lGraph) band(r int) []int { return g.order[g.layerStart[r]:g.layerStart[r+1]] }
