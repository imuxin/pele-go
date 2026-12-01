// Package kanban parses and lays out Mermaid Kanban boards.
package kanban

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type board struct {
	title, ticketURL string
	columnWidth      float64
	columns          []column
}

type column struct {
	card
	tasks []card
}

type card struct {
	id, label, classes, icon   string
	assigned, ticket, priority string
}

// Parse assigns headings at the first indentation level to columns. Deeper
// tasks and a terminal outdented task belong to the current column.
func Parse(in syntax.Input) (scene.Model, error) {
	p := cursor{lines: append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)}
	p.space()
	const keyword = "kanban"
	if len(p.rest()) < len(keyword) || !strings.EqualFold(p.rest()[:len(keyword)], keyword) {
		return nil, p.error(syntax.CodeSyntax, "Expected the kanban header.")
	}
	p.pos += len(keyword)
	if text := p.rest(); !atEnd(text) {
		r, _ := utf8.DecodeRuneInString(text)
		if !unicode.IsSpace(r) {
			return nil, p.error(syntax.CodeSyntax, "Expected a space or line break after kanban.")
		}
	}
	b := &board{title: in.Title, columnWidth: 200}
	config, _ := in.Config["kanban"].(map[string]any)
	b.ticketURL, _ = config["ticketBaseUrl"].(string)
	w, _ := config["sectionWidth"].(float64)
	if n, ok := config["sectionWidth"].(int); ok {
		w = float64(n)
	}
	if w > 0 && !math.IsInf(w, 0) {
		b.columnWidth = min(max(80, w), 2000)
	}
	var last *card
	var misplaced string
	level := 0
	for ; p.row < len(p.lines); p.row, p.pos = p.row+1, 0 {
		base := p.pos
		p.space()
		start := p
		if atEnd(p.rest()) {
			continue
		}
		if strings.HasPrefix(p.rest(), "::") {
			if err := p.decorate(last); err != nil {
				return nil, err
			}
			continue
		}
		indent := utf8.RuneCountInString(p.lines[p.row].Text[base:p.pos])
		item, err := p.readCard()
		if err != nil {
			return nil, err
		}
		if misplaced != "" {
			return nil, start.error(syntax.CodeSemantic, fmt.Sprintf("Items without section detected, found section (%q).", misplaced))
		}
		if len(b.columns) == 0 {
			level = indent
		}
		if indent == level {
			b.columns = append(b.columns, column{card: item})
			last = &b.columns[len(b.columns)-1].card
		} else {
			col := &b.columns[len(b.columns)-1]
			col.tasks = append(col.tasks, item)
			last = &col.tasks[len(col.tasks)-1]
			if indent < level {
				misplaced = item.label
			}
		}
	}
	return b, nil
}

type cursor struct {
	lines    []syntax.Line
	row, pos int
}

func (p cursor) rest() string { return p.lines[p.row].Text[p.pos:] }

func (p *cursor) space() {
	p.pos += len(p.rest()) - len(strings.TrimLeftFunc(p.rest(), unicode.IsSpace))
}

func (p cursor) error(code, message string) error {
	line := p.lines[p.row]
	err := syntax.At(line, utf8.RuneCountInString(line.Text[:p.pos])+1, message).(*syntax.Error)
	err.Code = code
	return err
}

func atEnd(text string) bool {
	text = strings.TrimSpace(text)
	return text == "" || strings.HasPrefix(text, "%%")
}

var inlineDecoration = regexp.MustCompile(`\s(::)`)

func (p cursor) decorate(item *card) error {
	text := p.rest()
	var icon, classes string
	switch {
	case strings.HasPrefix(text, ":::"):
		classes, _, _ = strings.Cut(text[3:], "%%")
		classes = strings.TrimSpace(classes)
		if classes == "" {
			return p.error(syntax.CodeSyntax, "Expected one or more class names after :::.")
		}
	case len(text) >= 7 && strings.EqualFold(text[:7], "::icon("):
		value, tail, closed := strings.Cut(text[7:], ")")
		icon = strings.TrimSpace(value)
		if !closed || icon == "" || !atEnd(tail) {
			return p.error(syntax.CodeSyntax, "Expected ::icon(name).")
		}
	default:
		return p.error(syntax.CodeSyntax, "Unknown kanban decoration.")
	}
	// A valid decoration before the first item has no target.
	if item == nil {
		return nil
	}
	if icon != "" {
		item.icon = icon
	} else {
		item.classes = classes
	}
	return nil
}

