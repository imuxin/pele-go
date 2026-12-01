// Package architecture parses and draws Mermaid architecture diagrams.
package architecture

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type kind uint8

const (
	group kind = iota
	service
	junction
)

type item struct {
	kind
	id, label, icon, iconText string
	parent                    int
}

type endpoint struct {
	item  int
	side  byte
	arrow bool
	group bool
}

type edge struct {
	from, to endpoint
	label    string
}

type alignment struct {
	row     bool
	members []int
}

type model struct {
	title, accTitle, description string
	items                        []item // Index zero is the top-level container.
	edges                        []edge
	alignments                   []alignment
	iconSize, fontSize, padding  float64
}

type name struct {
	text string
	at   int
}

type declaration struct {
	item
	name, parent name
}

type namedEndpoint struct {
	name
	endpoint
}

type reader struct {
	text   string
	lines  []syntax.Line
	starts []int
	pos    int
	err    error
}

var (
	labelTag       = regexp.MustCompile(`<\w+[^>]*>`)
	labelAttribute = regexp.MustCompile(`="([^"]*)"`)
	identifier     = regexp.MustCompile(`^[A-Za-z0-9_](?:[-A-Za-z0-9_]*[A-Za-z0-9_])?`)
	iconName       = regexp.MustCompile(`^\([A-Za-z0-9_:-]+\)`)
	quoted         = regexp.MustCompile(`^(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`)
	bracketed      = regexp.MustCompile(`^\[(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|[^\[\]\r\n]+)\]`)
)

// Parse reads declarations, resolves their references, and retains the named edge ports.
func Parse(in syntax.Input) (scene.Model, error) {
	r := reader{lines: append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)}
	var text strings.Builder
	for i, line := range r.lines {
		if i > 0 {
			text.WriteByte('\n')
		}
		r.starts = append(r.starts, text.Len())
		text.WriteString(line.Text)
	}
	// Inner HTML attributes use single quotes in the upstream grammar input.
	// Replacing the quote bytes keeps source locations unchanged.
	r.text = labelTag.ReplaceAllStringFunc(text.String(), func(tag string) string {
		return labelAttribute.ReplaceAllString(tag, `='$1'`)
	})
	r.pos = len(r.text) - len(strings.TrimLeft(r.text, "\ufeff \t"))
	header := r.word()
	if header.text != "architecture-beta" {
		return nil, r.diagnostic(header.at, syntax.CodeSyntax, "Expected architecture-beta.")
	}
	m := &model{title: in.Title, items: []item{{}}}
	section, _ := in.Config["architecture"].(map[string]any)
	m.iconSize = setting(section, "iconSize", 48, 8, 512)
	m.fontSize = setting(section, "fontSize", 0, 4, 128)
	m.padding = setting(section, "padding", 20, 0, 256)

	var declarations [3][]declaration
	type relation struct {
		from, to namedEndpoint
		label    string
	}
	var relations []relation
	type constraint struct {
		row     bool
		members []name
	}
	var constraints []constraint
	limit := in.MaxEdges
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	for r.err == nil {
		r.space()
		if r.pos == len(r.text) {
			break
		}
		if r.eat("\n") {
			continue
		}
		word := r.word()
		switch word.text {
		case "group", "service", "junction":
			d := r.declaration(word.text)
			declarations[d.kind] = append(declarations[d.kind], d)
		case "align":
			axis := r.word()
			if axis.text != "row" && axis.text != "column" {
				r.fail(axis.at, "Expected row or column after align.")
			}
			a := constraint{row: axis.text == "row", members: []name{r.id(), r.id()}}
			for r.err == nil && !r.lineEnd() {
				a.members = append(a.members, r.id())
			}
			constraints = append(constraints, a)
		case "title":
			if rest := r.text[r.pos:]; rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
				if value := r.lineValue(); value != "" {
					m.title = value
				}
			}
		case "accTitle", "accDescr":
			if parsed := r.metadata(m, word.text); parsed {
				break
			}
			fallthrough
		default:
			if word.text == "" || !validID(word.text) {
				r.fail(word.at, "Expected a group, service, junction, edge, alignment, or title.")
				break
			}
			if len(relations) == limit {
				return nil, r.diagnostic(word.at, syntax.CodeLimit, fmt.Sprintf("Architecture diagram exceeds the limit of %d edges.", limit))
			}
			from, to, label := r.relation(word)
			relations = append(relations, relation{from, to, label})
		}
		if !r.lineEnd() {
			r.fail(r.pos, "Expected a line break or the end of the diagram.")
		}
	}
	if r.err != nil {
		return nil, r.err
	}

	index := make(map[string]int)
	for _, list := range declarations {
		for _, d := range list {
			if index[d.id] != 0 {
				return nil, r.semantic(d.name, "Identifier %q is already in use.", d.id)
			}
			if d.parent.text != "" {
				if d.parent.text == d.id {
					return nil, r.semantic(d.parent, "%q cannot be placed within itself.", d.id)
				}
				d.item.parent = index[d.parent.text]
				if d.item.parent == 0 {
					return nil, r.semantic(d.parent, "Parent %q of %q does not exist yet.", d.parent.text, d.id)
				}
				if m.items[d.item.parent].kind != group {
					return nil, r.semantic(d.parent, "Parent %q of %q is not a group.", d.parent.text, d.id)
				}
			}
			index[d.id] = len(m.items)
			m.items = append(m.items, d.item)
		}
	}
	for _, rel := range relations {
		ends := [2]namedEndpoint{rel.from, rel.to}
		for i := range ends {
			end := &ends[i]
			end.item = index[end.text]
			if end.item == 0 || m.items[end.item].kind == group {
				return nil, r.semantic(end.name, "Edge endpoint %q must be a declared service or junction.", end.text)
			}
		}
		left, right := m.items[ends[0].item].parent, m.items[ends[1].item].parent
		if left != 0 && left == right {
			for _, end := range ends {
				if end.group {
					return nil, r.semantic(end.name, "Edge endpoint %q uses {group} inside the same group.", end.text)
				}
			}
		}
		m.edges = append(m.edges, edge{ends[0].endpoint, ends[1].endpoint, rel.label})
	}
	for _, hint := range constraints {
		a := alignment{row: hint.row}
		seen := make(map[int]bool, len(hint.members))
		for _, member := range hint.members {
			i := index[member.text]
			if i == 0 || m.items[i].kind == group {
				return nil, r.semantic(member, "Alignment member %q must be a declared service or junction.", member.text)
			}
			if seen[i] {
				return nil, r.semantic(member, "Alignment lists %q more than once.", member.text)
			}
			seen[i] = true
			a.members = append(a.members, i)
		}
		m.alignments = append(m.alignments, a)
	}
	return m, nil
}

