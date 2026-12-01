package block

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

const (
	rightArrow = 1 << iota
	leftArrow
	upArrow
	downArrow
)

func fixed(shape string) bool {
	return shape == "circle" || shape == "doublecircle" || shape == "diamond"
}

func shapeSize(n block, label textBlock) (float64, float64) {
	w, h := max(40, label.w+28), max(34, label.h+14)
	switch n.shape {
	case "circle", "doublecircle":
		diameter := math.Hypot(w, h)
		if n.shape == "doublecircle" {
			diameter += 8
		}
		return diameter, diameter
	case "diamond":
		return 1.8 * w, 1.8 * h
	case "cylinder":
		return w, max(h, label.h+40)
	case "stadium", "hexagon", "asymmetric", "lean-right", "lean-left", "trapezoid", "inv-trapezoid":
		return w + min(38, h), h
	case "subroutine":
		return w + 16, h
	case "block-arrow":
		return arrowSize(n.arrows, label.w, label.h)
	default:
		return w, h
	}
}

func shapeBox(c cell, shape string) box {
	b := c.box
	if fixed(shape) {
		b.w, b.h = c.needW, c.needH
	}
	switch shape {
	case "block-arrow":
		if c.span == 1 {
			b.w = c.needW
		}
		b.h = c.needH
	case "stadium", "hexagon", "asymmetric", "lean-right", "lean-left", "trapezoid", "inv-trapezoid":
		b.h = c.needH
	}
	b.x += (c.w - b.w) / 2
	b.y += (c.h - b.h) / 2
	return b
}

func drawShape(d *scene.Drawing, n block, b box, style scene.Style) scene.Point {
	c := b.center()
	x, y, w, h := b.x, b.y, b.w, b.h
	outline := scene.Style{Fill: "none", Stroke: style.Stroke, Width: style.Width, Dash: style.Dash}
	switch n.shape {
	case "circle", "doublecircle":
		d.Ellipse(c.X, c.Y, w/2, h/2, style)
		if n.shape == "doublecircle" {
			d.Ellipse(c.X, c.Y, w/2-4, h/2-4, outline)
		}
	case "cylinder":
		d.Polygon(blockOutline(n, b), style)
		r := cylinderRadius(b)
		d.Polyline(cap(c.X, y+r, w/2, r, 0), outline)
		c.Y += r / 2
	case "subroutine":
		d.Rect(x, y, w, h, 0, style)
		for _, side := range []float64{x + 8, x + w - 8} {
			d.Polyline([]scene.Point{{X: side, Y: y}, {X: side, Y: y + h}}, outline)
		}
	case "block-arrow":
		points, center := arrowPoints(n.arrows, b)
		d.Polygon(points, style)
		return center
	default:
		if points := blockOutline(n, b); len(points) > 0 {
			d.Polygon(points, style)
			if n.shape == "asymmetric" {
				c.X += 6
			}
		} else {
			r := 0.0
			switch n.shape {
			case "rounded":
				r = min(8, h/2)
			case "stadium":
				r = min(w, h) / 2
			}
			d.Rect(x, y, w, h, r, style)
		}
	}
	return c
}

func blockOutline(n block, b box) []scene.Point {
	left, top, right, bottom := b.x, b.y, b.x+b.w, b.y+b.h
	c := b.center()
	k := min(19, b.h*.45, b.w/4)
	switch n.shape {
	case "diamond":
		return []scene.Point{{X: c.X, Y: top}, {X: right, Y: c.Y}, {X: c.X, Y: bottom}, {X: left, Y: c.Y}}
	case "hexagon":
		return []scene.Point{{X: left + k, Y: top}, {X: right - k, Y: top}, {X: right, Y: c.Y}, {X: right - k, Y: bottom}, {X: left + k, Y: bottom}, {X: left, Y: c.Y}}
	case "asymmetric":
		return []scene.Point{{X: left, Y: top}, {X: right, Y: top}, {X: right, Y: bottom}, {X: left, Y: bottom}, {X: left + k, Y: c.Y}}
	case "lean-right":
		return []scene.Point{{X: left + k, Y: top}, {X: right, Y: top}, {X: right - k, Y: bottom}, {X: left, Y: bottom}}
	case "lean-left":
		return []scene.Point{{X: left, Y: top}, {X: right - k, Y: top}, {X: right, Y: bottom}, {X: left + k, Y: bottom}}
	case "trapezoid":
		return []scene.Point{{X: left + k, Y: top}, {X: right - k, Y: top}, {X: right, Y: bottom}, {X: left, Y: bottom}}
	case "inv-trapezoid":
		return []scene.Point{{X: left, Y: top}, {X: right, Y: top}, {X: right - k, Y: bottom}, {X: left + k, Y: bottom}}
	case "cylinder":
		r := cylinderRadius(b)
		return append(cap(c.X, top+r, b.w/2, r, math.Pi), cap(c.X, bottom-r, b.w/2, r, 0)...)
	case "block-arrow":
		points, _ := arrowPoints(n.arrows, b)
		return points
	}
	return nil
}

