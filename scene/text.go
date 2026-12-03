package scene

import (
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const defaultFontSize = 16

// Printable ASCII advances from upstream src/text/metrics.ts, in thousandths of an em.
const regularAdvances = "7q7q9vfgfgopij5b9999atg87q997q7qfgfgfgfgfgfgfgfgfgfg7q7qg8g8g8fgs7ijijk2k2ijgzlmk27qdwijfgn5k2lmijlmk2ijgzk2ijq8ijijgz7q7q7qd1fg99fgfgdwfgfg7qfgfg6666dw66n5fgfgfgfg99dw7qfgdwk2dwdwdw9a789ag8"

const boldAdvances = "7q99d6fgfgopk26m9999atg87q997q7qfgfgfgfgfgfgfgfgfgfg9999g8g8g8gzr3k2k2k2k2ijgzlmk27qfgk2gzn5k2lmijlmk2ijgzk2ijq8ijijgz997q99g8fg99fggzfggzfg99gzgz7q7qfg7qopgzgzgzgzatfg99gzfglmfgfgdwat7satg8"

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

// Measure returns the width of the widest line at FontSize. It uses a
// deterministic estimate for a missing measurer or an invalid measurement.
func (o Options) Measure(text string) float64 {
	size := positive(o.FontSize, defaultFontSize)
	var widest float64
	for {
		line, rest, more := cutLabelLine(text)
		widest = max(widest, o.measureLine(decodeEntities(line), size, 0))
		if !more {
			return widest
		}
		text = rest
	}
}

// MeasureLiteral measures one decoded line without interpreting escapes.
func (o Options) MeasureLiteral(text string) float64 {
	return o.measureLine(text, positive(o.FontSize, defaultFontSize), 0)
}

// TextLines returns the decoded lines of a text element, split at the label
// breaks the SVG renderer honors. A Literal element is a single line.
func (e Element) TextLines() []string {
	if e.Literal {
		return []string{e.Text}
	}
	var lines []string
	for text := e.Text; ; {
		line, rest, more := cutLabelLine(text)
		lines = append(lines, decodeEntities(line))
		if !more {
			return lines
		}
		text = rest
	}
}

// LineHeight returns the distance between the baselines of a text element.
func (e Element) LineHeight() float64 {
	size := positive(e.Size, defaultFontSize)
	return positive(math.Round(size*1.3), size)
}

func cutLabelLine(text string) (line, rest string, more bool) {
	if at := labelBreak.FindStringIndex(text); at != nil {
		return text[:at[0]], text[at[1]:], true
	}
	return text, "", false
}

func (o Options) measureLine(text string, size float64, face textFormat) float64 {
	if text == "" {
		return 0
	}
	if o.Measurer != nil {
		if width := o.Measurer(text, size); finite(width) && width >= 0 {
			return width
		}
	}
	return estimateWidth(text, size, face)
}

func estimateWidth(text string, size float64, face textFormat) float64 {
	var units float64
	advances := regularAdvances
	if face&boldText != 0 {
		advances = boldAdvances
	}
	for len(text) != 0 {
		r, n := utf8.DecodeRuneInString(text)
		text = text[n:]
		switch {
		case r == utf8.RuneError && n == 1, r < ' ', !xmlChar(r):
		case r <= '~' && face&monoText != 0:
			units += 600
		case r <= '~':
			i := int(r-' ') * 2
			units += float64(36*base36(advances[i]) + base36(advances[i+1]))
		case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Cf, r):
		case wideRune(r):
			units += 1000
		default:
			units += 580
		}
	}
	return min(units/1000*size, math.MaxFloat64)
}

func base36(c byte) int {
	if c <= '9' {
		return int(c - '0')
	}
	return int(c-'a') + 10
}

func wideRune(r rune) bool {
	return r >= 0x10000 ||
		r >= 0x1100 && r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf ||
		r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff ||
		r >= 0xfe30 && r <= 0xfe4f || r >= 0xff00 && r <= 0xff60 ||
		r >= 0xffe0 && r <= 0xffe6
}

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }

func positive(n, fallback float64) float64 {
	if n > 0 && finite(n) {
		return n
	}
	return fallback
}

func xmlChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		r >= ' ' && r <= 0xd7ff && r != 0x7f ||
		r >= 0xe000 && r <= 0xfffd || r >= 0x10000 && r <= utf8.MaxRune
}

// Mermaid accepts #name; and #number; in addition to terminated HTML entities.
var textEntity = regexp.MustCompile(`(?:&#[xX][0-9A-Fa-f]+|[&]?#(?:[0-9]+|[A-Za-z][A-Za-z0-9]*)|&[A-Za-z][A-Za-z0-9]*);`)

func decodeEntities(text string) string {
	if !strings.ContainsRune(text, ';') || !strings.ContainsAny(text, "&#") {
		return text
	}
	return textEntity.ReplaceAllStringFunc(text, decodeEntity)
}

func decodeEntity(entity string) string {
	code := entity[1 : len(entity)-1]
	if entity[0] == '#' && code[0] >= '0' && code[0] <= '9' {
		return entityRune(code, 10, entity)
	}
	if code[0] == '#' {
		if code[1] == 'x' || code[1] == 'X' {
			return entityRune(code[2:], 16, entity)
		}
		return entityRune(code[1:], 10, entity)
	}
	// The longest named HTML entity has 31 characters.
	if len(code) > 31 {
		return entity
	}
	decoded := html.UnescapeString("&" + code + ";")
	// html.UnescapeString can decode a prefix of an unknown name.
	if len(decoded) > 1 && strings.HasSuffix(decoded, ";") {
		return entity
	}
	return decoded
}

func entityRune(digits string, base int, entity string) string {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" || len(digits) > 7 {
		return entity
	}
	code, err := strconv.ParseUint(digits, base, 32)
	if err != nil || code > utf8.MaxRune || code >= 0xd800 && code <= 0xdfff {
		return entity
	}
	return string(rune(code))
}
