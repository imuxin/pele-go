package graph

import (
	"cmp"
	"math"
	"slices"
)

type cSide uint8

const (
	sideTop cSide = iota
	sideRight
	sideBottom
	sideLeft
)

func startSideOf(d direction) cSide {
	if d.horizontal {
		if d.reverse {
			return sideRight
		}
		return sideLeft
	}
	if d.reverse {
		return sideBottom
	}
	return sideTop
}

func oppositeSide(s cSide) cSide {
	return (s + 2) & 3
}

type cNode struct {
	w, h        float64
	parent      int
	isGroup     bool
	decision    bool
	hasDir      bool
	dir         direction
	padX        float64
	padTop      float64
	padBottom   float64
	minW        float64
	seq         int
	span        float64
	x, y        float64
	grown       bool
	vertexID    int
	loopReserve float64
}

type cEdge struct {
	src, dst             int
	minlen               int
	labelW, labelH       float64
	startCross, endCross float64
	startLead, endLead   float64
	// x, y, axis triples; axis 0 is vertical flow into the point, 1 horizontal.
	route          []float64
	labelX, labelY float64
}

type compoundResult struct {
	width, height float64
}

type portEdge struct {
	e     int
	inner int
	out   bool
	side  cSide
	hint  float64
	px    float64
	py    float64
	route []float64
}

type levelEdge struct {
	e, a, b int
}

type cLevel struct {
	id     int
	dir    direction
	items  []int
	edges  []levelEdge
	ports  []*portEdge
	portOf map[int]*portEdge
	routes map[int][]float64
	x, y   float64
}

const (
	maxCompoundPorts = 40000
	maxOrderedPorts  = 400
	maxOrderedEdges  = 500
	flatSlack        = 1.5
	flatSpare        = 4.0
	crossingFan      = 24.0
	curvePieces      = 3
	cornerPieces     = 2
	stepPieces       = 3
	turnHandle       = 0.62
	maxInsert        = 128
)

type routeStyle uint8

const (
	styleCurved routeStyle = iota
	styleStepped
	styleLinear
)

func routeStyleOf(opt layeredOptions) routeStyle {
	if opt.tracks {
		return styleStepped
	}
	if opt.straight {
		return styleLinear
	}
	return styleCurved
}

type compoundSnapshot struct {
	nodes  []float64
	routes [][]float64
	labels []float64
	levels []float64
	total  compoundResult
}

func takeSnapshot(nodes []cNode, edges []cEdge, levels []*cLevel, total compoundResult) compoundSnapshot {
	at := make([]float64, 0, len(nodes)*4)
	for _, c := range nodes {
		at = append(at, c.x, c.y, c.w, c.h)
	}
	routes := make([][]float64, len(edges))
	labels := make([]float64, 0, len(edges)*2)
	for i, e := range edges {
		routes[i] = slices.Clone(e.route)
		labels = append(labels, e.labelX, e.labelY)
	}
	var places []float64
	for _, lv := range levels {
		places = append(places, lv.x, lv.y)
		for _, port := range lv.ports {
			places = append(places, port.px, port.py)
		}
	}
	return compoundSnapshot{nodes: at, routes: routes, labels: labels, levels: places, total: total}
}

func restoreSnapshot(s compoundSnapshot, nodes []cNode, edges []cEdge, levels []*cLevel) compoundResult {
	for i := range nodes {
		nodes[i].x = s.nodes[4*i]
		nodes[i].y = s.nodes[4*i+1]
		nodes[i].w = s.nodes[4*i+2]
		nodes[i].h = s.nodes[4*i+3]
	}
	for i := range edges {
		edges[i].route = s.routes[i]
		edges[i].labelX = s.labels[2*i]
		edges[i].labelY = s.labels[2*i+1]
	}
	k := 0
	for _, lv := range levels {
		lv.x = s.levels[k]
		lv.y = s.levels[k+1]
		k += 2
		for _, port := range lv.ports {
			port.px = s.levels[k]
			port.py = s.levels[k+1]
			k += 2
		}
	}
	return s.total
}

func shiftCompound(nodes []cNode, edges []cEdge, ox, oy float64) {
	for i := range nodes {
		nodes[i].x += ox
		nodes[i].y += oy
	}
	for i := range edges {
		r := edges[i].route
		for k := 0; k < len(r); k += 3 {
			r[k] += ox
			r[k+1] += oy
		}
		edges[i].labelX += ox
		edges[i].labelY += oy
	}
}

