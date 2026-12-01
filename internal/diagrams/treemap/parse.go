// Package treemap parses and lays out Mermaid treemaps.
package treemap

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type node struct {
	name, class    string
	value, weight  float64
	parent, series int
	children       []int
	leaf           bool
}

type paint struct {
	fill, stroke, ink string
	line, font        float64
}

type diagram struct {
	title, accTitle, description string
	width, height, padding, gap  float64
	showValues                   bool
	format                       valueFormat
	nodes                        []node
	roots                        []int
	classes                      map[string]paint
}

// Parse reads weighted leaves, section indentation, and their class definitions.
func Parse(in syntax.Input) (scene.Model, error) {
	m := configure(in)
	header := syntax.Line{Number: in.HeaderLine, Text: in.Header}
	text := strings.TrimLeft(in.Header, " \t\ufeff")
	name, ok := headerName(text)
	if !ok {
		return nil, syntax.At(header, 1, "Expected a treemap header.")
	}
	lines := append([]syntax.Line{header}, in.Lines...)
	type section struct{ index, indent int }
	var sections []section
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		offset := 0
		if i == 0 {
			offset = len(in.Header) - len(text) + len(name)
		}
		p := rowReader{line: line, at: offset}
		p.skipSpace()
		indent := p.at - offset
		if p.end() {
			continue
		}
		if p.acceptWord("title") {
			if value := p.value(); value != "" {
				m.title = value
			}
			continue
		}
		if p.acceptWord("accTitle") {
			p.skipSpace()
			if !p.accept(":") {
				return nil, p.error("Expected ':' after accTitle.")
			}
			m.accTitle = p.value()
			continue
		}
		if p.acceptWord("accDescr") {
			p.skipSpace()
			if p.accept(":") {
				m.description = p.value()
				continue
			}
			if !p.accept("{") {
				return nil, p.error("Expected ':' or '{' after accDescr.")
			}
			var err error
			m.description, i, err = descriptionBlock(p, lines, i)
			if err != nil {
				return nil, err
			}
			continue
		}
		if p.acceptWord("classDef") {
			if err := m.readClass(p); err != nil {
				return nil, err
			}
			continue
		}
		n, next, err := p.readNode(lines, i)
		if err != nil {
			return nil, err
		}
		i = next
		for len(sections) > 0 && sections[len(sections)-1].indent >= indent {
			sections = sections[:len(sections)-1]
		}
		id := len(m.nodes)
		if len(sections) == 0 {
			n.parent, n.series = -1, len(m.roots)
			m.roots = append(m.roots, id)
		} else {
			n.parent = sections[len(sections)-1].index
			parent := &m.nodes[n.parent]
			n.series = parent.series
			parent.children = append(parent.children, id)
		}
		m.nodes = append(m.nodes, n)
		if !n.leaf {
			sections = append(sections, section{index: id, indent: indent})
		}
	}
	m.sumWeights()
	return m, nil
}

func headerName(text string) (string, bool) {
	for _, name := range []string{"treemap-beta", "treemap"} {
		if tail, ok := strings.CutPrefix(text, name); ok && (tail == "" || strings.ContainsRune(" \t\"'", rune(tail[0])) || strings.HasPrefix(tail, "%%")) {
			return name, true
		}
	}
	return "", false
}

// Normalizing before summing keeps area ratios even if the sum of values overflows.
func (m *diagram) sumWeights() {
	var largest float64
	for _, n := range m.nodes {
		largest = max(largest, n.value)
	}
	if largest == 0 {
		return
	}
	for i := len(m.nodes) - 1; i >= 0; i-- {
		n := &m.nodes[i]
		if n.leaf {
			n.weight = max(0, n.value) / largest
		}
		if n.parent >= 0 {
			parent := &m.nodes[n.parent]
			parent.weight += n.weight
			parent.value += max(0, n.value)
		}
	}
}

var className = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)
var numberToken = regexp.MustCompile(`^[0-9_.,]+$`)
var decimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

type rowReader struct {
	line syntax.Line
	at   int
}

func (p rowReader) rest() string { return p.line.Text[p.at:] }

func (p *rowReader) skipSpace() {
	p.at += len(p.rest()) - len(strings.TrimLeft(p.rest(), " \t"))
}

func (p rowReader) end() bool { return p.rest() == "" || strings.HasPrefix(p.rest(), "%%") }

