package flowchart

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// The compiled model is read-only. Presentation that is specific to this
// diagram family stays beside the shared graph, keyed by its drawing classes.
type model struct {
	graph                        graph.Graph
	vertices                     map[string]vertexView
	edges                        map[string]edgeView
	edgeLabels                   []edgeView
	title, accTitle, description string
	autoDirection                bool
	directionBreakpoint          float64
}

type vertexView struct {
	shape, class, labelClass, color string
	asset                           asset
	lane                            bool
}

type edgeView struct {
	class, color string
	from, to     string
	invisible    bool
}

func (p *parser) model() (model, error) {
	document := !p.swimlane && p.config["style"] == "document"
	if document {
		for _, n := range p.nodes {
			if n.declaration != nil && p.groupByID[n.ID] == nil {
				p.parents[n.ID] = n.declaration.ID
			}
		}
	}
	tree, err := p.groupTree()
	if err != nil {
		return model{}, err
	}
	m := model{
		graph:         graph.Graph{Direction: p.direction, Swimlane: p.swimlane},
		vertices:      make(map[string]vertexView, len(p.groups)+len(p.nodes)),
		edges:         make(map[string]edgeView, len(p.edges)),
		title:         p.title,
		accTitle:      p.accTitle,
		description:   p.description,
		autoDirection: p.config["autoDirection"] != false,
	}
	if document {
		m.graph.Style = graph.FlowDocument
	}
	m.directionBreakpoint, _ = p.config["directionBreakpoint"].(float64)
	switch width := p.config["wrappingWidth"].(type) {
	case float64:
		m.graph.WrappingWidth = width
	case int:
		m.graph.WrappingWidth = float64(width)
	}
	m.addGroups(p, tree)
	for _, n := range p.nodes {
		parent := p.parents[n.ID]
		if p.groupByID[n.ID] != nil || tree.collapsed[parent] != "" {
			continue
		}
		classes := n.classes
		style := p.classStyle(append([]string{"default", "node"}, classes...))
		style.apply(n.style)
		vertex := n.Node
		vertex.Group = parent
		m.addNode(vertex, n.asset, classes, style)
	}
	m.addEdges(p, tree)
	if p.swimlane {
		m.addDefaultLane(p)
	} else {
		p.inheritCrossedDirections(&m.graph, tree)
	}
	return m, nil
}

func (p *parser) classStyle(classes []string) appearance {
	var result appearance
	for _, class := range classes {
		result.apply(p.classes[class])
	}
	return result
}

type groupTree struct {
	depth     map[string]int
	collapsed map[string]string
}

func (p *parser) groupTree() (groupTree, error) {
	// Membership is resolved by close order. Placement of sibling frames uses
	// their source order, including a parent declared after a child reference.
	slices.SortStableFunc(p.groups, func(a, b *group) int { return cmp.Compare(a.opening, b.opening) })
	children := make(map[string][]*group, len(p.groups))
	for _, g := range p.groups {
		parent := p.parents[g.ID]
		children[parent] = append(children[parent], g)
	}
	tree := groupTree{depth: make(map[string]int, len(p.groups)), collapsed: make(map[string]string)}
	queue := slices.Clone(children[""])
	for index := 0; index < len(queue); index++ {
		g := queue[index]
		parent := p.parents[g.ID]
		tree.depth[g.ID] = tree.depth[parent] + 1
		collapsed := tree.collapsed[parent]
		if collapsed == "" && g.collapsed {
			collapsed = g.ID
		}
		if collapsed != "" {
			tree.collapsed[g.ID] = collapsed
		}
		queue = append(queue, children[g.ID]...)
	}
	if len(queue) != len(p.groups) {
		for _, g := range p.groups {
			if tree.depth[g.ID] == 0 {
				err := p.fail(g.opening, "Subgraph parents form a cycle involving "+strconv.Quote(g.ID)+".")
				err.Code = syntax.CodeSemantic
				return groupTree{}, err
			}
		}
	}
	return tree, nil
}

func (m *model) addGroups(p *parser, tree groupTree) {
	for _, raw := range p.groups {
		g := raw.Group
		g.Parent = p.parents[g.ID]
		collapsed := tree.collapsed[g.ID]
		if collapsed != "" && collapsed != g.ID {
			continue
		}
		classes := slices.Clone(raw.classes)
		if n := p.nodeByID[g.ID]; n != nil {
			classes = append(classes, n.classes...)
		}
		style := p.classStyle(classes)
		if n := p.nodeByID[g.ID]; n != nil {
			style.apply(n.style)
		}
		if collapsed == g.ID {
			m.addNode(graph.Node{ID: g.ID, Label: g.Label, Shape: "collapsed-group", Group: g.Parent}, asset{}, classes, style)
			continue
		}
		if p.swimlane {
			g.Direction = ""
		} else if g.Direction == "" && p.inheritDirection {
			g.Direction = p.direction
		}
		m.addGroup(g, classes, style)
	}
}

