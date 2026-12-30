package ui

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/scene"
)

const defaultFontSize = 16

// This pattern matches the entities accepted by the scene SVG renderer.
const labelEntity = `(?:&#[xX][0-9A-Fa-f]+|[&]?#(?:[0-9]+|[A-Za-z][A-Za-z0-9]*)|&[A-Za-z][A-Za-z0-9]*);`

var labelEntities = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(labelEntity) })

type textShapeKey struct {
	bold bool
	text string
	size float32
}

type labelShaper struct {
	font    string
	context *mygo.Context
	shaped  map[textShapeKey]*mygo.TextLayout
}

type labelLine struct {
	layout    *mygo.TextLayout
	left, top float32
}

func newLabelShaper(font string) *labelShaper {
	return &labelShaper{
		font:    font,
		context: mygo.Current(),
		shaped:  make(map[textShapeKey]*mygo.TextLayout),
	}
}

// measure receives one decoded line from scene.Options.Measure.
func (s *labelShaper) measure(text string, size float64) float64 {
	w := s.shape(inlineText(text), float32(fontSize(size)), false).Width
	return float64(w)
}

func (s *labelShaper) lines(element scene.Element) []labelLine {
	size, lineHeight := fontSize(element.Size), element.LineHeight()
	var anchor float32
	switch element.Anchor {
	case "middle":
		anchor = 0.5
	case "end":
		anchor = 1
	}
	var lines []labelLine
	for i, raw := range element.TextLines() {
		text := inlineText(raw)
		if text == "" {
			continue
		}
		layout := s.shape(text, float32(size), element.Style.Bold)
		if metrics := layout.Lines; len(metrics) > 0 {
			line := metrics[0]
			lines = append(lines, labelLine{
				layout: layout,
				left:   -line.X - anchor*line.Width,
				top:    float32(float64(i)*lineHeight) - line.Baseline,
			})
		}
	}
	return lines
}

func (s *labelShaper) shape(text string, size float32, bold bool) *mygo.TextLayout {
	key := textShapeKey{text: text, size: size, bold: bold}
	if shaped := s.shaped[key]; shaped != nil {
		return shaped
	}
	face := style.Of(style.Font(s.font), style.FontSize(size))
	if bold {
		face = style.Of(face, style.FontWeight(style.Bold))
	}
	shaped := s.context.ShapeText(text, face, 0)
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
	return labelEntities().ReplaceAllStringFunc(text, decodeLabelEntity)
}

func (s *labelShaper) plain(element scene.Element) string {
	var parts []string
	for _, raw := range element.TextLines() {
		if line := normalizeSpace(inlineText(raw)); line != "" {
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
