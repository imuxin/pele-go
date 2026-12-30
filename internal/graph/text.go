package graph

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/scene"
)

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)

type textBlock struct {
	lines          []string
	rich           *scene.TextLayout
	literal, boxed bool
	w, h, size     float64
}

func (l *layout) text(value string, size, preferredWidth float64) textBlock {
	return l.label(value, size, preferredWidth, false)
}

func (l *layout) label(value string, size, preferredWidth float64, literal bool) textBlock {
	if strings.TrimSpace(value) == "" {
		return textBlock{}
	}
	lineHeight := size * 1.25
	if l.style != 0 {
		lineHeight = size * 1.3
	}
	limit := preferredWidth
	if positive(l.wrapWidth) {
		limit = l.wrapWidth
	}
	if l.opts.MaxWidth > 0 {
		limit = min(limit, max(32, l.opts.MaxWidth-2*l.opts.Padding-34))
	}
	if !literal {
		opts := l.opts
		opts.FontSize = size
		if label, ok := opts.LayoutText(value, limit, lineHeight, l.markdown); ok {
			return textBlock{rich: &label, w: label.Width, h: label.Height, size: size}
		} else {
			value = label.PlainText(value)
		}
	}
	measure := func(s string) float64 { return l.measure(s, size) }
	lines := labelBreak.Split(value, -1)
	if literal {
		opts := l.opts
		opts.FontSize = size
		measure, lines = opts.MeasureLiteral, strings.Split(value, "\n")
	}
	block := textBlock{size: size, literal: literal}
	for _, line := range lines {
		block.lines = wrapLine(block.lines, line, limit, measure)
	}
	for _, line := range block.lines {
		block.w = max(block.w, measure(line))
	}
	block.h = lineHeight * float64(len(block.lines))
	return block
}

func (l *layout) measure(s string, size float64) float64 {
	opts := l.opts
	opts.FontSize = size
	return opts.Measure(s)
}

func wrapLine(lines []string, line string, limit float64, measure func(string) float64) []string {
	if measure(line) <= limit {
		return append(lines, line)
	}
	runes := []rune(line)
	for len(runes) > 0 {
		// Find a fitting prefix without repeatedly measuring the entire suffix
		// of a long word. Even a single over-wide rune needs its own line.
		lo, hi := 0, min(16, len(runes))
		for measure(string(runes[:hi])) <= limit {
			lo = hi
			if hi == len(runes) {
				return append(lines, string(runes))
			}
			hi = min(hi*2, len(runes))
		}
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if measure(string(runes[:mid])) <= limit {
				lo = mid
			} else {
				hi = mid
			}
		}
		cut := max(1, lo)
		for i := min(cut, len(runes)-1); i > 0; i-- {
			if unicode.IsSpace(runes[i]) {
				cut = i
				break
			}
		}
		lines = append(lines, strings.TrimRightFunc(string(runes[:cut]), unicode.IsSpace))
		runes = runes[cut:]
		for len(runes) > 0 && unicode.IsSpace(runes[0]) {
			runes = runes[1:]
		}
	}
	return lines
}

// draw places a block by the top of its line boxes. The scene accepts a baseline.
func (b textBlock) draw(d *scene.Drawing, x, y float64, anchor string, style scene.Style) {
	if b.rich != nil {
		b.rich.Draw(d, x, y, anchor, style)
		return
	}
	draw := d.Label
	if b.literal {
		draw = d.LiteralLabel
	}
	if len(b.lines) == 0 {
		return
	}
	lineHeight := b.h / float64(len(b.lines))
	for i, line := range b.lines {
		if line != "" {
			draw(x, y+b.size+lineHeight*float64(i), line, b.size, anchor, style)
		}
	}
}
