package architecture

import (
	"math"
)

type cell struct{ x, y int }

type gridBox struct {
	cell
	w, h int
}

func (b gridBox) overlaps(other gridBox) bool {
	return b.x < other.x+other.w && other.x < b.x+b.w && b.y < other.y+other.h && other.y < b.y+b.h
}

func step(side byte) cell {
	switch side {
	case 'L':
		return cell{x: -1}
	case 'R':
		return cell{x: 1}
	case 'T':
		return cell{y: -1}
	default:
		return cell{y: 1}
	}
}

type neighbor struct {
	here, there endpoint
	other       int
}

type grid struct {
	items        []item
	boxes        []gridBox
	children     [][]int
	hints, edges [][]neighbor
	depth        []int
	placed       []bool
}

// Place each group inside-out. A constraint between descendants moves the two
// children of their shared group, using the descendants as alignment anchors.
func (m *model) grid() []gridBox {
	n := len(m.items)
	g := &grid{
		items: m.items, boxes: make([]gridBox, n), children: make([][]int, n),
		hints: make([][]neighbor, n), edges: make([][]neighbor, n),
		depth: make([]int, n), placed: make([]bool, n),
	}
	for i := 1; i < n; i++ {
		p := m.items[i].parent
		g.depth[i] = g.depth[p] + 1
		g.children[p] = append(g.children[p], i)
		g.boxes[i] = gridBox{w: 1, h: 1}
	}
	for _, hint := range m.alignments {
		a, b := byte('B'), byte('T')
		if hint.row {
			a, b = 'R', 'L'
		}
		for i := 1; i < len(hint.members); i++ {
			g.connect(g.hints, endpoint{item: hint.members[i-1], side: a}, endpoint{item: hint.members[i], side: b})
		}
	}
	for _, sameSide := range []bool{false, true} {
		for _, e := range m.edges {
			if (e.from.side == e.to.side) == sameSide {
				g.connect(g.edges, e.from, e.to)
			}
		}
	}
	for i := n - 1; i >= 0; i-- {
		g.placeChildren(i)
	}
	for i := 1; i < n; i++ {
		b := &g.boxes[i]
		p := g.boxes[m.items[i].parent]
		b.x += p.x
		b.y += p.y
	}
	return g.boxes
}

func (g *grid) connect(links [][]neighbor, a, b endpoint) {
	if a.item == b.item {
		return
	}
	i, j := a.item, b.item
	for g.items[i].parent != g.items[j].parent {
		if g.depth[i] >= g.depth[j] {
			i = g.items[i].parent
		} else {
			j = g.items[j].parent
		}
	}
	links[i] = append(links[i], neighbor{a, b, j})
	links[j] = append(links[j], neighbor{b, a, i})
}

func (g *grid) anchor(descendant, child int) cell {
	var p cell
	for descendant != child {
		b := g.boxes[descendant]
		p.x += b.x
		p.y += b.y
		descendant = g.items[descendant].parent
	}
	return p
}

type placement struct {
	*grid
	order []int
	cells map[cell]int
	large []int
	jumps map[slideKey]int
}

type slideKey struct {
	gridBox
	delta cell
}

const maxIndexedCells = 64

func (g *grid) placeChildren(parent int) {
	if len(g.children[parent]) == 0 {
		return
	}
	type component struct {
		items []int
		gridBox
	}
	var parts []component
	p := placement{grid: g, cells: make(map[cell]int), jumps: make(map[slideKey]int)}
	var area, widest int
	for _, start := range g.children[parent] {
		if g.placed[start] {
			continue
		}
		p.order = p.order[:0]
		p.large = p.large[:0]
		clear(p.cells)
		clear(p.jumps)
		p.put(start, g.boxes[start])
		for hintAt, edgeAt := 0, 0; edgeAt < len(p.order); edgeAt++ {
			hintAt = p.followHints(hintAt)
			from := p.order[edgeAt]
			for _, link := range g.edges[from] {
				p.follow(from, link)
				hintAt = p.followHints(hintAt)
			}
		}
		var x0, y0, x1, y1 int
		for _, i := range p.order {
			b := g.boxes[i]
			x0, y0 = min(x0, b.x), min(y0, b.y)
			x1, y1 = max(x1, b.x+b.w), max(y1, b.y+b.h)
		}
		part := gridBox{cell{x0, y0}, x1 - x0, y1 - y0}
		parts = append(parts, component{append([]int(nil), p.order...), part})
		area += part.w * part.h
		widest = max(widest, part.w)
	}
	limit := max(widest, int(math.Ceil(math.Sqrt(2*float64(area)))))
	var x, y, width, shelf int
	for _, part := range parts {
		if x > 0 && x+part.w > limit {
			x, y, shelf = 0, y+shelf, 0
		}
		for _, i := range part.items {
			g.boxes[i].x += x - part.x
			g.boxes[i].y += y - part.y
		}
		x += part.w
		width, shelf = max(width, x), max(shelf, part.h)
	}
	g.boxes[parent].w, g.boxes[parent].h = width, y+shelf
}

