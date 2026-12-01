// Package xychart parses and lays out Mermaid XY charts.
package xychart

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type axis struct {
	title      string
	categories []string
	domain     interval
	hasRange   bool
}

type datum struct {
	value float64
	label string
}

type series struct {
	name string
	bar  bool
	data []datum
}

type chart struct {
	title, accTitle, description string
	x, y                         axis
	series                       []series
	settings                     settings
}

// Parse reads an XY chart and captures the settings used by its layout.
func Parse(in syntax.Input) (scene.Model, error) {
	header := syntax.Line{Number: in.HeaderLine, Text: in.Header}
	lines := make([]syntax.Line, 0, len(in.Lines)+1)
	p := reader{lines: append(append(lines, header), in.Lines...)}
	p.space()
	if !p.keyword("xychart-beta") && !p.keyword("xychart") {
		return nil, p.error("Expected an xychart header.")
	}
	p.space()
	var orientation string
	switch {
	case p.keyword("horizontal"):
		orientation = "horizontal"
	case p.keyword("vertical"):
		orientation = "vertical"
	}
	m := chart{title: in.Title, settings: readSettings(in.Config, orientation)}

	for p.row < len(p.lines) {
		p.space()
		switch {
		case p.lineEnd():
			p.nextLine()
		case p.take(";"):
		default:
			if err := p.statement(&m); err != nil {
				return nil, err
			}
			p.space()
			if !p.lineEnd() && !strings.HasPrefix(p.rest(), ";") {
				return nil, p.error("Expected a line break or ';'.")
			}
		}
	}
	if !m.x.hasRange && m.x.categories == nil && len(m.series) > 0 {
		// As in Pele, the first series sets the implicit numeric x range.
		m.x.domain = interval{1, float64(len(m.series[0].data))}
		m.x.hasRange = true
	}
	return m, nil
}

func (p *reader) statement(m *chart) error {
	switch {
	case p.keyword("title"):
		title, err := p.text(false)
		if err != nil {
			return err
		}
		if title != "" {
			m.title = title
		}
	case p.keyword("x-axis"):
		return p.readAxis(&m.x, true)
	case p.keyword("y-axis"):
		return p.readAxis(&m.y, false)
	case p.keyword("line"):
		return p.readSeries(m, false)
	case p.keyword("bar"):
		return p.readSeries(m, true)
	case p.keyword("accTitle"):
		p.space()
		if !p.take(":") {
			return p.error("Expected ':' after accTitle.")
		}
		m.accTitle = p.lineText()
	case p.keyword("accDescr"):
		text, err := p.description()
		if err != nil {
			return err
		}
		m.description = text
	default:
		return p.error("Expected title, x-axis, y-axis, line, or bar.")
	}
	return nil
}

func (p *reader) readAxis(a *axis, categorical bool) error {
	p.space()
	hasTitle := !isDecimal(p.rest()) && !strings.HasPrefix(p.rest(), "[")
	a.title = ""
	if hasTitle {
		title, err := p.text(true)
		if err != nil {
			return err
		}
		a.title = title
	}
	p.space()
	if categorical && p.take("[") {
		var categories []string
		for {
			category, err := p.text(false)
			if err != nil {
				return err
			}
			categories = append(categories, category)
			p.space()
			if p.take("]") {
				break
			}
			if !p.take(",") {
				return p.error("Expected ',' or ']' after the category.")
			}
		}
		a.categories, a.hasRange = categories, false
		return nil
	}
	if hasTitle && (p.lineEnd() || strings.HasPrefix(p.rest(), ";")) {
		return nil
	}
	first, err := p.number()
	if err != nil {
		return err
	}
	p.space()
	if !p.take("-->") {
		return p.error("Expected '-->' between the axis bounds.")
	}
	last, err := p.number()
	if err != nil {
		return err
	}
	a.categories, a.domain, a.hasRange = nil, interval{first, last}, true
	return nil
}

func (p *reader) readSeries(m *chart, bar bool) error {
	p.space()
	s := series{bar: bar}
	if !strings.HasPrefix(p.rest(), "[") {
		name, err := p.text(false)
		if err != nil {
			return err
		}
		s.name = name
	}
	p.space()
	if !p.take("[") {
		return p.error("Expected '[' before the series values.")
	}
	for {
		value, err := p.number()
		if err != nil {
			return err
		}
		p.space()
		entry := datum{value: value}
		if strings.HasPrefix(p.rest(), `"`) {
			entry.label, err = p.quoted()
			if err != nil {
				return err
			}
		}
		// A categorical series is bounded by the axis at its declaration.
		if m.x.categories == nil || len(s.data) < len(m.x.categories) {
			s.data = append(s.data, entry)
		}
		p.space()
		if p.take("]") {
			break
		}
		if !p.take(",") {
			return p.error("Expected ',' or ']' after the series value.")
		}
	}
	m.series = append(m.series, s)
	return nil
}

var decimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)`)
var entity = regexp.MustCompile(`^(?:&#[xX][0-9A-Fa-f]+|&?#[0-9]+|&?#[A-Za-z][A-Za-z0-9]*|&[A-Za-z][A-Za-z0-9]*);`)

func isDecimal(text string) bool { return decimal.FindStringIndex(text) != nil }

func (p *reader) number() (float64, error) {
	p.space()
	text := decimal.FindString(p.rest())
	if text == "" {
		return 0, p.error("Expected a decimal number.")
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, p.error("The number is outside the supported range.")
	}
	p.at += len(text)
	return value, nil
}

func (p *reader) text(axisTitle bool) (string, error) {
	p.space()
	if strings.HasPrefix(p.rest(), `"`) {
		return p.quoted()
	}
	start := *p
	var text strings.Builder
	// Whitespace between bare tokens is ignored by the XY grammar.
	for rest := p.rest(); rest != ""; rest = p.rest() {
		if strings.HasPrefix(rest, "-->") {
			break
		}
		c := rest[0]
		if !wordByte(c) && !strings.ContainsRune("&+=*.#", rune(c)) {
			break
		}
		width := 1
		if c == '&' || c == '#' {
			width = max(1, len(entity.FindString(rest)))
		}
		text.WriteString(rest[:width])
		p.at += width
		before := p.at
		p.space()
		if axisTitle && p.at != before && isDecimal(p.rest()) {
			break
		}
	}
	if text.Len() == 0 {
		return "", start.error("Expected a label.")
	}
	return text.String(), nil
}

func (p *reader) quoted() (string, error) {
	opening := *p
	p.at++
	var text strings.Builder
	for p.row < len(p.lines) {
		for rest := p.rest(); rest != ""; rest = p.rest() {
			c := rest[0]
			p.at++
			if c == '"' {
				return strings.TrimSpace(text.String()), nil
			}
			if c == '\\' && len(rest) > 1 && (rest[1] == '"' || rest[1] == '\\') {
				c = rest[1]
				p.at++
			}
			text.WriteByte(c)
		}
		text.WriteByte('\n')
		p.nextLine()
	}
	return "", opening.error("Unterminated quoted label.")
}

func (p *reader) description() (string, error) {
	p.space()
	if p.take(":") {
		return p.lineText(), nil
	}
	start := *p
	if !p.take("{") {
		return "", p.error("Expected ':' or '{' after accDescr.")
	}
	var lines []string
	for p.row < len(p.lines) {
		line, _, closed := strings.Cut(p.rest(), "}")
		lines = append(lines, strings.TrimSpace(line))
		if closed {
			p.at += len(line) + 1
			return strings.TrimSpace(strings.Join(lines, "\n")), nil
		}
		p.nextLine()
	}
	return "", start.error("Unterminated accessibility description.")
}

type reader struct {
	lines   []syntax.Line
	row, at int
}

func (p reader) rest() string { return p.lines[p.row].Text[p.at:] }

func (p *reader) nextLine() { p.row++; p.at = 0 }

func (p *reader) space() {
	rest := p.rest()
	p.at += len(rest) - len(strings.TrimLeftFunc(rest, unicode.IsSpace))
}

func (p *reader) take(mark string) bool {
	if strings.HasPrefix(p.rest(), mark) {
		p.at += len(mark)
		return true
	}
	return false
}

func (p *reader) keyword(word string) bool {
	rest := p.rest()
	if len(rest) < len(word) || !strings.EqualFold(rest[:len(word)], word) ||
		len(rest) > len(word) && wordByte(rest[len(word)]) {
		return false
	}
	p.at += len(word)
	return true
}

func wordByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '-'
}

func (p reader) lineEnd() bool { return p.rest() == "" || strings.HasPrefix(p.rest(), "%%") }

func (p *reader) lineText() string {
	text, _, _ := strings.Cut(p.rest(), "%%")
	p.at += len(text)
	return strings.TrimSpace(text)
}

func (p reader) error(message string) error {
	line := p.lines[p.row]
	return syntax.At(line, utf8.RuneCountInString(line.Text[:p.at])+1, message)
}
