package venn

import (
	"fmt"
	"math"

	"github.com/imuxin/pele-go/internal/syntax"
)

type pair struct{ a, b int }

type circle struct{ x, y, radius float64 }

const circleGap = 0.18

func (m *diagram) collectPairs(limit int) error {
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	for _, set := range m.sets {
		m.largest = max(m.largest, set.size)
	}
	if m.largest == 0 {
		m.largest = 10
	}
	m.pairs = make(map[pair]float64)
	add := func(a, b int, area float64, r region) error {
		if len(m.pairs) == limit {
			return r.position.error(syntax.CodeLimit, fmt.Sprintf("Venn diagram exceeds the limit of %d pairwise constraints.", limit))
		}
		m.pairs[pair{a, b}] = area
		return nil
	}
	for _, r := range m.overlaps {
		if len(r.members) == 2 {
			if err := add(r.members[0], r.members[1], min(1, max(0, r.size)/m.largest), r); err != nil {
				return err
			}
		}
	}
	for _, r := range m.overlaps {
		if len(r.members) <= 2 || r.size <= 0 {
			continue
		}
		// A multi-set intersection implies pairwise intersections. Keep
		// explicit pairs and infer targets only for the missing ones.
		for i, a := range r.members {
			for _, b := range r.members[i+1:] {
				if _, exists := m.pairs[pair{a, b}]; exists {
					continue
				}
				smallest := min(m.radius(a), m.radius(b))
				area := smallest * smallest
				shared := min(area, r.size/m.largest)
				if err := add(a, b, 0.18*area+0.65*shared, r); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (m diagram) radius(i int) float64 {
	if size := m.sets[i].size; size > 0 {
		return math.Sqrt(size) / math.Sqrt(m.largest)
	}
	return 0.3
}

func (m diagram) placeCircles() ([]circle, float64, float64) {
	circles := make([]circle, len(m.sets))
	groups := m.components()
	triple := make(map[[3]int]bool)
	for _, r := range m.overlaps {
		if len(r.members) == 3 && r.size > 0 {
			triple[[3]int(r.members)] = true
		}
	}
	bounds := make([]circleBounds, len(groups))
	var totalArea, widest float64
	for i, group := range groups {
		cs := make([]circle, len(group))
		for j, id := range group {
			cs[j].radius = m.radius(id)
		}
		switch len(group) {
		case 1:
		case 2:
			cs[1].x = m.separation(group[0], group[1], cs[0], cs[1])
		case 3:
			m.placeTriangle(group, cs, triple[[3]int(group)])
		default:
			m.relax(group, cs)
		}
		b := extents(cs)
		bounds[i] = b
		width, height := b.right-b.left, b.bottom-b.top
		totalArea += (width + circleGap) * (height + circleGap)
		widest = max(widest, width)
		for j, id := range group {
			circles[id] = cs[j]
		}
	}
	rowWidth := max(widest, math.Sqrt(totalArea)*1.6)
	var x, y, rowHeight, width float64
	for i, group := range groups {
		b := bounds[i]
		w, h := b.right-b.left, b.bottom-b.top
		if x > 0 && x+w > rowWidth {
			x, y, rowHeight = 0, y+rowHeight+circleGap*2, 0
		}
		for _, id := range group {
			circles[id].x += x - b.left
			circles[id].y += y - b.top
		}
		width = max(width, x+w)
		rowHeight = max(rowHeight, h)
		x += w + circleGap*2
	}
	return circles, width, y + rowHeight
}

func (m diagram) components() [][]int {
	parent := make([]int, len(m.sets))
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for i != parent[i] {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for key := range m.pairs {
		a, b := root(key.a), root(key.b)
		parent[max(a, b)] = min(a, b)
	}
	byRoot := make(map[int]int)
	var groups [][]int
	for i := range parent {
		r := root(i)
		index, ok := byRoot[r]
		if !ok {
			index = len(groups)
			byRoot[r] = index
			groups = append(groups, nil)
		}
		groups[index] = append(groups[index], i)
	}
	return groups
}

type circleBounds struct{ left, top, right, bottom float64 }

func extents(cs []circle) circleBounds {
	b := circleBounds{left: math.Inf(1), top: math.Inf(1), right: math.Inf(-1), bottom: math.Inf(-1)}
	for _, c := range cs {
		b.left = min(b.left, c.x-c.radius)
		b.top = min(b.top, c.y-c.radius)
		b.right = max(b.right, c.x+c.radius)
		b.bottom = max(b.bottom, c.y+c.radius)
	}
	return b
}

func (m diagram) separation(a, b int, x, y circle) float64 {
	if shared, ok := m.pairs[pair{a, b}]; ok {
		return distanceForOverlap(x.radius, y.radius, shared*math.Pi)
	}
	return x.radius + y.radius + circleGap
}

func (m diagram) placeTriangle(group []int, cs []circle, triple bool) {
	ab := m.separation(group[0], group[1], cs[0], cs[1])
	ac := m.separation(group[0], group[2], cs[0], cs[2])
	bc := m.separation(group[1], group[2], cs[1], cs[2])
	// If a triangle cannot realize the supplied distances, preserve the
	// first pair and use the nearest feasible distance for the last side.
	for attempt := 0; attempt < 24; attempt++ {
		var x float64
		if ab > 0 {
			x = max(-ac, min(ac, (ab*ab+ac*ac-bc*bc)/(2*ab)))
		}
		cs[1].x = ab
		cs[2].x, cs[2].y = x, math.Sqrt(max(0, (ac-x)*(ac+x)))
		if !triple || bestSpot(cs, []int{0, 1, 2}, nil).margin >= 0.08*min(cs[0].radius, cs[1].radius, cs[2].radius) {
			return
		}
		ab, ac, bc = ab*0.93, ac*0.93, bc*0.93
	}
}

// An arrangement of four or more circles need not admit every pairwise area.
// Relax their centers toward the stated distances while separating other pairs.
func (m diagram) relax(group []int, cs []circle) {
	n := len(cs)
	if n <= 64 {
		length := 0.0
		for _, c := range cs {
			length += c.radius*2 + circleGap
		}
		radius := length / (2 * math.Pi)
		for i := range cs {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(n))
			cs[i].x, cs[i].y = radius*cos, radius*sin
		}
	} else {
		columns := int(math.Ceil(math.Sqrt(float64(n))))
		for i := range cs {
			cs[i].x = float64(i%columns) * (2 + circleGap)
			cs[i].y = float64(i/columns) * (2 + circleGap)
		}
	}
	targets := make(map[pair]float64)
	for a := 0; a < n; a++ {
		for b := a + 1; b < n; b++ {
			if shared, ok := m.pairs[pair{group[a], group[b]}]; ok {
				targets[pair{a, b}] = distanceForOverlap(cs[a].radius, cs[b].radius, shared*math.Pi)
			}
		}
	}
	type shift struct{ x, y, n float64 }
	moves := make([]shift, n)
	rounds := max(3, min(180, 3_000_000/n/n))
	for round := 0; round < rounds; round++ {
		clear(moves)
		for a := 0; a < n; a++ {
			for b := a + 1; b < n; b++ {
				dx, dy := cs[b].x-cs[a].x, cs[b].y-cs[a].y
				dist := math.Hypot(dx, dy)
				wanted, constrained := targets[pair{a, b}]
				if !constrained {
					wanted = cs[a].radius + cs[b].radius + circleGap
					if dist >= wanted {
						continue
					}
				}
				ux, uy := 1.0, 0.0
				if dist > 1e-10 {
					ux, uy = dx/dist, dy/dist
				}
				amount := (dist - wanted) * 0.5
				ma, mb := &moves[a], &moves[b]
				ma.x, ma.y, ma.n = ma.x+ux*amount, ma.y+uy*amount, ma.n+1
				mb.x, mb.y, mb.n = mb.x-ux*amount, mb.y-uy*amount, mb.n+1
			}
		}
		for i, move := range moves {
			if move.n > 0 {
				cs[i].x += move.x / move.n
				cs[i].y += move.y / move.n
			}
		}
	}
}

func distanceForOverlap(r, s, area float64) float64 {
	low, high := math.Abs(r-s), r+s
	if area <= 0 {
		return high
	}
	if area >= math.Pi*min(r, s)*min(r, s) {
		return low
	}
	for i := 0; i < 48; i++ {
		mid := (low + high) / 2
		if lensArea(r, s, mid) > area {
			low = mid
		} else {
			high = mid
		}
	}
	return (low + high) / 2
}

func lensArea(r, s, d float64) float64 {
	if d >= r+s {
		return 0
	}
	if d <= math.Abs(r-s) {
		return math.Pi * min(r, s) * min(r, s)
	}
	a := math.Acos(max(-1, min(1, (d*d+r*r-s*s)/(2*d*r))))
	b := math.Acos(max(-1, min(1, (d*d+s*s-r*r)/(2*d*s))))
	triangle := math.Sqrt(max(0, (-d+r+s)*(d+r-s)*(d-r+s)*(d+r+s))) / 2
	return max(0, r*r*a+s*s*b-triangle)
}
