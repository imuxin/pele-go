package scene

import (
	"math"
	"math/bits"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TextLayout is a measured label. Draw keeps its line positions until
// ExpandLabels turns its spans into ordinary scene elements.
type TextLayout struct {
	Width, Height, AtomWidth float64
	size                     float64
	lines                    []labelLine
	plain                    *string
}

type labelLine struct {
	spans         []labelSpan
	width, height float64
}

type labelSpan struct {
	text, icon                             string
	glyph                                  *Drawing
	format                                 textFormat
	atomic                                 bool
	size, shift, width, height, glyphWidth float64
}

type textFormat uint16

const (
	boldText textFormat = 1 << iota
	italicText
	monoText
	underlinedText
	struckText
	subText
	supText
)

func (f textFormat) apply(s *Style) {
	s.Bold = s.Bold || f&boldText != 0
	s.Italic = s.Italic || f&italicText != 0
	s.Mono = s.Mono || f&monoText != 0
	s.Underline = s.Underline || f&underlinedText != 0
	s.Strike = s.Strike || f&struckText != 0
}

// LayoutText measures Markdown, inline HTML formatting, icons, and formulas.
// The boolean is false for ordinary labels, which can use the diagram's usual
// plain-text layout. Backtick-delimited Mermaid labels enable Markdown.
func (o Options) LayoutText(text string, maxWidth, lineHeight float64, markdown bool) (TextLayout, bool) {
	if !strings.ContainsAny(text, "<$`") && !strings.Contains(text, ":fa-") && (!markdown || !strings.ContainsAny(text, "*_~")) {
		return TextLayout{}, false
	}
	trimmed := strings.TrimSpace(text)
	wrapped := len(trimmed) >= 2 && trimmed[0] == '`' && trimmed[len(trimmed)-1] == '`'
	if wrapped {
		start, end := strings.IndexByte(text, '`'), strings.LastIndexByte(text, '`')
		text, markdown = text[:start]+text[start+1:end]+text[end+1:], true
	}
	size := positive(o.FontSize, defaultFontSize)
	parsed := o.parseLabel(text, size, markdown)
	if !parsed.marked && !wrapped {
		if !parsed.missingIcon {
			return TextLayout{}, false
		}
		var plain strings.Builder
		for i, line := range parsed.lines {
			if i != 0 {
				plain.WriteByte('\n')
			}
			for _, span := range line {
				plain.WriteString(literalLabelText.Replace(span.text))
			}
		}
		value := plain.String()
		return TextLayout{plain: &value}, false
	}
	layout := TextLayout{size: size}
	for _, spans := range parsed.lines {
		for i := range spans {
			o.measureSpan(&spans[i], size)
			if spans[i].atomic {
				layout.AtomWidth = max(layout.AtomWidth, spans[i].width)
			}
		}
		line := measureLabelLine(spans, lineHeight, size)
		if maxWidth > 0 && line.width > maxWidth {
			for _, part := range o.wrapSpans(spans, maxWidth, size) {
				layout.addLine(measureLabelLine(part, lineHeight, size))
			}
		} else {
			layout.addLine(line)
		}
	}
	return layout, true
}

// PlainText returns the text for a label that did not require a span layout.
// An unavailable icon and its separating space are removed here.
func (l TextLayout) PlainText(original string) string {
	if l.plain != nil {
		return *l.plain
	}
	return original
}

var literalLabelText = strings.NewReplacer("&", "&#38;", "#", "&#35;", "<", "&#60;", "\\", "&#92;")

func (l *TextLayout) addLine(line labelLine) {
	l.Width = max(l.Width, line.width)
	l.Height += line.height
	l.lines = append(l.lines, line)
}

// Draw appends measured lines at the given top and horizontal anchor.
func (l TextLayout) Draw(d *Drawing, x, top float64, anchor string, style Style) {
	for i := range l.lines {
		line := &l.lines[i]
		if len(line.spans) > 0 {
			var plain strings.Builder
			for _, span := range line.spans {
				plain.WriteString(span.text)
			}
			d.append(Element{Kind: "text", X: x, Y: top + line.height/2 + l.size*.35, Size: l.size, Anchor: anchor,
				Text: plain.String(), Style: style, Literal: true, label: line})
		}
		top += line.height
	}
}

// LabelBounds reports the ink box of a measured line awaiting expansion.
func (e Element) LabelBounds() (x, y, width, height float64, ok bool) {
	if e.label == nil {
		return 0, 0, 0, 0, false
	}
	return labelLeft(e.X, e.label.width, e.Anchor), e.Y - e.Size*.35 - e.label.height/2, e.label.width, e.label.height, true
}

func labelLeft(x, width float64, anchor string) float64 {
	switch anchor {
	case "middle":
		return x - width/2
	case "end":
		return x - width
	default:
		return x
	}
}

var inlineTag = regexp.MustCompile(`(?i)^<(/?)([a-z][a-z0-9-]*)(?:[\s\p{Zs}][^<>]*)?\s*(/?)>`)
var inlineIcon = regexp.MustCompile(`^fa[bklrs]?:fa-[A-Za-z0-9_-]+`)
var leadingBreak = regexp.MustCompile(`(?i)^(?:<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n)`)

type labelParser struct {
	lines               [][]labelSpan
	line                []labelSpan
	pending             strings.Builder
	htmlDepth           map[string]int
	htmlStyles          [7]int
	htmlFormat          textFormat
	md                  []markdownFormat
	marked, missingIcon bool
}

type markdownFormat struct {
	marker string
	bits   textFormat
}

func (o Options) parseLabel(text string, size float64, markdown bool) *labelParser {
	var p labelParser
	for text != "" {
		format := p.format()
		if end := breakEnd(text); end != 0 && (format&monoText == 0 || text[0] == '\n' || text[0] == '\r') {
			p.finishLine()
			text = text[end:]
			continue
		}
		if text[0] == '<' {
			if n := p.tag(text); n != 0 {
				text = text[n:]
				continue
			}
		}
		if format&monoText == 0 {
			if tex, end := formulaText(text); end > 0 {
				p.flush()
				span := labelSpan{format: format, atomic: true, glyph: o.formula(tex, size)}
				if span.glyph == nil {
					span.text = decodeEntities(text[:end])
				}
				p.line, p.marked = append(p.line, span), true
				text = text[end:]
				continue
			}
			if text[0] == 'f' {
				if name := inlineIcon.FindString(text); name != "" {
					text = p.icon(o, name, text[len(name):], format)
					continue
				}
			}
			if markdown {
				if n := p.markdown(text); n != 0 {
					text = text[n:]
					continue
				}
			}
		}
		p.pending.WriteByte(text[0])
		text = text[1:]
	}
	p.finishLine()
	return &p
}

func formulaText(text string) (string, int) {
	if !strings.HasPrefix(text, "$$") {
		return "", 0
	}
	rest := text[2:]
	if at := strings.Index(rest, "$$"); at > 0 && !strings.ContainsAny(rest[:at], "\r\n") {
		return rest[:at], at + 4
	}
	return "", 0
}

func breakEnd(text string) int {
	switch text[0] {
	case '<', '\\', '\r', '\n':
		if at := leadingBreak.FindStringIndex(text); at != nil {
			return at[1]
		}
	}
	return 0
}

func (p *labelParser) format() textFormat {
	format := p.htmlFormat
	for _, marker := range p.md {
		format |= marker.bits
	}
	return format
}

func (p *labelParser) flush() {
	if p.pending.Len() != 0 {
		p.line = append(p.line, labelSpan{text: decodeEntities(p.pending.String()), format: p.format()})
		p.pending.Reset()
	}
}

func (p *labelParser) finishLine() {
	p.flush()
	p.lines = append(p.lines, p.line)
	p.line, p.md = nil, nil
}

func tagStyle(name string) (textFormat, bool) {
	switch name {
	case "b", "strong":
		return boldText, true
	case "i", "em", "cite", "dfn", "var":
		return italicText, true
	case "code", "kbd", "samp", "tt":
		return monoText, true
	case "u", "ins":
		return underlinedText, true
	case "s", "strike", "del":
		return struckText, true
	case "sub":
		return subText, true
	case "sup":
		return supText, true
	case "a", "abbr", "bdi", "bdo", "big", "div", "font", "img", "mark", "p", "pre", "q", "small", "span":
		return 0, true
	}
	return 0, false
}

func (p *labelParser) tag(text string) int {
	match := inlineTag.FindStringSubmatch(text)
	if match == nil {
		return 0
	}
	name := strings.ToLower(match[2])
	style, known := tagStyle(name)
	closing := match[1] != ""
	if !known || p.format()&monoText != 0 && (!closing || style != monoText) {
		return 0
	}
	p.marked = true
	if style == 0 {
		return len(match[0])
	}
	p.flush()
	index := bits.TrailingZeros16(uint16(style))
	if closing {
		if p.htmlDepth[name] > 0 {
			p.htmlDepth[name]--
			p.htmlStyles[index]--
			if p.htmlStyles[index] == 0 {
				p.htmlFormat &^= style
			}
		}
	} else if !strings.HasSuffix(strings.TrimSpace(match[0][:len(match[0])-1]), "/") {
		if p.htmlDepth == nil {
			p.htmlDepth = make(map[string]int)
		}
		p.htmlDepth[name]++
		p.htmlStyles[index]++
		p.htmlFormat |= style
	}
	return len(match[0])
}

func (p *labelParser) markdown(text string) int {
	if text[0] == '`' {
		if end := strings.IndexAny(text[1:], "`\r\n"); end >= 0 && text[end+1] == '`' {
			p.flush()
			p.line = append(p.line, labelSpan{text: decodeEntities(text[1 : end+1]), format: p.format() | monoText})
			p.marked = true
			return end + 2
		}
	}
	marker, bits := emphasisMarker(text)
	if bits == 0 {
		return 0
	}
	for i := len(p.md) - 1; i >= 0; i-- {
		if p.md[i].marker == marker {
			p.flush()
			p.md = append(p.md[:i], p.md[i+1:]...)
			return len(marker)
		}
	}
	tail := text[len(marker):]
	if tail == "" {
		return 0
	}
	prev, _ := utf8.DecodeLastRuneInString(p.pending.String())
	next, _ := utf8.DecodeRuneInString(tail)
	if unicode.IsSpace(next) || marker[0] == '_' && (unicode.IsLetter(prev) || unicode.IsDigit(prev)) {
		return 0
	}
	if stop := strings.IndexAny(tail, "\r\n"); stop >= 0 {
		tail = tail[:stop]
	}
	if strings.Index(tail, marker) <= 0 {
		return 0
	}
	p.flush()
	p.md, p.marked = append(p.md, markdownFormat{marker, bits}), true
	return len(marker)
}

func emphasisMarker(text string) (string, textFormat) {
	switch {
	case strings.HasPrefix(text, "**"), strings.HasPrefix(text, "__"):
		return text[:2], boldText
	case strings.HasPrefix(text, "~~"):
		return text[:2], struckText
	case text[0] == '*' || text[0] == '_':
		return text[:1], italicText
	}
	return "", 0
}

func (p *labelParser) icon(o Options, name, rest string, format textFormat) string {
	p.flush()
	if glyph := o.icon(name); glyph != nil {
		p.marked = true
		p.line = append(p.line, labelSpan{icon: name, format: format, glyph: glyph, atomic: true})
		return rest
	}
	p.missingIcon = true
	if strings.HasPrefix(rest, " ") {
		rest = rest[1:]
	} else if len(p.line) > 0 && (rest == "" || breakEnd(rest) > 0) {
		last := &p.line[len(p.line)-1]
		last.text = strings.TrimRightFunc(last.text, unicode.IsSpace)
	}
	return rest
}

func (o Options) measureSpan(s *labelSpan, size float64) {
	s.size = size
	if s.glyph != nil {
		if s.icon != "" {
			s.width, s.height, s.glyphWidth = size*1.25, size*1.1, size*1.1
		} else {
			scale := min(1, 1e6/max(s.glyph.Width, s.glyph.Height))
			s.width, s.height = s.glyph.Width*scale, s.glyph.Height*scale
			s.glyphWidth = s.width
		}
		return
	}
	if s.format&subText != 0 {
		s.size, s.shift = size/1.2, size*.20
	} else if s.format&supText != 0 {
		s.size, s.shift = size/1.2, -size*.35
	}
	s.width = o.measureLine(s.text, s.size, s.format)
}

func measureLabelLine(spans []labelSpan, height, size float64) labelLine {
	line := labelLine{spans: spans, height: positive(height, size*1.25)}
	for _, span := range spans {
		line.width += span.width
		if span.glyph != nil {
			line.height = max(line.height, math.Ceil(span.height+size*.25))
		}
	}
	return line
}

func (o Options) wrapSpans(spans []labelSpan, width, size float64) [][]labelSpan {
	var lines [][]labelSpan
	var line, space []labelSpan
	var used, gap float64
	appendPart := func(s labelSpan) {
		if len(line) > 0 && !s.atomic {
			previous := &line[len(line)-1]
			if !previous.atomic && previous.format == s.format {
				previous.text += s.text
				previous.width += s.width
				return
			}
		}
		line = append(line, s)
	}
	add := func(s labelSpan) {
		if len(line) > 0 && used+gap+s.width > width {
			lines = append(lines, line)
			line, used = nil, 0
		}
		if len(line) > 0 {
			for _, part := range space {
				appendPart(part)
			}
			used += gap
		}
		appendPart(s)
		used += s.width
		space, gap = nil, 0
	}
	for _, s := range spans {
		if s.atomic {
			add(s)
			continue
		}
		for text := s.text; text != ""; {
			n, whitespace := textPiece(text)
			part := s
			part.text = text[:n]
			o.measureSpan(&part, size)
			if whitespace {
				space, gap = append(space, part), gap+part.width
			} else {
				add(part)
			}
			text = text[n:]
		}
	}
	return append(lines, line)
}

func textPiece(text string) (int, bool) {
	first, n := utf8.DecodeRuneInString(text)
	blank := unicode.IsSpace(first)
	han := unicode.Is(unicode.Han, first)
	for i, r := range text[n:] {
		if unicode.IsSpace(r) != blank || han && !unicode.IsMark(r) || !han && unicode.Is(unicode.Han, r) {
			return n + i, blank
		}
	}
	return len(text), blank
}
