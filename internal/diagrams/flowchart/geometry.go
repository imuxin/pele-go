package flowchart

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

type box struct{ x, y, w, h float64 }

func (b box) point(x, y float64) scene.Point {
	return scene.Point{X: b.x + x*b.w, Y: b.y + y*b.h}
}

func (b box) points(coordinates ...float64) []scene.Point {
	points := make([]scene.Point, 0, len(coordinates)/2)
	for i := 0; i < len(coordinates); i += 2 {
		points = append(points, b.point(coordinates[i], coordinates[i+1]))
	}
	return points
}

func (b box) offset(x, y float64) box { return box{b.x + x, b.y + y, b.w, b.h} }

func (b box) rect(d *scene.Drawing, r float64, style scene.Style) {
	d.Rect(b.x, b.y, b.w, b.h, r, style)
}

func elementBox(e scene.Element) box {
	if e.Kind == "ellipse" {
		return box{e.X - e.W, e.Y - e.H, e.W * 2, e.H * 2}
	}
	if len(e.Points) == 0 {
		return box{e.X, e.Y, e.W, e.H}
	}
	left, top, right, bottom := e.Points[0].X, e.Points[0].Y, e.Points[0].X, e.Points[0].Y
	for _, p := range e.Points[1:] {
		left, top, right, bottom = min(left, p.X), min(top, p.Y), max(right, p.X), max(bottom, p.Y)
	}
	return box{left, top, right - left, bottom - top}
}

func decoration(s scene.Style) scene.Style {
	return scene.Style{Fill: "none", Stroke: s.Stroke, Width: s.Width, Dash: s.Dash}
}

func shapeDecoration(s scene.Style) scene.Style {
	return scene.Style{Fill: s.Fill, Stroke: s.Stroke, Width: s.Width, Dash: s.Dash, Class: s.Class}
}

// These outlines use the same primitives in SVG and native drawing. A shared
// graph outline reserves room, and the visible shape is drawn inside that room.
func extendedOutline(proxy scene.Element, view vertexView, space assetSpace, opts scene.Options) []scene.Element {
	b := elementBox(proxy)
	var d scene.Drawing
	s := proxy.Style
	line := decoration(s)
	if view.asset.present() {
		view.asset.draw(&d, b, s, space, opts)
		return d.Elements
	}
	switch view.shape {
	case "datastore":
		fill := s
		fill.Stroke = "none"
		b.rect(&d, 0, fill)
		d.Polyline(b.points(0, 0, 1, 0), line)
		d.Polyline(b.points(0, 1, 1, 1), line)
	case "notch-rect", "notch-pent":
		x, y := min(10/b.w, .25), min(10/b.h, .25)
		if view.shape == "notch-pent" {
			d.Polygon(b.points(x, 0, 1-x, 0, 1, y, 1, 1, 0, 1, 0, y), s)
		} else {
			d.Polygon(b.points(x, 0, 1, 0, 1, 1, 0, 1, 0, y), s)
		}
	case "tri":
		d.Polygon(b.points(.5, 0, 1, 1, 0, 1), s)
	case "flip-tri":
		d.Polygon(b.points(0, 0, 1, 0, .5, 1), s)
	case "sl-rect":
		d.Polygon(b.points(0, min(10/b.h, .3), 1, 0, 1, 1, 0, 1), s)
	case "hourglass":
		d.Polygon(b.points(0, 0, 1, 0, 0, 1, 1, 1), s)
	case "bolt":
		d.Polygon(b.points(.65, 0, 0, .58, .45, .58, .35, 1, 1, .42, .55, .42), s)
	case "lin-rect", "div-rect", "win-pane", "console", "browser", "tag-rect":
		d.Elements = append(d.Elements, proxy)
		drawDividers(&d, b, line, view.shape)
	case "doc", "docs", "tag-doc", "lin-doc", "flag":
		drawPaper(&d, b, s, view.shape)
	case "st-rect", "collapsed-group", "composite":
		drawStack(&d, b, s, view.shape)
	case "delay", "h-cyl", "curv-trap", "bow-rect", "bucket":
		drawCurvedOutline(&d, b, s, view.shape)
	case "brace", "brace-r", "braces":
		fill := s
		fill.Fill, fill.Stroke = "none", "none"
		b.rect(&d, 0, fill)
		if view.shape != "brace-r" {
			drawBrace(&d, b.x+11, b.y, b.h, -1, line)
		}
		if view.shape != "brace" {
			drawBrace(&d, b.x+b.w-11, b.y, b.h, 1, line)
		}
	case "cross-circ":
		d.Elements = append(d.Elements, proxy)
		const near, far = .1464466094, .8535533906
		d.Polyline(b.points(near, near, far, far), line)
		d.Polyline(b.points(far, near, near, far), line)
	case "lin-cyl":
		// The original cap is part of the shared cylinder.
		d.Elements = append(d.Elements, proxy)
		ry := min(12, b.h/5)
		d.Polyline(arc(b.x+b.w/2, b.y+ry+7, b.w/2, ry, 0, math.Pi), line)
	case "folder":
		x, y := min(.45, 48/b.w), min(8/b.h, .3)
		d.Polygon(b.points(0, 0, x, 0, min(.9, x+.12), y, 1, y, 1, 1, 0, 1), s)
	case "person":
		r := min(12, b.h/4)
		body := box{b.x, b.y + 2*r, b.w, b.h - 2*r}
		body.rect(&d, min(9, body.h/2), s)
		d.Ellipse(b.x+b.w/2, b.y+r, r, r, shapeDecoration(s))
	case "cloud", "bang":
		d.Polygon(radialOutline(b, view.shape == "bang"), s)
	default:
		return nil
	}
	return d.Elements
}

