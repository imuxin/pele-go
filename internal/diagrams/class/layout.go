package class

import (
	"fmt"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type diagram struct {
	graph              graph.Graph
	title, description string
	boxes              map[string]boxAppearance
}

type boxAppearance struct {
	class, color string
	sections     [2][]member
}

func (p *parser) model(title string, hideEmpty, hierarchical, document bool) (scene.Model, error) {
	if p.accTitle != "" {
		title = p.accTitle
	}
	m := diagram{
		graph: graph.Graph{Direction: p.direction}, title: title, description: p.description,
		boxes: make(map[string]boxAppearance, len(p.classes)),
	}
	if document {
		m.graph.Style = graph.ClassDocument
	}
	for _, ns := range p.namespaces {
		label, parent := ns.label, namespaceID(ns.parent)
		if !hierarchical {
			if !ns.explicit {
				continue
			}
			label, parent = ns.name, ""
		}
		m.graph.Groups = append(m.graph.Groups, graph.Group{
			ID: namespaceID(ns.name), Parent: parent, Label: syntax.DecodeEntities(label),
			Style: scene.Style{ID: ns.name, Class: "pele-cluster pele-namespace"},
		})
	}
	for _, box := range p.classes {
		m.addBox(box, p.definitions, hideEmpty)
	}
	for i, n := range p.notes {
		id := fmt.Sprintf("note%d", i)
		key := "note:" + id
		m.graph.Nodes = append(m.graph.Nodes, graph.Node{
			ID: key, Group: namespaceID(n.namespace), Label: syntax.DecodeEntities(n.text), Shape: "note",
			Style: scene.Style{ID: id, Class: "pele-node pele-note"},
		})
		if p.boxes[n.target] == nil {
			continue
		}
		if len(m.graph.Edges)+len(p.edges) == p.maxEdges {
			return nil, edgeLimit(n.start, p.maxEdges)
		}
		m.graph.Edges = append(m.graph.Edges, graph.Edge{
			From: key, To: classID(n.target),
			Style: scene.Style{ID: fmt.Sprintf("edgeNote%d", i), Class: "pele-edge pele-note-edge", Dash: []float64{2, 4}},
		})
	}
	for _, item := range p.interfaces {
		m.graph.Nodes = append(m.graph.Nodes, graph.Node{
			ID: interfaceID(item.id), Group: namespaceID(p.boxes[item.owner].namespace), Label: item.label, Shape: "text",
			Style: scene.Style{ID: item.id, Class: "pele-node pele-interface"},
		})
	}
	m.graph.Edges = append(m.graph.Edges, p.edges...)
	return m, nil
}

func classID(name string) string     { return "class:" + name }
func interfaceID(name string) string { return "interface:" + name }
func namespaceID(name string) string {
	if name == "" {
		return ""
	}
	return "namespace:" + name
}

func (m *diagram) addBox(box *classBox, definitions map[string]styleRules, hideEmpty bool) {
	title := displayName(box.label, box.typeArgs)
	if len(box.annotations) > 0 {
		head := make([]string, 0, len(box.annotations)+1)
		for _, annotation := range box.annotations {
			head = append(head, "«"+syntax.DecodeEntities(annotation)+"»")
		}
		title = strings.Join(append(head, title), "\n")
	}
	style, color := resolveStyle(box, definitions)
	key := classID(box.id)
	m.boxes[key] = boxAppearance{
		class: strings.TrimSpace("pele-node pele-class " + style.Class), color: color,
		sections: [2][]member{box.attributes, box.methods},
	}
	// The graph copies the class onto its text elements. Use the box identity to
	// associate those elements with their member and paint before exposing them.
	style.Class = key
	style.Href, style.Target, style.Tooltip = box.href, box.target, box.tooltip
	node := graph.Node{ID: key, Label: title, Group: namespaceID(box.namespace), Style: style, LiteralCompartments: true}
	if !hideEmpty || len(box.attributes)+len(box.methods) != 0 {
		for _, section := range m.boxes[key].sections {
			lines := make([]string, 0, len(section))
			for _, row := range section {
				lines = append(lines, row.text)
			}
			node.Compartments = append(node.Compartments, lines)
		}
	}
	m.graph.Nodes = append(m.graph.Nodes, node)
}

func (m diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	drawing, err := m.graph.Layout(opts)
	if err != nil {
		return scene.Drawing{}, err
	}
	drawing.Title, drawing.Description = m.title, m.description
	var box boxAppearance
	var rows memberRows
	var underlines scene.Drawing
	section := -1
	for i := range drawing.Elements {
		e := &drawing.Elements[i]
		if e.Kind == "polyline" && e.Style.Class == "" && e.Style.ID == "" && section >= 0 && section < len(box.sections) {
			rows = memberRows{remaining: box.sections[section]}
			section++
			e.Style.Class = "pele-divider"
			continue
		}
		appearance, ok := m.boxes[e.Style.Class]
		if !ok {
			if e.Style.ID != "" {
				section = -1
			}
			if e.Kind == "text" && e.Style.Class == "pele-cluster pele-namespace" {
				e.Style.Class += " pele-cluster-label"
				e.Style.Fill = "muted"
			}
			continue
		}
		e.Style.Class = appearance.class
		if e.Style.Href != "" {
			e.Style.Href = normalizeWebLink(e.Style.Href)
		}
		if e.Kind != "text" {
			box, section = appearance, 0
			continue
		}
		if appearance.color != "" {
			e.Style.Fill = appearance.color
		}
		if e.Anchor == "middle" {
			if strings.HasPrefix(e.Text, "«") {
				e.Style.Class += " pele-annotation"
				if appearance.color == "" {
					e.Style.Fill = "muted"
				}
			} else {
				e.Style.Class += " pele-label"
			}
			continue
		}
		e.Style.Class += " pele-member"
		switch section {
		case 1:
			e.Style.Class += " pele-attribute"
		case 2:
			e.Style.Class += " pele-method"
		}
		switch rows.classifier(e.Text) {
		case '*':
			e.Style.Class += " pele-abstract"
		case '$':
			e.Style.Class += " pele-static"
			opts.FontSize = e.Size
			y := e.Y + .12*e.Size
			underlines.Polyline([]scene.Point{{X: e.X, Y: y}, {X: e.X + opts.MeasureLiteral(e.Text), Y: y}}, scene.Style{
				Fill: "none", Stroke: e.Style.Fill, Width: 1, Class: "pele-static",
			})
		}
	}
	drawing.Elements = append(drawing.Elements, underlines.Elements...)
	return drawing, nil
}

type memberRows struct {
	remaining []member
	pending   member
}

func (r *memberRows) classifier(text string) byte {
	for r.pending.text == "" && len(r.remaining) > 0 {
		r.pending, r.remaining = r.remaining[0], r.remaining[1:]
	}
	value := r.pending.classifier
	_, tail, found := strings.Cut(r.pending.text, text)
	if !found {
		return 0
	}
	r.pending.text = strings.TrimSpace(tail)
	return value
}