func (p *cursor) readCard() (card, error) {
	start := *p
	text := p.rest()
	at := strings.IndexAny(text, "[(){}@")
	prefix := text
	if at >= 0 {
		prefix = text[:at]
	}
	if marker := inlineDecoration.FindStringSubmatchIndex(prefix); marker != nil {
		p.pos += marker[2]
		return card{}, p.error(syntax.CodeSyntax, "Kanban decorations need a separate line.")
	}
	if at < 0 {
		id := strings.TrimSpace(text)
		return card{id: id, label: plainLabel(id)}, nil
	}
	if at == 1 && text[0] == '-' && text[1] == ')' {
		at = 0
	}
	id := strings.TrimSpace(text[:at])
	p.pos += at
	label := id
	if text[at] != '@' {
		open := p.rest()
		if strings.HasPrefix(open, "{{") || strings.HasPrefix(open, "((") || strings.HasPrefix(open, "))") || strings.HasPrefix(open, "(-") || strings.HasPrefix(open, "-)") {
			p.pos += 2
		} else if strings.ContainsRune("[()", rune(open[0])) {
			p.pos++
		} else {
			return card{}, p.error(syntax.CodeSyntax, "Expected a Kanban label or metadata block.")
		}
		var err error
		label, err = p.readLabel()
		if err != nil {
			return card{}, err
		}
	}
	label = strings.TrimSpace(label)
	if label == "" {
		return card{}, start.error(syntax.CodeSyntax, "Expected a Kanban column or task label.")
	}
	if id == "" {
		id = label
	}
	item := card{id: id, label: plainLabel(label)}
	p.space()
	if strings.HasPrefix(p.rest(), "@{") {
		if err := p.readMetadata(&item); err != nil {
			return card{}, err
		}
	}
	if !atEnd(p.rest()) {
		p.space()
		return card{}, p.error(syntax.CodeSyntax, "Unexpected text after a Kanban item.")
	}
	return item, nil
}

func (p *cursor) readLabel() (string, error) {
	opening := *p
	p.space()
	quote := ""
	if strings.HasPrefix(p.rest(), "\"`") {
		quote, p.pos = "`\"", p.pos+2
	} else if strings.HasPrefix(p.rest(), `"`) {
		quote, p.pos = `"`, p.pos+1
	}
	var label strings.Builder
	for ; p.row < len(p.lines); p.row, p.pos = p.row+1, 0 {
		p.space()
		for text := p.rest(); text != ""; text = p.rest() {
			if quote != "" {
				if strings.HasPrefix(text, quote) {
					p.pos += len(quote)
					p.space()
					if p.takeCloser(true) {
						return label.String(), nil
					}
					return "", p.error(syntax.CodeSyntax, "Expected a closing delimiter after the quoted label.")
				}
				if strings.HasPrefix(text, `\"`) {
					label.WriteByte('"')
					p.pos += 2
					continue
				}
			} else {
				if p.takeCloser(label.Len() == 0 && p.row == opening.row && p.pos == opening.pos) {
					return label.String(), nil
				}
				if text[0] == '[' || strings.HasPrefix(text, "{{") {
					return "", p.error(syntax.CodeSyntax, "Quote a Kanban label that contains a shape delimiter.")
				}
			}
			label.WriteByte(text[0])
			p.pos++
		}
		label.WriteByte('\n')
	}
	return "", opening.error(syntax.CodeSyntax, "Unterminated Kanban label.")
}

func (p *cursor) takeCloser(allowDash bool) bool {
	text := p.rest()
	for _, mark := range []string{"))", "((", "(-", "-)", "}}", ")", "(", "]"} {
		if mark == "-)" && !allowDash {
			continue
		}
		if strings.HasPrefix(text, mark) {
			p.pos += len(mark)
			return true
		}
	}
	return false
}

var emphasis = regexp.MustCompile("\\*\\*([^*\\n]+)\\*\\*|\\*([^*\\n]+)\\*|`([^`\\n]+)`")

func plainLabel(s string) string { return emphasis.ReplaceAllString(s, "$1$2$3") }
