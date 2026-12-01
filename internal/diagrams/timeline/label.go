package timeline

import (
	"math"
	"regexp"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type label struct {
	text       string
	w, h, size float64
}

var labelBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\n`)
var labelUnit = regexp.MustCompile(`(?:&#[xX][0-9A-Fa-f]+|[&]?#\w+|&[A-Za-z][A-Za-z0-9]*);|.`)

func fitLabel(opts scene.Options, raw string, size, room float64) label {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return label{}
	}
	opts.FontSize = size
	var rows []string
	for _, part := range labelBreak.Split(raw, -1) {
		line := strings.TrimSpace(part)
		if opts.Measure(line) <= room {
			rows = append(rows, line)
			continue
		}
		rows = wrapLine(rows, line, opts, room)
	}
	b := label{text: strings.Join(rows, "\n"), size: size, h: float64(len(rows)) * lineHeight(size)}
	for _, row := range rows {
		b.w = max(b.w, min(room, opts.Measure(row)))
	}
	return b
}

func wrapLine(rows []string, text string, opts scene.Options, room float64) []string {
	var row strings.Builder
	var used float64
	space := opts.Measure(" ")
	flush := func() {
		rows = append(rows, row.String())
		row.Reset()
		used = 0
	}
	for _, word := range strings.Fields(text) {
		w := opts.Measure(word)
		if row.Len() > 0 && used+space+w > room {
			flush()
		}
		if w > room {
			// Keep each Unicode character and entity intact while cutting a long word.
			for _, unit := range labelUnit.FindAllString(word, -1) {
				uw := opts.Measure(unit)
				if row.Len() > 0 && used+uw > room {
					flush()
				}
				row.WriteString(unit)
				used += uw
			}
			continue
		}
		if row.Len() > 0 {
			row.WriteByte(' ')
			used += space
		}
		row.WriteString(word)
		used += w
	}
	if row.Len() > 0 {
		flush()
	}
	return rows
}

func longestWord(opts scene.Options, text string, ceiling float64) float64 {
	var width float64
	for _, line := range labelBreak.Split(text, -1) {
		for _, word := range strings.Fields(line) {
			width = max(width, opts.Measure(word))
			if width >= ceiling {
				return ceiling
			}
		}
	}
	return width
}

func lineHeight(size float64) float64 { return max(size, math.Round(size*1.3)) }

func (l label) draw(d *scene.Drawing, x, top, height float64, anchor string, style scene.Style) {
	if l.text != "" {
		y := top + (height-l.h)/2 + lineHeight(l.size)/2 + l.size*.35
		d.Label(x, y, l.text, l.size, anchor, style)
	}
}

func layoutOptions(o scene.Options) scene.Options {
	if o.FontSize <= 0 || math.IsNaN(o.FontSize) || math.IsInf(o.FontSize, 0) {
		o.FontSize = 16
	}
	o.FontSize = min(max(o.FontSize, 1), 128)
	if o.Padding <= 0 || math.IsNaN(o.Padding) || math.IsInf(o.Padding, 0) {
		o.Padding = 8
	}
	o.Padding = min(o.Padding, 10000)
	return o
}
