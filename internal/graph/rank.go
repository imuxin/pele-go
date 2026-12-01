package graph

import (
	"cmp"
	"slices"
)

type cell struct {
	id, rank, lane, laneEndpoint int
	u, v, breadth, length        float64
	loopSpace, loopDepth         float64
	loops                        int
}

type rankRow struct {
	key   int
	cells []int
	depth float64
}

type neighbor struct {
	id     int
	minLen int
	out    bool
}

func makeRanks(cells []cell, routes []localRoute) []rankRow {
	if len(cells) == 0 {
		return nil
	}
	adj := make([][]neighbor, len(cells))
	for _, r := range routes {
		if r.from < 0 || r.to < 0 || r.from == r.to {
			continue
		}
		adj[r.from] = append(adj[r.from], neighbor{id: r.to, minLen: r.minLen, out: true})
		adj[r.to] = append(adj[r.to], neighbor{id: r.from, minLen: r.minLen})
	}
	order, finish := finishOrder(adj)
	keys := make([]int, len(cells))
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		for _, n := range adj[id] {
			if finish[id] > finish[n.id] {
				keys[n.id] = max(keys[n.id], keys[id]+n.minLen)
			}
		}
	}
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if keys[a] != keys[b] {
			return cmp.Compare(keys[a], keys[b])
		}
		return compareLanes(cells[a], cells[b])
	})
	var rows []rankRow
	for _, id := range order {
		if len(rows) == 0 || rows[len(rows)-1].key != keys[id] {
			rows = append(rows, rankRow{key: keys[id]})
		}
		rank := len(rows) - 1
		rows[rank].cells = append(rows[rank].cells, id)
		cells[id].rank = rank
	}
	orderWithinRanks(rows, cells, adj)
	return rows
}

func compareLanes(a, b cell) int {
	if a.lane != b.lane {
		return cmp.Compare(a.lane, b.lane)
	}
	return cmp.Compare(a.laneEndpoint, b.laneEndpoint)
}

// Reverse DFS postorder orients the back edges for ranking. The edge's own
// direction and markers are kept by the route as declared.
func finishOrder(adj [][]neighbor) ([]int, []int) {
	type visit struct{ id, next int }
	var stack []visit
	visited := make([]bool, len(adj))
	finish := make([]int, len(adj))
	order := make([]int, 0, len(adj))
	for root := range adj {
		if visited[root] {
			continue
		}
		stack = append(stack, visit{id: root})
		visited[root] = true
		for len(stack) > 0 {
			v := &stack[len(stack)-1]
			if v.next == len(adj[v.id]) {
				finish[v.id] = len(order)
				order = append(order, v.id)
				stack = stack[:len(stack)-1]
				continue
			}
			n := adj[v.id][v.next]
			v.next++
			if n.out && !visited[n.id] {
				visited[n.id] = true
				stack = append(stack, visit{id: n.id})
			}
		}
	}
	return order, finish
}

func orderWithinRanks(rows []rankRow, cells []cell, adj [][]neighbor) {
	position, scores := make([]float64, len(cells)), make([]float64, len(cells))
	recordPositions := func(row rankRow) {
		for i, id := range row.cells {
			position[id] = (float64(i) + .5) / float64(len(row.cells))
		}
	}
	for _, row := range rows {
		recordPositions(row)
	}
	for pass := range 4 {
		for i := range rows {
			rank := i
			if pass%2 == 1 {
				rank = len(rows) - 1 - i
			}
			row := rows[rank]
			if len(row.cells) < 2 {
				continue
			}
			for _, id := range row.cells {
				var sum float64
				var count int
				for _, n := range adj[id] {
					if (cells[n.id].rank < rank) == (pass%2 == 0) {
						sum += position[n.id]
						count++
					}
				}
				scores[id] = position[id]
				if count > 0 {
					scores[id] = sum / float64(count)
				}
			}
			slices.SortStableFunc(row.cells, func(a, b int) int {
				if order := compareLanes(cells[a], cells[b]); order != 0 {
					return order
				}
				return cmp.Compare(scores[a], scores[b])
			})
			recordPositions(row)
		}
	}
}
