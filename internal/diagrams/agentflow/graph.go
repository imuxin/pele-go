package agentflow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

func (m *model) buildGraph() {

	hidden := m.collapsedOwners()
	parents := m.visibleParents(hidden)
	g := graph.Graph{Direction: m.direction}
	visible := make(map[string]bool, len(m.vertices)+len(m.flows))
	// The upstream projects containers before vertices, in reverse closing order.
	for i := len(m.flows) - 1; i >= 0; i-- {
		f := m.flows[i]
		if hidden[f.id] != "" {
			continue
		}
		classes, styles := f.classes, []string(nil)
		if v := m.vertexByID[f.id]; v != nil {
			classes, styles = v.classes, v.styles
		}
		style := scene.Style{Stroke: "series-8", Fill: "surface-alt", ID: f.id}
		style = m.styled(style, classes, styles)
		if f.collapsed() {
			style.Class = addClasses("pele-node pele-shape-collapsed", classes)
			g.Nodes = append(g.Nodes, graph.Node{ID: f.id, Group: parents[f.id], Label: f.title.display(), Shape: "collapsedGroup", Style: style})
		} else {
			style.Class = addClasses("pele-cluster pele-flow", classes)
			g.Groups = append(g.Groups, graph.Group{ID: f.id, Parent: parents[f.id], Label: f.title.display(), Direction: f.direction, Style: style})
		}
		visible[f.id] = true
	}
	for _, v := range m.vertices {
		if hidden[v.id] != "" || visible[v.id] {
			continue
		}
		g.Nodes = append(g.Nodes, v.graphNode(parents[v.id], m.drawableShape(v), m.styled))
		visible[v.id] = true
	}
	for _, e := range m.edges {
		from, to := e.from, e.to
		if parent := hidden[from]; parent != "" {
			from = parent
		}
		if parent := hidden[to]; parent != "" {
			to = parent
		}
		// A relation within the same collapsed flow has no visible span.
		if from == to && e.from != e.to || !visible[from] || !visible[to] {
			continue
		}
		style := scene.Style{ID: e.id, Class: addClasses("pele-edge pele-edge-"+e.semantic, e.classes)}
		var end string
		switch e.semantic {
		case "sequence":
			end = "arrow"
		case "failure":
			end = "cross"
		case "reference":
			style.Dash = []float64{3, 4}
		}
		style = applyStyles(style, m.defaultEdgeStyle)
		style = m.styled(style, e.classes, e.styles)
		g.Edges = append(g.Edges, graph.Edge{From: from, To: to, Label: e.label.display(), End: end, MinLen: e.length, Style: style})
	}
	inheritCrossedDirections(&g, parents)
	m.graph = g
}

func (v *vertex) graphNode(group, shape string, applyStyle func(scene.Style, []string, []string) scene.Style) graph.Node {
	kind := v.kind()
	classes := "pele-node pele-shape-" + shapeClass(shape) + " pele-kind-" + kind
	style := scene.Style{Stroke: kindColor(kind), Fill: "surface", ID: v.id, Class: addClasses(classes, v.classes)}
	style = applyStyle(style, append([]string{"default", "node"}, v.classes...), v.styles)
	style.Href, style.Target, style.Tooltip = v.href, v.linkTarget, v.tooltip
	node := graph.Node{ID: v.id, Group: group, Label: v.label.display(), Shape: shape, Style: style}
	if slices.Contains(v.classes, "internal-link") {
		if v.href == "" {
			node.Style.Href, node.Style.Internal = v.label.text, true
		} else {
			node.Note = v.label.text
		}
	}
	return node
}

func (l label) display() string {
	if l.kind == "markdown" && l.text != "" {
		return "`" + l.text + "`"
	}
	return l.text
}

func (f *flow) collapsed() bool {
	view, _ := f.metadata["view"].(string)
	return view == "collapsed"
}

func (m *model) collapsedOwners() map[string]string {
	owner := make(map[string]string)
	for _, f := range m.flows {
		if !f.collapsed() || owner[f.id] != "" {
			continue
		}
		pending := []*flow{f}
		for len(pending) > 0 {
			last := len(pending) - 1
			current := pending[last]
			pending = pending[:last]
			for _, id := range current.members {
				if id == f.id || owner[id] != "" {
					continue
				}
				owner[id] = f.id
				if nested := m.flowByID[id]; nested != nil {
					pending = append(pending, nested)
				}
			}
		}
	}
	// A later collapsed flow may enclose a previously collapsed flow.
	for id := range owner {
		owner[id] = rootOf(owner, id)
	}
	return owner
}

func rootOf(parents map[string]string, id string) string {
	root := id
	for parents[root] != "" {
		root = parents[root]
	}
	for id != root {
		next := parents[id]
		parents[id] = root
		id = next
	}
	return root
}

func (m *model) visibleParents(hidden map[string]string) map[string]string {
	parents := make(map[string]string)
	roots := make(map[string]string)
	for i := len(m.flows) - 1; i >= 0; i-- {
		f := m.flows[i]
		if hidden[f.id] != "" || f.collapsed() {
			continue
		}
		for _, id := range f.members {
			if hidden[id] != "" {
				continue
			}
			if m.flowByID[id] != nil {
				child, parent := rootOf(roots, id), rootOf(roots, f.id)
				if child == parent {
					m.report("CONTAINMENT_VIOLATION", "warning", fmt.Sprintf("Container %q cannot contain %q because %q already contains it. The nesting that would close the loop is dropped.", f.id, id, id), id)
					continue
				}
				roots[child] = parent
			}
			parents[id] = f.id
		}
	}
	return parents
}

func inheritCrossedDirections(g *graph.Graph, parents map[string]string) {
	explicit := make(map[string]int)
	for i, group := range g.Groups {
		if group.Direction != "" {
			explicit[group.ID] = i
		}
	}
	if len(explicit) == 0 {
		return
	}
	depth := make(map[string]int, len(g.Groups))
	var path []string
	for _, group := range g.Groups {
		path = path[:0]
		id := group.ID
		for id != "" && depth[id] == 0 {
			path = append(path, id)
			id = parents[id]
		}
		for i := len(path) - 1; i >= 0; i-- {
			depth[path[i]] = depth[id] + 1
			id = path[i]
		}
	}
	// A group loses its local direction only on the part of an edge's
	// ancestor path below the shared container.
	for _, edge := range g.Edges {
		a, b := parents[edge.From], parents[edge.To]
		for a != b {
			if depth[a] < depth[b] {
				a, b = b, a
			}
			if i, ok := explicit[a]; ok {
				g.Groups[i].Direction = ""
				delete(explicit, a)
				if len(explicit) == 0 {
					return
				}
			}
			a = parents[a]
		}
	}
}

func (m *model) styled(style scene.Style, classes, styles []string) scene.Style {
	for _, class := range classes {
		style = applyStyles(style, m.classes[class])
	}
	return applyStyles(style, styles)
}

func addClasses(base string, classes []string) string {
	if len(classes) == 0 {
		return base
	}
	return base + " " + strings.Join(classes, " ")
}
