// Package packet parses and lays out Mermaid packet diagrams.
package packet

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const maxRows = 10_000

type field struct {
	start, end int // end is exclusive
	label      string
}

type diagram struct {
	title, accTitle, description                 string
	bitsPerRow                                   int
	bitWidth, rowHeight, gapX, gapY              float64
	descending, showBits                         bool
	fieldFill, fieldStroke, startColor, endColor string
	fields                                       []field
}

// Parse reads contiguous bit fields and the settings that determine their rows.
func Parse(in syntax.Input) (scene.Model, error) {
	m := newDiagram(in)
	header := syntax.Line{Number: in.HeaderLine, Text: in.Header}
	text := strings.TrimLeft(in.Header, " \t\ufeff")
	name := strings.Fields(text)
	if len(name) == 0 {
		return nil, syntax.At(header, 1, "Expected a packet header.")
	}
	word, _, _ := strings.Cut(name[0], "%%")
	if word != "packet" && word != "packet-beta" {
		return nil, syntax.At(header, 1, "Expected a packet header.")
	}

	lines := append([]syntax.Line{header}, in.Lines...)
	limit := m.bitsPerRow * maxRows
	next := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		offset := 0
		if i == 0 {
			offset = len(in.Header) - len(text) + len(word)
		}
		text := strings.TrimSpace(line.Text[offset:])
		if text == "" || strings.HasPrefix(text, "%%") {
			continue
		}
		if title, ok := keyword(text, "title"); ok {
			if title != "" {
				m.title = title
			}
			continue
		}
		if value, ok := strings.CutPrefix(text, "accTitle:"); ok {
			m.accTitle = lineValue(value)
			continue
		}
		if value, ok := strings.CutPrefix(text, "accDescr:"); ok {
			m.description = lineValue(value)
			continue
		}
		if value, ok := keyword(text, "accDescr"); ok && strings.HasPrefix(value, "{") {
			description, end, err := descriptionBlock(lines, i, strings.TrimPrefix(value, "{"))
			if err != nil {
				return nil, err
			}
			m.description, i = description, end
			continue
		}
		block, err := parseField(line, offset, next, limit)
		if err != nil {
			return nil, err
		}
		m.fields = append(m.fields, block)
		next = block.end
	}
	return m, nil
}

var fieldPrefix = regexp.MustCompile(`^(\+[ \t]*)?([0-9]+)(?:[ \t]*-[ \t]*([0-9]+))?[ \t]*:[ \t]*`)
var quotedField = regexp.MustCompile(`^(?:"([^"\\]|\\.)*"|'([^'\\]|\\.)*')`)

func parseField(line syntax.Line, offset, next, limit int) (field, error) {
	text := strings.TrimLeft(line.Text[offset:], " \t")
	indent := utf8.RuneCountInString(line.Text[:len(line.Text)-len(text)])
	at := func(offset int, message string) error {
		return syntax.At(line, indent+utf8.RuneCountInString(text[:offset])+1, message)
	}
	parts := fieldPrefix.FindStringSubmatch(text)
	if parts == nil || parts[1] != "" && parts[3] != "" {
		return field{}, at(0, "Expected a bit, a bit range, or a +bit count followed by ':'.")
	}
	label := quotedField.FindString(text[len(parts[0]):])
	if label == "" {
		return field{}, at(len(parts[0]), "Expected a quoted packet field label.")
	}
	if tail := strings.TrimSpace(text[len(parts[0])+len(label):]); tail != "" && !strings.HasPrefix(tail, "%%") {
		return field{}, at(len(parts[0])+len(label), "Unexpected text after packet field label.")
	}

	n, err := strconv.Atoi(parts[2])
	if err != nil {
		return field{}, fieldError(line, indent+1, syntax.CodeLimit, "Packet bit index is out of range.")
	}
	start, end := n, n
	if parts[1] != "" {
		if n == 0 {
			return field{}, fieldError(line, indent+1, syntax.CodeSemantic, "A packet field must contain at least one bit.")
		}
		if n > limit-next {
			return field{}, fieldError(line, indent+1, syntax.CodeLimit, "Packet exceeds the limit of 10000 rows.")
		}
		start, end = next, next+n-1
	} else if parts[3] != "" {
		end, err = strconv.Atoi(parts[3])
		if err != nil {
			return field{}, fieldError(line, indent+1, syntax.CodeLimit, "Packet bit index is out of range.")
		}
	}
	if end < start {
		return field{}, fieldError(line, indent+1, syntax.CodeSemantic, "Packet field end must be at least its start.")
	}
	if start != next {
		return field{}, fieldError(line, indent+1, syntax.CodeSemantic, fmt.Sprintf("Packet field must be contiguous and start at bit %d.", next))
	}
	if end >= limit {
		return field{}, fieldError(line, indent+1, syntax.CodeLimit, "Packet exceeds the limit of 10000 rows.")
	}
	return field{start: start, end: end + 1, label: unquote(label)}, nil
}