func (p *placement) followHints(at int) int {
	for ; at < len(p.order); at++ {
		from := p.order[at]
		for _, hint := range p.hints[from] {
			p.follow(from, hint)
		}
	}
	return at
}

func (p *placement) follow(from int, link neighbor) {
	to := link.other
	if p.placed[to] {
		return
	}
	a, b := p.boxes[from], p.boxes[to]
	d, incoming := step(link.here.side), step(link.there.side)
	facing := d.x == -incoming.x && d.y == -incoming.y
	if d == incoming {
		d = cell{x: abs(d.y), y: abs(d.x)}
	}
	pa, pb := p.anchor(link.here.item, from), p.anchor(link.there.item, to)
	b.x, b.y = a.x+pa.x-pb.x, a.y+pa.y-pb.y
	switch {
	case d.x > 0:
		b.x = a.x + a.w
	case d.x < 0:
		b.x = a.x - b.w
	case d.y > 0:
		b.y = a.y + a.h
	case d.y < 0:
		b.y = a.y - b.h
	}
	if facing {
		// Keep nodes on the requested side when the straight route is taken.
		d = cell{x: abs(d.y), y: abs(d.x)}
		forth := p.slide(b, d)
		back := 0
		if forth != 0 {
			back = p.slide(b, cell{-d.x, -d.y})
		}
		if back != 0 && back < forth {
			forth = -back
		}
		b.x, b.y = b.x+forth*d.x, b.y+forth*d.y
	} else {
		if link.here.side != link.there.side {
			b.x, b.y = b.x-incoming.x, b.y-incoming.y
		}
		far := p.slide(b, d)
		b.x, b.y = b.x+far*d.x, b.y+far*d.y
	}
	p.put(to, b)
}

func (p *placement) put(i int, b gridBox) {
	p.boxes[i] = b
	p.placed[i] = true
	p.order = append(p.order, i)
	if b.w*b.h > maxIndexedCells {
		p.large = append(p.large, i)
		return
	}
	for y := b.y; y < b.y+b.h; y++ {
		for x := b.x; x < b.x+b.w; x++ {
			p.cells[cell{x, y}] = i
		}
	}
}

func (p *placement) collision(b gridBox) int {
	if b.w*b.h > maxIndexedCells {
		for _, i := range p.order {
			if b.overlaps(p.boxes[i]) {
				return i
			}
		}
		return 0
	}
	for y := b.y; y < b.y+b.h; y++ {
		for x := b.x; x < b.x+b.w; x++ {
			if i := p.cells[cell{x, y}]; i != 0 {
				return i
			}
		}
	}
	for _, i := range p.large {
		if b.overlaps(p.boxes[i]) {
			return i
		}
	}
	return 0
}

func (p *placement) slide(b gridBox, d cell) int {
	key := slideKey{b, d}
	n := p.jumps[key]
	for {
		test := gridBox{cell{b.x + n*d.x, b.y + n*d.y}, b.w, b.h}
		i := p.collision(test)
		if i == 0 {
			p.jumps[key] = n
			return n
		}
		other := p.boxes[i]
		switch {
		case d.x > 0:
			n = other.x + other.w - b.x
		case d.x < 0:
			n = b.x + b.w - other.x
		case d.y > 0:
			n = other.y + other.h - b.y
		default:
			n = b.y + b.h - other.y
		}
	}
}

func abs(n int) int {
	return max(n, -n)
}
