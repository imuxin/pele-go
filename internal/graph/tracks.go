package graph

import (
	"cmp"
	"math"
	"slices"
)

const (
	// Tracks: clearance between a rank and nearest track, minimum pitch when
	// growing a gap, and maximum pitch when extra room is available.
	trackMargin = 18.0
	trackPitch  = 10.0
	trackSpread = 14.0

	// Levels for smooth curves that would otherwise run alongside or nearly touch.
	levelWide    = 2.0
	levelMargin  = 28.0
	levelPitch   = 12.0
	levelLead    = 12.0
	levelClear   = 8.0
	levelTouch   = 4.0
	crossedSlope = 0.5

	inLine     = 0.5
	maxWeighed = 400
	curveSteps = 16
)

// ease returns how far along the flow the cubic handles of a plain S-curve
// reach, as a fraction of the run along the flow. Half gives an even S; very
// wide curves turn sooner down to a quarter.
func ease(across, along float64) float64 {
	denom := math.Abs(across)
	if denom == 0 {
		denom = 1
	}
	return max(0.25, min(0.5, (4*math.Abs(along))/denom))
}

// lPieces stores all gap-crossing pieces of edges in one layered layout.
type lPieces struct {
	from   []float64
	to     []float64
	rank   []int
	lower  []int
	track  []int
	levels []int
	wide   []uint8
}

