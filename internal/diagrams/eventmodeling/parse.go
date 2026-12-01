// Package eventmodeling parses and lays out Mermaid event models.
package eventmodeling

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type reader struct {
	source source
	tokens []token
	at     int
	err    error
}

type frameDefinition struct {
	frame
	offset  int
	sources []string
	dataRef string
}

type document struct {
	annotations
	frames   []frameDefinition
	payloads map[string]string
}

// Parse reads event-modeling statements and resolves frame relations and payload references.
func Parse(in syntax.Input) (scene.Model, error) {
	src := newSource(in)
	tokens, err := src.tokens()
	if err != nil {
		return nil, err
	}
	r := reader{source: src, tokens: tokens}
	doc, err := r.readDocument(in.Title)
	if err != nil {
		return nil, err
	}
	m, err := buildModel(src, doc, in.MaxEdges)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (r *reader) readDocument(frontTitle string) (document, error) {
	r.expect(header)
	doc := document{annotations: annotations{title: frontTitle}, payloads: make(map[string]string)}
	for r.err == nil && r.peek().kind != eof {
		t := r.take()
		switch t.kind {
		case title:
			doc.title = singleLine(strings.TrimLeft(t.text, " \t")[5:])
			if doc.title == "" {
				doc.title = frontTitle
			}
		case accTitle:
			_, value, _ := strings.Cut(t.text, ":")
			doc.accTitle = singleLine(value)
		case accDescr:
			doc.description = description(strings.TrimLeft(t.text, " \t")[8:])
		case entityWord:
			doc.entities = append(doc.entities, r.qualifiedName())
		case timeFrame, resetFrame:
			doc.frames = append(doc.frames, r.readFrame(t))
		case dataWord:
			name := r.expect(identifier).text
			r.readDataType()
			block := r.expect(blockData).text
			if _, found := doc.payloads[name]; !found {
				doc.payloads[name] = blockText(block)
			}
		case noteWord:
			id := r.expect(frameID).text
			kind := r.readDataType()
			doc.notes = append(doc.notes, note{frame: id, dataType: kind, text: blockText(r.expect(blockData).text)})
		case gwtWord:
			doc.specifications = append(doc.specifications, r.readSpecification())
		default:
			r.unexpected(t, "a frame, entity, data block, note, or specification")
		}
	}
	return doc, r.err
}

func (r *reader) readFrame(t token) frameDefinition {
	f := frameDefinition{offset: t.offset}
	f.reset = t.kind == resetFrame
	f.id = r.expect(frameID).text
	f.kind = kindOf(r.expect(entityType).text)
	f.entity = r.qualifiedName()
	for r.accept(arrow) {
		f.sources = append(f.sources, r.expect(frameID).text)
	}
	if r.accept(openRef) {
		f.dataRef = r.expect(identifier).text
		r.expect(closeRef)
	}
	if r.peek().kind == tick || r.peek().kind == inlineData {
		f.dataType = r.readDataType()
		f.data = blockText(r.expect(inlineData).text)
	}
	return f
}

func (r *reader) readSpecification() specification {
	s := specification{frame: r.expect(frameID).text}
	r.expect(givenWord)
	s.given = r.statements()
	if r.accept(whenWord) {
		s.when = r.statements()
	}
	r.expect(thenWord)
	s.then = r.statements()
	return s
}

func (r *reader) statements() []string {
	var names []string
	for r.err == nil {
		r.expect(entityType)
		names = append(names, r.expect(identifier).text)
		if r.peek().kind != entityType {
			break
		}
	}
	return names
}

func (r *reader) readDataType() string {
	if !r.accept(tick) {
		return ""
	}
	kind := r.expect(payloadType).text
	r.expect(tick)
	return kind
}

func (r *reader) qualifiedName() string {
	first := r.expect(identifier).text
	if !r.accept(dot) {
		return first
	}
	var name strings.Builder
	name.WriteString(first)
	for {
		name.WriteByte('.')
		name.WriteString(r.expect(identifier).text)
		if !r.accept(dot) {
			return name.String()
		}
	}
}

func (r *reader) peek() token { return r.tokens[r.at] }

func (r *reader) take() token {
	t := r.peek()
	r.at++
	return t
}

func (r *reader) accept(kind tokenKind) bool {
	if r.err != nil || r.peek().kind != kind {
		return false
	}
	r.take()
	return true
}

func (r *reader) expect(kind tokenKind) token {
	if r.err != nil {
		return token{}
	}
	if t := r.peek(); t.kind != kind {
		r.unexpected(t, string(kind))
		return token{}
	}
	return r.take()
}

func (r *reader) unexpected(t token, expected string) {
	if t.kind == eof {
		r.err = r.source.diagnostic(t.offset, fmt.Sprintf("Expected %s, found end of input.", expected))
	} else {
		r.err = r.source.diagnostic(t.offset, fmt.Sprintf("Expected %s, found %q.", expected, t.text))
	}
}

func blockText(raw string) string {
	open, close := strings.IndexByte(raw, '{'), strings.LastIndexByte(raw, '}')
	var body string
	switch {
	case open >= 0 && close > open:
		body = raw[open+1 : close]
	case open == -1 && len(raw) >= 2:
		body = raw[1 : len(raw)-1]
	default:
		return ""
	}
	lines := strings.Split(body, "\n")
	for len(lines) > 0 && strings.TrimFunc(lines[0], isSpace) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimFunc(lines[len(lines)-1], isSpace) == "" {
		lines = lines[:len(lines)-1]
	}
	indent := len(body)
	for _, line := range lines {
		if trimmed := strings.TrimLeftFunc(line, isSpace); trimmed != "" {
			indent = min(indent, utf8.RuneCountInString(line[:len(line)-len(trimmed)]))
		}
	}
	for i, line := range lines {
		for n := 0; n < indent && line != ""; n++ {
			_, width := utf8.DecodeRuneInString(line)
			line = line[width:]
		}
		lines[i] = strings.TrimRightFunc(line, isSpace)
	}
	return strings.Join(lines, "\n")
}
