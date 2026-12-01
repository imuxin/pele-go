// Package mindmap parses and lays out Mermaid mind maps.
package mindmap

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

type mindMap struct {
	title string
	wrap  float64
	nodes []node
}

type node struct {
	id, label, shape, classes, icon string
	indent, depth, parent, section  int
	children                        []int
}

// Parse reads a mind map. A node belongs to its nearest less-indented ancestor.
func Parse(in syntax.Input) (scene.Model, error) {
	header := syntax.Line{Number: in.HeaderLine, Text: in.Header}
	const keyword = "mindmap"
	start := contentStart(header.Text, 0)
	if len(header.Text)-start < len(keyword) || !strings.EqualFold(header.Text[start:start+len(keyword)], keyword) {
		return nil, diagnostic(header, start, syntax.CodeSyntax, "Expected the mindmap header.")
	}
	end := start + len(keyword)
	if contentStart(header.Text, end) == end && end < len(header.Text) && !strings.HasPrefix(header.Text[end:], "%%") {
		return nil, diagnostic(header, end, syntax.CodeSyntax, "Expected a space or line break after mindmap.")
	}
	m := &mindMap{title: in.Title, wrap: 200}
	config, _ := in.Config["mindmap"].(map[string]any)
	width, _ := config["maxNodeWidth"].(float64)
	if n, ok := config["maxNodeWidth"].(int); ok {
		width = float64(n)
	}
	if width > 0 && !math.IsInf(width, 0) {
		m.wrap = min(width, 2000)
	}
	lines := append([]syntax.Line{header}, in.Lines...)
	var ancestors []int
	for row := 0; row < len(lines); row++ {
		line := lines[row]
		base := 0
		if row == 0 {
			base = end
		}
		start := contentStart(line.Text, base)
		text := strings.TrimSpace(line.Text[start:])
		if text == "" || strings.HasPrefix(text, "%%") {
			continue
		}
		if strings.HasPrefix(text, "::") {
			if err := m.decorate(line, start, text); err != nil {
				return nil, err
			}
			continue
		}
		n, next, err := readNode(lines, row, start)
		if err != nil {
			return nil, err
		}
		row = next
		n.indent = utf8.RuneCountInString(line.Text[base:start])
		for len(ancestors) > 0 && m.nodes[ancestors[len(ancestors)-1]].indent >= n.indent {
			ancestors = ancestors[:len(ancestors)-1]
		}
		if len(ancestors) == 0 && len(m.nodes) > 0 {
			return nil, diagnostic(line, start, syntax.CodeSemantic, fmt.Sprintf("There can be only one root. No parent could be found for %q.", n.label))
		}
		n.parent = -1
		if len(ancestors) > 0 {
			if in.MaxEdges > 0 && len(m.nodes) > in.MaxEdges {
				return nil, diagnostic(line, start, syntax.CodeLimit, "Mind map exceeds the configured edge limit.")
			}
			n.depth = len(ancestors)
			n.parent = ancestors[n.depth-1]
			parent := &m.nodes[n.parent]
			n.section = parent.section
			if n.parent == 0 {
				n.section = len(parent.children) % 11
			}
			parent.children = append(parent.children, len(m.nodes))
		}
		ancestors = append(ancestors, len(m.nodes))
		m.nodes = append(m.nodes, n)
	}
	return m, nil
}

func (m *mindMap) decorate(line syntax.Line, start int, text string) error {
	var icon, classes string
	switch {
	case strings.HasPrefix(text, ":::"):
		classes, _, _ = strings.Cut(text[3:], "%%")
		classes = strings.TrimSpace(classes)
		if classes == "" {
			return diagnostic(line, start+3, syntax.CodeSyntax, "Expected one or more class names after :::.")
		}
	case len(text) >= 7 && strings.EqualFold(text[:7], "::icon("):
		value, tail, closed := strings.Cut(text[7:], ")")
		icon = strings.TrimSpace(value)
		if !closed || icon == "" || !atEnd(tail) {
			return diagnostic(line, start, syntax.CodeSyntax, "Expected ::icon(name).")
		}
	default:
		return diagnostic(line, start, syntax.CodeSyntax, "Unknown mindmap decoration.")
	}
	// A valid decoration before the root has no target.
	if len(m.nodes) == 0 {
		return nil
	}
	n := &m.nodes[len(m.nodes)-1]
	if icon != "" {
		n.icon = icon
	} else {
		n.classes = classes
	}
	return nil
}

var inlineDecoration = regexp.MustCompile(`\s(::)`)

