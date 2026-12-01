package graph

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

// route joins the pieces through the frame of each crossed group. The interior
// part of a piece ends in a clear side gutter. The frame margin provides a
// path from that gutter to the port assigned by the parent level.
func (l *layout) route(indices []int) []scene.Point {
	var points []scene.Point
	for i, pi := range indices {
		p := l.pieces[pi]
		if p.from == 0 {
			rail := p.points[0]
			if i == 0 {
				points = addPoint(points, l.outerPort(p.level, rail))
			} else {
				previous := l.pieces[indices[i-1]].points
				border := l.frameRoute(p.level, rail, previous[len(previous)-1], pi)
				for j := len(border) - 1; j >= 0; j-- {
					points = addPoint(points, border[j])
				}
			}
		}
		for _, point := range p.points {
			points = addPoint(points, point)
		}
		if p.to == 0 {
			rail := p.points[len(p.points)-1]
			if i+1 == len(indices) {
				points = addPoint(points, l.outerPort(p.level, rail))
			} else {
				port := l.pieces[indices[i+1]].points[0]
				for _, point := range l.frameRoute(p.level, rail, port, pi) {
					points = addPoint(points, point)
				}
			}
		}
	}
	return points
}

func addPoint(points []scene.Point, p scene.Point) []scene.Point {
	n := len(points)
	if n > 0 && points[n-1] == p {
		return points
	}
	if n >= 2 {
		a, b := points[n-2], points[n-1]
		if a.X == b.X && b.X == p.X && (b.Y-a.Y)*(p.Y-b.Y) > 0 ||
			a.Y == b.Y && b.Y == p.Y && (b.X-a.X)*(p.X-b.X) > 0 {
			points[n-1] = p
			return points
		}
	}
	return append(points, p)
}

func (l *layout) outerPort(group int, rail scene.Point) scene.Point {
	b := l.vertices[group].frame
	if l.levels[group].horizontal {
		return b.onSide(rail, 2)
	}
	return b.onSide(rail, 1)
}

func (l *layout) frameRoute(group int, rail, port scene.Point, piece int) []scene.Point {
	b := l.vertices[group].frame
	margin := 6 + 2*float64(piece%4)
	inner := frame{x: b.x + margin, y: b.y + margin, w: b.w - 2*margin, h: b.h - 2*margin}
	fromSide := b.nearestSide(l.outerPort(group, rail))
	toSide := b.nearestSide(port)
	from, to := inner.onSide(rail, fromSide), inner.onSide(port, toSide)
	perimeter := 2 * (inner.w + inner.h)
	a, z := inner.perimeterAt(from, fromSide), inner.perimeterAt(to, toSide)
	clockwise := math.Mod(z-a+perimeter, perimeter) <= perimeter/2
	corners := [4]scene.Point{
		{X: inner.x, Y: inner.y}, {X: inner.x + inner.w, Y: inner.y},
		{X: inner.x + inner.w, Y: inner.y + inner.h}, {X: inner.x, Y: inner.y + inner.h},
	}
	points := []scene.Point{from}
	for side := fromSide; side != toSide; {
		if clockwise {
			side = (side + 1) % 4
			points = append(points, corners[side])
		} else {
			points = append(points, corners[side])
			side = (side + 3) % 4
		}
	}
	return append(points, to, port)
}

// Side order follows the perimeter clockwise from the upper left corner.
func (b frame) nearestSide(p scene.Point) int {
	distances := [4]float64{math.Abs(p.Y - b.y), math.Abs(p.X - b.x - b.w), math.Abs(p.Y - b.y - b.h), math.Abs(p.X - b.x)}
	best := 0
	for i, distance := range distances {
		if distance < distances[best] {
			best = i
		}
	}
	return best
}

func (b frame) onSide(p scene.Point, side int) scene.Point {
	p.X = min(b.x+b.w, max(b.x, p.X))
	p.Y = min(b.y+b.h, max(b.y, p.Y))
	switch side {
	case 0:
		p.Y = b.y
	case 1:
		p.X = b.x + b.w
	case 2:
		p.Y = b.y + b.h
	case 3:
		p.X = b.x
	}
	return p
}

func (b frame) perimeterAt(p scene.Point, side int) float64 {
	switch side {
	case 0:
		return p.X - b.x
	case 1:
		return b.w + p.Y - b.y
	case 2:
		return 2*b.w + b.h - (p.X - b.x)
	default:
		return 2*(b.w+b.h) - (p.Y - b.y)
	}
}
