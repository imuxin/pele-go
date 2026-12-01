// Package venn parses and lays out Mermaid Venn diagrams.
package venn

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type region struct {
	id, label string
	members   []int
	size      float64
	style     paint
	notes     []note
	position  statement
}

type note struct {
	id, label string
	style     paint
}

type diagram struct {
	title          string
	sets, overlaps []region
	largest        float64
	pairs          map[pair]float64
}

type reference struct {
	name string
	at   int
}

type annotation struct {
	targets []reference
	note    note
}

type styleRule struct {
	targets []reference
	style   paint
}

type parser struct {
	m        diagram
	sets     map[string]int
	overlaps map[string]int
	current  []reference
	notes    []annotation
	styles   []styleRule
}

// Parse reads sets, intersections, region text, and style declarations.
func Parse(in syntax.Input) (scene.Model, error) {
	p := parser{m: diagram{title: in.Title}, sets: make(map[string]int), overlaps: make(map[string]int)}
	header := syntax.Line{Number: in.HeaderLine, Text: in.Header}
	offset := len(in.Header) - len(strings.TrimLeft(in.Header, " \t\ufeff"))
	h := statement{line: header, at: offset}
	if !h.word("venn-beta") {
		return nil, h.error(syntax.CodeSyntax, "Expected a venn-beta header.")
	}
	if err := p.read(h, false); err != nil {
		return nil, err
	}
	for _, line := range in.Lines {
		r := statement{line: line}
		r.space()
		if err := p.read(r, r.at > 0); err != nil {
			return nil, err
		}
	}
	p.decorate()
	if err := p.m.collectPairs(in.MaxEdges); err != nil {
		return nil, err
	}
	return p.m, nil
}

func (p *parser) read(r statement, indented bool) error {
	r.space()
	if r.end() {
		return nil
	}
	start := r
	if r.word("title") {
		if title := unquote(r.title()); title != "" {
			p.m.title = title
		}
		return nil
	}
	if !indented {
		p.current = nil
	}
	switch {
	case r.word("set"):
		return p.readRegion(r, start, false)
	case r.word("union"):
		return p.readRegion(r, start, true)
	case r.word("text"):
		return p.readText(r, false)
	case indented && len(p.current) > 0 && r.gluedText():
		return p.readText(r, true)
	case r.word("style"):
		targets, err := r.references(false)
		if err != nil {
			return err
		}
		style, err := r.paint()
		if err != nil {
			return err
		}
		p.styles = append(p.styles, styleRule{targets, style})
		return nil
	default:
		return r.error(syntax.CodeSyntax, "Expected a Venn set, union, text, style, or title.")
	}
}

func (p *parser) readRegion(r, start statement, union bool) error {
	refs, err := r.references(false)
	if err != nil {
		return err
	}
	if union && len(refs) < 2 {
		return r.error(syntax.CodeSemantic, "Venn union requires multiple identifiers.")
	}
	if !union && len(refs) != 1 {
		r.at = refs[1].at
		return r.error(syntax.CodeSyntax, "Venn set requires a single identifier.")
	}
	label, err := r.label()
	if err != nil {
		return err
	}
	size := 10 / (float64(len(refs)) * float64(len(refs)))
	if r.take(":") {
		r.space()
		text := r.token()
		value, err := strconv.ParseFloat(text, 64)
		if err != nil || !numeric.MatchString(text) || math.IsInf(value, 0) || math.IsNaN(value) {
			return r.error(syntax.CodeSyntax, "Expected a finite Venn region size.")
		}
		size = value
		r.at += len(text)
	}
	if err := r.finish(); err != nil {
		return err
	}
	p.current = refs
	if !union {
		id := refs[0].name
		index, exists := p.sets[id]
		if !exists {
			index = len(p.m.sets)
			p.sets[id] = index
			p.m.sets = append(p.m.sets, region{id: id, members: []int{index}, position: start})
		}
		if label == "" {
			label = id
		}
		p.m.sets[index].size, p.m.sets[index].label = size, label
		return nil
	}

	members := make([]int, 0, len(refs))
	names := make([]string, 0, len(refs))
	seen := make(map[int]bool, len(refs))
	for _, ref := range refs {
		index, known := p.sets[ref.name]
		if !known || seen[index] {
			r.at = ref.at
			if !known {
				return r.error(syntax.CodeSemantic, fmt.Sprintf("Unknown Venn set identifier %q.", ref.name))
			}
			return r.error(syntax.CodeSemantic, fmt.Sprintf("Venn union repeats set %q.", ref.name))
		}
		seen[index] = true
		members = append(members, index)
		names = append(names, ref.name)
	}
	slices.Sort(members)
	slices.Sort(names)
	key := memberKey(members)
	overlap := region{id: strings.Join(names, "|"), members: members, label: label, size: size, position: start}
	if i, exists := p.overlaps[key]; exists {
		p.m.overlaps[i] = overlap
	} else {
		p.overlaps[key] = len(p.m.overlaps)
		p.m.overlaps = append(p.m.overlaps, overlap)
	}
	return nil
}

