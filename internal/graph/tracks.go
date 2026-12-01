package graph

import (
	"cmp"
	"container/heap"
	"slices"
)

type trackUse struct {
	left, right, thickness float64
	position               *float64
	track                  int
}

type track struct {
	end, thickness, center float64
}

type trackQueue struct {
	tracks []track
	ids    []int
}

func (q trackQueue) Len() int { return len(q.ids) }
func (q trackQueue) Less(i, j int) bool {
	a, b := q.ids[i], q.ids[j]
	x, y := q.tracks[a].end, q.tracks[b].end
	return x < y || x == y && a < b
}
func (q trackQueue) Swap(i, j int)   { q.ids[i], q.ids[j] = q.ids[j], q.ids[i] }
func (q *trackQueue) Push(value any) { q.ids = append(q.ids, value.(int)) }
func (q *trackQueue) Pop() any {
	i := len(q.ids) - 1
	id := q.ids[i]
	q.ids = q.ids[:i]
	return id
}

// Interval partitioning lets disjoint runs reuse a track. The heap holds the
// next available end of each track, avoiding comparisons between edge pairs.
func placeTracks(uses []trackUse, start float64) float64 {
	slices.SortStableFunc(uses, func(a, b trackUse) int { return cmp.Compare(a.left, b.left) })
	var queue trackQueue
	for i := range uses {
		u := &uses[i]
		if queue.Len() > 0 && queue.tracks[queue.ids[0]].end < u.left {
			id := queue.ids[0]
			t := &queue.tracks[id]
			t.end = u.right
			t.thickness = max(t.thickness, u.thickness)
			u.track = id
			heap.Fix(&queue, 0)
		} else {
			u.track = len(queue.tracks)
			queue.tracks = append(queue.tracks, track{end: u.right, thickness: u.thickness})
			heap.Push(&queue, u.track)
		}
	}
	at := start
	for i := range queue.tracks {
		t := &queue.tracks[i]
		t.center = at + t.thickness/2
		at += t.thickness
	}
	for _, u := range uses {
		*u.position = queue.tracks[u.track].center
	}
	return at
}
