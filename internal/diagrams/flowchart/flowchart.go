// Package flowchart parses and lays out Mermaid flowcharts and swimlanes.
package flowchart

import (
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// Parse reads a flowchart or swimlane from a prepared Mermaid input. The model
// can be laid out concurrently with different scene options.
func Parse(in syntax.Input) (scene.Model, error) {
	text, locations := newSource(in)
	p := parser{
		text:       text,
		sourceMap:  locations,
		maxEdges:   in.MaxEdges,
		title:      in.Title,
		nodeByID:   make(map[string]*node),
		edgeByID:   make(map[string]*edge),
		groupByID:  make(map[string]*group),
		parents:    make(map[string]string),
		classes:    make(map[string]appearance),
		edgeCounts: make(map[[2]string]int),
	}
	if p.maxEdges <= 0 {
		p.maxEdges = syntax.DefaultMaxEdges
	}
	if err := p.header(); err != nil {
		return nil, err
	}
	p.swimlane = p.swimlane || in.Type == "swimlane"
	flow, _ := in.Config["flowchart"].(map[string]any)
	p.config = flow
	if p.swimlane {
		if config, ok := in.Config["swimlane"].(map[string]any); ok {
			p.config = config
		}
	}
	p.inheritDirection, _ = flow["inheritDir"].(bool)
	if err := p.document(); err != nil {
		return nil, err
	}
	return p.model()
}

type parser struct {
	sourceMap
	text                                    string
	pos                                     int
	direction, title, accTitle, description string
	swimlane, inheritDirection              bool
	maxEdges, closedGroups                  int
	config                                  map[string]any

	nodes      []*node
	edges      []*edge
	groups     []*group
	open       []*group
	nodeByID   map[string]*node
	edgeByID   map[string]*edge
	groupByID  map[string]*group
	parents    map[string]string
	classes    map[string]appearance
	edgeCounts map[[2]string]int
	edgeStyle  appearance
	edgeCurve  string
}

type node struct {
	graph.Node
	declaration *group
	style       appearance
	classes     []string
	asset       asset
}

type edge struct {
	graph.Edge
	style            appearance
	classes          []string
	stroke           string
	curve, animation string
	animate          bool
}

type group struct {
	graph.Group
	members   []string
	classes   []string
	opening   int
	collapsed bool
}

func (p *parser) header() error {
	p.horizontal()
	keyword := ""
	for _, name := range []string{"flowchart-elk", "flowchart", "graph", "swimlane-beta"} {
		if p.take(name) {
			keyword = name
			break
		}
	}
	if keyword == "" {
		return p.fail(p.pos, "Expected a flowchart, graph, or swimlane-beta header.")
	}
	p.swimlane = keyword == "swimlane-beta"
	if !p.statementEnd() && skipSpace(p.text, p.pos, false) == p.pos && !strings.ContainsRune("<>^", rune(p.rest()[0])) {
		return p.fail(p.pos, "Expected a direction or a statement separator after the diagram type.")
	}
	p.horizontal()
	p.direction = "TB"
	if p.statementEnd() {
		return nil
	}
	var err error
	p.direction, err = p.readDirection()
	if err == nil {
		err = p.finishStatement()
	}
	return err
}

func (p *parser) readDirection() (string, error) {
	p.horizontal()
	start := p.pos
	if p.rest() != "" && strings.ContainsRune("<>^", rune(p.rest()[0])) {
		p.pos++
	} else {
		p.pos = p.idEnd(p.pos, false)
	}
	switch p.text[start:p.pos] {
	case "TD", "TB", "v", "BR":
		return "TB", nil
	case "LR", ">":
		return "LR", nil
	case "RL", "<":
		return "RL", nil
	case "BT", "^":
		return "BT", nil
	default:
		return "", p.fail(start, "Expected a direction (TB, TD, BT, LR, or RL).")
	}
}

func (p *parser) document() error {
	for p.pos < len(p.text) {
		p.horizontal()
		if p.pos == len(p.text) || p.take("\n") || p.take(";") || p.comment() {
			continue
		}
		if err := p.statement(); err != nil {
			return err
		}
		if err := p.finishStatement(); err != nil {
			return err
		}
	}
	if n := len(p.open); n > 0 {
		return p.fail(p.open[n-1].opening, "Unterminated subgraph. Expected 'end'.")
	}
	return nil
}

func (p *parser) finishStatement() error {
	p.horizontal()
	if !p.statementEnd() {
		return p.fail(p.pos, "Expected a newline or ';' after the statement.")
	}
	return nil
}

func (p *parser) statement() error {
	switch {
	case p.word("subgraph"):
		return p.openGroup()
	case p.word("end"):
		return p.closeGroup()
	case p.word("direction") && p.followedBySpace("direction"):
		return p.groupDirection()
	case p.word("classDef"):
		return p.styleStatement("classDef")
	case p.word("style"):
		return p.styleStatement("style")
	case p.word("class"):
		return p.classStatement()
	case p.word("linkStyle"):
		return p.linkStyle()
	case p.followedBySpace("click"):
		return p.click()
	case p.metadataKeyword("accTitle", ':'), p.metadataKeyword("accDescr", ':'):
		p.accessibilityLine()
		return nil
	case p.metadataKeyword("accDescr", '{'):
		return p.accessibilityBlock()
	default:
		return p.relation()
	}
}

func (p *parser) followedBySpace(word string) bool {
	if !strings.HasPrefix(p.rest(), word) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(p.rest()[len(word):])
	return isSpace(r) && r != '\n'
}

func (p *parser) addNode(id string) *node {
	if n := p.nodeByID[id]; n != nil {
		return n
	}
	n := &node{Node: graph.Node{ID: id, Label: id, Shape: "rect"}}
	p.nodeByID[id] = n
	p.nodes = append(p.nodes, n)
	return n
}

// A shaped node belongs to the group that declares it. An earlier bare
// endpoint in another group is a forward reference, not a second vertex.
func (p *parser) declare(n *node) {
	if n.declaration == nil && len(p.open) > 0 {
		n.declaration = p.open[len(p.open)-1]
	}
}

func (p *parser) relation() error {
	from, err := p.endpoints()
	if err != nil {
		return err
	}
	p.members(from)
	for {
		link, err := p.readEdge()
		if err != nil || link.stroke == "" {
			return err
		}
		to, err := p.endpoints()
		if err != nil {
			return err
		}
		p.members(to)
		if err := p.addEdges(from, to, link); err != nil {
			return err
		}
		from = to
	}
}

func (p *parser) endpoints() ([]string, error) {
	var ids []string
	for {
		p.horizontal()
		id, err := p.vertex()
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
		p.horizontal()
		if !p.take("&") {
			return ids, nil
		}
	}
}

func (p *parser) vertex() (string, error) {
	start := p.pos
	quoted := strings.HasPrefix(p.rest(), `"`)
	id, err := p.readID(true)
	if err != nil {
		return "", err
	}
	if !quoted && reservedID(id) {
		return "", p.fail(start, "Expected a node ID, got the reserved word "+id+".")
	}
	shape, label, err := p.nodeLabel()
	if err != nil {
		return "", err
	}
	metadata := strings.HasPrefix(p.rest(), "@{")
	// Existing groups and edges accept references or metadata without turning
	// into vertices. Forward group references are resolved after parsing.
	if p.groupByID[id] == nil && (p.edgeByID[id] == nil || !metadata) {
		n := p.addNode(id)
		if shape != "" {
			p.declare(n)
			n.Shape, n.Label = shape, label
		}
	}
	if metadata {
		if err := p.readMetadata(id); err != nil {
			return "", err
		}
	}
	if p.take(":::") {
		classes, err := p.idList()
		if err != nil {
			return "", err
		}
		p.applyClasses(id, classes)
		if !metadata && strings.HasPrefix(p.rest(), "@{") {
			if err := p.readMetadata(id); err != nil {
				return "", err
			}
		}
	}
	return id, nil
}

func reservedID(id string) bool {
	keyword, _, _ := strings.Cut(id, ".")
	keyword, _, _ = strings.Cut(keyword, "/")
	if id == "flowchart-elk" || id == "swimlane-beta" {
		return true
	}
	keyword, _, _ = strings.Cut(keyword, "-")
	switch keyword {
	case "graph", "flowchart", "style", "linkStyle", "interpolate", "classDef", "class", "_self", "_blank", "_parent", "_top", "end", "subgraph":
		return true
	}
	return false
}

type labelForm struct {
	open, close, shape string
	other, otherShape  string
}

var labelForms = [...]labelForm{
	{open: "(((", close: ")))", shape: "dbl-circ"},
	{open: "((", close: "))", shape: "circle"},
	{open: "([", close: "])", shape: "stadium"},
	{open: "(-", close: "-)", shape: "ellipse", other: "/)", otherShape: "ellipse"},
	{open: "(", close: ")", shape: "rounded"},
	{open: "[[", close: "]]", shape: "fr-rect"},
	{open: "[(", close: ")]", shape: "cyl"},
	{open: "[/", close: "/]", shape: "lean-r", other: "\\]", otherShape: "trap-b"},
	{open: "[\\", close: "\\]", shape: "lean-l", other: "/]", otherShape: "trap-t"},
	{open: "[|", close: "]", shape: "rect"},
	{open: "[", close: "]", shape: "rect"},
	{open: "{{", close: "}}", shape: "hex"},
	{open: "{", close: "}", shape: "diam"},
	{open: ">", close: "]", shape: "odd"},
}

func (p *parser) nodeLabel() (string, string, error) {
	opening := p.pos
	for _, form := range labelForms {
		if !p.take(form.open) {
			continue
		}
		if form.open == "[|" {
			start := p.pos
			field, _, err := p.label(opening, "|")
			if err != nil {
				return "", "", err
			}
			name, value, ok := strings.Cut(field, ":")
			if !ok || strings.TrimSpace(name) == "" || strings.TrimSpace(value) == "" {
				return "", "", p.fail(start, "Expected a node property in the form name:value.")
			}
		}
		closes := []string{form.close}
		if form.other != "" {
			closes = append(closes, form.other)
		}
		if form.shape == "ellipse" {
			closes = append(closes, "))")
		}
		text, close, err := p.label(opening, closes...)
		if err != nil {
			return "", "", err
		}
		shape := form.shape
		if close == form.other {
			shape = form.otherShape
		}
		return shape, displayLabel(text, false), nil
	}
	return "", "", nil
}