func setting(config map[string]any, key string, fallback, low, high float64) float64 {
	var value float64
	switch n := config[key].(type) {
	case float64:
		value = n
	case int:
		value = float64(n)
	default:
		return fallback
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fallback
	}
	return min(high, max(low, value))
}

func (r *reader) declaration(keyword string) declaration {
	kind := group
	switch keyword {
	case "service":
		kind = service
	case "junction":
		kind = junction
	}
	id := r.id()
	d := declaration{item: item{kind: kind, id: id.text}, name: id}
	if kind != junction {
		if icon := r.match(iconName); icon != "" {
			d.icon = icon[1 : len(icon)-1]
		} else if kind == service {
			if icon := r.match(quoted); icon != "" {
				d.iconText = iconText(icon[1 : len(icon)-1])
			}
		}
		d.label = r.label()
	}
	if identifier.FindString(r.remaining()) == "in" {
		r.pos += 2
		d.parent = r.id()
	}
	return d
}

func (r *reader) relation(first name) (namedEndpoint, namedEndpoint, string) {
	from := namedEndpoint{name: first}
	from.group = r.eat("{group}")
	r.expect(":")
	from.side = r.side()
	from.arrow = r.eat("<") || r.eat(">")
	var label string
	if !r.eat("--") {
		r.expect("-")
		at := r.pos
		label = r.label()
		if r.pos == at || r.text[r.pos-1] != ']' {
			r.fail(r.pos, "Expected a bracketed edge label.")
		}
		r.expect("-")
	}
	var to namedEndpoint
	to.arrow = r.eat(">") || r.eat("<")
	to.side = r.side()
	r.expect(":")
	to.name = r.id()
	to.group = r.eat("{group}")
	return from, to, label
}

func (r *reader) side() byte {
	if rest := r.remaining(); rest != "" && strings.ContainsRune("LRTB", rune(rest[0])) {
		r.pos++
		return rest[0]
	}
	r.fail(r.pos, "Expected a port direction (L, R, T, or B).")
	return 0
}