func fieldError(line syntax.Line, column int, code, message string) error {
	err := syntax.At(line, column, message).(*syntax.Error)
	err.Code = code
	return err
}

func keyword(text, word string) (string, bool) {
	rest, ok := strings.CutPrefix(text, word)
	if !ok || rest != "" && rest[0] != ' ' && rest[0] != '\t' && !strings.HasPrefix(rest, "%%") {
		return "", false
	}
	return lineValue(rest), true
}

func lineValue(text string) string {
	value, _, _ := strings.Cut(text, "%%")
	return strings.TrimSpace(value)
}

func descriptionBlock(lines []syntax.Line, start int, text string) (string, int, error) {
	var parts []string
	for i := start; i < len(lines); i++ {
		if i > start {
			text = lines[i].Text
		}
		part, tail, closed := strings.Cut(text, "}")
		parts = append(parts, strings.TrimSpace(part))
		if closed {
			if lineValue(tail) != "" {
				return "", i, syntax.At(lines[i], 1, "Unexpected text after accDescr block.")
			}
			return strings.TrimSpace(strings.Join(parts, "\n")), i, nil
		}
	}
	return "", start, syntax.At(lines[start], 1, "Unclosed accDescr block.")
}

func unquote(text string) string {
	var label strings.Builder
	for i := 1; i < len(text)-1; i++ {
		if text[i] == '\\' && i < len(text)-2 {
			if c, ok := escapedByte(text[i+1]); ok {
				label.WriteByte(c)
				i++
				continue
			}
		}
		label.WriteByte(text[i])
	}
	return label.String()
}

func escapedByte(c byte) (byte, bool) {
	switch c {
	case '"', '\'', '\\':
		return c, true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	default:
		return 0, false
	}
}

func newDiagram(in syntax.Input) diagram {
	cfg, _ := in.Config["packet"].(map[string]any)
	variables, _ := in.Config["themeVariables"].(map[string]any)
	colors, _ := variables["packet"].(map[string]any)
	return diagram{
		title: in.Title, bitsPerRow: int(setting(cfg, "bitsPerRow", 32, 1, 4096)),
		bitWidth: setting(cfg, "bitWidth", 32, 1, 400), rowHeight: setting(cfg, "rowHeight", 32, 1, 400),
		gapX: setting(cfg, "paddingX", 5, 0, 400), gapY: setting(cfg, "paddingY", 5, 0, 400),
		descending: cfg["bitOrder"] == "descending", showBits: cfg["showBits"] != false,
		fieldFill: color(colors, "blockFillColor", "surface"), fieldStroke: color(colors, "blockBorderColor", "border"),
		startColor: color(colors, "startByteColor", "muted"), endColor: color(colors, "endByteColor", "muted"),
	}
}

func setting(cfg map[string]any, key string, fallback, low, high float64) float64 {
	var n float64
	switch value := cfg[key].(type) {
	case float64:
		n = value
	case int:
		n = float64(value)
	default:
		return fallback
	}
	if n < low || math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return min(n, high)
}

func color(cfg map[string]any, key, fallback string) string {
	if raw, ok := cfg[key].(string); ok && scene.ValidColor(raw) {
		return strings.TrimSpace(raw)
	}
	return fallback
}
