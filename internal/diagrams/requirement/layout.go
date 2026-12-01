package requirement

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

var (
	requirementFields = []struct{ key, label string }{
		{"id", "ID"}, {"text", "Text"}, {"risk", "Risk"}, {"verifymethod", "Verification"},
	}
	elementFields = []struct{ key, label string }{{"type", "Type"}, {"docref", "Doc Ref"}}
)

func (d *diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	g := graph.Graph{Direction: d.direction, Markdown: true}
	known := make(map[string]*box, len(d.boxes))
	// Requirement boxes precede elements in the source renderer's graph.
	for _, elements := range []bool{false, true} {
		for _, b := range d.boxes {
			if (b.kind == "Element") == elements {
				g.Nodes = append(g.Nodes, b.node())
				known[b.name] = b
			}
		}
	}
	for i, r := range d.relations {
		if known[r.from] == nil || known[r.to] == nil {
			continue
		}
		edge := graph.Edge{
			From: r.from, To: r.to, Label: "«" + r.kind + "»",
			Style: scene.Style{ID: r.from + "-" + r.to + "-" + strconv.Itoa(i), Class: "requirement-" + r.kind},
		}
		if r.kind == "contains" {
			edge.Start = "circle"
		} else {
			edge.End = "arrow"
			edge.Style.Dash = []float64{5, 4}
		}
		g.Edges = append(g.Edges, edge)
	}
	out, err := g.Layout(opts)
	if err != nil {
		return scene.Drawing{}, err
	}
	out.Title, out.Description = d.title, d.description
	var current *box
	for i := range len(out.Elements) {
		e := &out.Elements[i]
		switch e.Kind {
		case "rect":
			current = known[e.Style.ID]
		case "text":
			if current != nil && current.paint.text != "" {
				e.Style.Fill = current.paint.text
			}
		case "ellipse":
			if e.Style.Class == "requirement-contains" {
				drawContainsPlus(&out, *e)
			}
		}
	}
	return out, nil
}

func (b *box) node() graph.Node {
	fields, class := requirementFields, "requirement-node"
	if b.kind == "Element" {
		fields, class = elementFields, "requirement-element"
	}
	style := b.paint.style
	style.Class = strings.Join(append([]string{class}, b.classes...), " ")
	n := graph.Node{ID: b.name, Label: "«" + b.kind + "»\n" + b.name, Shape: "rounded", Style: style}
	for _, f := range fields {
		if value := b.fields[f.key]; value != "" {
			n.Lines = append(n.Lines, f.label+": "+value)
		}
	}
	return n
}

func drawContainsPlus(d *scene.Drawing, ring scene.Element) {
	x, y, span := ring.X, ring.Y, ring.W*.65
	style := scene.Style{Stroke: ring.Style.Stroke, Width: 1, Class: "requirement-contains-plus"}
	d.Polyline([]scene.Point{{X: x - span, Y: y}, {X: x + span, Y: y}}, style)
	d.Polyline([]scene.Point{{X: x, Y: y - span}, {X: x, Y: y + span}}, style)
}

type paint struct {
	style scene.Style
	text  string
}

func parsePaint(raw string) (paint, bool) {
	if before, _, ok := strings.Cut(raw, "%%"); ok {
		raw = before
	}
	var result paint
	for _, part := range strings.Split(strings.TrimSuffix(strings.TrimSpace(raw), ";"), ",") {
		key, value, ok := strings.Cut(part, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			return paint{}, false
		}
		switch key {
		case "fill":
			result.style.Fill = value
		case "stroke":
			result.style.Stroke = value
		case "color":
			result.text = value
		case "stroke-width":
			if n, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64); err == nil && n > 0 && !math.IsInf(n, 0) {
				result.style.Width = n
			}
		}
	}
	return result, true
}

func (p *paint) apply(other paint) {
	if other.style.Fill != "" {
		p.style.Fill = other.style.Fill
	}
	if other.style.Stroke != "" {
		p.style.Stroke = other.style.Stroke
	}
	if other.style.Width != 0 {
		p.style.Width = other.style.Width
	}
	if other.text != "" {
		p.text = other.text
	}
}