func routeCrossings(nodes []cNode, edges []cEdge, style routeStyle) int {
	size := 0
	for _, e := range edges {
		if e.src != e.dst && len(e.route) > 3 {
			size += (len(e.route)/3 - 1) * stepPieces
		}
	}
	if size == 0 {
		return 0
	}
	ax := make([]float64, size)
	ay := make([]float64, size)
	bx := make([]float64, size)
	by := make([]float64, size)
	low := make([]float64, size)
	high := make([]float64, size)
	owner := make([]int, size)
	ends := make([]uint8, size)
	count := 0
	top, bottom := math.Inf(1), math.Inf(-1)
	fromX, fromY, toX, toY := math.NaN(), math.NaN(), math.NaN(), math.NaN()

	add := func(ei int, part uint8, x0, y0, x1, y1 float64) {
		if math.Abs(x0-x1) < 1e-6 && math.Abs(y0-y1) < 1e-6 {
			return
		}
		p := count - 1
		on := p >= 0 && x0 == toX && y0 == toY && ((y1 == y0 && fromY == y0) || (x1 == x0 && fromX == x0))
		if on && owner[p] == ei && ends[p] == part && (x1-toX)*(toX-fromX)+(y1-toY)*(toY-fromY) >= 0 {
			toX, toY = x1, y1
			if fromX <= toX {
				ax[p], ay[p], bx[p], by[p] = fromX, fromY, toX, toY
			} else {
				ax[p], ay[p], bx[p], by[p] = toX, toY, fromX, fromY
			}
			low[p] = min(fromY, toY)
			high[p] = max(fromY, toY)
			top = min(top, low[p])
			bottom = max(bottom, high[p])
			return
		}
		if count >= len(ax) {
			ax = append(ax, 0)
			ay = append(ay, 0)
			bx = append(bx, 0)
			by = append(by, 0)
			low = append(low, 0)
			high = append(high, 0)
			owner = append(owner, 0)
			ends = append(ends, 0)
		}
		fromX, fromY, toX, toY = x0, y0, x1, y1
		if x0 <= x1 {
			ax[count], ay[count], bx[count], by[count] = x0, y0, x1, y1
		} else {
			ax[count], ay[count], bx[count], by[count] = x1, y1, x0, y0
		}
		low[count] = min(y0, y1)
		high[count] = max(y0, y1)
		owner[count] = ei
		ends[count] = part
		top = min(top, low[count])
		bottom = max(bottom, high[count])
		count++
	}

	for ei, e := range edges {
		if e.src == e.dst || len(e.route) < 6 {
			continue
		}
		r := e.route
		aligned := func(k int) bool {
			return math.Abs(r[k]-r[k-3]) < 0.01 || math.Abs(r[k+1]-r[k-2]) < 0.01
		}
		segLen := func(k int) float64 {
			return math.Abs(r[k]-r[k-3]) + math.Abs(r[k+1]-r[k-2])
		}
		turns := func(k int) bool {
			return style == styleCurved &&
				k > 0 && k < len(r)-3 &&
				aligned(k) && aligned(k+3) &&
				segLen(k) >= 0.01 && segLen(k+3) >= 0.01 &&
				(math.Abs(r[k]-r[k-3]) < 0.01) != (math.Abs(r[k+3]-r[k]) < 0.01)
		}
		atX, atY := r[0], r[1]
		for k := 3; k < len(r); k += 3 {
			var part uint8
			if k == 3 {
				part |= 1
			}
			if k == len(r)-3 {
				part |= 2
			}
			x0, y0 := atX, atY
			x1, y1 := r[k], r[k+1]
			atX, atY = x1, y1
			if aligned(k) || style == styleLinear {
				if !turns(k) {
					add(ei, part, x0, y0, x1, y1)
					continue
				}
				before := segLen(k)
				if turns(k - 3) {
					before /= 2
				}
				after := segLen(k + 3)
				if turns(k + 3) {
					after /= 2
				}
				ux := (x1 - r[k-3]) / segLen(k)
				uy := (y1 - r[k-2]) / segLen(k)
				vx := (r[k+3] - x1) / segLen(k+3)
				vy := (r[k+4] - y1) / segLen(k+3)
				sx, sy := x1-ux*before, y1-uy*before
				add(ei, part, x0, y0, sx, sy)
				c1x, c1y := x1-ux*before*(1-turnHandle), y1-uy*before*(1-turnHandle)
				c2x, c2y := x1+vx*after*(1-turnHandle), y1+vy*after*(1-turnHandle)
				atX, atY = x1+vx*after, y1+vy*after
				turnPart := part
				if k+3 == len(r)-3 {
					turnPart |= 2
				}
				px, py := sx, sy
				for i := 1; i <= cornerPieces; i++ {
					t := float64(i) / cornerPieces
					u := 1 - t
					x := u*u*u*sx + 3*u*u*t*c1x + 3*u*t*t*c2x + t*t*t*atX
					y := u*u*u*sy + 3*u*u*t*c1y + 3*u*t*t*c2y + t*t*t*atY
					add(ei, turnPart, px, py, x, y)
					px, py = x, y
				}
				continue
			}
			if style == styleStepped {
				down := r[k+2] == 0
				mx, my := (x0+x1)/2, y0
				if down {
					mx, my = x0, (y0+y1)/2
				}
				add(ei, part, x0, y0, mx, my)
				if down {
					add(ei, part, mx, my, x1, my)
					add(ei, part, x1, my, x1, y1)
				} else {
					add(ei, part, mx, my, mx, y1)
					add(ei, part, mx, y1, x1, y1)
				}
				continue
			}
			down := r[k+2] == 0
			var c float64
			if down {
				c = ease(x1-x0, y1-y0)
			} else {
				c = ease(y1-y0, x1-x0)
			}
			px, py := x0, y0
			for i := 1; i <= curvePieces; i++ {
				t := float64(i) / curvePieces
				u := 1 - t
				across := t * t * (3 - 2*t)
				along := 3*c*t*u*u + 3*(1-c)*t*t*u + t*t*t
				var x, y float64
				if down {
					x = x0 + (x1-x0)*across
					y = y0 + (y1-y0)*along
				} else {
					x = x0 + (x1-x0)*along
					y = y0 + (y1-y0)*across
				}
				add(ei, part, px, py, x, y)
				px, py = x, y
			}
		}
	}
	if count < 2 {
		return 0
	}
	bands := 1
	scale := 0.0
	if bottom > top {
		bands = max(1, int(math.Round(math.Sqrt(float64(count)))))
		scale = float64(bands) / (bottom - top)
	}
	bandOf := func(y float64) int {
		b := int(math.Floor((y - top) * scale))
		return max(0, min(bands-1, b))
	}
	first := make([]int, count)
	bandStart := make([]int, bands+1)
	for p := range count {
		first[p] = bandOf(low[p])
		for b, last := first[p], bandOf(high[p]); b <= last; b++ {
			bandStart[b+1]++
		}
	}
	for b := range bands {
		bandStart[b+1] += bandStart[b]
	}
	fill := slices.Clone(bandStart[:bands])
	inBand := make([]int, bandStart[bands])
	for p := range count {
		for b, last := first[p], bandOf(high[p]); b <= last; b++ {
			inBand[fill[b]] = p
			fill[b]++
		}
	}

	runs := make([]float64, len(edges)*8)
	inLine3 := func(r []float64, a, b, c int) bool {
		return (math.Abs(r[a]-r[b]) < inLine && math.Abs(r[a]-r[c]) < inLine) ||
			(math.Abs(r[a+1]-r[b+1]) < inLine && math.Abs(r[a+1]-r[c+1]) < inLine)
	}
	for ei, e := range edges {
		r := e.route
		if len(r) < 6 {
			continue
		}
		k := 3
		for k+3 < len(r) && inLine3(r, 0, k, k+3) {
			k += 3
		}
		last := len(r) - 3
		j := last - 3
		for j >= 3 && inLine3(r, last, j, j-3) {
			j -= 3
		}
		o := ei * 8
		runs[o], runs[o+1], runs[o+2], runs[o+3] = r[0], r[1], r[k], r[k+1]
		runs[o+4], runs[o+5], runs[o+6], runs[o+7] = r[j], r[j+1], r[last], r[last+1]
	}
	onRun := func(ei int, end uint8, x, y float64) bool {
		o := ei * 8
		if end != 1 {
			o += 4
		}
		x0, y0 := runs[o], runs[o+1]
		dx, dy := runs[o+2]-x0, runs[o+3]-y0
		l2 := dx*dx + dy*dy
		t := 0.0
		if l2 > 0 {
			t = max(0.0, min(1.0, ((x-x0)*dx+(y-y0)*dy)/l2))
		}
		return math.Hypot(x-x0-t*dx, y-y0-t*dy) < inLine
	}

	total := 0
	for band := range bands {
		bStart, bEnd := bandStart[band], bandStart[band+1]
		if bEnd-bStart > maxInsert {
			slices.SortFunc(inBand[bStart:bEnd], func(p, q int) int {
				if c := cmp.Compare(ax[p], ax[q]); c != 0 {
					return c
				}
				return cmp.Compare(p, q)
			})
		} else {
			for i := bStart + 1; i < bEnd; i++ {
				p := inBand[i]
				j := i
				for ; j > bStart && ax[inBand[j-1]] > ax[p]; j-- {
					inBand[j] = inBand[j-1]
				}
				inBand[j] = p
			}
		}
		for s := bStart; s < bEnd; s++ {
			p := inBand[s]
			dx, dy := bx[p]-ax[p], by[p]-ay[p]
			here := first[p] == band
			for t := s + 1; t < bEnd; t++ {
				q := inBand[t]
				if ax[q] > bx[p] {
					break
				}
				if high[q] < low[p] || low[q] > high[p] || owner[p] == owner[q] || (!here && first[q] != band) {
					continue
				}
				d1 := dx*(ay[q]-ay[p]) - dy*(ax[q]-ax[p])
				d2 := dx*(by[q]-ay[p]) - dy*(bx[q]-ax[p])
				if (d1 > 0) == (d2 > 0) {
					continue
				}
				ex, ey := bx[q]-ax[q], by[q]-ay[q]
				d3 := ex*(ay[p]-ay[q]) - ey*(ax[p]-ax[q])
				d4 := ex*(by[p]-ay[q]) - ey*(bx[p]-ax[q])
				if (d3 > 0) == (d4 > 0) {
					continue
				}
				ep, eq := edges[owner[p]], edges[owner[q]]
				at := d3 / (d3 - d4)
				x, y := ax[p]+at*dx, ay[p]+at*dy
				fan := func(v int, pe, qe uint8) bool {
					return ((ends[p]&pe) != 0 && (ends[q]&qe) != 0) ||
						(math.Abs(x-nodes[v].x) < nodes[v].w/2+crossingFan && math.Abs(y-nodes[v].y) < nodes[v].h/2+crossingFan) ||
						(onRun(owner[p], pe, x, y) && onRun(owner[q], qe, x, y))
				}
				if ep.src == eq.src && fan(ep.src, 1, 1) {
					continue
				}
				if ep.src == eq.dst && fan(ep.src, 1, 2) {
					continue
				}
				if ep.dst == eq.src && fan(ep.dst, 2, 1) {
					continue
				}
				if ep.dst == eq.dst && fan(ep.dst, 2, 2) {
					continue
				}
				total++
			}
		}
	}
	return total
}

