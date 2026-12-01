package usecase

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

func (d *diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	if opts.Padding <= 0 && d.padding > 0 && !math.IsInf(d.padding, 0) {
		opts.Padding = d.padding
	}
	if opts.FontSize <= 0 || math.IsNaN(opts.FontSize) || math.IsInf(opts.FontSize, 0) {
		opts.FontSize = 16
	}
	g := graph.Graph{Direction: d.direction}
	nodes := make(map[string]*node, len(d.nodes))
	actorStyles := make(map[string]scene.Style)
	for i, n := range d.nodes {
		nodes[n.id] = n
		style := n.style(i, d.rotateColors)
		if n.kind == "actor" {
			actorStyles[n.id] = style
		}
		if n.kind == "boundary" {
			g.Groups = append(g.Groups, n.boundaryFrame(style))
		} else {
			g.Nodes = append(g.Nodes, n.vertex(style))
		}
	}
	for _, e := range d.relations {
		g.Edges = append(g.Edges, e.edge())
	}
	for i, n := range d.notes {
		id := "note-" + strconv.Itoa(i)
		g.Nodes = append(g.Nodes, graph.Node{
			ID: id, Label: n.label.display(), Shape: "note", Group: nodes[n.target].group,
			Style: scene.Style{Class: "usecase-note"},
		})
		g.Edges = append(g.Edges, graph.Edge{
			From: n.target, To: id, Style: scene.Style{ID: id + "-edge", Dash: []float64{2, 4}, Class: "usecase-note-edge"},
		})
	}
	out, err := g.Layout(opts)
	if err != nil {
		return scene.Drawing{}, err
	}
	out.Title, out.Description = d.title, d.description
	attachActorEdges(&out, g.Edges, nodes, opts.FontSize)
	drawSymbols(&out, nodes, actorStyles, opts)
	return out, nil
}

func (n *node) style(index int, rotate bool) scene.Style {
	style := n.paint.style
	class := "usecase-" + n.kind
	switch n.kind {
	case "usecase":
		class = "usecase-node"
	case "actor":
		typ := n.actorType
		if typ == "" {
			typ = "normal"
		}
		if n.icon != "" {
			typ = "icon"
		}
		class += " usecase-actor-" + typ
	case "boundary":
		if n.shape == "package" {
			class += " usecase-package"
		}
	}
	if n.business {
		class += " usecase-business"
	}
	style.Class = strings.Join(append([]string{class}, n.classes...), " ")
	if rotate && style.Stroke == "" {
		style.Stroke = "series-" + strconv.Itoa(index%8+1)
	}
	return style
}

func (n *node) boundaryFrame(style scene.Style) graph.Group {
	return graph.Group{ID: n.id, Label: n.label.display(), Style: style}
}

func (n *node) vertex(style scene.Style) graph.Node {
	text := n.label.display()
	if n.stereotype != "" {
		text = "«" + n.stereotype + "»\n" + text
	}
	v := graph.Node{ID: n.id, Label: text, Shape: n.shape, Group: n.group, Style: style}
	switch n.kind {
	case "actor":
		if strings.TrimSpace(text) == "" {
			text = "\u200b"
		}
		v.Label, v.Shape = "\n\n"+text, "text"
		v.Style.Fill, v.Style.Stroke = "none", "none"
	case "usecase":
		if v.Shape == "" {
			v.Shape = "ellipse"
		}
	case "json":
		for _, row := range n.rows {
			text := literalLabel.Replace(row.value)
			if row.key != "" {
				text = literalLabel.Replace(row.key) + ": " + text
			}
			v.Lines = append(v.Lines, text)
		}
	}
	return v
}

func (e *relation) edge() graph.Edge {
	style := e.paint.style
	class := "usecase-" + e.kind
	style.ID = e.id
	style.Class = strings.Join(append([]string{class}, e.classes...), " ")
	if style.Dash == nil {
		if e.kind == "include" || e.kind == "extend" {
			style.Dash = []float64{5, 4}
		} else if e.animate || e.animation != "" {
			style.Dash = []float64{7, 4}
		}
	}
	edge := graph.Edge{From: e.from, To: e.to, Label: e.label.display(), Start: e.start, End: e.end, MinLen: e.minLen, Style: style}
	if edge.Start != "" {
		edge.From, edge.To, edge.Start, edge.End = edge.To, edge.From, edge.End, edge.Start
	}
	return edge
}

func (c caption) display() string {
	if c.markdown {
		return "`" + c.text + "`"
	}
	return literalLabel.Replace(c.text)
}

var literalLabel = strings.NewReplacer("&", "&#38;", "<", "&#60;", ">", "&#62;", "\\", "&#92;")

func drawSymbols(d *scene.Drawing, nodes map[string]*node, actorStyles map[string]scene.Style, opts scene.Options) {
	elements := d.Elements
	d.Elements = make([]scene.Element, 0, len(elements)+4*len(actorStyles))
	var current *node
	for _, e := range elements {
		if e.Style.ID != "" {
			current = nodes[e.Style.ID]
		}
		if e.Kind == "rect" && current != nil && e.Style.ID == current.id {
			if current.kind == "actor" {
				drawActor(d, current, e, actorStyles[current.id], opts.FontSize)
				continue
			}
			if current.kind == "boundary" && current.shape == "package" {
				current.drawPackage(d, e, opts)
				continue
			}
		}
		if e.Kind == "text" && current != nil {
			if e.Text == "\u200b" && current.kind == "actor" {
				continue
			}
			if current.paint.text != "" && e.Style.Class != "" && !strings.HasPrefix(e.Style.Class, "usecase-boundary") {
				e.Style.Fill = current.paint.text
			}
		}
		d.Elements = append(d.Elements, e)
		if e.Kind == "ellipse" && current != nil && e.Style.ID == current.id && current.business {
			drawBusinessSlash(d, e.X, e.Y, e.W*.7, e.H*.7, e.Style)
		}
	}
}

func drawBusinessSlash(d *scene.Drawing, x, y, dx, dy float64, style scene.Style) {
	style.ID, style.Fill, style.Class = "", "none", "usecase-business-slash"
	d.Polyline([]scene.Point{{X: x - dx, Y: y + dy}, {X: x + dx, Y: y - dy}}, style)
}

func (n *node) drawPackage(d *scene.Drawing, box scene.Element, opts scene.Options) {
	width := min(box.W, opts.Measure(n.label.display())+42)
	height := min(box.H/2, 22+opts.FontSize*1.25)
	style := box.Style
	style.ID, style.Class = "", "usecase-package-tab"
	d.Rect(box.X, box.Y, width, height, 0, style)
	d.Rect(box.X, box.Y+height, box.W, box.H-height, 0, box.Style)
}
