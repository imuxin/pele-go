package venn

import (
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

type spot struct{ x, y, margin float64 }

func (p spot) transform(scale, x, y float64) spot {
	return spot{x + p.x*scale, y + p.y*scale, p.margin * scale}
}

func regionSpot(cs []circle, members []int) spot {
	small := cs[members[0]]
	for _, i := range members[1:] {
		if c := cs[i]; c.radius < small.radius {
			small = c
		}
	}
	var outside []int
	for i, c := range cs {
		if _, member := slices.BinarySearch(members, i); member {
			continue
		}
		if math.Hypot(c.x-small.x, c.y-small.y) < c.radius+2*small.radius {
			outside = append(outside, i)
		}
	}
	p := bestSpot(cs, members, outside)
	if p.margin <= 0 && len(outside) > 0 {
		return bestSpot(cs, members, nil)
	}
	return p
}

// Maximize clearance from the circle outlines, starting with the smallest set.
func bestSpot(cs []circle, inside, outside []int) spot {
	first := cs[inside[0]]
	if len(inside) == 1 && len(outside) == 0 {
		return spot{first.x, first.y, first.radius}
	}
	small := first
	var x, y float64
	for _, i := range inside {
		c := cs[i]
		x += c.x / float64(len(inside))
		y += c.y / float64(len(inside))
		if c.radius < small.radius {
			small = c
		}
	}
	best := spot{x, y, clearance(cs, inside, outside, x, y)}
	consider := func(x, y float64) bool {
		if margin := clearance(cs, inside, outside, x, y); margin > best.margin {
			best = spot{x, y, margin}
			return true
		}
		return false
	}
	if len(inside) == 2 {
		other := cs[inside[1]]
		dx, dy := other.x-first.x, other.y-first.y
		if dist := math.Hypot(dx, dy); dist > 0 {
			fraction := max(0, min(1, (dist+first.radius-other.radius)/(2*dist)))
			consider(first.x+dx*fraction, first.y+dy*fraction)
		}
	}
	const grid = 7
	step := small.radius / grid
	for dy := -grid; dy <= grid; dy++ {
		for dx := -grid; dx <= grid; dx++ {
			if dx*dx+dy*dy <= grid*grid {
				consider(small.x+float64(dx)*step, small.y+float64(dy)*step)
			}
		}
	}
	for pass := 0; pass < 24 && step > small.radius*1e-7; pass++ {
		x, y := best.x, best.y
		moved := false
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if consider(x+float64(dx)*step, y+float64(dy)*step) {
					moved = true
				}
			}
		}
		if !moved {
			step /= 2
		}
	}
	return best
}

func clearance(cs []circle, inside, outside []int, x, y float64) float64 {
	margin := math.Inf(1)
	for _, i := range inside {
		c := cs[i]
		margin = min(margin, c.radius-math.Hypot(x-c.x, y-c.y))
	}
	for _, i := range outside {
		c := cs[i]
		margin = min(margin, math.Hypot(x-c.x, y-c.y)-c.radius)
	}
	return margin
}

// The intersection is convex. Each ray from an interior point meets its
// boundary where it first exits any member circle.
func intersectionPolygon(cs []circle, members []int, p spot) []scene.Point {
	const vertices = 72
	points := make([]scene.Point, vertices)
	for i := range points {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / vertices)
		radius := math.Inf(1)
		for _, id := range members {
			c := cs[id]
			dx, dy := c.x-p.x, c.y-p.y
			along, across := dx*cos+dy*sin, dx*sin-dy*cos
			end := along + math.Sqrt(max(0, (c.radius-across)*(c.radius+across)))
			radius = min(radius, end)
		}
		points[i] = scene.Point{X: p.x + radius*cos, Y: p.y + radius*sin}
	}
	return points
}