func sameFloat(a, b float64) bool {
	return a == b || (math.IsNaN(a) && math.IsNaN(b))
}

// compoundLayout lays out a graph whose nodes may be nested inside groups with
// independent local directions. Cross-group edges pass through border ports.
func compoundLayout(nodes []cNode, edges []cEdge, rootDir direction, opt layeredOptions) compoundResult {
	n := len(nodes)
	if n == 0 {
		return compoundResult{}
	}
	levelOf := make(map[int]*cLevel)
	var order []*cLevel
	makeLevel := func(id int, dir direction) *cLevel {
		lv := &cLevel{
			id: id, dir: dir,
			portOf: make(map[int]*portEdge),
			routes: make(map[int][]float64),
		}
		levelOf[id] = lv
		return lv
	}
	root := makeLevel(-1, rootDir)

	children := make([][]int, n)
	var rootItems []int
	for i := range n {
		p := nodes[i].parent
		if p >= 0 && p < n && p != i && nodes[p].isGroup {
			children[p] = append(children[p], i)
		} else {
			nodes[i].parent = -1
			rootItems = append(rootItems, i)
		}
	}
	root.items = rootItems
	order = append(order, root)
	depth := make([]int, n)
	placed := make([]bool, n)
	descend := func(from int) {
		for q := from; q < len(order); q++ {
			lv := order[q]
			for _, item := range lv.items {
				placed[item] = true
				if lv.id < 0 {
					depth[item] = 0
				} else {
					depth[item] = depth[lv.id] + 1
				}
				if nodes[item].isGroup {
					dir := lv.dir
					if nodes[item].hasDir {
						dir = nodes[item].dir
					}
					child := makeLevel(item, dir)
					child.items = children[item]
					order = append(order, child)
				}
			}
		}
	}
	descend(0)

	for q := len(order) - 1; q > 0; q-- {
		lv := order[q]
		hasSeq := false
		minSeq := 0
		for _, item := range lv.items {
			if !hasSeq || nodes[item].seq < minSeq {
				minSeq, hasSeq = nodes[item].seq, true
			}
		}
		if hasSeq {
			nodes[lv.id].seq = minSeq
		}
	}
	for _, lv := range order {
		slices.SortFunc(lv.items, func(a, b int) int {
			if c := cmp.Compare(nodes[a].seq, nodes[b].seq); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
	}

	ports := 0
	for i := range edges {
		e := &edges[i]
		a, b := e.src, e.dst
		crossed := 0
		for ; depth[a] > depth[b]; crossed++ {
			a = nodes[a].parent
		}
		for ; depth[b] > depth[a]; crossed++ {
			b = nodes[b].parent
		}
		for ; a != b && nodes[a].parent != nodes[b].parent; crossed += 2 {
			a = nodes[a].parent
			b = nodes[b].parent
		}
		if a == b {
			continue
		}
		if ports+crossed > maxCompoundPorts {
			e.src, e.dst = a, b
		} else {
			ports += crossed
		}
	}

	type containmentEdge struct {
		ei      int
		outward bool // true if descendant -> ancestor, false if ancestor -> descendant
	}
	var loops []int
	var containment []containmentEdge
	for ei := range edges {
		e := &edges[ei]
		e.route = nil
		if e.src == e.dst {
			loops = append(loops, ei)
			continue
		}
		a, b := e.src, e.dst
		var aPath, bPath []int
		for depth[a] > depth[b] {
			aPath = append(aPath, a)
			a = nodes[a].parent
		}
		for depth[b] > depth[a] {
			bPath = append(bPath, b)
			b = nodes[b].parent
		}
		if a == b {
			// Ancestor <-> descendant edge: attach border ports along the nesting
			// chain so the edge connects the ancestor's border directly to the descendant.
			if len(bPath) > 0 {
				for _, inner := range bPath {
					lv := levelOf[nodes[inner].parent]
					p := &portEdge{e: ei, inner: inner, out: false, side: startSideOf(lv.dir), hint: math.NaN()}
					lv.ports = append(lv.ports, p)
					lv.portOf[ei*2+1] = p
					ports++
				}
				containment = append(containment, containmentEdge{ei: ei, outward: false})
			} else if len(aPath) > 0 {
				for _, inner := range aPath {
					lv := levelOf[nodes[inner].parent]
					p := &portEdge{e: ei, inner: inner, out: true, side: oppositeSide(startSideOf(lv.dir)), hint: math.NaN()}
					lv.ports = append(lv.ports, p)
					lv.portOf[ei*2] = p
					ports++
				}
				containment = append(containment, containmentEdge{ei: ei, outward: true})
			}
			continue
		}
		for nodes[a].parent != nodes[b].parent {
			aPath = append(aPath, a)
			bPath = append(bPath, b)
			a = nodes[a].parent
			b = nodes[b].parent
		}
		lcaLevel := levelOf[nodes[a].parent]
		lcaLevel.edges = append(lcaLevel.edges, levelEdge{e: ei, a: a, b: b})
		for _, inner := range aPath {
			lv := levelOf[nodes[inner].parent]
			p := &portEdge{e: ei, inner: inner, out: true, side: sideTop, hint: math.NaN()}
			lv.ports = append(lv.ports, p)
			lv.portOf[ei*2] = p
		}
		for _, inner := range bPath {
			lv := levelOf[nodes[inner].parent]
			p := &portEdge{e: ei, inner: inner, out: false, side: sideTop, hint: math.NaN()}
			lv.ports = append(lv.ports, p)
			lv.portOf[ei*2+1] = p
		}
	}

	local := make([]int, n)
	endpointBelow := func(item int, e cEdge, out bool) bool {
		if out {
			return e.src != item
		}
		return e.dst != item
	}

	ordered := ports > 1 && ports <= maxOrderedPorts && len(edges) <= maxOrderedEdges
	key := make([]float64, n)
	for i := range key {
		key[i] = math.NaN()
	}
	keyed := false
	flatCrossings := 0
	var farHint func(*cLevel, *portEdge) float64
	flat := len(order) > 1 && ordered
	for _, lv := range order {
		if lv.dir != rootDir {
			flat = false
			break
		}
	}
	if flat {
		vertical := !rootDir.horizontal
		leaf := make([]int, n)
		group := make([]int, n)
		for i := range n {
			leaf[i] = -1
			group[i] = -1
		}
		var lnodes []lNode
		var of, parent []int
		for i := range n {
			if !nodes[i].isGroup {
				continue
			}
			group[i] = len(parent)
			parent = append(parent, -1)
		}
		for i := range n {
			p := nodes[i].parent
			if nodes[i].isGroup {
				if p >= 0 {
					parent[group[i]] = group[p]
				}
			} else {
				leaf[i] = len(lnodes)
				w, h := nodes[i].h, nodes[i].w
				if vertical {
					w, h = nodes[i].w, nodes[i].h
				}
				lnodes = append(lnodes, makeLNode(w, h, kindNode))
				if p >= 0 {
					of = append(of, group[p])
				} else {
					of = append(of, -1)
				}
			}
		}
		var ledges []lEdge
		ledgeOf := make([]int, len(edges))
		for i := range ledgeOf {
			ledgeOf[i] = -1
		}
		for ei, e := range edges {
			if e.src == e.dst || leaf[e.src] < 0 || leaf[e.dst] < 0 {
				continue
			}
			ledgeOf[ei] = len(ledges)
			lw, lh := e.labelH, e.labelW
			if vertical {
				lw, lh = e.labelW, e.labelH
			}
			ledges = append(ledges, makeLEdge(leaf[e.src], leaf[e.dst], e.minlen, lw, lh))
		}
		flatOpt := opt
		flatOpt.groups = &layeredGroups{of: of, parent: parent}
		flatOpt.orderOnly = true
		// A port fan from distinct sources must keep the same handedness
		// on both sides of the boundary, including the flat order hints.
		if opt.style == FlowDocument {
			flatOpt.mirrorPorts = hasSplitExits(order)
		}
		flatRes := layered(lnodes, ledges, flatOpt)
		flatCrossings = min(flatRes.crossings, flatRes.declared)
		sum := make([]float64, n)
		cnt := make([]int, n)
		last := make([]int, n)
		for i := range last {
			last[i] = -1
		}
		for i := range n {
			if leaf[i] < 0 {
				continue
			}
			key[i] = lnodes[leaf[i]].x
			for p := nodes[i].parent; p >= 0; p = nodes[p].parent {
				sum[p] += key[i]
				cnt[p]++
				if lnodes[leaf[i]].rank > last[p] {
					last[p] = lnodes[leaf[i]].rank
				}
			}
		}
		for i := range n {
			if cnt[i] > 0 {
				key[i] = sum[i] / float64(cnt[i])
			}
		}
		farHint = func(lv *cLevel, port *portEdge) float64 {
			le := ledgeOf[port.e]
			if le < 0 || lv.id < 0 || !port.out || port.side != oppositeSide(startSideOf(lv.dir)) {
				return math.NaN()
			}
			pts := ledges[le].points
			inside := key[edges[port.e].src]
			outside := 0.0
			for k := 0; k < len(pts); k += 2 {
				if int(pts[k]) == last[lv.id] {
					inside = pts[k+1]
				}
				if int(pts[k]) == last[lv.id]+1 {
					outside = pts[k+1]
				}
			}
			return inside + outside*1e-6
		}
	}

	build := func(lv *cLevel, sized bool) ([]lNode, []lEdge, []int) {
		vertical := !lv.dir.horizontal
		start := startSideOf(lv.dir)
		lnodes := make([]lNode, 0, len(lv.items)+len(lv.ports))
		ledges := make([]lEdge, 0, len(lv.edges)+len(lv.ports))
		for i, item := range lv.items {
			local[item] = i
			nd := nodes[item]
			var ln lNode
			if sized {
				if vertical {
					ln = makeLNode(nd.w, nd.h, kindNode)
				} else {
					ln = makeLNode(nd.h, nd.w, kindNode)
				}
			} else {
				ln = makeLNode(0, 0, kindNode)
			}
			if nd.isGroup {
				ln.span = min(nd.span, max(0, ln.w-2*nd.padX))
			} else {
				ln.span = nd.span
			}
			if keyed {
				ln.key = key[item]
			}
			ln.decision = nd.decision
			lnodes = append(lnodes, ln)
		}
		held := func(item, ei int, out bool) bool {
			return nodes[item].isGroup && endpointBelow(item, edges[ei], out)
		}
		offset := func(item, ei int, out bool) float64 {
			if !sized || !nodes[item].isGroup || !endpointBelow(item, edges[ei], out) {
				return 0
			}
			k := ei * 2
			if !out {
				k++
			}
			port := levelOf[item].portOf[k]
			if vertical {
				return port.px - nodes[item].w/2
			}
			return port.py - nodes[item].h/2
		}
		for _, le := range lv.edges {
			e := edges[le.e]
			edge := makeLEdge(local[le.a], local[le.b], e.minlen, 0, 0)
			if sized {
				if vertical {
					edge.labelW, edge.labelH = e.labelW, e.labelH
				} else {
					edge.labelW, edge.labelH = e.labelH, e.labelW
				}
				edge.tailDx = offset(le.a, le.e, true)
				edge.headDx = offset(le.b, le.e, false)
				edge.tailFixed = held(le.a, le.e, true)
				edge.headFixed = held(le.b, le.e, false)
				if !endpointBelow(le.a, e, true) {
					edge.tailCross = e.startCross
					edge.tailLead = e.startLead
				}
				if !endpointBelow(le.b, e, false) {
					edge.headCross = e.endCross
					edge.headLead = e.endLead
				}
			}
			ledges = append(ledges, edge)
		}
		dummies := make([]int, len(lv.ports))
		for i := range dummies {
			dummies[i] = -1
		}
		for i, port := range lv.ports {
			if port.side == start || port.side == oppositeSide(start) {
				d := len(lnodes)
				k := kindEndPort
				if port.side == start {
					k = kindStartPort
				}
				ln := makeLNode(0, 0, k)
				if keyed {
					target := edges[port.e].src
					if port.out {
						target = edges[port.e].dst
					}
					ln.key = key[target]
				}
				if math.IsNaN(port.hint) && keyed && farHint != nil {
					ln.hint = farHint(lv, port)
				} else {
					ln.hint = port.hint
				}
				lnodes = append(lnodes, ln)
				dummies[i] = d
				var edge lEdge
				if port.out {
					edge = makeLEdge(local[port.inner], d, 1, 0, 0)
					edge.tailDx = offset(port.inner, port.e, true)
					edge.tailFixed = held(port.inner, port.e, true)
					if !endpointBelow(port.inner, edges[port.e], true) {
						edge.tailCross = edges[port.e].startCross
						edge.tailLead = edges[port.e].startLead
					}
				} else {
					edge = makeLEdge(d, local[port.inner], 1, 0, 0)
					edge.headDx = offset(port.inner, port.e, false)
					edge.headFixed = held(port.inner, port.e, false)
					if !endpointBelow(port.inner, edges[port.e], false) {
						edge.headCross = edges[port.e].endCross
						edge.headLead = edges[port.e].endLead
					}
				}
				ledges = append(ledges, edge)
			} else {
				if port.side == sideTop || port.side == sideLeft {
					lnodes[local[port.inner]].pin = -1
				} else {
					lnodes[local[port.inner]].pin = 1
				}
			}
		}
		return lnodes, ledges, dummies
	}

	type cachedLevel struct {
		given  []float64
		lnodes []lNode
		ledges []lEdge
		size   layeredResult
	}
	var balanced map[int]bool
	laid := make(map[int][]cachedLevel)
	layOut := func(lv *cLevel, lnodes []lNode, ledges []lEdge) ([]lNode, []lEdge, layeredResult) {
		if balanced[lv.id] {
			alt := opt
			alt.balance = true
			return lnodes, ledges, layered(lnodes, ledges, alt)
		}
		if !ordered {
			return lnodes, ledges, layered(lnodes, ledges, opt)
		}
		given := make([]float64, 0, len(lnodes)*7+len(ledges)*11)
		for _, ln := range lnodes {
			given = append(given, ln.w, ln.h, float64(ln.kind), float64(ln.pin), ln.hint, ln.key, ln.span)
		}
		for _, le := range ledges {
			tf, hf := 0.0, 0.0
			if le.tailFixed {
				tf = 1
			}
			if le.headFixed {
				hf = 1
			}
			given = append(given, float64(le.tail), float64(le.head), float64(le.minlen),
				le.labelW, le.labelH, le.tailDx, le.headDx, tf, hf, le.tailCross, le.headCross)
		}
		for _, p := range laid[lv.id] {
			if len(p.given) != len(given) {
				continue
			}
			same := true
			for i := range given {
				if !sameFloat(p.given[i], given[i]) {
					same = false
					break
				}
			}
			if same {
				return p.lnodes, p.ledges, p.size
			}
		}
		res := layered(lnodes, ledges, opt)
		laid[lv.id] = append(laid[lv.id], cachedLevel{given: given, lnodes: lnodes, ledges: ledges, size: res})
		return lnodes, ledges, res
	}

	var total compoundResult
	place := func() {
		// Rank parents first to determine which group borders edges cross.
		for _, lv := range order {
			for _, port := range lv.ports {
				if nodes[port.inner].isGroup && endpointBelow(port.inner, edges[port.e], port.out) {
					k := port.e * 2
					if !port.out {
						k++
					}
					levelOf[port.inner].portOf[k].side = port.side
				}
			}
			if len(lv.edges) == 0 {
				continue
			}
			needed := false
			for _, le := range lv.edges {
				e := edges[le.e]
				if (nodes[le.a].isGroup && e.src != le.a) || (nodes[le.b].isGroup && e.dst != le.b) {
					needed = true
					break
				}
			}
			if !needed {
				continue
			}
			lnodes, ledges, _ := build(lv, false)
			orient(lnodes, ledges, opt.style)
			rank(lnodes, ledges, 1, opt.style)
			start := startSideOf(lv.dir)
			for i, le := range lv.edges {
				e := edges[le.e]
				aAbove := !ledges[i].reversed
				if nodes[le.a].isGroup && e.src != le.a {
					if aAbove {
						levelOf[le.a].portOf[le.e*2].side = oppositeSide(start)
					} else {
						levelOf[le.a].portOf[le.e*2].side = start
					}
				}
				if nodes[le.b].isGroup && e.dst != le.b {
					if aAbove {
						levelOf[le.b].portOf[le.e*2+1].side = start
					} else {
						levelOf[le.b].portOf[le.e*2+1].side = oppositeSide(start)
					}
				}
			}
		}

		// Lay out children bottom-up so group sizes are known before placing parents.
		for q := len(order) - 1; q >= 0; q-- {
			lv := order[q]
			var group *cNode
			if lv.id >= 0 {
				group = &nodes[lv.id]
			}
			vertical := !lv.dir.horizontal
			flip := lv.dir.reverse
			lnodes, ledges, dummies := build(lv, true)
			lnodes, ledges, size := layOut(lv, lnodes, ledges)

			contentW, contentH := size.height, size.width
			if vertical {
				contentW, contentH = size.width, size.height
			}
			padX, padTop, padBottom, minW := 0.0, 0.0, 0.0, 0.0
			if group != nil {
				padX, padTop, padBottom, minW = group.padX, group.padTop, group.padBottom, group.minW
			}
			boxW := max(contentW+2*padX, minW)
			boxH := contentH + padTop + padBottom
			if group != nil {
				boxW = max(boxW, 28+2*padX)
				if contentH == 0 {
					boxH = 12 + padTop + padBottom
				}
			}
			offX := (boxW - contentW) / 2
			offY := padTop
			tx := func(lx, ly float64) float64 {
				if vertical {
					return offX + lx
				}
				if flip {
					return offX + size.height - ly
				}
				return offX + ly
			}
			ty := func(lx, ly float64) float64 {
				if vertical {
					if flip {
						return offY + size.height - ly
					}
					return offY + ly
				}
				return offY + lx
			}
			axis := 1.0
			if vertical {
				axis = 0.0
			}
			convert := func(pts []float64) []float64 {
				out := make([]float64, 0, len(pts)/2*3)
				for i := 0; i < len(pts); i += 2 {
					out = append(out, tx(pts[i], pts[i+1]), ty(pts[i], pts[i+1]), axis)
				}
				return out
			}

			for i, item := range lv.items {
				if lnodes[i].grown && !nodes[item].isGroup {
					if vertical {
						nodes[item].w = lnodes[i].w
					} else {
						nodes[item].h = lnodes[i].w
					}
					nodes[item].grown = true
				}
				nodes[item].x = tx(lnodes[i].x, lnodes[i].y)
				nodes[item].y = ty(lnodes[i].x, lnodes[i].y)
			}
			for i, le := range lv.edges {
				edge := ledges[i]
				lv.routes[le.e] = convert(edge.points)
				e := &edges[le.e]
				if e.labelW > 0 {
					e.labelX = tx(edge.labelX, edge.labelY)
					e.labelY = ty(edge.labelX, edge.labelY)
				}
			}
			k := len(lv.edges)
			for i, port := range lv.ports {
				item := nodes[port.inner]
				if dummies[i] >= 0 {
					route := convert(ledges[k].points)
					k++
					at := 0
					if port.out {
						at = len(route) - 3
					}
					bx, by := route[at], route[at+1]
					switch port.side {
					case sideTop:
						by = 0
					case sideBottom:
						by = boxH
					case sideLeft:
						bx = 0
					case sideRight:
						bx = boxW
					}
					if port.out {
						route = append(route, bx, by, axis)
					} else {
						route = append([]float64{bx, by, axis}, route...)
					}
					port.px, port.py = bx, by
					port.route = route
					continue
				}
				ix, iy := item.x, item.y
				if item.isGroup && endpointBelow(port.inner, edges[port.e], port.out) {
					pk := port.e * 2
					if !port.out {
						pk++
					}
					inner := levelOf[port.inner].portOf[pk]
					ix += inner.px - item.w/2
					iy += inner.py - item.h/2
				} else {
					switch port.side {
					case sideTop:
						iy -= item.h / 2
					case sideBottom:
						iy += item.h / 2
					case sideLeft:
						ix -= item.w / 2
					case sideRight:
						ix += item.w / 2
					}
				}
				bx, by := ix, iy
				switch port.side {
				case sideTop:
					by = 0
				case sideBottom:
					by = boxH
				case sideLeft:
					bx = 0
				case sideRight:
					bx = boxW
				}
				a := 1.0
				if port.side == sideTop || port.side == sideBottom {
					a = 0.0
				}
				port.px, port.py = bx, by
				if port.out {
					port.route = []float64{ix, iy, a, bx, by, a}
				} else {
					port.route = []float64{bx, by, a, ix, iy, a}
				}
			}

			if group != nil {
				group.w, group.h = boxW, boxH
			} else {
				total = compoundResult{width: boxW, height: boxH}
			}
		}

		for _, lv := range order {
			ox, oy := lv.x, lv.y
			for _, item := range lv.items {
				nd := &nodes[item]
				nd.x += ox
				nd.y += oy
				if nd.isGroup {
					child := levelOf[item]
					child.x = nd.x - nd.w/2
					child.y = nd.y - nd.h/2
				}
			}
		}

		appendPart := func(route, part []float64, ox, oy float64) []float64 {
			for i := 0; i < len(part); i += 3 {
				x, y := part[i]+ox, part[i+1]+oy
				if n := len(route); n >= 3 && math.Abs(route[n-3]-x) < 0.01 && math.Abs(route[n-2]-y) < 0.01 {
					continue
				}
				route = append(route, x, y, part[i+2])
			}
			return route
		}

		for _, lv := range order {
			for _, le := range lv.edges {
				e := &edges[le.e]
				var route []float64
				var outward []*cLevel
				for item := e.src; nodes[item].parent != lv.id; item = nodes[item].parent {
					outward = append(outward, levelOf[nodes[item].parent])
				}
				for _, ol := range outward {
					route = appendPart(route, ol.portOf[le.e*2].route, ol.x, ol.y)
				}
				route = appendPart(route, lv.routes[le.e], lv.x, lv.y)
				var inward []*cLevel
				for item := e.dst; nodes[item].parent != lv.id; item = nodes[item].parent {
					inward = append(inward, levelOf[nodes[item].parent])
				}
				for i := len(inward) - 1; i >= 0; i-- {
					route = appendPart(route, inward[i].portOf[le.e*2+1].route, inward[i].x, inward[i].y)
				}
				e.route = route
				if e.labelW > 0 {
					e.labelX += lv.x
					e.labelY += lv.y
				}
			}
		}

		for _, ce := range containment {
			e := &edges[ce.ei]
			var route []float64
			if ce.outward {
				for item := e.src; item != e.dst; item = nodes[item].parent {
					lv := levelOf[nodes[item].parent]
					route = appendPart(route, lv.portOf[ce.ei*2].route, lv.x, lv.y)
				}
			} else {
				var inward []*cLevel
				for item := e.dst; item != e.src; item = nodes[item].parent {
					inward = append(inward, levelOf[nodes[item].parent])
				}
				for i := len(inward) - 1; i >= 0; i-- {
					route = appendPart(route, inward[i].portOf[ce.ei*2+1].route, inward[i].x, inward[i].y)
				}
			}
			e.route = route
			if e.labelW > 0 && len(route) >= 6 {
				mid := (len(route) / 3) / 2 * 3
				e.labelX, e.labelY = route[mid], route[mid+1]
			}
		}
	}

	style := routeStyleOf(opt)
	keyed = flat
	place()
	crossings := -1
	if flat {
		crossings = routeCrossings(nodes, edges, style)
		if float64(crossings) > float64(flatCrossings)*flatSlack+flatSpare {
			first := takeSnapshot(nodes, edges, order, total)
			keyed = false
			place()
			own := routeCrossings(nodes, edges, style)
			if own >= crossings {
				keyed = true
				total = restoreSnapshot(first, nodes, edges, order)
			} else {
				crossings = own
			}
		}
	}

	if keyed == flat && ordered {
		again := false
		for _, lv := range order {
			if lv.id < 0 {
				continue
			}
			box := nodes[lv.id]
			vertical := !lv.dir.horizontal
			end := oppositeSide(startSideOf(lv.dir))
			type pair struct{ pos, hint float64 }
			var seen []pair
			for _, port := range lv.ports {
				if port.side != end {
					continue
				}
				route := edges[port.e].route
				bx, by := lv.x+port.px, lv.y+port.py
				at := -1
				for k := 0; k < len(route) && (at < 0 || port.out); k += 3 {
					if math.Abs(route[k]-bx) < 0.01 && math.Abs(route[k+1]-by) < 0.01 {
						at = k
					}
				}
				if at < 0 {
					continue
				}
				a := 1
				if vertical {
					a = 0
				}
				step := -3
				if port.out {
					step = 3
				}
				next := at + step
				for next >= 0 && next < len(route) && math.Abs(route[next+a]-route[at+a]) < inLine {
					next += step
				}
				if next < 0 || next >= len(route) {
					continue
				}
				if vertical {
					port.hint = route[next] - (box.x - box.w/2)
					seen = append(seen, pair{port.px, port.hint})
				} else {
					port.hint = route[next+1] - (box.y - box.h/2)
					seen = append(seen, pair{port.py, port.hint})
				}
			}
			slices.SortFunc(seen, func(p, q pair) int { return cmp.Compare(p.pos, q.pos) })
			for i := 1; i < len(seen); i++ {
				if seen[i-1].hint > seen[i].hint {
					again = true
					break
				}
			}
		}
		if again {
			before := crossings
			if before < 0 {
				before = routeCrossings(nodes, edges, style)
			}
			if before > 0 {
				first := takeSnapshot(nodes, edges, order, total)
				place()
				if routeCrossings(nodes, edges, style) >= before {
					total = restoreSnapshot(first, nodes, edges, order)
				}
			}
		}
	}

	// A perfectly straight boundary edge can still push entire clusters
	// apart. Try one balanced placement for a multi-input join and keep
	// it only if it saves space without introducing more crossings.
	if opt.style == FlowDocument && keyed {
		balanced = flowJoinLevels(order, nodes, edges)
	}
	if len(balanced) > 0 {
		first := takeSnapshot(nodes, edges, order, total)
		before := routeCrossings(nodes, edges, style)
		place()
		if total.width*total.height >= first.total.width*first.total.height || routeCrossings(nodes, edges, style) > before {
			total = restoreSnapshot(first, nodes, edges, order)
		}
	}

	for _, ei := range loops {
		e := &edges[ei]
		nd := nodes[e.src]
		e.labelX = nd.x + nd.w/2 + 28 + e.labelW/2
		e.labelY = nd.y
	}

	return total
}
