// Package pie parses and lays out Mermaid pie charts.
package pie

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type section struct {
	label string
	value float64
}

type chart struct {
	title, accTitle, description string
	showData, document           bool
	sections                     []section
	textPosition, donutHole      float64
	legendPosition               string
}

// Parse reads a pie chart and snapshots the settings used by its layout.
func Parse(in syntax.Input) (scene.Model, error) {
	lines := make([]syntax.Line, 1, len(in.Lines)+1)
	lines[0] = syntax.Line{Number: in.HeaderLine, Text: in.Header}
	header := strings.TrimLeftFunc(in.Header, unicode.IsSpace)
	p := parser{lines: append(lines, in.Lines...), at: len(in.Header) - len(header)}
	if !p.keyword("pie") {
		return nil, p.error("Expected a pie header.")
	}

	m := chart{textPosition: 0.75, legendPosition: "right"}
	p.skipSpace()
	m.showData = p.keyword("showData")
	seen := make(map[string]bool)
	for p.line < len(p.lines) {
		if err := p.statement(&m, seen); err != nil {
			return nil, err
		}
		if !p.endOfLine() {
			return nil, p.error("Expected a line break.")
		}
		p.nextLine()
	}
	if m.title == "" {
		m.title = in.Title
	}
	m.configure(in.Config)
	return m, nil
}

func (m *chart) configure(config map[string]any) {
	settings, _ := config["pie"].(map[string]any)
	m.document = settings["style"] == "document"
	if m.document {
		m.textPosition = .65
	}
	if position, ok := numberSetting(settings["textPosition"]); ok && position >= 0 && position <= 1 {
		m.textPosition = position
	}
	if hole, ok := numberSetting(settings["donutHole"]); ok && hole > 0 && hole <= 0.9 {
		m.donutHole = hole
	}
	if position, ok := settings["legendPosition"].(string); ok {
		switch position {
		case "left", "right", "top", "bottom", "center", "none":
			m.legendPosition = position
		}
	}
}

func numberSetting(value any) (float64, bool) {
	switch value := value.(type) {
	case float64:
		return value, true
	case int:
		return float64(value), true
	default:
		return 0, false
	}
}

type parser struct {
	lines    []syntax.Line
	line, at int
}

func (p parser) rest() string { return p.lines[p.line].Text[p.at:] }

func (p *parser) skipSpace() { p.at += len(p.rest()) - len(strings.TrimLeft(p.rest(), " \t")) }

func (p *parser) nextLine() { p.line++; p.at = 0 }

func (p *parser) keyword(word string) bool {
	rest, ok := strings.CutPrefix(p.rest(), word)
	if !ok || rest != "" && rest[0] != ' ' && rest[0] != '\t' && !strings.HasPrefix(rest, "%%") {
		return false
	}
	p.at += len(word)
	return true
}

func (p *parser) endOfLine() bool {
	p.skipSpace()
	return p.rest() == "" || strings.HasPrefix(p.rest(), "%%")
}

func (p parser) error(message string) error {
	line := p.lines[p.line]
	return syntax.At(line, utf8.RuneCountInString(line.Text[:p.at])+1, message)
}

func (p *parser) statement(m *chart, seen map[string]bool) error {
	if p.endOfLine() {
		return nil
	}
	switch {
	case p.keyword("title"):
		m.title = p.lineValue()
	case strings.HasPrefix(p.rest(), "accTitle"):
		p.at += len("accTitle")
		p.skipSpace()
		if !strings.HasPrefix(p.rest(), ":") {
			return p.error("Expected ':' after accTitle.")
		}
		p.at++
		m.accTitle = p.lineValue()
	case strings.HasPrefix(p.rest(), "accDescr"):
		p.at += len("accDescr")
		description, err := p.description()
		if err != nil {
			return err
		}
		m.description = description
	case p.rest()[0] == '"' || p.rest()[0] == '\'':
		entry, err := p.section()
		if err != nil {
			return err
		}
		if !seen[entry.label] {
			m.sections = append(m.sections, entry)
			seen[entry.label] = true
		}
	default:
		return p.error("Expected a quoted slice label or a title.")
	}
	return nil
}

func (p *parser) lineValue() string {
	value, _, _ := strings.Cut(p.rest(), "%%")
	p.at += len(value)
	return strings.Join(strings.Fields(value), " ")
}

func (p *parser) description() (string, error) {
	p.skipSpace()
	if strings.HasPrefix(p.rest(), ":") {
		p.at++
		return p.lineValue(), nil
	}
	opening := *p
	for p.rest() == "" && p.line+1 < len(p.lines) {
		p.nextLine()
		p.skipSpace()
	}
	if !strings.HasPrefix(p.rest(), "{") {
		return "", opening.error("Expected ':' or '{' after accDescr.")
	}
	p.at++
	var lines []string
	for p.line < len(p.lines) {
		value, _, closed := strings.Cut(p.rest(), "}")
		if text := strings.Join(strings.Fields(value), " "); text != "" {
			lines = append(lines, text)
		}
		if closed {
			p.at += len(value) + 1
			return strings.Join(lines, "\n"), nil
		}
		p.nextLine()
	}
	return "", opening.error("Unterminated accessibility description.")
}

var sliceNumber = regexp.MustCompile(`^-?(?:[0-9]+\.[0-9]+|0|[1-9][0-9]*)(?:[ \t]|%%|$)`)

func (p *parser) section() (section, error) {
	label, err := p.quotedLabel()
	if err != nil {
		return section{}, err
	}
	p.skipSpace()
	if !strings.HasPrefix(p.rest(), ":") {
		return section{}, p.error("Expected ':' after the slice label.")
	}
	p.at++
	p.skipSpace()
	written := sliceNumber.FindString(p.rest())
	if written == "" {
		return section{}, p.error("Expected a decimal slice value.")
	}
	written = strings.TrimRight(written, " \t%")
	value, err := strconv.ParseFloat(written, 64)
	if err != nil {
		return section{}, p.error("The slice value is outside the supported numeric range.")
	}
	if value < 0 {
		message := fmt.Sprintf("\"%s\" has invalid value: %s. Negative values are not allowed in pie charts. All slice values must be >= 0.", label, formatValue(value))
		diagnostic := p.error(message).(*syntax.Error)
		diagnostic.Code = syntax.CodeSemantic
		return section{}, diagnostic
	}
	p.at += len(written)
	return section{label: label, value: value}, nil
}

func (p *parser) quotedLabel() (string, error) {
	opening := *p
	quote := p.rest()[0]
	p.at++
	var label strings.Builder
	for p.line < len(p.lines) {
		text := p.lines[p.line].Text
		for p.at < len(text) {
			ch := text[p.at]
			p.at++
			if ch == quote {
				return label.String(), nil
			}
			if ch == '\\' {
				if p.at == len(text) {
					return "", opening.error("Unterminated quoted slice label.")
				}
				ch = unescape(text[p.at])
				p.at++
			}
			label.WriteByte(ch)
		}
		label.WriteByte('\n')
		p.nextLine()
	}
	return "", opening.error("Unterminated quoted slice label.")
}

func unescape(ch byte) byte {
	switch ch {
	case 'b':
		return '\b'
	case 'f':
		return '\f'
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	case 'v':
		return '\v'
	case '0':
		return 0
	default:
		return ch
	}
}

func formatValue(value float64) string {
	if value == 0 {
		return "0"
	}
	if magnitude := math.Abs(value); magnitude < 1e-6 || magnitude >= 1e21 {
		return strings.Replace(strconv.FormatFloat(value, 'e', -1, 64), "e-0", "e-", 1)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
