// Package ishikawa parses and lays out Mermaid fishbone diagrams.
package ishikawa

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type fishbone struct {
	title string
	nodes []cause
}

type cause struct {
	text                 string
	level, depth, parent int
	children             []int
}

// Parse takes the first entry as the effect and nests later entries relative to
// the indentation of the first cause. The effect's own indentation is independent.
func Parse(in syntax.Input) (scene.Model, error) {
	header := syntax.Line{Number: in.HeaderLine, Text: in.Header}
	base := firstText(header.Text, 0)
	word := headerWord(header.Text[base:])
	if word == 0 {
		return nil, at(header, base, syntax.CodeSyntax, "Expected the ishikawa or ishikawa-beta header.")
	}
	m := &fishbone{title: in.Title}
	lines := append([]syntax.Line{header}, in.Lines...)
	var ancestors []int
	var causeIndent int
	for row := 0; row < len(lines); row++ {
		line := lines[row]
		from := 0
		if row == 0 {
			from = base + word
		}
		start := firstText(line.Text, from)
		text := strings.TrimSpace(line.Text[start:])
		if text == "" || strings.HasPrefix(text, "%%") {
			continue
		}
		if headerWord(text) > 0 {
			return nil, at(line, start, syntax.CodeSyntax, "Expected an effect or a cause label.")
		}
		text, next, err := readLabel(lines, row, start)
		if err != nil {
			return nil, err
		}
		row = next
		n := cause{text: text, parent: -1}
		if len(ancestors) > 0 {
			indent := utf8.RuneCountInString(line.Text[from:start])
			if len(m.nodes) == 1 {
				causeIndent = indent
			}
			n.level = max(1, indent-causeIndent+1)
			for m.nodes[ancestors[len(ancestors)-1]].level >= n.level {
				ancestors = ancestors[:len(ancestors)-1]
			}
			if in.MaxEdges > 0 && len(m.nodes) > in.MaxEdges {
				return nil, at(line, start, syntax.CodeLimit, "Fishbone diagram exceeds the configured edge limit.")
			}
			n.depth = len(ancestors)
			n.parent = ancestors[n.depth-1]
			p := &m.nodes[n.parent]
			p.children = append(p.children, len(m.nodes))
		}
		ancestors = append(ancestors, len(m.nodes))
		m.nodes = append(m.nodes, n)
	}
	if len(m.nodes) == 0 {
		return nil, at(header, base+word, syntax.CodeSyntax, "Expected an effect after the ishikawa header.")
	}
	return m, nil
}

func headerWord(text string) int {
	for _, word := range []string{"ishikawa-beta", "ishikawa"} {
		if len(text) < len(word) || !strings.EqualFold(text[:len(word)], word) {
			continue
		}
		tail := text[len(word):]
		if r, _ := utf8.DecodeRuneInString(tail); tail == "" || unicode.IsSpace(r) || strings.HasPrefix(tail, "%%") {
			return len(word)
		}
	}
	return 0
}

var directiveMark = regexp.MustCompile(`(?:^|\s)(::|@\{)`)

func readLabel(lines []syntax.Line, row, start int) (string, int, error) {
	opening := lines[row]
	text := opening.Text[start:]
	if !strings.HasPrefix(text, `"`) {
		if mark := directiveMark.FindStringSubmatchIndex(text); mark != nil {
			return "", row, at(opening, start+mark[2], syntax.CodeSyntax, "Unexpected directive in fishbone diagram.")
		}
		return strings.TrimSpace(text), row, nil
	}
	var label strings.Builder
	pos := start + 1
	for ; row < len(lines); row++ {
		line := lines[row]
		for pos < len(line.Text) {
			switch ch := line.Text[pos]; {
			case ch == '"':
				tail := firstText(line.Text, pos+1)
				if tail != len(line.Text) && !strings.HasPrefix(line.Text[tail:], "%%") {
					return "", row, at(line, tail, syntax.CodeSyntax, "Unexpected text after a quoted fishbone label.")
				}
				value := strings.TrimSpace(label.String())
				if value == "" {
					return "", row, at(opening, start, syntax.CodeSyntax, "Expected a fishbone label inside the quotes.")
				}
				return value, row, nil
			case ch == '\\' && pos+1 < len(line.Text) && line.Text[pos+1] == '"':
				label.WriteByte('"')
				pos += 2
			default:
				label.WriteByte(ch)
				pos++
			}
		}
		label.WriteByte('\n')
		if row+1 < len(lines) {
			pos = firstText(lines[row+1].Text, 0)
		}
	}
	return "", row, at(opening, start, syntax.CodeSyntax, "Unterminated quoted fishbone label.")
}

func firstText(text string, from int) int {
	return len(text) - len(strings.TrimLeftFunc(text[from:], unicode.IsSpace))
}

func at(line syntax.Line, offset int, code, message string) error {
	err := syntax.At(line, utf8.RuneCountInString(line.Text[:offset])+1, message).(*syntax.Error)
	err.Code = code
	return err
}
