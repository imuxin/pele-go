// Package agentflow parses and lays out Mermaid agentflow diagrams.
package agentflow

import (
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// Parse reads an agentflow diagram. Instructions and connector configuration
// are stored as diagram metadata.
func Parse(in syntax.Input) (scene.Model, error) {
	p := newParser(in)
	direction, err := p.header()
	if err != nil {
		return nil, err
	}
	m := newModel(in, direction)
	p.model = m
	if err := p.document(); err != nil {
		return nil, err
	}
	m.complete(p.locateNode)
	return m, nil
}

type parser struct {
	text      string
	lines     []syntax.Line
	starts    []int
	pos       int
	model     *model
	locations map[string]int
	blocks    []block
}

type block struct {
	id        string
	title     label
	direction string
	members   []string
	global    bool
	start     int
	metadata  metadataBlock
}

func (p *parser) header() (string, error) {
	p.space()
	if !p.keyword("agentflow-beta") {
		return "", p.fail("Expected an agentflow-beta header.")
	}
	p.take("agentflow-beta")
	p.blanks()
	if p.peek() == '\n' || p.comment() {
		return "TB", nil
	}
	dir, ok := p.direction()
	if !ok {
		return "", p.fail("Expected an agentflow direction or a line break.")
	}
	return dir, p.finish()
}

func (p *parser) direction() (string, bool) {
	for _, dir := range []string{"TB", "BT", "LR", "RL", "TD", "BR"} {
		if p.keyword(dir) {
			p.take(dir)
			if dir == "TD" {
				dir = "TB"
			}
			return dir, true
		}
	}
	for _, dir := range []struct{ symbol, value string }{{"<", "RL"}, {">", "LR"}, {"^", "BT"}, {"v", "TB"}} {
		if p.keyword(dir.symbol) {
			p.take(dir.symbol)
			return dir.value, true
		}
	}
	return "", false
}

func (p *parser) document() error {
	last := p.pos
	for {
		p.space()
		switch {
		case p.take(";"):
			continue
		case p.comment():
			p.pos = p.lineEnd()
			continue
		case p.pos == len(p.text):
			if len(p.blocks) != 0 {
				return p.errorAt(last, syntax.CodeSyntax, "Expected 'end' to close the agentflow block.")
			}
			return nil
		}
		if err := p.statement(); err != nil {
			return err
		}
		last = p.pos
	}
}

func (p *parser) statement() error {
	switch {
	case p.keyword("end"):
		if len(p.blocks) == 0 {
			return p.fail("Unexpected 'end'.")
		}
		p.take("end")
		if err := p.finish(); err != nil {
			return err
		}
		return p.closeBlock()
	case p.keyword("global"):
		at := p.pos
		p.take("global")
		if err := p.finish(); err != nil {
			return err
		}
		p.blocks = append(p.blocks, block{global: true, start: at})
		return nil
	case p.keyword("flow"):
		frame, err := p.blockHeader("flow")
		if err != nil {
			return err
		}
		p.blocks = append(p.blocks, frame)
		return nil
	case p.keyword("connector"):
		frame, err := p.blockHeader("connector")
		if err != nil {
			return err
		}
		if frame.id == "" {
			return p.errorAt(frame.start, syntax.CodeSyntax, "Expected a connector identifier.")
		}
		p.model.declareConnector(frame.id, frame.title)
		p.recordLocation(frame.id, frame.start)
		p.recordMembers([]string{frame.id})
		return p.attachMetadata(frame.id, frame.metadata)
	case p.keyword("direction"):
		at := p.pos
		p.take("direction")
		if p.blanks() {
			if dir, ok := p.direction(); ok {
				p.pos = p.lineEnd()
				if n := len(p.blocks); n > 0 {
					p.blocks[n-1].direction = dir
				}
				return nil
			}
		}
		p.pos = at
	case p.keyword("accTitle"):
		if ok, err := p.accessibility("accTitle"); ok {
			return err
		}
	case p.keyword("accDescr"):
		if ok, err := p.accessibility("accDescr"); ok {
			return err
		}
	case p.keyword("style"):
		return p.nodeStyle("style")
	case p.keyword("classDef"):
		return p.nodeStyle("classDef")
	case p.keyword("class"):
		return p.nodeStyle("class")
	case p.keyword("linkStyle"):
		return p.linkStyle()
	case p.keywordBeforeSpace("click"):
		return p.click()
	}
	return p.vertexStatement()
}

func (p *parser) accessibility(name string) (bool, error) {
	at := p.pos
	p.take(name)
	p.blanks()
	switch {
	case p.take(":"):
		end := p.lineEnd()
		p.model.annotate(name, p.text[p.pos:end])
		p.pos = end
	case name == "accDescr" && p.take("{"):
		end := strings.IndexByte(p.rest(), '}')
		if end < 0 {
			return true, p.errorAt(at, syntax.CodeSyntax, "Unterminated accessibility description.")
		}
		p.model.annotate(name, p.rest()[:end])
		p.pos += end + 1
		return true, p.finish()
	default:
		p.pos = at
		return false, nil
	}
	return true, nil
}

func (p *parser) blockHeader(keyword string) (block, error) {
	frame := block{start: p.pos, title: label{kind: "text"}}
	p.take(keyword)
	if p.separator() {
		frame.title.kind = "markdown"
		return frame, nil
	}
	if !p.blanks() {
		return frame, p.fail("Expected a space before the identifier.")
	}
	start := p.pos
	if p.peek() == '"' {
		id, err := p.quoted()
		if err != nil {
			return frame, err
		}
		frame.id = strings.TrimSpace(id.text)
		p.blanks()
	} else {
		if p.id() == "" {
			return frame, p.fail("Expected an identifier after '" + keyword + "'.")
		}
		for p.blanks() && !p.separator() {
			if p.id() == "" {
				break
			}
		}
		frame.id = strings.TrimSpace(p.text[start:p.pos])
	}
	if p.take("[") {
		title, _, err := p.delimitedLabel([]string{"]"})
		if err != nil {
			return frame, err
		}
		frame.title = title
	}
	var err error
	frame.metadata, err = p.readMetadata()
	if err != nil {
		return frame, err
	}
	return frame, p.finish()
}

func (p *parser) closeBlock() error {
	last := len(p.blocks) - 1
	frame := p.blocks[last]
	p.blocks = p.blocks[:last]
	if frame.global {
		p.model.declareGlobal(frame.members)
		return nil
	}
	id := p.model.declareFlow(frame.id, frame.title, frame.direction, frame.members)
	p.recordLocation(id, frame.start)
	p.recordMembers([]string{id})
	return p.attachMetadata(id, frame.metadata)
}

func (p *parser) locateNode(id string) location {
	if at, ok := p.locations[id]; ok {
		return p.location(at)
	}
	return location{}
}

func (p *parser) recordLocation(id string, at int) {
	if _, exists := p.locations[id]; !exists {
		p.locations[id] = at
	}
}

func (p *parser) recordMembers(ids []string) {
	if n := len(p.blocks); n > 0 {
		p.blocks[n-1].members = append(p.blocks[n-1].members, ids...)
	}
}