func (p *parser) readText(r statement, glued bool) error {
	var refs []reference
	var id reference
	var numericID bool
	if glued {
		var err error
		id, numericID, err = r.identifier(true)
		if err != nil {
			return err
		}
		refs = p.current
	} else {
		var err error
		refs, numericID, err = r.textReferences(len(p.current) > 0)
		if err != nil {
			return err
		}
		r.space()
		if len(refs) == 1 && (r.end() || strings.HasPrefix(r.rest(), "[")) {
			if len(p.current) == 0 {
				return r.error(syntax.CodeSemantic, "Indented Venn text requires a preceding set or union.")
			}
			id, refs = refs[0], p.current
		} else {
			id, numericID, err = r.identifier(true)
			if err != nil {
				return err
			}
		}
	}
	var label string
	if !numericID {
		var err error
		label, err = r.label()
		if err != nil {
			return err
		}
	}
	if err := r.finish(); err != nil {
		return err
	}
	if label == "" {
		label = id.name
	}
	p.notes = append(p.notes, annotation{refs, note{id: id.name, label: label}})
	return nil
}

func (p *parser) decorate() {
	noteStyles := make(map[string]paint)
	for _, rule := range p.styles {
		if target := p.findRegion(rule.targets); target != nil {
			target.style.merge(rule.style)
		}
		if len(rule.targets) == 1 {
			id := rule.targets[0].name
			style := noteStyles[id]
			style.merge(rule.style)
			noteStyles[id] = style
		}
	}
	for _, entry := range p.notes {
		if target := p.findRegion(entry.targets); target != nil {
			entry.note.style = noteStyles[entry.note.id]
			target.notes = append(target.notes, entry.note)
		}
	}
}

func (p *parser) findRegion(refs []reference) *region {
	if len(refs) == 1 {
		if i, ok := p.sets[refs[0].name]; ok {
			return &p.m.sets[i]
		}
		return nil
	}
	members := make([]int, len(refs))
	for j, ref := range refs {
		i, ok := p.sets[ref.name]
		if !ok {
			return nil
		}
		members[j] = i
	}
	slices.Sort(members)
	if i, ok := p.overlaps[memberKey(members)]; ok {
		return &p.m.overlaps[i]
	}
	return nil
}

func memberKey(members []int) string {
	var key strings.Builder
	for _, i := range members {
		key.WriteString(strconv.Itoa(i))
		key.WriteByte(',')
	}
	return key.String()
}

