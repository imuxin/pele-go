package agentflow

import (
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
)

type model struct {
	direction, title, accTitle, accDescr string
	vertices                             []*vertex
	flows                                []*flow
	edges                                []*edge
	classes                              map[string][]string
	defaultEdgeStyle                     []string
	defaultCurve                         string
	diagnostics                          []diagnostic
	graph                                graph.Graph

	vertexByID map[string]*vertex
	flowByID   map[string]*flow
	edgeByID   map[string]*edge
	pairCount  map[[2]string]int
	memberOf   map[string]string
	global     map[string]bool
	flowCount  int
	maxEdges   int
	inheritDir bool
}

type vertex struct {
	id, shape, href, linkTarget, tooltip string
	label                                label
	classes, styles                      []string
	props                                map[string]string
	metadata                             map[string]any
	connector                            bool
}

type flow struct {
	id, direction    string
	title            label
	members, classes []string
	metadata         map[string]any
}

type edge struct {
	id, from, to, curve string
	link
	userDefinedID   bool
	classes, styles []string
	metadata        map[string]any
}

type link struct {
	operator, stroke, semantic string
	label                      label
	length                     int
}

type diagnostic struct {
	code, severity, message, nodeID string
	location
}

func newModel(in syntax.Input, direction string) *model {
	settings, _ := in.Config["flowchart"].(map[string]any)
	inherit, _ := settings["inheritDir"].(bool)
	maxEdges := in.MaxEdges
	if maxEdges <= 0 {
		maxEdges = syntax.DefaultMaxEdges
	}
	return &model{
		direction: direction, title: in.Title, maxEdges: maxEdges, inheritDir: inherit,
		vertexByID: make(map[string]*vertex), flowByID: make(map[string]*flow),
		edgeByID: make(map[string]*edge), pairCount: make(map[[2]string]int),
		memberOf: make(map[string]string), global: make(map[string]bool),
		classes: make(map[string][]string),
	}
}

func (m *model) complete(locate func(string) location) {
	m.releaseGlobals()
	m.buildGraph()
	for i := range m.diagnostics {
		m.diagnostics[i].location = locate(m.diagnostics[i].nodeID)
	}
	m.vertexByID, m.flowByID, m.edgeByID = nil, nil, nil
	m.pairCount, m.memberOf, m.global = nil, nil, nil
}

func (m *model) annotate(name, value string) {
	value = strings.TrimSpace(value)
	if name == "accTitle" {
		m.accTitle = value
		return
	}
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	m.accDescr = strings.Join(lines, "\n")
}

func (m *model) declareVertex(id string, text label, shape string, props map[string]string) {
	if id == "connectors" || m.edgeByID[id] != nil {
		return
	}
	v := m.ensureVertex(id)
	if shape != "" {
		text.text = strings.TrimSpace(text.text)
		v.label, v.shape = text, shape
	}
	if len(props) != 0 {
		if v.props == nil {
			v.props = props
		} else {
			for key, value := range props {
				v.props[key] = value
			}
		}
	}
}

func (m *model) declareConnector(id string, title label) {
	v := m.ensureVertex(id)
	if !v.connector {
		*v = vertex{id: id, label: label{id, "text"}, connector: true}
	}
	if text := strings.TrimSpace(title.text); text != "" {
		v.label.text = text
	}
}

func (m *model) ensureVertex(id string) *vertex {
	if v := m.vertexByID[id]; v != nil {
		return v
	}
	v := &vertex{id: id, label: label{id, "text"}}
	m.vertexByID[id] = v
	m.vertices = append(m.vertices, v)
	return v
}

func (m *model) report(code, severity, message, nodeID string) {
	m.diagnostics = append(m.diagnostics, diagnostic{code: code, severity: severity, message: message, nodeID: nodeID})
}
