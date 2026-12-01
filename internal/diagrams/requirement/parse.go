// Package requirement parses Mermaid requirement diagrams.
package requirement

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type diagram struct {
	title, description, direction string
	boxes                         []*box
	relations                     []relation
}

type box struct {
	name, kind string
	fields     map[string]string
	classes    []string
	paint      paint
}

type relation struct{ from, to, kind string }

type parser struct {
	diagram
	lines     []syntax.Line
	next      int
	maxEdges  int
	known     map[string]*box
	classDefs map[string]paint
	classes   map[string][]string
	styles    map[string]paint
}

// Parse reads declarations and directed relationships from a prepared input.
func Parse(in syntax.Input) (scene.Model, error) {
	header := cursor{line: syntax.Line{Number: in.HeaderLine, Text: in.Header}}
	header.space()
	start := header.pos
	if !strings.EqualFold(header.word(), "requirementDiagram") {
		return nil, header.at(start, "expected requirementDiagram")
	}
	if err := header.end(); err != nil {
		return nil, err
	}
	p := parser{
		diagram: diagram{title: in.Title, direction: "TB"}, lines: in.Lines,
		maxEdges: in.MaxEdges, known: make(map[string]*box), classDefs: make(map[string]paint),
		classes: make(map[string][]string), styles: make(map[string]paint),
	}
	if p.maxEdges <= 0 {
		p.maxEdges = syntax.DefaultMaxEdges
	}
	for p.next < len(p.lines) {
		c := p.line()
		if err := p.statement(&c); err != nil {
			return nil, err
		}
	}
	for _, b := range p.boxes {
		b.classes = append(b.classes, p.classes[b.name]...)
		b.paint = p.classDefs["default"]
		for _, class := range b.classes {
			b.paint.apply(p.classDefs[class])
		}
		b.paint.apply(p.styles[b.name])
	}
	return &p.diagram, nil
}

var kinds = map[string]string{
	"requirement": "Requirement", "functionalrequirement": "Functional Requirement",
	"interfacerequirement": "Interface Requirement", "performancerequirement": "Performance Requirement",
	"physicalrequirement": "Physical Requirement", "designconstraint": "Design Constraint", "element": "Element",
}

func (p *parser) statement(c *cursor) error {
	c.space()
	if c.empty() {
		return nil
	}
	start := c.pos
	keyword := strings.ToLower(c.word())
	if kind, ok := kinds[keyword]; ok {
		return p.declaration(c, kind)
	}
	switch keyword {
	case "direction":
		c.space()
		at := c.pos
		dir := strings.ToUpper(c.word())
		switch dir {
		case "TB", "BT", "LR", "RL":
			p.direction = dir
		default:
			return c.at(at, "expected TB, BT, LR or RL")
		}
		return c.end()
	case "acctitle", "accdescr":
		return p.accessibility(c, keyword == "acctitle")
	case "classdef", "class", "style":
		return p.style(c, keyword)
	}
	c.pos = start
	name, err := c.value("<:-{}", "requirement or element name")
	if err != nil {
		return err
	}
	if c.take(":::") {
		classes, err := c.names()
		if err != nil {
			return err
		}
		p.classes[name] = append(p.classes[name], classes...)
		return c.end()
	}
	if !strings.HasPrefix(c.rest(), "<-") && !strings.HasPrefix(c.rest(), "-") {
		return c.at(start, "expected a requirement, element or relationship")
	}
	return p.relationship(c, name)
}

func (p *parser) declaration(c *cursor, kind string) error {
	c.space()
	at := c.pos
	name, err := c.value(":{}<-,=", "declaration name")
	if err != nil {
		return err
	}
	if strings.TrimSpace(name) == "" {
		return c.at(at, "expected a nonempty declaration name")
	}
	b := &box{name: name, kind: kind, fields: make(map[string]string)}
	if c.take(":::") {
		b.classes, err = c.names()
		if err != nil {
			return err
		}
	}
	c.space()
	opening := *c
	if !c.take("{") {
		return c.at(c.pos, "expected '{' to open the declaration")
	}
	if c.take("}") {
		err = c.end()
	} else if err = c.end(); err == nil {
		err = p.body(b, opening)
	}
	if err != nil {
		return err
	}
	if p.known[name] == nil {
		p.known[name] = b
		p.boxes = append(p.boxes, b)
	} else {
		p.known[name].classes = append(p.known[name].classes, b.classes...)
	}
	return nil
}

func (p *parser) body(b *box, opening cursor) error {
	for p.next < len(p.lines) {
		c := p.line()
		c.space()
		if c.empty() {
			continue
		}
		if c.take("}") {
			return c.end()
		}
		at := c.pos
		key := strings.ToLower(c.word())
		if b.kind == "Element" && key != "type" && key != "docref" ||
			b.kind != "Element" && key != "id" && key != "text" && key != "risk" && key != "verifymethod" {
			return c.at(at, fmt.Sprintf("unknown field %q for %s", key, b.kind))
		}
		if !c.take(":") {
			return c.at(c.pos, "expected ':' after the field name")
		}
		if err := b.readField(&c, key); err != nil {
			return err
		}
	}
	return opening.at(opening.pos, "unclosed requirement or element declaration")
}

func (b *box) readField(c *cursor, key string) error {
	c.space()
	at := c.pos
	var value string
	if key == "risk" || key == "verifymethod" {
		raw := strings.ToLower(c.word())
		if key == "risk" {
			switch raw {
			case "low", "medium", "high":
				value = raw
			default:
				return c.at(at, "expected low, medium or high risk")
			}
		} else {
			switch raw {
			case "analysis", "demonstration", "inspection", "test":
				value = raw
			default:
				return c.at(at, "expected analysis, demonstration, inspection or test")
			}
		}
	} else {
		var err error
		value, err = c.value(":,{<>-=}", "field value")
		if err != nil {
			return err
		}
	}
	if err := c.end(); err != nil {
		return err
	}
	if _, seen := b.fields[key]; !seen {
		b.fields[key] = value
	}
	return nil
}

