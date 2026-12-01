package agentflow

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

func (m *model) Layout(opts scene.Options) (scene.Drawing, error) {
	drawing, err := m.graph.Layout(opts)
	if err != nil {
		return scene.Drawing{}, err
	}
	drawing.Title, drawing.Description = m.accTitle, m.accDescr
	if drawing.Title == "" {
		drawing.Title = m.title
	}
	m.drawSpecialShapes(&drawing)
	if m.title != "" {
		drawTitle(&drawing, m.title, opts)
	}
	return drawing, nil
}

func (m *model) drawSpecialShapes(drawing *scene.Drawing) {
	shapes := make(map[string]string)
	for _, node := range m.graph.Nodes {
		switch node.Shape {
		case "lin-doc", "lined-document", "collapsedGroup":
			shapes[node.ID] = node.Shape
		}
	}
	if len(shapes) == 0 {
		return
	}

	// Shared layout provides the measured frame for these two rectangle-based shapes.
	elements := drawing.Elements
	drawing.Elements = make([]scene.Element, 0, len(elements)+2*len(shapes))
	for _, element := range elements {
		if element.Kind == "rect" {
			switch shapes[element.Style.ID] {
			case "lin-doc", "lined-document":
				drawDocument(drawing, element)
				continue
			case "collapsedGroup":
				drawCollapsed(drawing, element)
				continue
			}
		}
		drawing.Elements = append(drawing.Elements, element)
	}
}

func drawDocument(d *scene.Drawing, e scene.Element) {
	x, y := e.X, e.Y
	right, bottom := x+e.W, y+e.H
	wave := min(5, e.H/8)
	d.Polygon([]scene.Point{
		{X: x, Y: y}, {X: right, Y: y}, {X: right, Y: bottom - wave},
		{X: x + e.W*.85, Y: bottom - 2*wave}, {X: x + e.W*.68, Y: bottom - 1.6*wave}, {X: x + e.W*.5, Y: bottom},
		{X: x + e.W*.24, Y: bottom}, {X: x, Y: bottom - wave},
	}, e.Style)
	d.Polyline([]scene.Point{{X: x + 8, Y: y}, {X: x + 8, Y: bottom - wave*.7}}, scene.Style{
		Fill: "none", Stroke: e.Style.Stroke, Width: e.Style.Width, Class: "pele-document-line",
	})
}

func drawCollapsed(d *scene.Drawing, e scene.Element) {
	s := e.Style
	back := scene.Style{Fill: s.Fill, Stroke: s.Stroke, Width: s.Width, Dash: s.Dash, Class: s.Class}
	radius := min(8, e.H/4)
	d.Rect(e.X+6, e.Y+6, e.W-12, e.H-6, radius, back)
	d.Rect(e.X, e.Y, e.W, e.H-4, radius, e.Style)
}

func drawTitle(d *scene.Drawing, title string, opts scene.Options) {
	size, padding := opts.FontSize, opts.Padding
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		size = 16
	}
	if padding <= 0 || math.IsNaN(padding) || math.IsInf(padding, 0) {
		padding = 12
	}
	lines := strings.Split(title, "\n")
	style := scene.Style{Fill: "fg", Class: "pele-title"}
	width := max(d.Width, math.Ceil(opts.Measure(title)+2*padding))
	top := math.Ceil(2*padding + 1.5*size*float64(len(lines)))
	x := (width - d.Width) / 2
	elements := d.Elements
	d.Width, d.Height = width, d.Height+top
	d.Elements = make([]scene.Element, 0, len(elements)+len(lines))
	for i, text := range lines {
		if text != "" {
			d.Label(width/2, padding+size*(1+1.5*float64(i)), text, size, "middle", style)
		}
	}
	for _, e := range elements {
		e.X, e.Y = e.X+x, e.Y+top
		for i := range e.Points {
			e.Points[i].X += x
			e.Points[i].Y += top
		}
		d.Elements = append(d.Elements, e)
	}
}
