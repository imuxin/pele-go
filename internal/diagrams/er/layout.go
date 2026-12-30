package er

import (
	"math"
	"slices"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

type diagram struct {
	graph              graph.Graph
	title, description string
	appearance         map[string]appearance
}

type appearance struct {
	class, color string
	group        bool
	rows         []attributeRow
}

func (p *parser) model(title string) diagram {
	if p.accTitle != "" {
		title = p.accTitle
	}
	m := diagram{
		graph: graph.Graph{Direction: p.direction, Edges: p.relations, Markdown: true}, title: title, description: p.description,
		appearance: make(map[string]appearance, len(p.entities)+len(p.groups)),
	}
	for _, group := range p.groups {
		style, color := group.resolve(group.name, p.definitions)
		key := "subgraph:" + group.name
		m.appearance[key] = appearance{class: strings.TrimSpace("pele-cluster " + style.Class), color: color, group: true}
		style.Class = key
		m.graph.Groups = append(m.graph.Groups, graph.Group{
			ID: group.name, Parent: group.parent, Label: group.label, Direction: group.direction, Style: style,
		})
	}
	for _, entity := range p.entities {
		// A relationship to a name also used by a subgraph connects to the frame.
		if p.groupAt[entity.name] != nil {
			continue
		}
		style, color := entity.resolve(entity.name, p.definitions)
		key := "entity:" + entity.name
		view := appearance{class: strings.TrimSpace("pele-node pele-entity " + style.Class), color: color}
		style.Class = key
		display := entity.alias
		if display == "" {
			display = entity.name
		}
		node := graph.Node{ID: entity.name, Group: p.parentOf[entity.name], Label: display, Style: style}
		if slices.Contains(entity.tags, "internal-link") {
			node.Style.Href, node.Style.Internal = display, true
		}
		if len(entity.attributes) > 0 {
			rows := make([]string, 0, len(entity.attributes))
			for _, attr := range entity.attributes {
				row := attr.row()
				view.rows = append(view.rows, row)
				rows = append(rows, row.label())
			}
			node.Compartments = [][]string{rows}
		}
		m.appearance[key] = view
		m.graph.Nodes = append(m.graph.Nodes, node)
	}
	return m
}

func (m diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	tableOpts := opts
	if m.graph.Style == graph.EntityDocument {
		tableOpts.FontSize = math.Round(opts.FontSize * .875)
	}
	tables, tableOpts := m.measureTables(tableOpts)
	opts.Measurer = tableOpts.Measurer
	g := m.graph
	var adjusted []graph.Node
	for i, node := range g.Nodes {
		if table := tables[node.Style.Class]; table.rich {
			if adjusted == nil {
				adjusted = slices.Clone(g.Nodes)
			}
			rows := make([]string, 0, len(m.appearance[node.Style.Class].rows))
			for _, row := range m.appearance[node.Style.Class].rows {
				rows = append(rows, strings.Join(slices.DeleteFunc(slices.Clone(row[:]), func(cell string) bool { return cell == "" }), " "))
			}
			adjusted[i].Compartments = [][]string{rows}
		}
	}
	if adjusted != nil {
		g.Nodes = adjusted
	}
	drawing, err := g.Layout(opts)
	if err != nil {
		return scene.Drawing{}, err
	}
	drawing.Title, drawing.Description = m.title, m.description
	elements := make([]scene.Element, 0, len(drawing.Elements))
	var box scene.Element
	for _, e := range drawing.Elements {
		key := e.Style.Class
		if style, found := m.appearance[key]; found {
			e.Style.Class = style.class
			switch {
			case e.Kind == "rect":
				box = e
			case e.Kind == "text":
				if style.color != "" {
					e.Style.Fill = style.color
				}
				switch {
				case style.group:
					e.Style.Class += " pele-cluster-label"
				case e.Anchor == "middle":
					e.Style.Class += " pele-label"
				default:
					elements = tables[key].appendCells(elements, e, box)
					continue
				}
			}
		}
		elements = append(elements, e)
	}
	drawing.Elements = elements
	return drawing, nil
}