func (p *parser) relationship(c *cursor, from string) error {
	left := c.take("<-")
	closing := "-"
	if !left {
		c.take("-")
		closing = "->"
	}
	c.space()
	at := c.pos
	kind := strings.ToLower(c.word())
	switch kind {
	case "contains", "copies", "derives", "satisfies", "verifies", "refines", "traces":
	default:
		return c.at(at, fmt.Sprintf("unknown requirement relationship %q", kind))
	}
	if !c.take(closing) {
		return c.at(c.pos, fmt.Sprintf("expected %q after %s", closing, kind))
	}
	to, err := c.value(":,{<>-=}", "relationship endpoint")
	if err != nil {
		return err
	}
	if err := c.end(); err != nil {
		return err
	}
	if len(p.relations) == p.maxEdges {
		err := c.at(at, fmt.Sprintf("requirement diagram exceeds the limit of %d relationships", p.maxEdges)).(*syntax.Error)
		err.Code = syntax.CodeLimit
		return err
	}
	if left {
		from, to = to, from
	}
	p.relations = append(p.relations, relation{from, to, kind})
	return nil
}

func (p *parser) accessibility(c *cursor, title bool) error {
	if c.take(":") {
		value := strings.TrimSpace(c.rest())
		if title {
			p.title = value
		} else {
			p.description = value
		}
		return nil
	}
	if title || !c.take("{") {
		return c.at(c.pos, "expected accessibility text")
	}
	opening := *c
	var lines []string
	for {
		if before, _, ok := strings.Cut(c.rest(), "}"); ok {
			lines = append(lines, strings.TrimSpace(before))
			c.pos += len(before) + 1
			p.description = strings.TrimSpace(strings.Join(lines, "\n"))
			return c.end()
		}
		lines = append(lines, strings.TrimSpace(c.rest()))
		if p.next == len(p.lines) {
			return opening.at(opening.pos-1, "unclosed accessibility description")
		}
		line := p.line()
		c = &line
	}
}

func (p *parser) style(c *cursor, keyword string) error {
	ids, err := c.names()
	if err != nil {
		return err
	}
	if keyword == "class" {
		classes, err := c.names()
		if err != nil {
			return err
		}
		for _, id := range ids {
			p.classes[id] = append(p.classes[id], classes...)
		}
		return c.end()
	}
	c.space()
	style, ok := parsePaint(c.rest())
	if !ok {
		return c.at(c.pos, "expected style properties in key:value form")
	}
	styles := p.styles
	if keyword == "classdef" {
		styles = p.classDefs
	}
	for _, id := range ids {
		previous := styles[id]
		previous.apply(style)
		styles[id] = previous
	}
	return nil
}

func (p *parser) line() cursor {
	line := p.lines[p.next]
	p.next++
	return cursor{line: line}
}

// The cursor keeps byte offsets into the physical source line for diagnostics.
type cursor struct {
	line syntax.Line
	pos  int
}

func (c *cursor) rest() string { return c.line.Text[c.pos:] }

func (c *cursor) space() {
	c.pos = len(c.line.Text) - len(strings.TrimLeftFunc(c.rest(), unicode.IsSpace))
}

func (c *cursor) empty() bool {
	return c.rest() == "" || strings.HasPrefix(c.rest(), "%") || strings.HasPrefix(c.rest(), "#")
}

func (c *cursor) word() string {
	start := c.pos
	for i, r := range c.rest() {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_' {
			c.pos += i
			return c.line.Text[start:c.pos]
		}
	}
	c.pos = len(c.line.Text)
	return c.line.Text[start:c.pos]
}

func (c *cursor) value(stops, expected string) (string, error) {
	c.space()
	start := c.pos
	if c.take(`"`) {
		i := strings.IndexByte(c.rest(), '"')
		if i < 0 {
			return "", c.at(start, "unclosed quoted string")
		}
		value := c.rest()[:i]
		c.pos += i + 1
		return value, nil
	}
	if c.empty() {
		return "", c.at(start, "expected "+expected)
	}
	r, _ := utf8.DecodeRuneInString(c.rest())
	if !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_' {
		return "", c.at(start, "expected "+expected)
	}
	end := len(c.rest())
	if i := strings.IndexAny(c.rest(), stops+`"`); i >= 0 {
		end = i
	}
	if i := strings.Index(c.rest()[:end], "%%"); i >= 0 {
		end = i
	}
	c.pos += end
	return strings.TrimSpace(c.line.Text[start:c.pos]), nil
}

func (c *cursor) names() ([]string, error) {
	var names []string
	for {
		c.space()
		at := c.pos
		var name string
		if strings.HasPrefix(c.rest(), `"`) {
			var err error
			name, err = c.value("", "identifier")
			if err != nil {
				return nil, err
			}
		} else {
			name = c.word()
		}
		if name == "" {
			return nil, c.at(at, "expected an identifier")
		}
		names = append(names, name)
		if !c.take(",") {
			return names, nil
		}
	}
}

func (c *cursor) take(value string) bool {
	c.space()
	if !strings.HasPrefix(c.rest(), value) {
		return false
	}
	c.pos += len(value)
	return true
}

func (c *cursor) end() error {
	c.space()
	if c.empty() {
		return nil
	}
	return c.at(c.pos, "unexpected text after the statement")
}

func (c cursor) at(pos int, message string) error {
	return syntax.At(c.line, utf8.RuneCountInString(c.line.Text[:pos])+1, message)
}