func drawDividers(d *scene.Drawing, b box, line scene.Style, shape string) {
	x, y := min(8/b.w, .25), min(8/b.h, .25)
	switch shape {
	case "lin-rect", "win-pane":
		d.Polyline(b.points(x, 0, x, 1), line)
	}
	switch shape {
	case "div-rect", "win-pane":
		d.Polyline(b.points(0, y, 1, y), line)
	case "console", "browser":
		y = min(12/b.h, .35)
		d.Polyline(b.points(0, y, 1, y), line)
		if shape == "console" {
			d.Polyline([]scene.Point{{X: b.x + 7, Y: b.y + 3}, {X: b.x + 11, Y: b.y + 6}, {X: b.x + 7, Y: b.y + 9}}, line)
			d.Polyline([]scene.Point{{X: b.x + 13, Y: b.y + 9}, {X: b.x + 18, Y: b.y + 9}}, line)
		} else {
			for x := range 3 {
				d.Ellipse(b.x+8+float64(x)*7, b.y+6, 1.5, 1.5, line)
			}
		}
	case "tag-rect":
		d.Polyline(b.points(1-x, 1, 1, 1-y), line)
	}
}

func drawPaper(d *scene.Drawing, b box, style scene.Style, shape string) {
	if shape == "docs" {
		back := shapeDecoration(style)
		b.w, b.h = b.w-8, b.h-8
		for i := range 2 {
			shift := float64(i * 4)
			d.Polygon(paperOutline(b.offset(8-shift, shift), false), back)
		}
		d.Polygon(paperOutline(b.offset(0, 8), false), style)
		return
	}
	d.Polygon(paperOutline(b, shape == "flag"), style)
	line := decoration(style)
	switch shape {
	case "lin-doc":
		d.Polyline(b.points(min(8/b.w, .2), 0, min(8/b.w, .2), .86), line)
	case "tag-doc":
		d.Polyline(b.points(.8, .86, 1, .55), line)
	}
}

func paperOutline(b box, both bool) []scene.Point {
	amplitude := min(5, b.h/6)
	points := []scene.Point{b.point(0, 0), b.point(1, 0)}
	if both {
		points = sineEdge(b.x, b.y+amplitude, b.w, -amplitude)
	}
	return append(points, sineEdge(b.x+b.w, b.y+b.h-amplitude, -b.w, -amplitude)...)
}

func sineEdge(x, y, width, amplitude float64) []scene.Point {
	const samples = 16
	points := make([]scene.Point, 0, samples+1)
	for i := range samples + 1 {
		t := float64(i) / samples
		points = append(points, scene.Point{X: x + width*t, Y: y + amplitude*math.Sin(2*math.Pi*t)})
	}
	return points
}

func drawStack(d *scene.Drawing, b box, style scene.Style, shape string) {
	back := shapeDecoration(style)
	if shape == "st-rect" {
		b.w, b.h = b.w-8, b.h-8
		b.offset(8, 0).rect(d, 5, back)
		b.offset(4, 4).rect(d, 5, back)
		b.offset(0, 8).rect(d, 5, style)
		return
	}
	box{b.x + 5, b.y + 5, b.w - 10, b.h - 5}.rect(d, 6, back)
	box{b.x, b.y, b.w, b.h - 5}.rect(d, 6, style)
}