func (r *reader) metadata(m *model, keyword string) bool {
	if r.eat(":") {
		value := r.lineValue()
		if keyword == "accTitle" {
			m.accTitle = value
		} else {
			m.description = value
		}
		return true
	}
	if keyword != "accDescr" {
		return false
	}
	at := r.pos
	r.pos += len(r.text[at:]) - len(strings.TrimLeft(r.text[at:], " \t\n"))
	if !r.eat("{") {
		r.pos = at
		return false
	}
	body, _, ok := strings.Cut(r.text[r.pos:], "}")
	if !ok {
		r.fail(r.pos, "Unterminated accessibility description.")
		return true
	}
	r.pos += len(body) + 1
	var lines []string
	for line := range strings.SplitSeq(body, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	m.description = strings.Join(lines, "\n")
	return true
}

func (r *reader) lineValue() string {
	line, _, _ := strings.Cut(r.text[r.pos:], "\n")
	r.pos += len(line)
	line, _, _ = strings.Cut(line, "%%")
	return strings.Join(strings.Fields(line), " ")
}

func (r *reader) word() name {
	r.space()
	n := name{text: identifier.FindString(r.text[r.pos:]), at: r.pos}
	r.pos += len(n.text)
	return n
}

func (r *reader) id() name {
	n := r.word()
	if !validID(n.text) {
		r.fail(n.at, "Expected an architecture identifier.")
	}
	return n
}

func validID(id string) bool {
	if id == "" || strings.ContainsRune("LRTB", rune(id[0])) {
		return false
	}
	switch id {
	case "group", "service", "junction", "align", "row", "column", "in", "title", "architecture-beta":
		return false
	}
	return true
}

func (r *reader) label() string {
	text := r.match(bracketed)
	if text == "" {
		return ""
	}
	text = strings.TrimSpace(text[1 : len(text)-1])
	if len(text) >= 2 && (text[0] == '"' || text[0] == '\'') && text[0] == text[len(text)-1] {
		text = strings.NewReplacer(`\"`, `"`, `\'`, `'`).Replace(text[1 : len(text)-1])
	}
	return strings.TrimSpace(text)
}

func iconText(text string) string {
	var out strings.Builder
	for len(text) > 0 {
		if text[0] == '\\' {
			text = text[1:]
			if i := strings.IndexByte("ntrvfb0", text[0]); i >= 0 {
				out.WriteByte("\n\t\r\v\f\b\x00"[i])
				text = text[1:]
				continue
			}
		}
		out.WriteByte(text[0])
		text = text[1:]
	}
	return out.String()
}

func (r *reader) space() {
	for r.pos < len(r.text) && (r.text[r.pos] == ' ' || r.text[r.pos] == '\t') {
		r.pos++
	}
	if strings.HasPrefix(r.text[r.pos:], "%%") {
		line, _, _ := strings.Cut(r.text[r.pos:], "\n")
		r.pos += len(line)
	}
}

func (r *reader) remaining() string {
	r.space()
	return r.text[r.pos:]
}

func (r *reader) lineEnd() bool {
	left := r.remaining()
	return left == "" || left[0] == '\n'
}

func (r *reader) match(pattern *regexp.Regexp) string {
	text := pattern.FindString(r.remaining())
	r.pos += len(text)
	return text
}

func (r *reader) eat(literal string) bool {
	if !strings.HasPrefix(r.remaining(), literal) {
		return false
	}
	r.pos += len(literal)
	return true
}

func (r *reader) expect(literal string) {
	if !r.eat(literal) {
		r.fail(r.pos, fmt.Sprintf("Expected %q.", literal))
	}
}

func (r *reader) fail(at int, message string) {
	if r.err == nil {
		r.err = r.diagnostic(at, syntax.CodeSyntax, message)
	}
}

func (r *reader) semantic(n name, format string, args ...any) error {
	return r.diagnostic(n.at, syntax.CodeSemantic, fmt.Sprintf(format, args...))
}

func (r *reader) diagnostic(at int, code, message string) error {
	i := sort.SearchInts(r.starts, at+1) - 1
	column := utf8.RuneCountInString(r.text[r.starts[i]:at]) + 1
	err := syntax.At(r.lines[i], column, message).(*syntax.Error)
	err.Type, err.MermaidType, err.Code = "architecture", "architecture", code
	return err
}
