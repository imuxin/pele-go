package agentflow

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/internal/syntax"
)

func (p *parser) vertexStatement() error {
	from, err := p.nodeSet()
	if err != nil {
		return err
	}
	sets := [][]string{from}
	for {
		at := p.pos
		info, id, ok, err := p.readLink()
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		to, err := p.nodeSet()
		if err != nil {
			return err
		}
		if err := p.model.addEdges(from, to, info, id); err != nil {
			return p.errorAt(at, syntax.CodeLimit, err.Error())
		}
		sets = append(sets, to)
		from = to
	}
	if err := p.finish(); err != nil {
		return err
	}
	// The grammar collects the last set of a chain first in a flow body.
	for i := len(sets) - 1; i >= 0; i-- {
		p.recordMembers(sets[i])
	}
	return nil
}

func (p *parser) nodeSet() ([]string, error) {
	var ids []string
	for {
		at := p.pos
		id, err := p.vertexID()
		if err != nil {
			return nil, err
		}
		text, shape, props, err := p.vertexLabel()
		if err != nil {
			return nil, err
		}
		p.model.declareVertex(id, text, shape, props)
		p.recordLocation(id, at)
		if p.take(":::") {
			class := p.id()
			if class == "" {
				return nil, p.fail("Expected a class name after ':::'.")
			}
			p.model.setClass(id, class)
		}
		data, err := p.readMetadata()
		if err != nil {
			return nil, err
		}
		if err := p.attachMetadata(id, data); err != nil {
			return nil, err
		}
		ids = append(ids, id)
		end := p.pos
		if !p.blanks() || !p.take("&") {
			p.pos = end
			return ids, nil
		}
		if !p.blanks() {
			return nil, p.fail("Expected a space after the parallel separator '&'.")
		}
	}
}

func (p *parser) readLink() (link, string, bool, error) {
	before := p.pos
	p.space()
	start := p.pos
	id := ""
	if p.comment() {
		p.pos = before
		return link{}, "", false, nil
	}
	if p.pos != before && !strings.ContainsRune(p.text[before:p.pos], '\n') && !strings.HasPrefix(p.rest(), "--") && !strings.HasPrefix(p.rest(), "-.") {
		run := p.rest()
		if n := strings.IndexFunc(run, unicode.IsSpace); n >= 0 {
			run = run[:n]
		}
		if at := strings.IndexByte(run, '@'); at > 0 && !strings.ContainsAny(run[:at], ";\"[]{}()|") && !strings.HasPrefix(run[at:], "@{") {
			id = run[:at]
			p.pos += at + 1
			p.space()
		}
	}
	info, ok := p.arrow()
	if !ok && p.take("--") {
		label, err := p.splitLabel()
		if err != nil {
			return link{}, "", false, err
		}
		info, ok = p.arrow()
		if !ok || info.stroke != "normal" {
			return link{}, "", false, p.fail("Expected '-->' or '--x' after the edge label.")
		}
		info.label = label
	} else if ok {
		p.space()
		if p.take("|") {
			text, _, err := p.delimitedLabel([]string{"|"})
			if err != nil {
				return link{}, "", false, err
			}
			info.label = text
		}
	}
	if !ok {
		if id != "" {
			return link{}, "", false, p.errorAt(start, syntax.CodeSyntax, "Expected an edge operator after the edge ID.")
		}
		p.pos = before
		return link{}, "", false, nil
	}
	info.label.text = strings.TrimSpace(info.label.text)
	p.space()
	return info, id, true, nil
}

func (p *parser) arrow() (link, bool) {
	at := p.pos
	info := link{label: label{kind: "text"}}
	switch {
	case p.take("--"):
		for p.take("-") {
		}
		info.stroke, info.length = "normal", min(10, p.pos-at-1)
		switch {
		case p.take(">"):
			info.operator, info.semantic = "arrow_point", "sequence"
			return info, true
		case p.take("x"):
			info.operator, info.semantic = "arrow_cross", "failure"
			return info, true
		}
	case p.take("-."):
		for p.take(".") {
		}
		info.stroke, info.length = "dotted", min(10, p.pos-at-1)
		if p.take("-") {
			info.operator, info.semantic = "arrow_open", "reference"
			return info, true
		}
	}
	p.pos = at
	return link{}, false
}

func (p *parser) splitLabel() (label, error) {
	p.space()
	if p.peek() == '"' {
		text, err := p.quoted()
		p.space()
		return text, err
	}
	start := p.pos
	for p.pos < len(p.text) && !strings.HasPrefix(p.rest(), "--") {
		p.pos++
	}
	text := strings.TrimSpace(p.text[start:p.pos])
	if text == "" || strings.ContainsRune(text, '"') || p.pos == len(p.text) {
		return label{}, p.errorAt(start, syntax.CodeSyntax, "Expected text and a closing operator for the edge label.")
	}
	return label{text, "text"}, nil
}

func (m *model) addEdges(from, to []string, info link, id string) error {
	remaining := m.maxEdges - len(m.edges)
	if len(from) > remaining/len(to) {
		return fmt.Errorf("Edge limit exceeded. The limit is %d.", m.maxEdges)
	}
	for i, a := range from {
		for j, b := range to {
			pair := [2]string{a, b}
			count := m.pairCount[pair]
			e := &edge{from: a, to: b, curve: m.defaultCurve, link: info}
			if id != "" && i == len(from)-1 && j == 0 && m.edgeByID[id] == nil {
				e.id, e.userDefinedID = id, true
			} else {
				number := 0
				if count > 0 {
					number = count + 1
				}
				e.id = fmt.Sprintf("L_%s_%s_%d", a, b, number)
			}
			m.edges = append(m.edges, e)
			m.pairCount[pair] = count + 1
			if m.edgeByID[e.id] == nil {
				m.edgeByID[e.id] = e
			}
		}
	}
	return nil
}
