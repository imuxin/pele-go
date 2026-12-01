// Package radar parses and lays out Mermaid radar charts.
package radar

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type caption struct {
	name, label string
}

type curve struct {
	caption
	values []float64
}

type chart struct {
	title, accTitle, description string
	axes                         []caption
	curves                       []curve
	min, max, ticks              float64
	hasMax, polygon, showLegend  bool
	settings                     settings
}

type pendingCurve struct {
	curve
	named map[string]float64
	start reader
}

// Parse reads a radar chart and resolves its named entries into axis order.
func Parse(in syntax.Input) (scene.Model, error) {
	lines := make([]syntax.Line, 0, len(in.Lines)+1)
	lines = append(lines, syntax.Line{Number: in.HeaderLine, Text: in.Header})
	p := reader{lines: append(lines, in.Lines...)}
	p.space()
	if !p.keyword("radar-beta") {
		return nil, p.error("Expected a radar-beta header.")
	}
	p.space()
	p.take(":")
	m := chart{title: in.Title, ticks: 5, showLegend: true, settings: readSettings(in.Config)}
	var pending []pendingCurve
	for p.row < len(p.lines) {
		p.space()
		if p.lineEnd() {
			p.nextLine()
			continue
		}
		if err := p.statement(&m, &pending); err != nil {
			return nil, err
		}
	}
	for _, entry := range pending {
		c := entry.curve
		if entry.named != nil {
			if len(m.axes) == 0 {
				return nil, entry.start.semantic("Axes must be populated before curves for reference entries.")
			}
			for _, axis := range m.axes {
				value, ok := entry.named[axis.name]
				if !ok {
					return nil, entry.start.semantic("Missing entry for axis " + axis.label + ".")
				}
				c.values = append(c.values, value)
			}
		}
		m.curves = append(m.curves, c)
	}
	return m, nil
}

func (p *reader) statement(m *chart, pending *[]pendingCurve) error {
	switch {
	case p.keyword("axis"):
		for {
			axis, err := p.caption()
			if err != nil {
				return err
			}
			m.axes = append(m.axes, axis)
			p.space()
			if !p.take(",") {
				return nil
			}
		}
	case p.keyword("curve"):
		for {
			c, err := p.curve()
			if err != nil {
				return err
			}
			*pending = append(*pending, c)
			p.space()
			if !p.take(",") {
				return nil
			}
		}
	case p.keyword("title"):
		if title := p.lineText(); title != "" {
			m.title = title
		}
	case p.keyword("accTitle"):
		p.space()
		if !p.take(":") {
			return p.error("Expected ':' after accTitle.")
		}
		m.accTitle = p.lineText()
	case p.keyword("accDescr"):
		description, err := p.description()
		if err != nil {
			return err
		}
		m.description = description
		p.space()
		if !p.lineEnd() {
			return p.error("Expected a line break after accDescr.")
		}
	default:
		for {
			if err := p.option(m); err != nil {
				return err
			}
			p.space()
			if !p.take(",") {
				return nil
			}
			p.space()
		}
	}
	return nil
}

func (p *reader) option(m *chart) error {
	// These values have lexical precedence over identifiers after their option.
	switch {
	case p.keyword("showLegend"):
		p.space()
		switch {
		case p.take("true"):
			m.showLegend = true
		case p.take("false"):
			m.showLegend = false
		default:
			return p.error("Expected true or false after showLegend.")
		}
	case p.keyword("graticule"):
		p.space()
		switch {
		case p.take("circle"):
			m.polygon = false
		case p.take("polygon"):
			m.polygon = true
		default:
			return p.error("Expected circle or polygon after graticule.")
		}
	case p.keyword("ticks"):
		p.space()
		start := *p
		value, err := p.number()
		if err != nil {
			return err
		}
		if value < 0 {
			return start.semantic("Ticks must be nonnegative.")
		}
		m.ticks = min(value, 32)
	case p.keyword("min"):
		value, err := p.number()
		if err != nil {
			return err
		}
		m.min = value
	case p.keyword("max"):
		value, err := p.number()
		if err != nil {
			return err
		}
		m.max, m.hasMax = value, true
	default:
		return p.error("Expected an axis, curve, title, or radar option.")
	}
	return nil
}

func (p *reader) caption() (caption, error) {
	name, err := p.name()
	if err != nil {
		return caption{}, err
	}
	c := caption{name: name, label: name}
	p.space()
	if p.take("[") {
		c.label, err = p.quoted()
		if err != nil {
			return caption{}, err
		}
		p.space()
		if !p.take("]") {
			return caption{}, p.error("Expected ']' after the label.")
		}
	}
	return c, nil
}

