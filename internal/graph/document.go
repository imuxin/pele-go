package graph

import (
	"math"
	"slices"
)

type shortBranch struct{ in, out int }

// A caption on a parallel transition expands the gap between two layers.
// A state with one labeled input and one plain output can use that spare
// space for its own input, keeping its output short.
func shortBranches(nodes []lNode, edges []lEdge, first []int, heads []uint8, widths []float64) []shortBranch {
	in, out := make([]int, len(nodes)), make([]int, len(nodes))
	visit := func(slot *int, i int) {
		if *slot != 0 {
			*slot = -1
		} else {
			*slot = i + 1
		}
	}
	for i, e := range edges {
		visit(&in[e.head], i)
		visit(&out[e.tail], i)
	}
	var result []shortBranch
	for v, n := range nodes {
		if n.kind != kindNode || in[v] <= 0 || out[v] <= 0 {
			continue
		}
		i, j := in[v]-1, out[v]-1
		a, b := edges[i], edges[j]
		if a.headFixed || b.tailFixed || n.pin != 0 || a.reversed || b.reversed || a.labelW == 0 || b.labelW != 0 || first[i] < 0 || first[j] < 0 ||
			n.rank-nodes[a.tail].rank != 2 || nodes[b.head].rank-n.rank != 2 || heads[n.rank+1] == 0 {
			continue
		}
		widths[first[j]] = n.w
		result = append(result, shortBranch{i, j})
	}
	return result
}

func (b shortBranch) align(nodes []lNode, edges []lEdge, g *lGraph, x []float64, opt layeredOptions) {
	in, out := &edges[b.in], &edges[b.out]
	v := in.head
	node := &nodes[v]
	if len(out.points) < 4 || len(in.points) < 4 || math.Abs(in.labelX-node.x) > .01 || math.Abs(in.points[len(in.points)-2]-node.x) > .01 {
		return
	}
	// Leave bends, ports and crossings where the router placed them.
	for i := 0; i < len(out.points); i += 2 {
		if math.Abs(out.points[i]-node.x) > .01 {
			return
		}
	}
	delta := out.points[len(out.points)-1] - out.points[1] - opt.rankSep
	if delta <= 0 {
		return
	}
	// The caption moves into the original node band. Check the two
	// neighbors in that band before moving it.
	r := node.rank
	i := g.layerStart[r] + g.pos[v]
	for _, j := range [...]int{i - 1, i + 1} {
		if j >= g.layerStart[r] && j < g.layerStart[r+1] {
			other := g.order[j]
			if math.Abs(x[other]-x[v]) < (g.w[other]+in.labelW)/2+opt.edgeSep {
				return
			}
		}
	}
	node.y += delta
	in.points[len(in.points)-1] += delta
	in.labelY += delta
	out.points = []float64{node.x, node.y + node.h/2, node.x, out.points[len(out.points)-1]}
}

// Return a common parent only for a complete layer of terminal rows,
// optionally separated from the parent by a layer of relation labels.
func (g *lGraph) tableParent(r, step int) int {
	row := g.band(r)
	if len(row) < 2 || (step == 2 && len(g.band(r-1)) != len(row)) {
		return -1
	}
	parent := -1
	for _, child := range row {
		if g.kind[child] != kindNode || g.succStart[child] != g.succStart[child+1] {
			return -1
		}
		v := child
		for i := range step {
			if g.predStart[v+1]-g.predStart[v] != 1 {
				return -1
			}
			v = g.ef[g.predE[g.predStart[v]]]
			if i+1 < step && !isDummy(g.kind[v]) {
				return -1
			}
		}
		if g.kind[v] != kindNode || parent >= 0 && v != parent {
			return -1
		}
		parent = v
	}
	return parent
}

func (g *lGraph) orderTables(step int, style DocumentStyle, span []int) {
	// Route dependencies that skip levels to the left of the main chain.
	if style == ClassDocument && slices.ContainsFunc(span, func(d int) bool { return d > step }) {
		for r := 0; r <= g.maxRank-step; r++ {
			if g.fixed[r] == 0 {
				slices.Reverse(g.band(r))
			}
		}
	}
	for r := step; r <= g.maxRank; r++ {
		if len(g.band(r)) < 3 || g.tableParent(r, step) < 0 {
			continue
		}
		// Keep the first pair together on the trailing side of the fan.
		for d := range step {
			row := g.band(r - d)
			a, b := row[0], row[1]
			copy(row, row[2:])
			row[len(row)-2], row[len(row)-1] = a, b
		}
	}
}

func (g *lGraph) anchorTables(xs []float64, step int) {
	for r := step; r <= g.maxRank; r++ {
		p := g.tableParent(r, step)
		if p < 0 {
			continue
		}
		row := g.band(r)
		offset := g.w[p] * (.5 - 1/float64(len(row)+1))
		left := xs[row[0]] + offset
		if len(g.band(r-step)) > 1 {
			// Shift the trunk as a unit only above a terminal fan.
			if r != g.maxRank || g.pos[p] != len(g.band(r-step))-1 {
				continue
			}
			dx := xs[row[len(row)-1]] - offset - xs[p]
			if dx < 0 {
				continue
			}
			for i := 0; i <= r-step; i++ {
				for _, v := range g.band(i) {
					xs[v] += dx
				}
			}
		} else {
			xs[p] = left
		}
	}
}
