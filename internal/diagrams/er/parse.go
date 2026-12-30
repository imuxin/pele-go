// Package er parses Mermaid entity relationship diagrams for the shared graph layout.
package er

import (
	"fmt"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// Parse reads entities, attributes, relationships, and subgraphs into a reusable model.
func Parse(in syntax.Input) (scene.Model, error) {
	lines := make([]syntax.Line, 1, len(in.Lines)+1)
	lines[0] = syntax.Line{Number: in.HeaderLine, Text: in.Header}
	config, _ := in.Config["er"].(map[string]any)
	document := config["style"] == "document"
	dir := "TB"
	if document {
		dir = "LR"
	}
	p := parser{
		source: source{lines: append(lines, in.Lines...)}, direction: dir, maxEdges: in.MaxEdges,
		entityAt: make(map[string]*entity), groupAt: make(map[string]*subgraph),
		parentOf: make(map[string]string), definitions: make(map[string]styleRules),
	}
	if !p.keyword("erDiagram") {
		return nil, p.error("Expected an erDiagram header.")
	}
	if p.maxEdges <= 0 {
		p.maxEdges = syntax.DefaultMaxEdges
	}
	for p.more() {
		if p.end() {
			p.next()
			continue
		}
		if p.take(";") {
			continue
		}
		if err := p.statement(); err != nil {
			return nil, err
		}
		if !p.end() && !p.take(";") {
			return nil, p.error("Unexpected text after the ER diagram statement.")
		}
	}
	if len(p.open) > 0 {
		return nil, p.open[len(p.open)-1].start.error("Unterminated subgraph. Expected 'end'.")
	}
	m := p.model(in.Title)
	if document {
		m.graph.Style = graph.EntityDocument
	}
	return m, nil
}

type entity struct {
	name, alias string
	format
	attributes []attribute
}

type subgraph struct {
	name, label, parent, direction string
	format
}

type groupFrame struct {
	group   *subgraph
	start   source
	members []string
}

type parser struct {
	source
	direction, accTitle, description string
	maxEdges                         int
	entities                         []*entity
	entityAt                         map[string]*entity
	groups                           []*subgraph
	groupAt                          map[string]*subgraph
	open                             []groupFrame
	parentOf                         map[string]string
	relations                        []graph.Edge
	definitions                      map[string]styleRules
}

func (p *parser) statement() error {
	switch {
	case p.keyword("subgraph"):
		return p.openSubgraph()
	case p.keyword("end"):
		return p.closeSubgraph()
	case p.keyword("direction"):
		return p.parseDirection()
	case p.keyword("style"):
		return p.styleNodes()
	case p.keyword("classDef"):
		return p.defineStyle()
	case p.keyword("class"):
		return p.tagNodes()
	case p.keyword("accTitle"):
		if !p.take(":") {
			return p.error("Expected ':' after accTitle.")
		}
		p.accTitle = p.lineText()
		return nil
	case p.keyword("accDescr"):
		var err error
		p.description, err = p.readDescription()
		return err
	default:
		return p.entityStatement()
	}
}

func (p *parser) parseDirection() error {
	p.space()
	start := p.source
	value := strings.ToUpper(p.word())
	switch value {
	case "TB", "TD", "BT", "LR", "RL":
		if len(p.open) > 0 {
			p.open[len(p.open)-1].group.direction = value
		} else {
			p.direction = value
		}
		return nil
	default:
		return start.error("Expected an ER diagram direction.")
	}
}

func (p *parser) openSubgraph() error {
	p.space()
	start := p.source
	id, err := p.entityName()
	if err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	if p.groupAt[id] != nil {
		return start.error(fmt.Sprintf("Subgraph %q has already been declared.", id))
	}
	group := &subgraph{name: id, label: id}
	if p.take("[") {
		var title []string
		for {
			part, err := p.entityName()
			if err != nil {
				return err
			}
			title = append(title, part)
			if p.take("]") {
				break
			}
		}
		group.label = strings.Join(title, " ")
	}
	if len(p.open) > 0 {
		group.parent = p.open[len(p.open)-1].group.name
	}
	p.open = append(p.open, groupFrame{group: group, start: start})
	p.groups = append(p.groups, group)
	p.groupAt[id] = group
	return nil
}

func (p *parser) closeSubgraph() error {
	if len(p.open) == 0 {
		return p.error("Unexpected 'end' outside a subgraph.")
	}
	frame := p.open[len(p.open)-1]
	p.open = p.open[:len(p.open)-1]
	// A group that closes first owns its entities, even when an outer group
	// mentioned them in a relationship before the nested group opened.
	for _, id := range frame.members {
		if _, claimed := p.parentOf[id]; !claimed {
			p.parentOf[id] = frame.group.name
		}
	}
	return nil
}

func (p *parser) mention(id, alias string, tags []string) *entity {
	node := p.entityAt[id]
	if node == nil {
		node = &entity{name: id}
		node.tag("default")
		p.entityAt[id] = node
		p.entities = append(p.entities, node)
	}
	if node.alias == "" {
		node.alias = alias
	}
	node.tag(tags...)
	if group := p.groupAt[id]; group != nil {
		group.tag(tags...)
	}
	if len(p.open) > 0 {
		frame := &p.open[len(p.open)-1]
		frame.members = append(frame.members, id)
	}
	return node
}

func (p *parser) entityStatement() error {
	start := p.source
	name, err := p.entityName()
	if err != nil {
		return err
	}
	var alias string
	if p.take("[") {
		alias, err = p.entityName()
		if err != nil {
			return err
		}
		if !p.take("]") {
			return p.error("Expected ']' after the entity alias.")
		}
	}
	tags, err := p.inlineClasses()
	if err != nil {
		return err
	}
	if alias == "" {
		if cardinality := p.cardinality(); cardinality != "" {
			return p.relationship(start, name, tags, cardinality)
		}
	}
	node := p.mention(name, alias, tags)
	if p.take("{") {
		attributes, err := p.attributeBlock()
		if err != nil {
			return err
		}
		node.attributes = append(node.attributes, attributes...)
	}
	return nil
}

func (p *parser) relationship(start source, from string, tags []string, first string) error {
	edge := graph.Edge{From: from, Start: first, Style: scene.Style{Class: "pele-edge pele-er-relation"}}
	switch {
	case p.take("--"), p.keyword("to"):
	case p.take(".."), p.take(".-"), p.take("-."), p.phrase("optionally to"):
		edge.Style.Dash = []float64{6, 4}
	default:
		return p.error("Expected an identifying or non-identifying relationship operator.")
	}
	edge.End = p.cardinality()
	if edge.End == "" {
		return p.error("Expected a cardinality at the second relationship end.")
	}
	to, err := p.entityName()
	if err != nil {
		return err
	}
	edge.To = to
	otherTags, err := p.inlineClasses()
	if err != nil {
		return err
	}
	if !p.take(":") {
		return p.error("Expected ':' before the relationship label.")
	}
	label, err := p.role()
	if err != nil {
		return err
	}
	edge.Label = label
	if len(p.relations) == p.maxEdges {
		problem := start.error(fmt.Sprintf("ER diagram exceeds the limit of %d edges.", p.maxEdges))
		problem.Code = syntax.CodeLimit
		return problem
	}
	p.mention(from, "", tags)
	p.mention(to, "", otherTags)
	edge.Style.ID = fmt.Sprintf("id_%s_%s_%d", from, to, len(p.relations))
	p.relations = append(p.relations, edge)
	return nil
}

func (p *parser) cardinality() string {
	for _, form := range [...]struct{ symbol, marker string }{
		{"||", "only_one"}, {"|o", "zero_or_one"}, {"o|", "zero_or_one"},
		{"}|", "one_or_more"}, {"|{", "one_or_more"}, {"}o", "zero_or_more"}, {"o{", "zero_or_more"},
		{"1+", "one_or_more"}, {"0+", "zero_or_more"}, {"many(0)", "zero_or_more"}, {"many(1)", "one_or_more"},
	} {
		if p.takeFold(form.symbol) {
			return form.marker
		}
	}
	for _, form := range [...]struct{ words, marker string }{
		{"zero or one", "zero_or_one"}, {"one or zero", "zero_or_one"},
		{"zero or more", "zero_or_more"}, {"zero or many", "zero_or_more"}, {"many", "zero_or_more"},
		{"one or more", "one_or_more"}, {"one or many", "one_or_more"},
		{"only one", "only_one"}, {"one", "only_one"}, {"1", "only_one"}, {"u", "md_parent"},
	} {
		if p.phrase(form.words) {
			return form.marker
		}
	}
	return ""
}
