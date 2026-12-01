package quadrant

import (
	"slices"

	"github.com/imuxin/pele-go/scene"
)

const maxCollisionPoints = 300

type dot struct {
	center        scene.Point
	radius, reach float64
	text          label
	style         scene.Style
}

func (p chartPoint) visible() bool {
	return 0 <= p.x && p.x <= 1 && 0 <= p.y && p.y <= 1
}

func (l layout) drawPoints(d *scene.Drawing, m chart, taken []box) {
	var dots []dot
	a := l.area
	for _, p := range m.points {
		if !p.visible() {
			continue
		}
		x, y := a.left+p.x*a.width(), a.top+(1-p.y)*a.height()
		radius, reach, style := l.pointStyle(p, m.settings)
		dots = append(dots, dot{center: scene.Point{X: x, Y: y}, radius: radius, reach: reach, style: style,
			text: measureLabel(l.opts, p.label, l.pointSize, a.width())})
	}
	// The first declaration stays visible when dots share the same coordinate.
	for _, p := range slices.Backward(dots) {
		d.Ellipse(p.center.X, p.center.Y, p.radius, p.radius, p.style)
	}
	careful := len(dots) <= maxCollisionPoints
	if careful {
		for _, p := range dots {
			x, y, r := p.center.X, p.center.Y, p.reach
			taken = append(taken, box{x - r, y - r, x + r, y + r})
		}
	}
	for _, p := range dots {
		if p.text.height == 0 {
			continue
		}
		at := l.pointLabel(p, taken, careful)
		p.text.draw(d, at.X, at.Y, "middle", scene.Style{Fill: m.settings.pointText, Class: "pele-point-label"})
		if careful {
			taken = append(taken, p.text.bounds(at.X, at.Y))
		}
	}
}

func (l layout) pointStyle(p chartPoint, s settings) (radius, reach float64, style scene.Style) {
	radius = s.radius
	if p.style.radius != nil {
		radius = *p.style.radius
	}
	radius = min(radius, l.radiusLimit)
	fill := p.style.fill
	if fill == "" {
		fill = s.pointColor
	}
	stroke, width := "none", 0.0
	if p.style.strokeWidth != nil && *p.style.strokeWidth > 0 {
		width = min(*p.style.strokeWidth, 400, l.radiusLimit)
		stroke = p.style.stroke
		if stroke == "" {
			stroke = s.pointColor
		}
	}
	return radius, radius + width/2, scene.Style{Fill: fill, Stroke: stroke, Width: width, Class: "pele-point " + p.class, ID: p.label}
}

func (l layout) pointLabel(p dot, taken []box, careful bool) scene.Point {
	a := l.area
	x, y := p.center.X, p.center.Y
	w, h := p.text.width/2, p.text.height/2
	sep := p.reach + l.pointPadding
	centerX := fitCenter(x, w, a.left, a.right)
	quadrant := l.quadrantIndex(p.center)
	belowHeading := max(y+sep, taken[2+quadrant].bottom+l.pointPadding) + h
	spots := [...]scene.Point{
		{X: centerX, Y: y + sep + h},
		{X: centerX, Y: y - sep - h},
		{X: x + sep + w, Y: y},
		{X: x - sep - w, Y: y},
		{X: centerX, Y: belowHeading},
		{X: centerX, Y: y + sep + 3*h},
		{X: centerX, Y: y - sep - 3*h},
		{X: x + sep + 3*w, Y: y},
		{X: x - sep - 3*w, Y: y},
	}

	fallback := scene.Point{X: centerX, Y: fitCenter(spots[0].Y, h, a.top, a.bottom)}
	found := false
	for _, blockers := range [][]box{taken, taken[2:]} {
		for _, spot := range spots {
			bounds := p.text.bounds(spot.X, spot.Y)
			if !a.contains(bounds) {
				continue
			}
			if !careful || !slices.ContainsFunc(blockers, func(b box) bool { return b.intersects(bounds) }) {
				return spot
			}
			if !found {
				fallback, found = spot, true
			}
		}
	}
	return fallback
}

func (l layout) quadrantIndex(p scene.Point) int {
	left := p.X < l.area.left+l.area.width()/2
	if p.Y < l.area.top+l.area.height()/2 {
		if left {
			return 1
		}
		return 0
	}
	if left {
		return 2
	}
	return 3
}

func fitCenter(at, half, start, end float64) float64 {
	if end-start < 2*half {
		return start + (end-start)/2
	}
	return min(max(at, start+half), end-half)
}