func (p *reader) curve() (pendingCurve, error) {
	p.space()
	start := *p
	label, err := p.caption()
	if err != nil {
		return pendingCurve{}, err
	}
	p.space()
	if !p.take("{") {
		return pendingCurve{}, p.error("Expected '{' before the curve entries.")
	}
	c := pendingCurve{curve: curve{caption: label}, start: start}
	p.listSpace()
	if !decimal.MatchString(p.rest()) && identifier.MatchString(p.rest()) {
		c.named = make(map[string]float64)
	}
	for {
		if c.named == nil {
			value, err := p.number()
			if err != nil {
				return pendingCurve{}, err
			}
			c.values = append(c.values, value)
		} else {
			name, err := p.name()
			if err != nil {
				return pendingCurve{}, err
			}
			p.space()
			p.take(":")
			value, err := p.number()
			if err != nil {
				return pendingCurve{}, err
			}
			if _, exists := c.named[name]; !exists {
				c.named[name] = value
			}
		}
		p.space()
		if !p.take(",") {
			break
		}
		p.listSpace()
	}
	p.listSpace()
	if !p.take("}") {
		return pendingCurve{}, p.error("Expected ',' or '}' after the curve entry.")
	}
	return c, nil
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_-]*[A-Za-z0-9_])?`)
var integer = regexp.MustCompile(`^[0-9]+$`)
var decimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)`)

func (p *reader) name() (string, error) {
	p.space()
	name := identifier.FindString(p.rest())
	switch name {
	case "", "radar-beta", "axis", "curve", "title", "ticks", "max", "min", "showLegend", "graticule", "circle", "polygon", "true", "false":
		return "", p.error("Expected an axis or curve name.")
	}
	if integer.MatchString(name) {
		return "", p.error("Expected an axis or curve name.")
	}
	p.at += len(name)
	return name, nil
}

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

func (p *reader) quoted() (string, error) {
	p.space()
	opening := *p
	rest := p.rest()
	if len(rest) == 0 || rest[0] != '"' && rest[0] != '\'' {
		return "", p.error("Expected a quoted label.")
	}
	quote := rest[0]
	p.at++
	var text strings.Builder
	for p.row < len(p.lines) {
		for rest := p.rest(); rest != ""; rest = p.rest() {
			c := rest[0]
			p.at++
			if c == quote {
				return text.String(), nil
			}
			if c == '\\' {
				if len(rest) == 1 {
					return "", opening.error("Unterminated quoted label.")
				}
				c = unescape(rest[1])
				p.at++
			}
			text.WriteByte(c)
		}
		text.WriteByte('\n')
		p.nextLine()
	}
	return "", opening.error("Unterminated quoted label.")
}

func unescape(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	case 'b':
		return '\b'
	case 'f':
		return '\f'
	case 'v':
		return '\v'
	case '0':
		return 0
	default:
		return c
	}
}

func (p *reader) description() (string, error) {
	p.space()
	if p.take(":") {
		return p.lineText(), nil
	}
	start := *p
	p.listSpace()
	if !p.take("{") {
		return "", start.error("Expected ':' or '{' after accDescr.")
	}
	var lines []string
	for p.row < len(p.lines) {
		line, _, closed := strings.Cut(p.rest(), "}")
		if text := strings.Join(strings.Fields(line), " "); text != "" {
			lines = append(lines, text)
		}
		if closed {
			p.at += len(line) + 1
			return strings.Join(lines, "\n"), nil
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

func (p *reader) listSpace() {
	p.space()
	for p.lineEnd() && p.row+1 < len(p.lines) {
		p.nextLine()
		p.space()
	}
}

func (p *reader) take(mark string) bool {
	if strings.HasPrefix(p.rest(), mark) {
		p.at += len(mark)
		return true
	}
	return false
}

func (p *reader) keyword(word string) bool {
	rest, ok := strings.CutPrefix(p.rest(), word)
	if !ok || rest != "" && (rest[0] == '-' || identifier.MatchString(rest)) {
		return false
	}
	p.at += len(word)
	return true
}

func (p reader) lineEnd() bool { return p.rest() == "" || strings.HasPrefix(p.rest(), "%%") }

func (p *reader) lineText() string {
	text, _, _ := strings.Cut(p.rest(), "%%")
	p.at += len(text)
	return strings.Join(strings.Fields(text), " ")
}

func (p reader) error(message string) *syntax.Error {
	line := p.lines[p.row]
	return syntax.At(line, utf8.RuneCountInString(line.Text[:p.at])+1, message).(*syntax.Error)
}

func (p reader) semantic(message string) error {
	err := p.error(message)
	err.Code = syntax.CodeSemantic
	return err
}
