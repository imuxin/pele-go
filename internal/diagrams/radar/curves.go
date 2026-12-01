package radar

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

type curveShape struct {
	index, count int
	name         string
	points       []scene.Point
}

func (m chart) curveShapes(directions []scene.Point) ([]curveShape, bounds) {
	if len(directions) == 0 {
		return nil, bounds{}
	}
	upper := m.max
	if !m.hasMax {
		upper = m.min
		for _, curve := range m.curves {
			for _, value := range curve.values {
				upper = max(upper, value)
			}
		}
	}
	var shapes []curveShape
	var extents bounds
	for i, curve := range m.curves {
		if len(curve.values) != len(directions) {
			// An incomplete positional series still appears in the legend.
			continue
		}
		points := make([]scene.Point, len(directions))
		for i, value := range curve.values {
			points[i] = polar(scene.Point{}, directions[i], relativeRadius(value, m.min, upper))
		}
		if !m.polygon && m.settings.tension > 0 && len(points) >= 3 {
			points = roundCurve(points, m.settings.tension)
		}
		for _, p := range points {
			extents.include(bounds{p.X, p.Y, p.X, p.Y})
		}
		shapes = append(shapes, curveShape{index: i, name: curve.name, count: len(directions), points: points})
	}
	return shapes, extents
}

func relativeRadius(value, low, high float64) float64 {
	if high <= low {
		return 0
	}
	value = min(max(value, low), high)
	if span := high - low; !math.IsInf(span, 0) {
		return (value - low) / span
	}
	return (value/2 - low/2) / (high/2 - low/2)
}

func (l layout) drawCurves(d *scene.Drawing, origin scene.Point, radius float64) {
	for _, c := range l.curves {
		stroke := l.settings.seriesColor(c.index)
		style := scene.Style{Fill: l.settings.curveFill(c.index), Stroke: stroke, Width: 1.5, Class: "pele-curve", ID: c.name}
		points := polarPoints(origin, c.points, radius)
		switch c.count {
		case 1:
			r := min(2.5, radius/12)
			style.Fill = stroke
			d.Ellipse(points[0].X, points[0].Y, r, r, style)
		case 2:
			d.Polyline(points, style)
		default:
			d.Polygon(points, style)
		}
	}
}

func polar(origin, direction scene.Point, radius float64) scene.Point {
	return scene.Point{X: origin.X + direction.X*radius, Y: origin.Y + direction.Y*radius}
}

func polarPoints(origin scene.Point, unit []scene.Point, radius float64) []scene.Point {
	points := make([]scene.Point, len(unit))
	for i, p := range unit {
		points[i] = polar(origin, p, radius)
	}
	return points
}

// Sample Pele's closed Catmull-Rom curve for the scene polygon primitive.
func roundCurve(points []scene.Point, tension float64) []scene.Point {
	n := len(points)
	steps := max(2, min(8, 128/n))
	out := make([]scene.Point, 0, n*steps)
	for i, start := range points {
		previous := points[(i+n-1)%n]
		end := points[(i+1)%n]
		following := points[(i+2)%n]
		c1 := scene.Point{X: start.X + (end.X-previous.X)*tension, Y: start.Y + (end.Y-previous.Y)*tension}
		c2 := scene.Point{X: end.X - (following.X-start.X)*tension, Y: end.Y - (following.Y-start.Y)*tension}
		for j := 0; j < steps; j++ {
			t := float64(j) / float64(steps)
			u := 1 - t
			a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
			out = append(out, scene.Point{X: a*start.X + b*c1.X + c*c2.X + d*end.X, Y: a*start.Y + b*c1.Y + c*c2.Y + d*end.Y})
		}
	}
	return out
}
