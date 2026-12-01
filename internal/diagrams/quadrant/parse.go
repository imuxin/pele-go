// Package quadrant parses and lays out Mermaid quadrant charts.
package quadrant

import (
	"errors"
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

type chart struct {
	title, accTitle, description string
	x, y                         [2]string
	quadrants                    [4]string
	points                       []chartPoint
	settings                     settings
}

type chartPoint struct {
	x, y         float64
	label, class string
	style        pointStyle
}

type pointStyle struct {
	fill, stroke        string
	radius, strokeWidth *float64
}

func (s pointStyle) with(overrides pointStyle) pointStyle {
	if overrides.fill != "" {
		s.fill = overrides.fill
	}
	if overrides.stroke != "" {
		s.stroke = overrides.stroke
	}
	if overrides.radius != nil {
		s.radius = overrides.radius
	}
	if overrides.strokeWidth != nil {
		s.strokeWidth = overrides.strokeWidth
	}
	return s
}

// Parse reads a quadrant chart and resolves class styles against each point.
func Parse(in syntax.Input) (scene.Model, error) {
	lines := make([]syntax.Line, 0, len(in.Lines)+1)
	lines = append(lines, syntax.Line{Number: in.HeaderLine, Text: in.Header})
	p := reader{lines: append(lines, in.Lines...)}
	p.space()
	if !p.keyword("quadrantChart") {
		return nil, p.error("Expected a quadrantChart header.")
	}
	m := chart{title: in.Title, settings: readSettings(in.Config)}
	classes := make(map[string]pointStyle)
	for p.row < len(p.lines) {
		p.space()
		switch {
		case p.lineEnd():
			p.nextLine()
		case p.take(";"):
		default:
			if err := p.statement(&m, classes); err != nil {
				return nil, err
			}
			p.space()
			if !p.statementEnd() {
				return nil, p.error("Expected a line break or ';'.")
			}
		}
	}
	for i, point := range m.points {
		m.points[i].style = classes[point.class].with(point.style)
	}
	return m, nil
}

func (p *reader) statement(m *chart, classes map[string]pointStyle) error {
	switch {
	case p.keyword("title"):
		p.space()
		var title string
		if strings.HasPrefix(p.rest(), `"`) {
			label, err := p.label(false)
			if err != nil {
				return err
			}
			title = label
		} else {
			title = p.lineText()
		}
		if title != "" {
			m.title = title
		}
		return nil
	case p.keyword("accTitle"):
		p.space()
		if !p.take(":") {
			return p.error("Expected ':' after accTitle.")
		}
		m.accTitle = p.lineText()
		return nil
	case p.keyword("accDescr"):
		description, err := p.description()
		m.description = description
		return err
	case p.keyword("x-axis"):
		return p.axis(&m.x)
	case p.keyword("y-axis"):
		return p.axis(&m.y)
	case p.keyword("classDef"):
		p.space()
		name, err := p.className()
		if err != nil {
			return err
		}
		style, err := p.styles()
		classes[name] = style
		return err
	}
	for i := range m.quadrants {
		if p.keyword("quadrant-" + strconv.Itoa(i+1)) {
			label, err := p.label(false)
			m.quadrants[i] = label
			return err
		}
	}
	point, err := p.point()
	if err == nil {
		m.points = append(m.points, point)
	}
	return err
}

func (p *reader) axis(labels *[2]string) error {
	first, err := p.label(true)
	if err != nil {
		return err
	}
	labels[0] = first
	p.space()
	if arrow := axisArrow.FindString(p.rest()); arrow != "" {
		p.at += len(arrow)
		p.space()
		if p.statementEnd() {
			labels[0] += " ⟶"
			return nil
		}
		labels[1], err = p.label(false)
	}
	return err
}

func (p *reader) point() (chartPoint, error) {
	label, err := p.label(false)
	if err != nil {
		return chartPoint{}, err
	}
	point := chartPoint{label: label}
	p.space()
	if p.take(":::") {
		point.class, err = p.className()
		if err != nil {
			return chartPoint{}, err
		}
		p.space()
	}
	if !p.take(":") {
		return chartPoint{}, p.error("Expected ':' before the point coordinates.")
	}
	p.listSpace()
	if !p.take("[") {
		return chartPoint{}, p.error("Expected '[' before the point coordinates.")
	}
	point.x, err = p.coordinate()
	if err != nil {
		return chartPoint{}, err
	}
	p.listSpace()
	if !p.take(",") {
		return chartPoint{}, p.error("Expected ',' between the x and y coordinates.")
	}
	point.y, err = p.coordinate()
	if err != nil {
		return chartPoint{}, err
	}
	p.listSpace()
	if !p.take("]") {
		return chartPoint{}, p.error("Expected ']' after the y coordinate.")
	}
	p.space()
	if !p.statementEnd() {
		point.style, err = p.styles()
	}
	return point, err
}

var className = regexp.MustCompile(`^[\pL\pN_][\pL\pN_-]*`)
var axisArrow = regexp.MustCompile(`^--+>`)
var integer = regexp.MustCompile(`^[0-9]+$`)
var hexCode = regexp.MustCompile(`^#?(?:[\da-fA-F]{3}|[\da-fA-F]{6})$`)
var entity = regexp.MustCompile(`^(?:&#[xX][0-9A-Fa-f]+|&?#[0-9]+|&?#[A-Za-z][A-Za-z0-9]*|&[A-Za-z][A-Za-z0-9]*);`)
var inlineMarkdown = regexp.MustCompile("`([^`\\n]+)`|\\*\\*([^*\\n]+)\\*\\*|__([^_\\n]+)__|\\*([^*\\n]+)\\*|_([^_\\n]+)_")

func (p *reader) coordinate() (float64, error) {
	p.listSpace()
	rest := p.rest()
	if rest == "" || rest[0] != '0' && rest[0] != '1' {
		return 0, p.error("Expected a point coordinate starting with 0 or 1.")
	}
	// The upstream 0(.\d+)? token uses a wildcard as the decimal separator.
	end := 1
	if rest[0] == '0' && len(rest) >= 3 {
		separator, width := utf8.DecodeRuneInString(rest[1:])
		if separator <= 0xffff && !strings.ContainsRune("\r\n\u2028\u2029", separator) {
			for i := 1 + width; i < len(rest) && rest[i] >= '0' && rest[i] <= '9'; i++ {
				end = i + 1
			}
		}
	}
	p.at += end
	return coordinateValue(rest[:end]), nil
}

func coordinateValue(text string) float64 {
	if len(text) == 1 {
		return float64(text[0] - '0')
	}
	// Convert the token as JavaScript Number does. Some tokens have no numeric value.
	switch text[1] {
	case 'x', 'X', 'o', 'O', 'b', 'B':
		if value, err := strconv.ParseUint(text, 0, 64); err == nil {
			return float64(value)
		}
	case '.', 'e', 'E', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		if value, err := strconv.ParseFloat(text, 64); err == nil || errors.Is(err, strconv.ErrRange) {
			return value
		}
	}
	return math.NaN()
}

func (p *reader) className() (string, error) {
	name := className.FindString(p.rest())
	if name == "" {
		return "", p.error("Expected a class name.")
	}
	p.at += len(name)
	return name, nil
}

func (p *reader) styles() (pointStyle, error) {
	var style pointStyle
	for {
		p.space()
		end := strings.IndexAny(p.rest(), ",;:%")
		if end < 0 || p.rest()[end] != ':' {
			return pointStyle{}, p.error("Expected a point style in the form 'property: value'.")
		}
		key := strings.TrimSpace(p.rest()[:end])
		p.at += end + 1
		p.space()
		end = strings.IndexAny(p.rest(), ",;")
		if end < 0 {
			end = len(p.rest())
		}
		if comment := strings.Index(p.rest()[:end], "%%"); comment >= 0 {
			end = comment
		}
		if err := p.setStyle(&style, key, strings.TrimSpace(p.rest()[:end])); err != nil {
			return pointStyle{}, err
		}
		p.at += end
		if !p.take(",") {
			return style, nil
		}
	}
}

func (p reader) setStyle(s *pointStyle, key, value string) error {
	switch key {
	case "color", "stroke-color":
		if !hexCode.MatchString(value) {
			return p.semantic(fmt.Sprintf("value for %s %s is invalid, please use a valid hex code", key, value))
		}
		color := "#" + strings.TrimPrefix(value, "#")
		if key == "color" {
			s.fill = color
		} else {
			s.stroke = color
		}
	case "radius", "stroke-width":
		digits, unit := value, "number"
		if key == "stroke-width" {
			digits = strings.TrimSuffix(value, "px")
			unit = "number of pixels (eg. 10px)"
			if digits == value {
				digits = ""
			}
		}
		n, err := strconv.ParseFloat(digits, 64)
		if !integer.MatchString(digits) || err != nil && !errors.Is(err, strconv.ErrRange) {
			return p.semantic(fmt.Sprintf("value for %s %s is invalid, please use a valid %s", key, value, unit))
		}
		if key == "radius" {
			s.radius = &n
		} else {
			s.strokeWidth = &n
		}
	default:
		return p.semantic(fmt.Sprintf("style named %s is not supported.", key))
	}
	return nil
}

func (p *reader) label(stopAtArrow bool) (string, error) {
	p.space()
	if strings.HasPrefix(p.rest(), `"`) {
		return p.quoted()
	}
	start := *p
	for rest := p.rest(); !p.statementEnd(); rest = p.rest() {
		c := rest[0]
		if strings.ContainsRune(`:[]{}"`, rune(c)) {
			break
		}
		if c == '-' && stopAtArrow {
			run := len(rest) - len(strings.TrimLeft(rest, "-"))
			if run >= 2 && len(rest) > run && rest[run] == '>' {
				break
			}
			p.at += run
			continue
		}
		if c == '&' || c == '#' {
			if encoded := entity.FindString(rest); encoded != "" {
				p.at += len(encoded)
				continue
			}
		}
		p.at++
	}
	text := strings.TrimSpace(start.rest()[:p.at-start.at])
	if text == "" {
		return "", start.error("Expected a label.")
	}
	return text, nil
}

func (p *reader) quoted() (string, error) {
	opening := *p
	p.at++
	end := `"`
	if p.take("`") {
		end = "`\""
	}
	var text strings.Builder
	for p.row < len(p.lines) {
		for rest := p.rest(); rest != ""; rest = p.rest() {
			if p.take(end) {
				value := strings.TrimSpace(text.String())
				if end != `"` {
					value = inlineMarkdown.ReplaceAllString(value, "${1}${2}${3}${4}${5}")
				}
				return value, nil
			}
			c := rest[0]
			p.at++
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
		text, _, closed := strings.Cut(p.rest(), "}")
		lines = append(lines, strings.TrimSpace(text))
		if closed {
			p.at += len(text) + 1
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
	rest := p.rest()
	if len(rest) < len(word) || !strings.EqualFold(rest[:len(word)], word) || className.MatchString(rest[len(word):]) {
		return false
	}
	p.at += len(word)
	return true
}

func (p reader) lineEnd() bool { return p.rest() == "" || strings.HasPrefix(p.rest(), "%%") }

func (p reader) statementEnd() bool { return p.lineEnd() || strings.HasPrefix(p.rest(), ";") }

func (p *reader) lineText() string {
	text, _, _ := strings.Cut(p.rest(), "%%")
	p.at += len(text)
	return strings.TrimSpace(text)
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