// assignTracks gives every non-straight piece a track across its rank gap and
// populates trackCount per rank. In curved mode (smooth edges), only pieces
// that run far across alongside another piece or pass too close as plain
// S-curves are assigned levels; gaps whose curves mostly cross instead request
// extra vertical height in tall.
func assignTracks(pieces *lPieces, trackCount []int, curved bool, room, tall []float64) {
	total := len(pieces.from)
	pieces.track = make([]int, total)
	pieces.levels = make([]int, total)
	byRank := make(map[int][]int)
	var ranks []int
	for k := range total {
		pieces.track[k] = -1
		if math.Abs(pieces.from[k]-pieces.to[k]) < inLine {
			continue
		}
		r := pieces.rank[k]
		if _, ok := byRank[r]; !ok {
			ranks = append(ranks, r)
		}
		byRank[r] = append(byRank[r], k)
	}
	if len(byRank) == 0 {
		return
	}
	slices.Sort(ranks)

	lo := make([]float64, total)
	hi := make([]float64, total)
	for k := range total {
		lo[k] = min(pieces.from[k], pieces.to[k])
		hi[k] = max(pieces.from[k], pieces.to[k])
	}
	within := func(x float64, k int) int {
		if x >= lo[k]-inLine && x <= hi[k]+inLine {
			return 1
		}
		return 0
	}
	mates := func(a, b int) bool {
		return math.Abs(pieces.from[a]-pieces.from[b]) < inLine || math.Abs(pieces.to[a]-pieces.to[b]) < inLine
	}
	overlap := func(a, b int) bool {
		return lo[a] < hi[b]-inLine && lo[b] < hi[a]-inLine
	}
	clash := func(a, b int) bool { return overlap(a, b) && !mates(a, b) }
	meet := func(a, b int) bool {
		return overlap(a, b) || within(pieces.to[a], b)+within(pieces.from[b], a)+within(pieces.to[b], a)+within(pieces.from[a], b) > 0
	}
	crossings := func(a, b int) int { return within(pieces.to[a], b) + within(pieces.from[b], a) }

	nearPairs := func(list []int) []int {
		byLo := make([]int, len(list))
		for i := range byLo {
			byLo[i] = i
		}
		slices.SortFunc(byLo, func(a, b int) int {
			if c := cmp.Compare(lo[list[a]], lo[list[b]]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		var pairs []int
		for x := range byLo {
			i := byLo[x]
			reach := hi[list[i]] + 4*inLine
			for y := x + 1; y < len(byLo) && lo[list[byLo[y]]] <= reach; y++ {
				j := byLo[y]
				pairs = append(pairs, min(i, j), max(i, j))
			}
		}
		return pairs
	}

	lay := func(list []int) int {
		slices.SortFunc(list, func(a, b int) int {
			if c := cmp.Compare(hi[b]-lo[b], hi[a]-lo[a]); c != 0 {
				return c
			}
			if c := cmp.Compare(lo[a], lo[b]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		count := len(list)
		if count == 0 {
			return 0
		}
		group := make([]int, count)
		for i := range group {
			group[i] = i
		}
		find := func(i int) int {
			for group[i] != i {
				group[i] = group[group[i]]
				i = group[i]
			}
			return i
		}
		weighed := count <= maxWeighed
		var pairs []int
		var clashes [][]int
		if weighed {
			pairs = nearPairs(list)
			clashes = make([][]int, count)
			for p := 0; p < len(pairs); p += 2 {
				i, j := pairs[p], pairs[p+1]
				if !clash(list[i], list[j]) {
					continue
				}
				clashes[i] = append(clashes[i], j)
				clashes[j] = append(clashes[j], i)
			}
		}
		var above [][]int
		sequence := make([]int, count)
		for i := range sequence {
			sequence[i] = i
		}
		if weighed {
			waiting := make([]int, count)
			above = make([][]int, count)
			after := make([][]int, count)
			for p := 0; p < len(pairs); p += 2 {
				i, j := pairs[p], pairs[p+1]
				a, b := list[i], list[j]
				if !meet(a, b) {
					continue
				}
				group[find(i)] = find(j)
				ab, ba := crossings(a, b), crossings(b, a)
				if ab == ba {
					continue
				}
				first, second := i, j
				if ba < ab {
					first, second = j, i
				}
				above[second] = append(above[second], first)
				after[first] = append(after[first], second)
				waiting[second]++
			}
			placed := make([]bool, count)
			sequence = sequence[:0]
			for range count {
				pick := -1
				for i := range count {
					if placed[i] {
						continue
					}
					if pick < 0 || waiting[i] < waiting[pick] {
						pick = i
					}
					if waiting[i] == 0 {
						break
					}
				}
				placed[pick] = true
				sequence = append(sequence, pick)
				for _, j := range after[pick] {
					waiting[j]--
				}
			}
		}
		taken := make(map[int]struct{})
		var onTrack [][]int
		rows := 0
		for _, at := range sequence {
			k := list[at]
			t := 0
			if at < len(above) {
				for _, i := range above[at] {
					if pieces.track[list[i]] >= t {
						t = pieces.track[list[i]] + 1
					}
				}
			}
			if weighed {
				clear(taken)
				for _, i := range clashes[at] {
					taken[pieces.track[list[i]]] = struct{}{}
				}
				for {
					if _, used := taken[t]; !used {
						break
					}
					t++
				}
			} else {
				for t < len(onTrack) && slices.ContainsFunc(onTrack[t], func(other int) bool { return clash(k, other) }) {
					t++
				}
				for len(onTrack) <= t {
					onTrack = append(onTrack, nil)
				}
				onTrack[t] = append(onTrack[t], k)
			}
			pieces.track[k] = t
			if t >= rows {
				rows = t + 1
			}
		}
		first := make([]int, count)
		last := make([]int, count)
		for i := range count {
			first[i] = rows
			last[i] = -1
		}
		for i := range count {
			root := find(i)
			t := pieces.track[list[i]]
			first[root] = min(first[root], t)
			last[root] = max(last[root], t)
		}
		for i := range count {
			root := find(i)
			pieces.levels[list[i]] = last[root] - first[root] + 1
			if curved {
				pieces.track[list[i]] -= first[root]
			}
		}
		return rows
	}

	// Stack-local sample buffers keep concurrent Layout calls race-free.
	var lineA, lineB [2*curveSteps + 2]float64
	sample := func(k int, h float64, out *[2*curveSteps + 2]float64) {
		c := ease(pieces.to[k]-pieces.from[k], h)
		for i := range curveSteps + 1 {
			t := float64(i) / curveSteps
			u := 1 - t
			out[2*i] = pieces.from[k] + (pieces.to[k]-pieces.from[k])*t*t*(3-2*t)
			out[2*i+1] = h * (3*c*t*u*u + 3*(1-c)*t*t*u + t*t*t)
		}
	}
	reaches := func(points, line *[2*curveSteps + 2]float64, limit float64) bool {
		bound := limit * limit * (1 + 1e-9)
		for i := range curveSteps + 1 {
			px, py := points[2*i], points[2*i+1]
			for j := range curveSteps {
				dx := line[2*j+2] - line[2*j]
				dy := line[2*j+3] - line[2*j+1]
				denom := dx*dx + dy*dy
				if denom == 0 {
					denom = 1
				}
				t := max(0.0, min(1.0, ((px-line[2*j])*dx+(py-line[2*j+1])*dy)/denom))
				ex := px - line[2*j] - t*dx
				ey := py - line[2*j+1] - t*dy
				if ex*ex+ey*ey < bound && math.Hypot(ex, ey) < limit {
					return true
				}
			}
		}
		return false
	}
	near := func(a, b int, height, limit float64) bool {
		h := max(height/2, height-2*levelLead)
		sample(a, h, &lineA)
		sample(b, h, &lineB)
		return reaches(&lineA, &lineB, limit) || reaches(&lineB, &lineA, limit)
	}

	for _, r := range ranks {
		all := byRank[r]
		if !curved {
			trackCount[r] = lay(all)
			continue
		}
		if len(all) > maxWeighed {
			continue
		}
		var far []int
		for _, k := range all {
			if pieces.wide[k] == 1 {
				far = append(far, k)
			}
		}
		lay(far)
		level := make(map[int]struct{})
		for _, k := range far {
			if pieces.levels[k] > 1 {
				level[k] = struct{}{}
			}
		}
		pairs := nearPairs(all)
		for p := 0; p < len(pairs); p += 2 {
			a, b := all[pairs[p]], all[pairs[p+1]]
			_, hasA := level[a]
			_, hasB := level[b]
			if (hasA && hasB) || !clash(a, b) || (pieces.from[a] < pieces.to[a]) != (pieces.from[b] < pieces.to[b]) {
				continue
			}
			limit := levelTouch
			if pieces.wide[a] == 1 || pieces.wide[b] == 1 {
				limit = levelClear
			}
			if near(a, b, room[r], limit) {
				level[a] = struct{}{}
				level[b] = struct{}{}
			}
		}
		for _, k := range far {
			pieces.track[k] = -1
			pieces.levels[k] = 0
		}
		if len(level) == 0 {
			continue
		}
		crossing, alongside := 0, 0
		beside := make(map[int]struct{})
		for p := 0; p < len(pairs); p += 2 {
			a, b := all[pairs[p]], all[pairs[p+1]]
			_, hasA := level[a]
			_, hasB := level[b]
			if hasA && hasB {
				if !overlap(a, b) {
					continue
				}
				if (pieces.from[a] < pieces.to[a]) != (pieces.from[b] < pieces.to[b]) {
					crossing++
				} else if !mates(a, b) {
					alongside++
				}
			} else if (hasA || hasB) && meet(a, b) {
				beside[a] = struct{}{}
				beside[b] = struct{}{}
			}
		}
		if crossing > alongside {
			for _, k := range all {
				if cand := (hi[k] - lo[k]) * crossedSlope; cand > tall[r] {
					tall[r] = cand
				}
			}
			continue
		}
		var members []int
		for _, k := range all {
			_, inLevel := level[k]
			_, inBeside := beside[k]
			if inLevel || (pieces.wide[k] != 1 && inBeside) {
				members = append(members, k)
			}
		}
		lay(members)
		most := 0
		for _, k := range members {
			if pieces.levels[k] > most {
				most = pieces.levels[k]
			}
		}
		trackCount[r] = most
	}
}