func cylinderRadius(b box) float64 { return min(12, b.h/4, max(6, b.w/14)) }

func cap(x, y, rx, ry, from float64) []scene.Point {
	const segments = 14
	points := make([]scene.Point, segments+1)
	for i := range points {
		a := from + math.Pi*float64(i)/segments
		points[i] = scene.Point{X: x + rx*math.Cos(a), Y: y + ry*math.Sin(a)}
	}
	return points
}

func arrowSize(mask int, w, h float64) (float64, float64) {
	horizontal, vertical := mask&(rightArrow|leftArrow), mask&(upArrow|downArrow)
	const overhang = 14
	if vertical == 0 {
		height := max(h+8, 14) + overhang
		return max(w+12, 16) + min(20, height/2)*heads(horizontal, rightArrow, leftArrow), height
	}
	if horizontal == 0 {
		width := max(w+16, 14) + overhang
		return width, max(h+8, 16) + min(20, width/2)*heads(vertical, upArrow, downArrow)
	}
	return max(w+16, 24) + 12*heads(horizontal, rightArrow, leftArrow), max(h+8, 24) + 12*heads(vertical, upArrow, downArrow)
}

func heads(mask, a, b int) float64 {
	return float64((mask&a)/a + (mask&b)/b)
}

func arrowPoints(mask int, b box) ([]scene.Point, scene.Point) {
	horizontal, vertical := mask&(rightArrow|leftArrow), mask&(upArrow|downArrow)
	if horizontal == 0 {
		// Build the same shaft rotated clockwise, with left pointing up.
		rotated := box{w: b.h, h: b.w}
		rotatedMask := (vertical&upArrow)>>1 | (vertical&downArrow)>>3
		points, center := shaft(rotatedMask, rotated)
		for i := range points {
			points[i] = scene.Point{X: b.x + b.w - points[i].Y, Y: b.y + points[i].X}
		}
		return points, scene.Point{X: b.x + b.w - center.Y, Y: b.y + center.X}
	}
	if vertical == 0 {
		return shaft(horizontal, b)
	}
	left, top, right, bottom := b.x, b.y, b.x+b.w, b.y+b.h
	x0, y0, x1, y1 := left, top, right, bottom
	if mask&leftArrow != 0 {
		x0 += 12
	}
	if mask&rightArrow != 0 {
		x1 -= 12
	}
	if mask&upArrow != 0 {
		y0 += 12
	}
	if mask&downArrow != 0 {
		y1 -= 12
	}
	cx, cy := (x0+x1)/2, (y0+y1)/2
	points := []scene.Point{{X: x0, Y: y0}}
	if mask&upArrow != 0 {
		points = append(points, scene.Point{X: cx - 10, Y: y0}, scene.Point{X: cx, Y: top}, scene.Point{X: cx + 10, Y: y0})
	}
	points = append(points, scene.Point{X: x1, Y: y0})
	if mask&rightArrow != 0 {
		points = append(points, scene.Point{X: x1, Y: cy - 10}, scene.Point{X: right, Y: cy}, scene.Point{X: x1, Y: cy + 10})
	}
	points = append(points, scene.Point{X: x1, Y: y1})
	if mask&downArrow != 0 {
		points = append(points, scene.Point{X: cx + 10, Y: y1}, scene.Point{X: cx, Y: bottom}, scene.Point{X: cx - 10, Y: y1})
	}
	points = append(points, scene.Point{X: x0, Y: y1})
	if mask&leftArrow != 0 {
		points = append(points, scene.Point{X: x0, Y: cy + 10}, scene.Point{X: left, Y: cy}, scene.Point{X: x0, Y: cy - 10})
	}
	return points, scene.Point{X: cx, Y: cy}
}

func shaft(mask int, b box) ([]scene.Point, scene.Point) {
	left, top, right, bottom := b.x, b.y, b.x+b.w, b.y+b.h
	x0, x1 := left, right
	depth := min(20, b.h/2)
	if mask&leftArrow != 0 {
		x0 += depth
	}
	if mask&rightArrow != 0 {
		x1 -= depth
	}
	cy := (top + bottom) / 2
	points := []scene.Point{{X: x0, Y: top + 7}, {X: x1, Y: top + 7}}
	if mask&rightArrow != 0 {
		points = append(points, scene.Point{X: x1, Y: top}, scene.Point{X: right, Y: cy}, scene.Point{X: x1, Y: bottom})
	}
	points = append(points, scene.Point{X: x1, Y: bottom - 7}, scene.Point{X: x0, Y: bottom - 7})
	if mask&leftArrow != 0 {
		points = append(points, scene.Point{X: x0, Y: bottom}, scene.Point{X: left, Y: cy}, scene.Point{X: x0, Y: top})
	}
	return points, scene.Point{X: (x0 + x1) / 2, Y: cy}
}