func drawCurvedOutline(d *scene.Drawing, b box, style scene.Style, shape string) {
	x, y, w, h := b.x, b.y, b.w, b.h
	line := decoration(style)
	switch shape {
	case "delay", "curv-trap", "h-cyl":
		rx := min(h/2, w/2)
		if shape != "delay" {
			rx = min(12, h/4)
		}
		points := b.points(0, 0)
		if shape == "curv-trap" {
			points[0].X += rx
		} else if shape == "h-cyl" {
			points = nil
		}
		points = append(points, arc(x+w-rx, y+h/2, rx, h/2, -math.Pi/2, math.Pi/2)...)
		switch shape {
		case "delay":
			points = append(points, b.point(0, 1))
		case "curv-trap":
			points = append(points, scene.Point{X: x + rx, Y: y + h}, b.point(0, .5))
		case "h-cyl":
			points = append(points, arc(x+rx, y+h/2, rx, h/2, math.Pi/2, 3*math.Pi/2)...)
		}
		d.Polygon(points, style)
		if shape == "h-cyl" {
			d.Polyline(arc(x+w-rx, y+h/2, rx, h/2, math.Pi/2, 3*math.Pi/2), line)
		}
	case "bow-rect":
		k := min(12, h*.25)
		points := arc(x+w, y+h/2, -k, h/2, -math.Pi/2, math.Pi/2)
		points = append(points, arc(x+k, y+h/2, -k, h/2, math.Pi/2, -math.Pi/2)...)
		d.Polygon(points, style)
	case "bucket":
		cap, taper := min(6, h/6), min(14, h/5)
		points := arc(x+w/2, y+cap, w/2, cap, math.Pi, 2*math.Pi)
		points = append(points, arc(x+w/2, y+h-cap, w/2-taper, cap, 0, math.Pi)...)
		d.Polygon(points, style)
		d.Polyline(arc(x+w/2, y+cap, w/2, cap, 0, math.Pi), line)
	}
}

func arc(x, y, rx, ry, from, to float64) []scene.Point {
	const samples = 14
	points := make([]scene.Point, 0, samples+1)
	for i := range samples + 1 {
		angle := from + (to-from)*float64(i)/samples
		sin, cos := math.Sincos(angle)
		points = append(points, scene.Point{X: x + cos*rx, Y: y + sin*ry})
	}
	return points
}

func radialOutline(b box, spikes bool) []scene.Point {
	const samples = 112
	points := make([]scene.Point, 0, samples)
	for i := range samples {
		angle := 2 * math.Pi * float64(i) / samples
		sin, cos := math.Sincos(angle)
		radius := .91 + .09*math.Cos(7*angle)
		if spikes {
			radius = []float64{1, .82}[i%2]
		}
		points = append(points, b.point(.5+.5*cos*radius, .5+.5*sin*radius))
	}
	return points
}

func drawBrace(d *scene.Drawing, x, y, h, outward float64, line scene.Style) {
	k := 5 * outward
	pts := []scene.Point{
		{X: x - k/2, Y: y}, {X: x + k/2, Y: y + 2}, {X: x + k, Y: y + 5},
		{X: x + k, Y: y + h/2 - 5}, {X: x + 1.4*k, Y: y + h/2 - 2},
		{X: x + 2*k, Y: y + h/2}, {X: x + 1.4*k, Y: y + h/2 + 2},
		{X: x + k, Y: y + h/2 + 5}, {X: x + k, Y: y + h - 5},
		{X: x + k/2, Y: y + h - 2}, {X: x - k/2, Y: y + h},
	}
	d.Polyline(pts, line)
}

func labelOffset(shape string, b box) scene.Point {
	var offset scene.Point
	switch shape {
	case "tri":
		offset.Y = b.h * .16
	case "flip-tri":
		offset.Y = -b.h * .14
	case "doc", "tag-doc", "lin-doc":
		offset.Y = -4
	case "div-rect", "sl-rect", "win-pane", "st-rect", "folder":
		offset.Y = 4
	case "console", "browser", "person":
		offset.Y = 6
	case "lin-rect":
		offset.X = 4
	case "brace":
		offset.X = 3
	case "brace-r":
		offset.X = -3
	}
	return offset
}