func (p rowReader) error(message string) error {
	return syntax.At(p.line, utf8.RuneCountInString(p.line.Text[:p.at])+1, message)
}

func (p *rowReader) classIdentifier() string {
	name := className.FindString(p.rest())
	p.at += len(name)
	return name
}

func (p *rowReader) accept(text string) bool {
	if !strings.HasPrefix(p.rest(), text) {
		return false
	}
	p.at += len(text)
	return true
}

func (p *rowReader) acceptWord(word string) bool {
	rest, ok := strings.CutPrefix(p.rest(), word)
	if !ok || rest != "" && !strings.ContainsRune(" \t:{", rune(rest[0])) && !strings.HasPrefix(rest, "%%") {
		return false
	}
	p.at += len(word)
	return true
}

func (p rowReader) value() string {
	text, _, _ := strings.Cut(p.rest(), "%%")
	return strings.TrimSpace(text)
}

func (p rowReader) readNode(lines []syntax.Line, start int) (node, int, error) {
	text := p.rest()
	if text[0] != '"' && text[0] != '\'' {
		return node{}, start, p.error("Expected a quoted treemap node name or a class definition.")
	}
	name, endRow, err := p.readQuoted(lines, start)
	if err != nil {
		return node{}, start, err
	}
	n := node{name: name}
	p.skipSpace()
	if !strings.HasPrefix(p.rest(), ":::") && (p.accept(":") || p.accept(",")) {
		p.skipSpace()
		raw, _, _ := strings.Cut(p.value(), ":::")
		v, ok := parseLeafValue(raw)
		if !ok {
			return node{}, endRow, p.error("Expected a finite treemap leaf value.")
		}
		n.leaf, n.value = true, v
		p.at += len(raw)
		p.skipSpace()
	}
	if p.accept(":::") {
		p.skipSpace()
		n.class = p.classIdentifier()
		if n.class == "" {
			return node{}, endRow, p.error("Expected a treemap class name after ':::'.")
		}
		p.skipSpace()
	}
	if !p.end() {
		return node{}, endRow, p.error("Unexpected text after treemap node.")
	}
	return n, endRow, nil
}

func (p *rowReader) readQuoted(lines []syntax.Line, start int) (string, int, error) {
	origin := *p
	quote := p.rest()[0]
	p.at++
	if end := strings.IndexByte(p.rest(), quote); end >= 0 {
		name := p.rest()[:end]
		p.at += end + 1
		return name, start, nil
	}
	var name strings.Builder
	name.WriteString(p.rest())
	for i := start + 1; i < len(lines); i++ {
		name.WriteByte('\n')
		*p = rowReader{line: lines[i]}
		if end := strings.IndexByte(p.rest(), quote); end >= 0 {
			name.WriteString(p.rest()[:end])
			p.at += end + 1
			return name.String(), i, nil
		}
		name.WriteString(p.rest())
	}
	return "", start, origin.error("Unclosed treemap node name.")
}

func parseLeafValue(raw string) (float64, bool) {
	trimmed := strings.TrimSpace(raw)
	number := strings.ReplaceAll(strings.ReplaceAll(trimmed, ",", ""), "_", "")
	if numberToken.MatchString(trimmed) {
		// Upstream NUMBER2 accepts any run of digits, dots, commas, and underscores,
		// and treats non-finite or non-positive results as zero-weight leaves.
		v, err := strconv.ParseFloat(number, 64)
		if err != nil || math.IsInf(v, 0) || math.IsNaN(v) || v < 0 {
			return 0, true
		}
		return v, true
	}
	v, err := strconv.ParseFloat(number, 64)
	if err != nil || !decimal.MatchString(number) || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

func descriptionBlock(p rowReader, lines []syntax.Line, start int) (string, int, error) {
	var content []string
	origin := p
	for i := start; i < len(lines); i++ {
		if i > start {
			p = rowReader{line: lines[i]}
		}
		text, _, closed := strings.Cut(p.rest(), "}")
		content = append(content, strings.TrimSpace(text))
		if closed {
			p.at += len(text) + 1
			p.skipSpace()
			if !p.end() {
				return "", i, p.error("Unexpected text after accDescr block.")
			}
			return strings.TrimSpace(strings.Join(content, "\n")), i, nil
		}
	}
	return "", start, origin.error("Unclosed accDescr block.")
}
