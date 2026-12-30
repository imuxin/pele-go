package sequence

import "github.com/imuxin/pele-go/scene"

func figure(kind string) bool {
	switch kind {
	case "actor", "boundary", "control", "entity", "database":
		return true
	}
	return false
}

func creationCenter(kind string, height float64) float64 {
	switch kind {
	case "actor", "boundary", "database":
		return 17
	case "control":
		return 21
	case "entity":
		return 15
	default:
		return height / 2
	}
}

func participantSide(kind string, width, side float64) float64 {
	switch kind {
	case "actor":
		return 10
	case "boundary":
		if side > 0 {
			return 14
		}
		return 19
	case "control", "entity":
		return 11
	case "database":
		return 14
	}
	return width / 2
}

func (l *layout) drawParticipant(d *scene.Drawing, index int, y float64, footer bool) {
	a, c := l.model.participants[index], l.columns[index]
	class := "pele-node pele-actor pele-actor-" + a.kind
	id := a.name
	if footer {
		class += " pele-actor-footer"
		id += "-footer"
	}
	if extra, ok := a.properties["class"].(string); ok {
		class += " " + extra
	}
	style := scene.Style{Class: class, ID: id, Fill: "surface", Stroke: "border", Width: l.lineWidth}
	ink := scene.Style{Class: "pele-actor-label", Fill: "fg", ID: id + "-label"}
	x := c.x
	if figure(a.kind) {
		drawFigure(d, a.kind, x, y, style)
		if a.box >= 0 {
			ink.Fill = scene.InkOn(l.model.boxes[a.box].fill, "fg")
		}
		c.label.draw(d, x, y+actorGlyphHeight+actorGlyphGap, "middle", ink)
		return
	}
	left := x - c.w/2
	top := y + (c.h-c.label.height)/2
	switch a.kind {
	case "collections":
		stack := scene.Style{Class: "pele-actor-detail", Fill: "surface-alt", Stroke: "border", Width: 1.5}
		d.Rect(left+5, y, c.w-5, c.h-5, 4, stack)
		d.Rect(left, y+5, c.w-5, c.h-5, 4, style)
		x, top = x-2.5, top+2.5
	case "queue":
		d.Rect(left, y, c.w, c.h, 8, style)
		line := stroke("pele-actor-detail", "border")
		right := left + c.w - 9
		d.Polyline([]scene.Point{
			{X: right + 2, Y: y + 1}, {X: right - 3, Y: y + c.h/4}, {X: right - 4, Y: y + c.h/2},
			{X: right - 3, Y: y + 3*c.h/4}, {X: right + 2, Y: y + c.h - 1},
		}, line)
		x -= 4
	default:
		d.Rect(left, y, c.w, c.h, 4, style)
	}
	c.label.draw(d, x, top, "middle", ink)
}

func drawFigure(d *scene.Drawing, kind string, x, top float64, style scene.Style) {
	ink := stroke("pele-actor-detail", "border")
	switch kind {
	case "actor":
		d.Ellipse(x, top+7, 6, 6, style)
		d.Polyline([]scene.Point{{X: x, Y: top + 13}, {X: x, Y: top + 24}}, ink)
		d.Polyline([]scene.Point{{X: x - 10, Y: top + 17}, {X: x + 10, Y: top + 17}}, ink)
		d.Polyline([]scene.Point{{X: x - 8, Y: top + 34}, {X: x, Y: top + 24}, {X: x + 8, Y: top + 34}}, ink)
	case "boundary":
		d.Ellipse(x+3, top+17, 11, 11, style)
		d.Polyline([]scene.Point{{X: x - 19, Y: top + 6}, {X: x - 19, Y: top + 28}}, ink)
		d.Polyline([]scene.Point{{X: x - 19, Y: top + 17}, {X: x - 8, Y: top + 17}}, ink)
	case "control":
		d.Ellipse(x, top+21, 11, 11, style)
		d.Polyline([]scene.Point{{X: x + 5, Y: top + 5}, {X: x - 1, Y: top + 10}, {X: x + 5, Y: top + 15}}, ink)
	case "entity":
		d.Ellipse(x, top+15, 11, 11, style)
		d.Polyline([]scene.Point{{X: x - 11, Y: top + 30}, {X: x + 11, Y: top + 30}}, ink)
	case "database":
		detail := scene.Style{Class: "pele-actor-detail", Fill: "surface", Stroke: "border", Width: 1.5}
		d.Ellipse(x, top+27, 14, 5, detail)
		d.Rect(x-14, top+7, 28, 20, 0, scene.Style{Fill: "surface", Stroke: "none", Class: "pele-actor-detail"})
		d.Polyline([]scene.Point{{X: x - 14, Y: top + 27}, {X: x - 14, Y: top + 7}}, ink)
		d.Polyline([]scene.Point{{X: x + 14, Y: top + 27}, {X: x + 14, Y: top + 7}}, ink)
		d.Ellipse(x, top+7, 14, 5, style)
	}
}