func readNode(lines []syntax.Line, row, start int) (node, int, error) {
	line := lines[row]
	text := line.Text[start:]
	at := strings.IndexAny(text, "[(){}")
	prefix := text
	if at >= 0 {
		prefix = text[:at]
	}
	if marker := inlineDecoration.FindStringSubmatchIndex(prefix); marker != nil {
		return node{}, row, diagnostic(line, start+marker[2], syntax.CodeSyntax, "Mindmap decorations need a separate line.")
	}
	if at < 0 {
		label := strings.TrimSpace(text)
		return node{id: label, label: plainLabel(label)}, row, nil
	}
	if text[at] == '}' || text[at] == '{' && !strings.HasPrefix(text[at:], "{{") {
		return node{}, row, diagnostic(line, start+at, syntax.CodeSyntax, "Expected a mindmap node shape.")
	}
	if at == 1 && text[0] == '-' && text[1] == ')' {
		at = 0
	}
	open, labelStart := delimiter(text[at:])
	id := strings.TrimSpace(text[:at])
	label, close, next, end, err := readShapeLabel(lines, row, start+at+labelStart)
	if err != nil {
		return node{}, next, err
	}
	if tail := contentStart(lines[next].Text, end); !atEnd(lines[next].Text[tail:]) {
		return node{}, next, diagnostic(lines[next], tail, syntax.CodeSyntax, "Unexpected text after a mindmap node.")
	}
	label = plainLabel(strings.TrimSpace(label))
	if label == "" {
		return node{}, row, diagnostic(line, start+at, syntax.CodeSyntax, "Expected text inside the mindmap shape.")
	}
	if id == "" {
		id = label
	}
	return node{id: id, label: label, shape: nodeShape(open, close)}, next, nil
}

func delimiter(text string) (string, int) {
	if len(text) >= 2 {
		switch text[:2] {
		case "((", "))", "{{", "}}", "(-", "-)":
			return text[:2], 2
		}
	}
	return text[:1], 1
}

func nodeShape(open, close string) string {
	switch open {
	case "[":
		return "rect"
	case "((":
		return "circle"
	case "))":
		return "bang"
	case "{{":
		return "hexagon"
	case "(":
		if close == ")" {
			return "rounded"
		}
		return "cloud"
	case ")":
		return "cloud"
	}
	return ""
}

func readShapeLabel(lines []syntax.Line, row, start int) (label, close string, endRow, end int, err error) {
	opening := lines[row]
	var out strings.Builder
	pos := contentStart(opening.Text, start)
	quote := ""
	if strings.HasPrefix(opening.Text[pos:], "\"`") {
		quote, pos = "`\"", pos+2
	} else if strings.HasPrefix(opening.Text[pos:], `"`) {
		quote, pos = `"`, pos+1
	}
	for ; row < len(lines); row++ {
		line := lines[row]
		for pos < len(line.Text) {
			part := line.Text[pos:]
			if quote != "" {
				if strings.HasPrefix(part, quote) {
					pos = contentStart(line.Text, pos+len(quote))
					end := closingDelimiter(line.Text[pos:], true)
					if end == "" {
						return "", "", row, pos, diagnostic(line, pos, syntax.CodeSyntax, "Expected a closing delimiter after the quoted label.")
					}
					return out.String(), end, row, pos + len(end), nil
				}
				if strings.HasPrefix(part, `\"`) {
					out.WriteByte('"')
					pos += 2
					continue
				}
			} else {
				// Upstream RE_DESCR matches '-' inside unquoted text, so '-)' only closes
				// right after an opener or closing quote, not after scanned label characters.
				if end := closingDelimiter(part, out.Len() == 0 && line.Number == opening.Number && pos == start); end != "" {
					return out.String(), end, row, pos + len(end), nil
				}
				if part[0] == '[' || strings.HasPrefix(part, "{{") {
					return "", "", row, pos, diagnostic(line, pos, syntax.CodeSyntax, "Quote a mindmap label that contains a shape delimiter.")
				}
			}
			out.WriteByte(line.Text[pos])
			pos++
		}
		out.WriteByte('\n')
		if row+1 < len(lines) {
			pos = contentStart(lines[row+1].Text, 0)
		}
	}
	return "", "", row, 0, diagnostic(opening, start, syntax.CodeSyntax, "Unterminated mindmap label.")
}

func closingDelimiter(text string, allowDash bool) string {
	if text == "" {
		return ""
	}
	end, _ := delimiter(text)
	switch end {
	case ")", "(", "]", "))", "((", "(-", "}}":
		return end
	case "-)":
		if allowDash {
			return end
		}
	}
	return ""
}

var emphasis = regexp.MustCompile("\\*\\*([^*\\n]+)\\*\\*|\\*([^*\\n]+)\\*|`([^`\\n]+)`")

func plainLabel(text string) string { return emphasis.ReplaceAllString(text, "$1$2$3") }

func contentStart(text string, from int) int {
	return len(text) - len(strings.TrimLeftFunc(text[from:], unicode.IsSpace))
}

func atEnd(text string) bool {
	text = strings.TrimSpace(text)
	return text == "" || strings.HasPrefix(text, "%%")
}

func diagnostic(line syntax.Line, offset int, code, message string) error {
	err := syntax.At(line, utf8.RuneCountInString(line.Text[:offset])+1, message).(*syntax.Error)
	err.Code = code
	return err
}
