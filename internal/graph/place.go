package graph

import (
	"cmp"
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

func (l *layout) layoutOptions() layeredOptions {
	defaultCurve := resolveCurve("", l.opts.DefaultEdgeStyle())
	tracks := defaultCurve.usesTracks()
	straight := defaultCurve == curveLinear

	// If every non-loop edge carries an explicit curve override with an agreed
	// track/linear mode, let that override drive gap track allocation too.
	hasNonLoop := false
	allExplicit := true
	allTracks := true
	allLinear := true
	for _, r := range l.relations {
		if r.loop {
			continue
		}
		hasNonLoop = true
		if !r.explicitCurve {
			allExplicit = false
			break
		}
		if !r.curve.usesTracks() {
			allTracks = false
		}
		if r.curve != curveLinear {
			allLinear = false
		}
	}
	if hasNonLoop && allExplicit {
		tracks = allTracks
		straight = allLinear
	}

	nodeSep, edgeSep, portSep := defaultNodeSep, defaultEdgeSep, defaultPortSep
	if l.style != 0 {
		edgeSep = 6
	}
	if l.style == FlowDocument || l.style == StateDocument {
		// Header and frame insets already clear the boundary ports.
		nodeSep, portSep = 28, 0
	}
	rankSep := defaultRankSep
	switch l.style {
	case ClassDocument:
		nodeSep, rankSep = 40, 60
	case EntityDocument:
		nodeSep = 70
	}
	return layeredOptions{
		style:    l.style,
		nodeSep:  nodeSep,
		edgeSep:  edgeSep,
		rankSep:  rankSep,
		portSep:  portSep,
		tracks:   tracks,
		straight: straight,
		headRoom: arrow.trim(),
	}
}

func (l *layout) place() {
	opt := l.layoutOptions()
	if l.lanes != nil {
		l.placeSwimlanes(opt)
		return
	}
	if len(l.vertices) <= 1 {
		return
	}

	components := l.connectedComponents()
	limit := 0.0
	if l.opts.MaxWidth > 0 {
		limit = l.opts.MaxWidth - 2*l.opts.Padding
	}
	gap := opt.nodeSep
	var x, y, rowHeight, totalW float64
	for _, comp := range components {
		w, h := l.placeComponent(comp, opt)
		if limit > 0 && x > 0 && x+w > limit {
			y += rowHeight + gap
			x = 0
			rowHeight = 0
		}
		l.shiftComponent(comp, x, y)
		totalW = max(totalW, x+w)
		rowHeight = max(rowHeight, h)
		x += w + gap
	}
	l.width = totalW
	l.height = y + rowHeight
}

type graphComponent struct {
	vertices  []int
	relations []int
	minSeq    int
}

// connectedComponents partitions all groups and nodes into disconnected parts
// while preserving source declaration order.
func (l *layout) connectedComponents() []graphComponent {
	n := len(l.vertices)
	parent := make([]int, n)
	for i := 1; i < n; i++ {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	join := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	for i := 1; i < n; i++ {
		if p := l.vertices[i].parent; p > 0 {
			join(i, p)
		}
	}
	for _, r := range l.relations {
		join(r.from, r.to)
	}

	byRoot := make(map[int]int)
	var comps []graphComponent
	for i := 1; i < n; i++ {
		root := find(i)
		idx, ok := byRoot[root]
		if !ok {
			idx = len(comps)
			byRoot[root] = idx
			comps = append(comps, graphComponent{minSeq: l.vertices[i].seq})
		}
		comps[idx].vertices = append(comps[idx].vertices, i)
		if l.vertices[i].seq < comps[idx].minSeq {
			comps[idx].minSeq = l.vertices[i].seq
		}
	}
	for ri, r := range l.relations {
		idx := byRoot[find(r.from)]
		comps[idx].relations = append(comps[idx].relations, ri)
	}
	slices.SortStableFunc(comps, func(a, b graphComponent) int {
		return cmp.Compare(a.minSeq, b.minSeq)
	})
	return comps
}

func (l *layout) placeComponent(comp graphComponent, opt layeredOptions) (float64, float64) {
	index := make(map[int]int, len(comp.vertices))
	cnodes := make([]cNode, len(comp.vertices))
	for i, vid := range comp.vertices {
		index[vid] = i
		v := l.vertices[vid]
		isGroup := l.isGroup(vid)
		sideways := l.vertexDirection(vid).horizontal
		cn := cNode{
			w:         v.w,
			h:         v.h,
			parent:    -1,
			isGroup:   isGroup,
			decision:  l.style == FlowDocument && v.shape == "diamond",
			hasDir:    v.hasDir,
			dir:       v.dir,
			padX:      v.padX,
			padTop:    v.padTop,
			padBottom: v.padBottom,
			seq:       v.seq,
			vertexID:  vid,
		}
		if isGroup {
			cn.span = math.Inf(1)
			if v.title.w > 0 {
				cn.minW = v.title.w + 2*v.padX
			}
		} else {
			cn.span = v.shape.span(v.w, v.h, sideways)
		}
		cnodes[i] = cn
	}
	for i, vid := range comp.vertices {
		if p := l.vertices[vid].parent; p > 0 {
			if pi, ok := index[p]; ok {
				cnodes[i].parent = pi
			}
		}
	}

	// Build edges and reserve space for self-loops beside their host nodes.
	type edgePair struct{ a, b int }
	pairCount := make(map[edgePair]int, len(comp.relations))
	for _, ri := range comp.relations {
		r := l.relations[ri]
		if r.loop {
			continue
		}
		src, dst := index[r.from], index[r.to]
		pairCount[edgePair{min(src, dst), max(src, dst)}]++
	}
	cedges := make([]cEdge, len(comp.relations))
	adjacentCross := make([]float64, len(comp.vertices))
	for i, ri := range comp.relations {
		r := l.relations[ri]
		src, dst := index[r.from], index[r.to]
		ce := cEdge{
			src:    src,
			dst:    dst,
			minlen: r.minLen,
		}
		if r.label.h > 0 {
			box := r.label.labelBox(scene.Point{})
			ce.labelW, ce.labelH = box.w+2, box.h
		}
		d := l.vertexDirection(r.from)
		var startCross, endCross float64
		if r.startLabel.h > 0 {
			room := r.startLabel.endLabelRoom(r.start.reach())
			startCross, ce.startLead = d.size(room.X, room.Y)
		}
		if r.endLabel.h > 0 {
			room := r.endLabel.endLabelRoom(r.end.reach())
			endCross, ce.endLead = d.size(room.X, room.Y)
		}
		// Match cross-flow port spacing at both ends for parallel edges so
		// cardinalities fit between neighbors while keeping edges dead straight.
		if portRoom := max(startCross, endCross); portRoom > 0 {
			if r.loop || pairCount[edgePair{min(src, dst), max(src, dst)}] > 1 {
				ce.startCross = portRoom + 3
				ce.endCross = portRoom + 3
			}
			if !r.loop {
				adjacentCross[src] = max(adjacentCross[src], portRoom+3)
				adjacentCross[dst] = max(adjacentCross[dst], portRoom+3)
			}
		}
		cedges[i] = ce
	}
	// For an isolated chain, padDrawing can size the actual loop on
	// the left instead of reserving unused space on both sides.
	singleChain := len(comp.vertices) == len(l.vertices)-1 && len(comp.relations) == len(comp.vertices)
	if singleChain {
		in, out := make([]bool, len(cnodes)), make([]bool, len(cnodes))
		for _, e := range cedges {
			if e.src == e.dst {
				continue
			}
			if in[e.dst] || out[e.src] {
				singleChain = false
				break
			}
			in[e.dst], out[e.src] = true, true
		}
	}
	loopCount := make([]int, len(comp.vertices))
	for i, ri := range comp.relations {
		r := l.relations[ri]
		if !r.loop {
			continue
		}
		src := index[r.from]
		ce := cedges[i]
		d := l.vertexDirection(r.from)
		k := loopCount[src]
		loopCount[src]++
		if singleChain && l.compactLoop(r) {
			continue
		}
		reach := loopBaseReach + float64(k)*8
		if r.startLabel.h > 0 || r.endLabel.h > 0 {
			extra := max(ce.startCross, ce.endCross, ce.startLead, ce.endLead) + adjacentCross[src]
			reach = max(reach, 36+float64(k)*10, extra)
		}
		extra := reach + 12
		if d.horizontal {
			if r.label.h > 0 {
				extra += r.label.h + 8
			}
			cnodes[src].h += 2 * extra
		} else {
			if r.label.w > 0 {
				extra += r.label.w + 12
			}
			cnodes[src].w += 2 * extra
		}
		cnodes[src].loopReserve += extra
	}

	res := compoundLayout(cnodes, cedges, l.levels[0].direction, opt)

	for i, vid := range comp.vertices {
		cn := cnodes[i]
		v := &l.vertices[vid]
		if cn.isGroup {
			v.w, v.h = cn.w, cn.h
		} else if cn.grown {
			d := l.vertexDirection(vid)
			if d.horizontal {
				v.h = cn.h - 2*cn.loopReserve
				if v.shape.elliptical() && v.shape != "ellipse" {
					v.w = v.h
				}
			} else {
				v.w = cn.w - 2*cn.loopReserve
				if v.shape.elliptical() && v.shape != "ellipse" {
					v.h = v.w
				}
			}
		}
		v.x = cn.x - v.w/2
		v.y = cn.y - v.h/2
	}
	for i, ri := range comp.relations {
		r := &l.relations[ri]
		r.route = cedges[i].route
		r.labelAt = scene.Point{X: cedges[i].labelX, Y: cedges[i].labelY}
	}
	return res.width, res.height
}

func (l *layout) shiftComponent(comp graphComponent, dx, dy float64) {
	if dx == 0 && dy == 0 {
		return
	}
	for _, vid := range comp.vertices {
		l.vertices[vid].x += dx
		l.vertices[vid].y += dy
	}
	for _, ri := range comp.relations {
		r := &l.relations[ri]
		for k := 0; k < len(r.route); k += 3 {
			r.route[k] += dx
			r.route[k+1] += dy
		}
		r.labelAt.X += dx
		r.labelAt.Y += dy
	}
}
