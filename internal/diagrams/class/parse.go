// Package class parses Mermaid class diagrams for the shared graph layout.
package class

import (
	"fmt"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// Parse reads classDiagram and classDiagram-v2 into a reusable drawing model.
func Parse(in syntax.Input) (scene.Model, error) {
	header := source{lines: []syntax.Line{{Number: in.HeaderLine, Text: in.Header}}}
	if !(header.keyword("classDiagram-v2") || header.keyword("classDiagram")) || !header.end() {
		return nil, header.error("Expected a classDiagram header.")
	}
	section, _ := in.Config["class"].(map[string]any)
	hideEmpty, _ := section["hideEmptyMembersBox"].(bool)
	hierarchical, configured := section["hierarchicalNamespaces"].(bool)
	p := parser{
		source: source{lines: in.Lines}, direction: "TB", maxEdges: in.MaxEdges,
		boxes: make(map[string]*classBox), namespaceAt: make(map[string]int),
		definitions: make(map[string]styleRules),
	}
	if p.maxEdges <= 0 {
		p.maxEdges = syntax.DefaultMaxEdges
	}
	for p.more() {
		switch {
		case p.end():
			p.next()
		case p.has("}"):
			if err := p.closeNamespace(); err != nil {
				return nil, err
			}
		default:
			p.order++
			if p.keyword("namespace") {
				if err := p.openNamespace(); err != nil {
					return nil, err
				}
				continue
			}
			if err := p.statement(); err != nil {
				return nil, err
			}
			p.markNamespaceChild()
			if err := p.finishStatement(); err != nil {
				return nil, err
			}
		}
	}
	if len(p.open) != 0 {
		return nil, p.open[len(p.open)-1].start.error("Unterminated namespace.")
	}
	if p.order == 0 {
		return nil, header.error("Expected a class diagram statement.")
	}
	return p.model(in.Title, hideEmpty, !configured || hierarchical, section["style"] == "document")
}

type className struct{ id, typeArgs string }

type classBox struct {
	className
	label, namespace, href string
	tooltip, target        string
	annotations            []string
	attributes, methods    []member
	tags                   []classTag
	styles                 styleRules
}

type namespace struct {
	name, label, parent string
	explicit            bool
}

type namespaceFrame struct {
	name        string
	start       source
	hasChildren bool
}

type note struct {
	text, target, namespace string
	start                   source
}

type interfaceNode struct{ id, label, owner string }

type parser struct {
	source
	direction, accTitle, description string
	maxEdges, order                  int
	boxes                            map[string]*classBox
	classes                          []*classBox
	namespaces                       []namespace
	namespaceAt                      map[string]int
	open                             []namespaceFrame
	notes                            []note
	interfaces                       []interfaceNode
	edges                            []graph.Edge
	definitions                      map[string]styleRules
}

func (p *parser) statement() error {
	switch {
	case p.keyword("class"):
		return p.declareClass()
	case p.keyword("note"):
		return p.addNote()
	}
	if len(p.open) != 0 {
		return p.error("Expected a class, note, or namespace declaration.")
	}
	switch {
	case p.keyword("direction"):
		p.space()
		start := p.source
		direction := p.word()
		switch direction {
		case "TB", "TD", "BT", "LR", "RL":
			p.direction = direction
			return nil
		default:
			return start.error("Expected a class diagram direction.")
		}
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
	case p.keyword("classDef"):
		return p.defineStyle()
	case p.keyword("style"):
		return p.styleClass()
	case p.keyword("cssClass"):
		return p.tagClasses()
	case p.keyword("link"):
		return p.interaction("href")
	case p.keyword("callback"):
		return p.interaction("callback")
	case p.keyword("click"):
		return p.interaction("")
	case p.has("<<"):
		annotation, err := p.annotation()
		if err != nil {
			return err
		}
		name, err := p.className()
		if err != nil {
			return err
		}
		box := p.ensureClass(name)
		box.annotations = append(box.annotations, annotation)
		return nil
	default:
		return p.memberOrRelation()
	}
}

func (p *parser) finishStatement() error {
	if p.end() || len(p.open) != 0 && p.has("}") {
		return nil
	}
	return p.error("Unexpected text after the class diagram statement.")
}

func (p *parser) ensureClass(name className) *classBox {
	if box := p.boxes[name.id]; box != nil {
		return box
	}
	box := &classBox{className: name, label: name.id, tags: []classTag{{"default", p.order}}}
	p.boxes[name.id] = box
	p.classes = append(p.classes, box)
	return box
}

func (p *parser) declareClass() error {
	name, err := p.className()
	if err != nil {
		return err
	}
	box := p.ensureClass(name)
	if group := p.namespace(); group != "" {
		box.namespace = group
	}
	if p.has("[") {
		if box.label, err = p.label(); err != nil {
			return err
		}
	}
	if p.take(":::") {
		tag := p.word()
		if tag == "" {
			return p.error("Expected a style class after ':::'.")
		}
		box.tags = append(box.tags, classTag{tag, p.order})
	}
	if p.has("<<") {
		annotation, err := p.annotation()
		if err != nil {
			return err
		}
		box.annotations = append(box.annotations, annotation)
	}
	if !p.take("{") {
		return nil
	}
	start := p.source
	for p.more() {
		if p.end() {
			p.next()
			continue
		}
		if p.take("}") {
			return nil
		}
		addMember(box, p.memberLine())
		if p.has("{") {
			return p.error("A class member cannot open a block.")
		}
	}
	return start.error("Unterminated class body.")
}

func (p *parser) openNamespace() error {
	start := p.source
	name, err := p.name()
	if err != nil {
		return err
	}
	label := ""
	if p.has("[") {
		if label, err = p.label(); err != nil {
			return err
		}
	}
	if !p.take("{") {
		return p.error("Expected '{' after the namespace name.")
	}
	parent := p.namespace()
	qualified := name
	from := 0
	if parent != "" {
		qualified = parent + "." + name
		from = len(parent) + 1
	}
	for from <= len(qualified) {
		part, _, final := strings.Cut(qualified[from:], ".")
		if part == "" {
			return start.error("Expected a name between namespace separators.")
		}
		end := from + len(part)
		current := qualified[:end]
		index, exists := p.namespaceAt[current]
		if !exists {
			index = len(p.namespaces)
			p.namespaceAt[current] = index
			p.namespaces = append(p.namespaces, namespace{name: current, label: part, parent: parent})
		}
		if !final {
			ns := &p.namespaces[index]
			ns.explicit = true
			if label != "" {
				ns.label = label
			}
		}
		parent, from = current, end+1
	}
	p.markNamespaceChild()
	p.open = append(p.open, namespaceFrame{name: qualified, start: start})
	return nil
}

func (p *parser) closeNamespace() error {
	if len(p.open) == 0 {
		return p.error("Unexpected '}' outside a namespace.")
	}
	if !p.open[len(p.open)-1].hasChildren {
		return p.error("Expected a class, note, or nested namespace before '}'.")
	}
	p.take("}")
	p.open = p.open[:len(p.open)-1]
	return p.finishStatement()
}

func (p *parser) namespace() string {
	if len(p.open) == 0 {
		return ""
	}
	return p.open[len(p.open)-1].name
}

func (p *parser) markNamespaceChild() {
	if len(p.open) != 0 {
		p.open[len(p.open)-1].hasChildren = true
	}
}

func (p *parser) addNote() error {
	n := note{namespace: p.namespace(), start: p.source}
	if p.keyword("for") {
		name, err := p.className()
		if err != nil {
			return err
		}
		n.target = name.id
	}
	text, err := p.quoted('"')
	if err != nil {
		return err
	}
	n.text = text
	p.notes = append(p.notes, n)
	return nil
}

func (p *parser) memberOrRelation() error {
	start := p.source
	from, err := p.className()
	if err != nil {
		return err
	}
	if p.take(":") {
		text := p.lineText()
		if text == "" {
			return p.error("Expected a class member after ':'.")
		}
		addMember(p.ensureClass(from), text)
		return nil
	}
	edge := graph.Edge{Style: scene.Style{Class: "pele-edge pele-relation"}}
	if edge.StartLabel, err = p.cardinality(); err != nil {
		return err
	}
	edge.Start = p.marker()
	switch {
	case p.take("--"):
	case p.take(".."):
		edge.Style.Dash = []float64{6, 4}
	default:
		return p.error("Expected a class relation ('--' or '..') or a member (':').")
	}
	edge.End = p.marker()
	if edge.EndLabel, err = p.cardinality(); err != nil {
		return err
	}
	to, err := p.className()
	if err != nil {
		return err
	}
	if p.take(":") {
		edge.Label = syntax.DecodeEntities(p.lineText())
	}
	if len(p.edges) == p.maxEdges {
		return edgeLimit(start, p.maxEdges)
	}
	p.addRelation(from, to, edge)
	return nil
}

func (p *parser) cardinality() (string, error) {
	if !p.has("\"") {
		return "", nil
	}
	value, err := p.quoted('"')
	value = strings.TrimSpace(value)
	if value == "none" {
		value = ""
	}
	return syntax.DecodeEntities(value), err
}

func (p *parser) addRelation(from, to className, edge graph.Edge) {
	edge.From, edge.To = classID(from.id), classID(to.id)
	id1, id2 := from.id, to.id
	switch {
	case edge.Start == "lollipop" && edge.End == "":
		p.ensureClass(to)
		item := p.addInterface(from, to)
		edge.From, id1 = interfaceID(item), item
	case edge.End == "lollipop" && edge.Start == "":
		p.ensureClass(from)
		item := p.addInterface(to, from)
		edge.To, id2 = interfaceID(item), item
	default:
		p.ensureClass(from)
		p.ensureClass(to)
	}
	edge.Style.ID = fmt.Sprintf("id_%s_%s_%d", id1, id2, len(p.edges)+1)
	p.edges = append(p.edges, edge)
}

func (p *parser) addInterface(name, owner className) string {
	id := fmt.Sprintf("interface%d", len(p.interfaces))
	p.interfaces = append(p.interfaces, interfaceNode{id: id, label: displayName(name.id, name.typeArgs), owner: owner.id})
	return id
}

func edgeLimit(start source, limit int) error {
	problem := start.error(fmt.Sprintf("Class diagram exceeds the limit of %d edges.", limit))
	problem.Code = syntax.CodeLimit
	return problem
}
