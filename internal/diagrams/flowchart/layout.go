package flowchart

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

func (m model) Layout(opts scene.Options) (scene.Drawing, error) {
	g, layoutOpts, assets := m.reserveAssets(m.graph, opts)
	drawing, err := g.Layout(layoutOpts)
	if err != nil {
		return scene.Drawing{}, err
	}
	breakpoint := positiveOr(m.directionBreakpoint, 640)
	if m.autoDirection && (g.Direction == "LR" || g.Direction == "RL") && opts.MaxWidth > 0 && opts.MaxWidth < breakpoint && drawing.Width > opts.MaxWidth {
		g.Direction = "TB"
		vertical, err := g.Layout(layoutOpts)
		if err != nil {
			return scene.Drawing{}, err
		}
		if vertical.Width < drawing.Width {
			drawing = vertical
		}
	}
	m.paint(&drawing, assets, opts)
	drawing.Title, drawing.Description = m.accTitle, m.description
	if drawing.Title == "" {
		drawing.Title = m.title
	}
	addTitle(&drawing, m.title, opts)
	return drawing, nil
}

func (m model) placeVertices(elements []scene.Element, assets map[string]assetSpace, opts scene.Options) map[string]placedVertex {
	placed := make(map[string]placedVertex, len(m.vertices))
	for _, e := range elements {
		owner := e.Style.Class
		view, ok := m.vertices[owner]
		if !ok {
			continue
		}
		p := placed[owner]
		if e.Kind != "text" && e.Style.ID != "" {
			p.proxy = e
			e.Style.Class = view.class
			if view.shape != "" {
				p.parts = extendedOutline(e, view, assets[owner], opts)
			}
			placed[owner] = p
		} else if view.lane && e.Kind == "text" {
			p.band = max(p.band, e.Y-p.proxy.Y+e.Size*.3+4)
			placed[owner] = p
		}
	}
	return placed
}

func (m model) paint(d *scene.Drawing, assets map[string]assetSpace, opts scene.Options) {
	elements := d.Elements
	d.Elements = make([]scene.Element, 0, len(elements))
	placed := m.placeVertices(elements, assets, opts)
	var edge edgePlacement
	var label edgeView
	labelIndex := 0
	for _, el := range elements {
		owner := el.Style.Class
		if view, ok := m.vertices[owner]; ok {
			drawVertex(d, el, view, placed[owner], assets[owner])
			continue
		}
		if view, ok := m.edges[owner]; ok {
			if view.invisible {
				continue
			}
			if el.Style.ID != "" {
				from, to := placed["node\x00"+view.from], placed["node\x00"+view.to]
				el, edge = positionEdge(el, from, to)
				el.Style.Class = view.class
				if n := len(d.Elements); n > 0 && d.Elements[n-1].Style.Class == "pele-edge-casing" &&
					(edge.shiftStart != (scene.Point{}) || edge.shiftEnd != (scene.Point{})) {
					d.Elements[n-1], _ = positionEdge(d.Elements[n-1], from, to)
				}
			} else {
				el = edge.moveMarker(el)
				el.Style.Class = "pele-marker"
			}
		} else if el.Style.ID == "" && (owner == "" || owner == "pele-edge-label-bg") {
			// The shared graph emits each edge label's background followed by
			// its text, in the same order as the nonempty edge labels.
			if el.Kind == "rect" && el.Style.Fill == "bg" && (el.Style.Stroke == "none" || owner == "pele-edge-label-bg") && labelIndex < len(m.edgeLabels) {
				label = m.edgeLabels[labelIndex]
				labelIndex++
				el.Style.Class = "pele-edge-label-bg"
			} else if el.Kind == "text" {
				el.Style.Class = "pele-edge-label"
				if label.color != "" {
					el.Style.Fill = label.color
				}
			}
		}
		d.Elements = append(d.Elements, el)
	}
}

func drawVertex(d *scene.Drawing, e scene.Element, view vertexView, p placedVertex, a assetSpace) {
	if e.Kind == "text" {
		if a.spacer != "" && e.Text == a.spacer {
			return
		}
		e.Style.Class = view.labelClass
		if view.color != "" {
			e.Style.Fill = view.color
		}
		offset := labelOffset(view.shape, elementBox(p.proxy))
		d.Elements = append(d.Elements, moveElement(e, offset))
		return
	}
	if len(p.parts) > 0 {
		d.Elements = append(d.Elements, p.parts...)
		return
	}
	e.Style.Class = view.class
	if view.lane {
		header := e.Style
		e.Style.Fill = "none"
		d.Elements = append(d.Elements, e)
		if p.band > 0 {
			header.ID, header.Class = "", "pele-lane-header"
			d.Rect(e.X, e.Y, e.W, min(e.H, p.band), 0, header)
		}
		return
	}
	d.Elements = append(d.Elements, e)
}

func addTitle(d *scene.Drawing, title string, opts scene.Options) {
	title = strings.TrimSpace(title)
	if title == "" {
		return
	}
	size, pad := positiveOr(opts.FontSize, 16), positiveOr(opts.Padding, 12)
	opts.FontSize = size
	lines := strings.Split(title, "\n")
	width := max(d.Width, math.Ceil(opts.Measure(title)+2*pad))
	height := math.Ceil(1.5*size*float64(len(lines)) + pad)
	elements := d.Elements
	offset := scene.Point{X: (width - d.Width) / 2, Y: height}
	d.Width, d.Height = width, d.Height+height
	d.Elements = make([]scene.Element, 0, len(elements)+len(lines))
	for i, line := range lines {
		if line != "" {
			d.Label(d.Width/2, pad+size*(1+1.5*float64(i)), line, size, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
		}
	}
	for _, e := range elements {
		d.Elements = append(d.Elements, moveElement(e, offset))
	}
}