var bareID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*`)
var numeric = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

type statement struct {
	line syntax.Line
	at   int
}

func (r statement) rest() string { return r.line.Text[r.at:] }

func (r *statement) space() {
	r.at += len(r.rest()) - len(strings.TrimLeft(r.rest(), " \t"))
}

func (r statement) error(code, text string) error {
	diagnostic := syntax.At(r.line, utf8.RuneCountInString(r.line.Text[:r.at])+1, text).(*syntax.Error)
	diagnostic.Code = code
	return diagnostic
}

func (r *statement) take(text string) bool {
	if !strings.HasPrefix(r.rest(), text) {
		return false
	}
	r.at += len(text)
	return true
}

func (r *statement) word(word string) bool {
	text := r.rest()
	if len(text) < len(word) || !strings.EqualFold(text[:len(word)], word) {
		return false
	}
	tail := text[len(word):]
	if tail != "" && tail[0] != ' ' && tail[0] != '\t' && !strings.HasPrefix(tail, "%%") {
		return false
	}
	r.at += len(word)
	return true
}

// An indented text line matches upstream INDENT_TEXT whenever `text` ends at a
// non-word boundary (e.g. `  text-5` or `  text"note"`).
func (r *statement) gluedText() bool {
	text := r.rest()
	if len(text) < 5 || !strings.EqualFold(text[:4], "text") || isWordByte(text[4]) {
		return false
	}
	r.at += 4
	return true
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

func (r statement) end() bool { return r.rest() == "" || strings.HasPrefix(r.rest(), "%%") }

func (r *statement) finish() error {
	r.space()
	if !r.end() {
		return r.error(syntax.CodeSyntax, "Unexpected text after Venn statement.")
	}
	return nil
}

func (r statement) token() string {
	text := r.rest()
	if i := strings.IndexAny(text, " \t%[,]"); i >= 0 {
		text = text[:i]
	}
	return text
}

func (r statement) title() string {
	text := strings.TrimSpace(r.rest())
	if strings.HasPrefix(text, `"`) {
		if end := strings.IndexByte(text[1:], '"'); end >= 0 {
			part, _, _ := strings.Cut(text[end+2:], "%%")
			return strings.TrimSpace(text[:end+2] + part)
		}
	}
	text, _, _ = strings.Cut(text, "%%")
	return strings.TrimSpace(text)
}

func (r *statement) references(numbers bool) ([]reference, error) {
	refs, _, err := r.textReferences(numbers)
	return refs, err
}

func (r *statement) textReferences(numbers bool) ([]reference, bool, error) {
	var refs []reference
	firstNumeric := false
	for {
		ref, isNum, err := r.identifier(numbers)
		if err != nil {
			return nil, false, err
		}
		if len(refs) == 0 {
			firstNumeric = isNum
		}
		refs = append(refs, ref)
		r.space()
		if !r.take(",") {
			return refs, firstNumeric, nil
		}
	}
}

func (r *statement) identifier(numbers bool) (reference, bool, error) {
	r.space()
	ref := reference{at: r.at}
	isNum := false
	if r.take(`"`) {
		end := strings.IndexByte(r.rest(), '"')
		if end < 0 {
			return ref, false, r.error(syntax.CodeSyntax, "Unclosed quoted Venn identifier.")
		}
		ref.name = r.rest()[:end]
		r.at += end + 1
	} else if word := bareID.FindString(r.rest()); word != "" {
		ref.name = word
		r.at += len(word)
	} else if word := r.token(); numbers && numeric.MatchString(word) {
		ref.name = word
		isNum = true
		r.at += len(word)
	}
	if ref.name == "" {
		return ref, false, r.error(syntax.CodeSyntax, "Expected a Venn identifier.")
	}
	return ref, isNum, nil
}

func (r *statement) label() (string, error) {
	r.space()
	if !r.take("[") {
		return "", nil
	}
	var label string
	if r.take(`"`) {
		end := strings.IndexByte(r.rest(), '"')
		if end < 0 {
			return "", r.error(syntax.CodeSyntax, "Unclosed quoted Venn label.")
		}
		label = r.rest()[:end]
		r.at += end + 1
		r.space()
	} else {
		end := strings.IndexByte(r.rest(), ']')
		if end < 0 {
			return "", r.error(syntax.CodeSyntax, "Unclosed Venn label.")
		}
		label = strings.TrimSpace(r.rest()[:end])
		r.at += end
	}
	if !r.take("]") {
		return "", r.error(syntax.CodeSyntax, "Expected ']' after Venn label.")
	}
	r.space()
	return label, nil
}

func unquote(text string) string {
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		return text[1 : len(text)-1]
	}
	return text
}
