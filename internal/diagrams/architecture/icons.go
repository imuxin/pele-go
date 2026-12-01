package architecture

import "github.com/imuxin/pele-go/scene"

// The architecture icon slot falls back to the built-in Mermaid icons.
func drawIcon(d *scene.Drawing, opts scene.Options, id, icon string, x, y, size float64) {
	d.Rect(x, y, size, size, 0, scene.Style{Fill: "none", Stroke: "none", Class: "pele-icon", ID: id + "-icon-" + icon})
	if opts.DrawIcon(d, icon, x, y, size, size, scene.Style{Fill: "fg"}) {
		return
	}
	unit := size / 24
	style := scene.Style{Fill: "none", Stroke: "fg", Width: max(.75, 1.5*unit), Class: "pele-icon-detail"}
	line := func(points ...scene.Point) {
		for i := range points {
			points[i].X = x + unit*points[i].X
			points[i].Y = y + unit*points[i].Y
		}
		d.Polyline(points, style)
	}
	oval := func(cx, cy, rx, ry float64) {
		d.Ellipse(x+unit*cx, y+unit*cy, unit*rx, unit*ry, style)
	}
	rect := func(dx, dy, w, h float64) {
		d.Rect(x+unit*dx, y+unit*dy, unit*w, unit*h, unit, style)
	}
	switch icon {
	case "database":
		oval(12, 6, 8, 3)
		line(scene.Point{X: 4, Y: 6}, scene.Point{X: 4, Y: 18}, scene.Point{X: 5, Y: 19.5}, scene.Point{X: 8, Y: 20.6}, scene.Point{X: 12, Y: 21}, scene.Point{X: 16, Y: 20.6}, scene.Point{X: 19, Y: 19.5}, scene.Point{X: 20, Y: 18}, scene.Point{X: 20, Y: 6})
		line(scene.Point{X: 4, Y: 12}, scene.Point{X: 6, Y: 14}, scene.Point{X: 12, Y: 15}, scene.Point{X: 18, Y: 14}, scene.Point{X: 20, Y: 12})
	case "server":
		for _, top := range []float64{4, 13} {
			rect(3, top, 18, 7)
			oval(7, top+3.5, .4, .4)
			line(scene.Point{X: 11, Y: top + 3.5}, scene.Point{X: 17, Y: top + 3.5})
		}
	case "disk":
		rect(5, 3, 14, 18)
		oval(12, 10.5, 4, 4)
		oval(12, 10.5, .4, .4)
		line(scene.Point{X: 8, Y: 18}, scene.Point{X: 11, Y: 18})
	case "internet":
		oval(12, 12, 9, 9)
		oval(12, 12, 4, 9)
		line(scene.Point{X: 3, Y: 12}, scene.Point{X: 21, Y: 12})
	case "cloud":
		line(scene.Point{X: 7, Y: 18}, scene.Point{X: 4, Y: 17}, scene.Point{X: 3, Y: 14}, scene.Point{X: 4, Y: 11}, scene.Point{X: 7, Y: 10}, scene.Point{X: 9, Y: 7}, scene.Point{X: 12, Y: 6}, scene.Point{X: 15, Y: 7}, scene.Point{X: 17.5, Y: 10}, scene.Point{X: 20.5, Y: 11}, scene.Point{X: 22, Y: 14}, scene.Point{X: 20.5, Y: 17}, scene.Point{X: 18, Y: 18}, scene.Point{X: 7, Y: 18})
	}
}