func (m *model) addNode(n graph.Node, asset asset, classes []string, style appearance) {
	shape := n.Shape
	if asset.image != "" {
		shape = "image"
	} else if asset.icon != "" {
		shape = "icon"
	}
	if !shapeHasLabel(shape) {
		n.Label = ""
	}
	n.Shape = graphShape(shape)
	owner := "node\x00" + n.ID
	tooltip, target := n.Style.Tooltip, n.Style.Target
	n.Style = style.style(owner)
	n.Style.Tooltip, n.Style.Target = tooltip, target
	switch shape {
	case "text":
		n.Style.Fill, n.Style.Stroke = "none", "none"
	case "sm-circ":
		if n.Style.Fill == "" {
			n.Style.Fill = "surface"
		}
		if n.Style.Stroke == "" {
			n.Style.Stroke = "border"
		}
	case "f-circ":
		if n.Style.Fill == "" {
			n.Style.Fill = "line"
		}
	}
	if slices.Contains(classes, "internal-link") {
		name := n.Label
		if len(name) >= 2 && name[0] == '`' && name[len(name)-1] == '`' {
			name = name[1 : len(name)-1]
		}
		if n.Href == "" {
			n.Href, n.Style.Internal = name, true
		} else {
			n.Note = name
		}
	}
	// A literal fill need not match the document theme. Only infer ink
	// when the author did not specify a text color.
	if m.graph.Style == graph.FlowDocument && style.color == "" && n.Style.Fill != "" {
		style.color = scene.InkOn(n.Style.Fill, "")
	}
	m.vertices[owner] = vertexView{
		shape: shape, asset: asset, color: style.color,
		class: withClasses("pele-node pele-shape-"+shape, classes), labelClass: withClasses("pele-label", classes),
	}
	m.graph.Nodes = append(m.graph.Nodes, n)
}

func (m *model) addGroup(g graph.Group, classes []string, style appearance) {
	owner := "group\x00" + g.ID
	g.Style = style.style(owner)
	class := "pele-cluster"
	lane := m.graph.Swimlane && g.Parent == ""
	if lane {
		class += " pele-lane"
	}
	m.vertices[owner] = vertexView{
		color: style.color, class: withClasses(class, classes), labelClass: withClasses("pele-cluster-label", classes), lane: lane,
	}
	m.graph.Groups = append(m.graph.Groups, g)
}

func (m *model) addDefaultLane(p *parser) {
	var loose []int
	for i, n := range m.graph.Nodes {
		if n.Group == "" {
			loose = append(loose, i)
		}
	}
	if len(loose) == 0 {
		return
	}
	const base = "__swimlane_default__"
	id := base
	for suffix := 1; p.nodeByID[id] != nil || p.groupByID[id] != nil; suffix++ {
		id = base + strconv.Itoa(suffix)
	}
	for _, i := range loose {
		m.graph.Nodes[i].Group = id
	}
	m.addGroup(graph.Group{ID: id}, nil, appearance{})
	// The unassigned lane precedes the named lanes across the flow.
	groups := m.graph.Groups
	last := len(groups) - 1
	lane := groups[last]
	copy(groups[1:], groups[:last])
	groups[0] = lane
}

func (m *model) addEdges(p *parser, tree groupTree) {
	redirect := func(id string) string {
		if group := tree.collapsed[id]; group != "" {
			return group
		}
		if group := tree.collapsed[p.parents[id]]; group != "" {
			return group
		}
		return id
	}
	defaultCurve := p.edgeCurve
	if defaultCurve == "" {
		defaultCurve, _ = p.config["curve"].(string)
	}
	for _, raw := range p.edges {
		e := raw.Edge
		e.From, e.To = redirect(e.From), redirect(e.To)
		if e.From == e.To && (raw.From != e.From || raw.To != e.To) {
			continue
		}
		var style appearance
		switch raw.stroke {
		case thick:
			style.shape.Width = 2.5
		case dotted:
			style.shape.Dash = []float64{3, 4}
		}
		if raw.animate || raw.animation != "" {
			style.shape.Dash = []float64{9, 5}
		}
		style.apply(p.classStyle(raw.classes))
		style.apply(p.edgeStyle)
		style.apply(raw.style)
		owner := "edge\x00" + strconv.Itoa(len(m.graph.Edges))
		e.Style = style.style(owner)
		e.Style.ID = raw.Style.ID
		if raw.stroke == invisible {
			e.Style.Stroke = "none"
		}
		curve := raw.curve
		if curve == "" {
			curve = defaultCurve
		}
		if curve != "" {
			e.Curve = curve
		}
		view := edgeView{
			class: withClasses("pele-edge flowchart-link", raw.classes), color: style.color,
			from: e.From, to: e.To, invisible: raw.stroke == invisible,
		}
		m.edges[owner] = view
		if strings.TrimSpace(e.Label) != "" {
			m.edgeLabels = append(m.edgeLabels, view)
		}
		m.graph.Edges = append(m.graph.Edges, e)
	}
}

func (p *parser) inheritCrossedDirections(g *graph.Graph, tree groupTree) {
	if !slices.ContainsFunc(g.Groups, func(group graph.Group) bool { return group.Direction != "" }) {
		return
	}
	crossed := make(map[string]bool)
	checked := make(map[[2]string]bool)
	for _, e := range g.Edges {
		a, b := p.parents[e.From], p.parents[e.To]
		pair := [2]string{min(a, b), max(a, b)}
		if a == b || checked[pair] {
			continue
		}
		checked[pair] = true
		for a != b {
			if tree.depth[a] >= tree.depth[b] {
				crossed[a] = true
				a = p.parents[a]
			} else {
				crossed[b] = true
				b = p.parents[b]
			}
		}
	}
	for i, group := range g.Groups {
		if crossed[group.ID] {
			g.Groups[i].Direction = ""
		}
	}
}

func withClasses(base string, classes []string) string {
	if len(classes) == 0 {
		return base
	}
	return base + " " + strings.Join(classes, " ")
}
