package ui

import (
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/scene"
)

const defaultFontSize = 16

// These patterns match the breaks and entities accepted by the scene SVG renderer.
const labelBreak = `(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`
const labelEntity = `(?:&#[xX][0-9A-Fa-f]+|[&]?#(?:[0-9]+|[A-Za-z][A-Za-z0-9]*)|&[A-Za-z][A-Za-z0-9]*);`

type textShapeKey struct {
	text string
	size float32
}

type labelShaper struct {
	font   mygo.Font
	breaks *regexp.Regexp
	entity *regexp.Regexp
	shaped map[textShapeKey]*mygo.TextLayout
}

type labelLine struct {
	layout    *mygo.TextLayout
	left, top float32
}

func newLabelShaper(font mygo.Font) *labelShaper {
	return &labelShaper{
		font:   font,
		breaks: regexp.MustCompile(labelBreak),
		entity: regexp.MustCompile(labelEntity),
		shaped: make(map[textShapeKey]*mygo.TextLayout),
	}
}

// measure receives one decoded line from scene.Options.Measure.
func (s *labelShaper) measure(text string, size float64) float64 {
	w, _ := s.shape(inlineText(text), float32(fontSize(size))).Size()
	return float64(w)
}

func (s *labelShaper) lines(element scene.Element) []labelLine {
	size := fontSize(element.Size)
	lineHeight := math.Round(size * 1.3)
	if lineHeight <= 0 {
		lineHeight = size
	}
	var anchor float32
	switch element.Anchor {
	case "middle":
		anchor = 0.5
	case "end":
		anchor = 1
	}
	var lines []labelLine
	for i, raw := range s.breaks.Split(element.Text, -1) {
		text := inlineText(s.decode(raw))
		if text == "" {
			continue
		}
		layout := s.shape(text, float32(size))
		if metrics := layout.Lines(); len(metrics) > 0 {
			line := metrics[0]
			lines = append(lines, labelLine{
				layout: layout,
				left:   -line.Rect.X - anchor*line.Rect.W,
				top:    float32(float64(i)*lineHeight) - line.Baseline,
			})
		}
	}
	return lines
}

func (s *labelShaper) shape(text string, size float32) *mygo.TextLayout {
	key := textShapeKey{text: text, size: size}
	if shaped := s.shaped[key]; shaped != nil {
		return shaped
	}
	font := s.font
	font.Size = size
	shaped := mygo.ShapeText(text, font, 0)
	s.shaped[key] = shaped
	return shaped
}

func fontSize(value float64) float64 {
	if positiveSize(value) > 0 {
		return value
	}
	return defaultFontSize
}

func (s *labelShaper) decode(text string) string {
	return s.entity.ReplaceAllStringFunc(text, decodeLabelEntity)
}

func (s *labelShaper) plain(element scene.Element) string {
	if element.Literal {
		return normalizeSpace(inlineText(element.Text))
	}
	var parts []string
	for _, raw := range s.breaks.Split(element.Text, -1) {
		if line := normalizeSpace(inlineText(s.decode(raw))); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " ")
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func hasReadableContent(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r)
	})
}

func decodeLabelEntity(entity string) string {
	name := strings.TrimPrefix(entity[:len(entity)-1], "&")
	name = strings.TrimPrefix(name, "#")
	base := 10
	if strings.HasPrefix(entity, "&#x") || strings.HasPrefix(entity, "&#X") {
		name, base = name[1:], 16
	}
	if base == 16 || name[0] >= '0' && name[0] <= '9' {
		if code, err := strconv.ParseUint(name, base, 32); err == nil && code > 0 && code <= utf8.MaxRune && utf8.ValidRune(rune(code)) {
			return string(rune(code))
		}
		return entity
	}
	decoded := html.UnescapeString("&" + name + ";")
	if len(decoded) > 1 && strings.HasSuffix(decoded, ";") {
		return entity
	}
	return decoded
}

func inlineText(s string) string {
	// Explicit line breaks were split before decoding. SVG's preserved text
	// whitespace treats tabs and line breaks within a span as spaces.
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\r' || r == '\n':
			return ' '
		case r < ' ' || r == 0x7f || r == '\ufffe' || r == '\uffff':
			return -1
		default:
			return r
		}
	}, strings.ToValidUTF8(s, ""))
}
