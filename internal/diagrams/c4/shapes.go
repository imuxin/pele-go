package c4

import (
	"fmt"
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

func (e element) drawBoundary(d *scene.Drawing, p panel, resources scene.ResourcePolicy) {
	style := scene.Style{ID: e.alias, Class: "pele-cluster pele-c4-boundary", Fill: paint(e.fields["bgColor"], "surface-alt"), Stroke: paint(e.fields["borderColor"], "border"), Width: 1.4, Dash: []float64{6, 4}}
	if strings.HasPrefix(e.kind, "Node") || e.kind == "Deployment_Node" {
		style.Class, style.Dash = "pele-cluster pele-c4-node", nil
	}
	d.Rect(p.x, p.y, p.w, p.h, 8, style)
	drawLink(d, p.drawHeading(d, paint(e.fields["fontColor"], "fg")), e.alias, resources.Link(e.fields["link"]))
}

func (e element) drawShape(d *scene.Drawing, p panel, i int, resources scene.ResourcePolicy) {
	fill := "surface"
	if strings.HasSuffix(e.kind, "_Ext") {
		fill = "bg"
	}
	id := e.alias
	if id == "" {
		id = fmt.Sprintf("shape-%d", i)
	}
	style := scene.Style{ID: id, Class: "pele-node pele-c4-" + strings.ToLower(e.kind), Fill: paint(e.fields["bgColor"], fill), Stroke: paint(e.fields["borderColor"], "border"), Width: 1.4}
	outline := scene.Style{Fill: "none", Stroke: style.Stroke, Width: style.Width}
	c := p.center()
	bodyTop, bodyBottom := p.y, p.y+p.h
	switch p.form {
	case "person":
		bodyTop += 30
		d.Rect(p.x, bodyTop, p.w, p.h-30, 12, style)
		head := style
		head.ID, head.Class = "", "pele-person-head"
		d.Ellipse(c.X, p.y+18, 18, 18, head)
	case "cylinder":
		bodyTop, bodyBottom = bodyTop+12, bodyBottom-12
		top := halfOval(c.X, bodyTop, p.w/2, 12, math.Pi, 2*math.Pi)
		bottom := halfOval(c.X, bodyBottom, p.w/2, 12, 0, math.Pi)
		d.Polygon(append(top, bottom...), style)
		d.Polyline(halfOval(c.X, bodyTop, p.w/2, 12, 0, math.Pi), outline)
	case "queue":
		left, right := p.x+16, p.x+p.w-16
		a := halfOval(left, c.Y, 16, p.h/2, math.Pi/2, 3*math.Pi/2)
		b := halfOval(right, c.Y, 16, p.h/2, -math.Pi/2, math.Pi/2)
		d.Polygon(append(a, b...), style)
		d.Polyline(halfOval(right, c.Y, 16, p.h/2, math.Pi/2, 3*math.Pi/2), outline)
		c.X -= 8
	default:
		d.Rect(p.x, p.y, p.w, p.h, 8, style)
	}
	p.drawContent(d, c.X, bodyTop, bodyBottom, paint(e.fields["fontColor"], "fg"))
	drawLink(d, p.box, id, resources.Link(e.fields["link"]))
}

func (p panel) drawHeading(d *scene.Drawing, fill string) box {
	x, y := p.x+groupPad, p.y+12
	text := scene.Style{Class: "pele-cluster-label", Fill: fill}
	for _, label := range p.labels {
		label.draw(d, x, y, "start", text)
		y += label.h
	}
	if p.heading == 0 {
		return p.box
	}
	return box{x - 3, p.y + 7, p.heading + 6, y - p.y - 2}
}

func (p panel) drawContent(d *scene.Drawing, x, bodyTop, bodyBottom float64, fill string) {
	var textH float64
	for _, label := range p.labels {
		textH += label.h
	}
	if p.labels[3].h > 0 {
		textH += 4
	}
	y := (bodyTop + bodyBottom - textH) / 2
	text := scene.Style{Class: "pele-label", Fill: fill}
	for n, label := range p.labels {
		if n == 3 && label.h > 0 {
			y += 4
		}
		label.draw(d, x, y, "middle", text)
		y += label.h
	}
}

func halfOval(x, y, rx, ry, from, to float64) []scene.Point {
	const segments = 14
	points := make([]scene.Point, segments+1)
	for i := range points {
		a := from + (to-from)*float64(i)/segments
		points[i] = scene.Point{X: x + rx*math.Cos(a), Y: y + ry*math.Sin(a)}
	}
	return points
}

func drawLink(d *scene.Drawing, b box, id, href string) {
	if href != "" {
		// A single hit area covers the painted shape or label for both scene consumers.
		d.Rect(b.x, b.y, b.w, b.h, 0, scene.Style{Class: "pele-link", Fill: "transparent", Stroke: "none", ID: id, Href: href})
	}
}
