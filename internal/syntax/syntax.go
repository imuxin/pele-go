// Package syntax prepares Mermaid source for diagram parsers.
package syntax

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultSourceLimit = 50_000
	DefaultMaxEdges    = 5_000
)

// Line is a physical source line without its line ending. Number starts at 1.
type Line struct {
	Number int
	Text   string
}

// Input contains the diagram header, body, and effective configuration.
type Input struct {
	Type, MermaidType, Header, Title string
	HeaderLine                       int
	Lines                            []Line
	Config                           map[string]any
	MaxEdges                         int
}

// Prepare applies the source limit and preprocesses the text for the diagram parser.
// Nonpositive limits select the defaults. The source limit counts UTF-16 code units.
func Prepare(source string, limit, maxEdges int, config map[string]any) (Input, error) {
	if limit <= 0 {
		limit = DefaultSourceLimit
	}
	if exceedsLimit(source, limit) {
		return Input{}, &Error{
			Code:    CodeLimit,
			Message: fmt.Sprintf("Diagram source is longer than the limit of %d UTF-16 code units.", limit),
		}
	}
	if maxEdges <= 0 {
		maxEdges = DefaultMaxEdges
	}
	return prepare(source, maxEdges, config)
}

func prepare(source string, maxEdges int, config map[string]any) (Input, error) {
	lines := sourceLines(source)
	effective := make(map[string]any, len(config))
	mergeConfig(effective, config)

	lines, title, err := frontMatter(lines, effective)
	if err != nil {
		return Input{}, err
	}
	lines, err = applyDirectives(lines, effective)
	if err != nil {
		return Input{}, err
	}

	const unknown = "No diagram type detected for the given text."
	i := firstContent(lines)
	if i == len(lines) {
		return Input{}, &Error{Code: CodeUnsupportedDiagram, Message: unknown}
	}
	header := lines[i]
	text := trimSourceStart(header.Text)
	kind, mermaidType := detectHeader(text)
	if kind == "" {
		column := utf8.RuneCountInString(header.Text[:len(header.Text)-len(text)]) + 1
		return Input{}, errorAt(CodeUnsupportedDiagram, header, column, unknown)
	}

	body := lines[i+1:]
	// These upstream grammars read comments themselves and can embed raw text blocks.
	if kind != "agentflow" && kind != "eventmodeling" {
		clean := body[:0]
		for _, line := range body {
			if !isComment(trimSourceStart(line.Text)) {
				clean = append(clean, line)
			}
		}
		body = clean
	}
	return Input{
		Type: kind, MermaidType: mermaidType, Header: header.Text, HeaderLine: header.Number,
		Title: title, Lines: body, Config: effective, MaxEdges: maxEdges,
	}, nil
}

func exceedsLimit(source string, limit int) bool {
	if len(source) <= limit {
		return false
	}
	for _, r := range source {
		limit--
		if r > 0xffff {
			limit--
		}
		if limit < 0 {
			return true
		}
	}
	return false
}

func sourceLines(source string) []Line {
	source = strings.TrimPrefix(source, "\ufeff")
	if strings.ContainsRune(source, '\r') {
		source = strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
	}
	if source == "" {
		return nil
	}
	// A final line ending terminates the previous line.
	lines := make([]Line, 0, strings.Count(source, "\n")+1)
	for text := range strings.SplitSeq(strings.TrimSuffix(source, "\n"), "\n") {
		lines = append(lines, Line{Number: len(lines) + 1, Text: text})
	}
	return lines
}

func firstContent(lines []Line) int {
	for i, line := range lines {
		text := trimSourceStart(line.Text)
		if text != "" && !isComment(text) {
			return i
		}
	}
	return len(lines)
}

func isComment(trimmed string) bool {
	return strings.HasPrefix(trimmed, "%%") && !strings.HasPrefix(trimmed, "%%{")
}

func trimSourceStart(text string) string {
	return strings.TrimLeftFunc(text, func(r rune) bool {
		return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r)
	})
}
