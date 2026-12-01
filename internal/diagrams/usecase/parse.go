// Package usecase parses Mermaid's native usecase-beta diagrams.
package usecase

import (
	"fmt"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type parser struct {
	scanner
	title, description, direction string
	group                         string
	groupAt                       int
	maxEdges                      int
	declarations                  []declaration
	links                         []link
	notes                         []note
	metadata                      []metadata
	classDefs                     map[string]paint
	assignments                   []assignment
}

type declaration struct {
	id, kind, group, shape, stereotype string
	label                              caption
	classes                            []string
	rows                               []jsonRow
	at                                 int
	generated, hasMetadata             bool
	properties                         []property
}

type property struct {
	key, value string
	at         int
	boolean    bool
}

type metadata struct {
	id         string
	at         int
	properties []property
}

// Parse reads declarations, groups, and relationships and resolves their symbols.
func Parse(in syntax.Input) (scene.Model, error) {
	p := parser{scanner: scan(in), title: in.Title, direction: "LR", maxEdges: in.MaxEdges, classDefs: make(map[string]paint)}
	if p.maxEdges <= 0 {
		p.maxEdges = syntax.DefaultMaxEdges
	}
	if !p.keyword("usecase-beta") {
		return nil, p.here("expected usecase-beta")
	}
	if err := p.endLine(); err != nil {
		return nil, err
	}
	for {
		p.skipBlank()
		if p.rest() == "" {
			break
		}
		if err := p.statement(); err != nil {
			return nil, err
		}
	}
	if p.group != "" {
		return nil, p.at(p.groupAt, "unclosed system boundary; expected 'end'")
	}
	return p.resolve(in.Config)
}

func (p *parser) statement() error {
	if p.group != "" {
		switch {
		case p.keyword("end"):
			p.group = ""
			return p.endLine()
		case p.keyword("actor"):
			return p.actors()
		default:
			return p.useCase()
		}
	}
	switch {
	case p.keyword("actor"):
		return p.actors()
	case p.keyword("systemBoundary"):
		return p.boundary()
	case p.keyword("direction"):
		p.space()
		at := p.mark()
		dir := p.word()
		switch dir {
		case "TD":
			p.direction = "TB"
		case "TB", "BT", "LR", "RL":
			p.direction = dir
		default:
			return p.at(at, "expected TD, TB, BT, LR or RL")
		}
		return p.endLine()
	case p.keyword("note"):
		return p.note()
	case p.keyword("json"):
		return p.jsonNode()
	case p.keyword("accTitle"):
		return p.accessibility(true)
	case p.keyword("accDescr"):
		return p.accessibility(false)
	case p.keyword("classDef"):
		return p.styleStatement("classDef")
	case p.keyword("class"):
		return p.styleStatement("class")
	case p.keyword("style"):
		return p.styleStatement("style")
	case p.keyword("end"):
		return p.at(p.mark()-3, "unmatched 'end'")
	default:
		return p.useCase()
	}
}

func (p *parser) name(kind string) (declaration, error) {
	p.space()
	d := declaration{kind: kind, group: p.group, at: p.mark()}
	if label, quoted, err := p.quoted(); quoted {
		if err != nil {
			return d, err
		}
		d.id, d.label, d.generated = generatedID(label.text), label, true
		if d.id == "" {
			return d, p.at(d.at, "expected a nonempty name")
		}
		return d, nil
	}
	id, err := p.identifier("an actor, use case or boundary ID")
	if err != nil {
		return d, err
	}
	d.id, d.label = id, caption{text: id}
	close := byte(')')
	switch {
	case p.take("("):
		d.shape = "ellipse"
	case kind != "actor" && p.take("["):
		d.shape, close = "rect", ']'
	default:
		return d, nil
	}
	d.label, err = p.delimited(close)
	if err != nil {
		return d, err
	}
	if !p.take(string(close)) {
		return d, p.here(fmt.Sprintf("expected %q after the label", close))
	}
	return d, nil
}

func (p *parser) item(kind string) (declaration, error) {
	d, err := p.name(kind)
	if err != nil {
		return d, err
	}
	if p.take("@{") {
		d.hasMetadata = true
		d.properties, err = p.properties()
		if err != nil {
			return d, err
		}
	}
	if kind != "boundary" && p.take("<<") {
		d.stereotype, err = p.stereotype()
		if err != nil {
			return d, err
		}
	}
	if p.take(":::") {
		d.classes, err = p.ids()
	}
	return d, err
}

func (p *parser) actors() error {
	first, err := p.item("actor")
	if err != nil {
		return err
	}
	if !p.take(",") {
		if p.group == "" && p.onLine() != "" {
			return p.relationship(first)
		}
		p.declarations = append(p.declarations, first)
		return p.endLine()
	}
	p.declarations = append(p.declarations, first)
	for {
		actor, err := p.item("actor")
		if err != nil {
			return err
		}
		p.declarations = append(p.declarations, actor)
		if !p.take(",") {
			return p.endLine()
		}
	}
}

func (p *parser) useCase() error {
	d, err := p.item("usecase")
	if err != nil {
		return err
	}
	switch strings.ToLower(d.id) {
	case "allowmixing", "newpage", "package", "rectangle", "skinparam":
		if !d.generated {
			return p.at(d.at, "expected Mermaid usecase-beta syntax")
		}
	}
	if p.group == "" {
		if d.hasMetadata && d.shape == "" && d.stereotype == "" && len(d.classes) == 0 {
			p.metadata = append(p.metadata, metadata{id: d.id, at: d.at, properties: d.properties})
			return p.endLine()
		}
		if p.onLine() != "" {
			return p.relationship(d)
		}
	}
	if d.shape == "" {
		d.shape = "ellipse"
	}
	p.declarations = append(p.declarations, d)
	return p.endLine()
}

func (p *parser) boundary() error {
	d, err := p.item("boundary")
	if err != nil {
		return err
	}
	d.shape = ""
	p.declarations = append(p.declarations, d)
	if d.hasMetadata {
		p.metadata = append(p.metadata, metadata{id: d.id, at: d.at, properties: d.properties})
		p.declarations[len(p.declarations)-1].properties = nil
	}
	p.group, p.groupAt = d.id, d.at
	return p.endLine()
}

func (p *parser) note() error {
	if !p.keyword("for") {
		return p.here("expected 'for' after note")
	}
	p.space()
	at := p.mark()
	target, err := p.identifier("a note target")
	if err != nil {
		return err
	}
	label, quoted, err := p.quoted()
	if err != nil {
		return err
	}
	if !quoted {
		label.text = strings.TrimSpace(p.readLine())
		if label.text == "" {
			return p.at(at, "expected note text")
		}
	}
	p.notes = append(p.notes, note{target: target, label: label, at: at})
	return p.endLine()
}

func (p *parser) accessibility(title bool) error {
	if p.take(":") {
		value := strings.TrimSpace(p.readLine())
		if title {
			p.title = value
		} else {
			p.description = value
		}
		return p.endLine()
	}
	if title || !p.take("{") {
		return p.here("expected accessibility text")
	}
	opening := p.mark() - 1
	text, closed := p.blockText("}")
	if !closed {
		return p.at(opening, "unclosed accessibility description")
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	p.description = strings.TrimSpace(strings.Join(lines, "\n"))
	return p.endLine()
}

func (p *parser) properties() ([]property, error) {
	opening := p.mark() - 2
	var properties []property
	for {
		for p.take("\n") {
		}
		if p.take("}") {
			return properties, nil
		}
		if p.rest() == "" {
			return nil, p.at(opening, "unclosed use case metadata")
		}
		at := p.mark()
		key, _, err := p.metadataValue()
		if err != nil {
			return nil, err
		}
		if !p.take(":") {
			return nil, p.here("expected ':' after the metadata key")
		}
		value, boolean, err := p.metadataValue()
		if err != nil {
			return nil, err
		}
		properties = append(properties, property{key: key, value: value, at: at, boolean: boolean})
		if p.take(",") || strings.HasPrefix(p.rest(), "\n") || strings.HasPrefix(p.rest(), "}") {
			continue
		}
		return nil, p.here("expected ',' or '}' after the metadata value")
	}
}

func (p *parser) metadataValue() (string, bool, error) {
	if value, quoted, err := p.quoted(); quoted {
		if value.markdown {
			return "", false, p.here("expected a plain metadata value")
		}
		return value.text, false, err
	}
	value := p.word()
	if value == "" {
		return "", false, p.here("expected a metadata key or value")
	}
	return value, value == "true" || value == "false", nil
}
