package sequence

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/scene"
)

var captionBreak = regexp.MustCompile("(?i)<br[\\s\\p{Zs}]*/?>|\\\\n|\\r\\n?|\\n")

type measuredLabel struct {
	text                string
	width, height, size float64
	rich                *scene.TextLayout
}

func measureLiteralLabel(text string, opts scene.Options, room float64) measuredLabel {
	if text == "" {
		return measuredLabel{}
	}
	lines := captionBreak.Split(text, -1)
	var fitted []string
	for _, line := range lines {
		if opts.Measure(line) <= room {
			fitted = append(fitted, line)
		} else {
			fitted = appendWrapped(fitted, line, opts, room)
		}
	}
	size := opts.FontSize
	text = strings.Join(fitted, "\n")
	return measuredLabel{text: text, width: opts.Measure(text), height: max(1, math.Round(size*1.3)) * float64(len(fitted)), size: size}
}

func measureLabel(text string, opts scene.Options, room float64) measuredLabel {
	if layout, ok := opts.LayoutText(text, room, max(1, math.Round(opts.FontSize*1.3)), false); ok {
		return measuredLabel{text: text, width: layout.Width, height: layout.Height, size: opts.FontSize, rich: &layout}
	} else {
		text = layout.PlainText(text)
	}
	return measureLiteralLabel(text, opts, room)
}

func appendWrapped(lines []string, line string, opts scene.Options, room float64) []string {
	var current string
	for _, word := range strings.Fields(line) {
		if current != "" {
			candidate := current + " " + word
			if opts.Measure(candidate) <= room {
				current = candidate
				continue
			}
			lines = append(lines, current)
		}
		current = word
		if opts.Measure(word) > room {
			lines, current = breakWord(lines, word, opts, room)
		}
	}
	return append(lines, current)
}

func breakWord(lines []string, word string, opts scene.Options, room float64) ([]string, string) {
	// An encoded entity and a base character with combining marks stay atomic.
	ends := []int{0}
	for i := 0; i < len(word); {
		n := entityLength(word[i:])
		if n == 0 {
			_, n = utf8.DecodeRuneInString(word[i:])
		}
		i += n
		for i < len(word) {
			r, size := utf8.DecodeRuneInString(word[i:])
			if !unicode.IsMark(r) {
				break
			}
			i += size
		}
		ends = append(ends, i)
	}
	last := len(ends) - 1
	start := 0
	for start < last {
		good, end := start+1, start+1
		for step := 2; end < last; step *= 2 {
			end = min(last, start+step)
			if opts.Measure(word[ends[start]:ends[end]]) > room {
				end = good + sort.Search(end-good, func(i int) bool {
					return opts.Measure(word[ends[start]:ends[good+i+1]]) > room
				})
				break
			}
			good = end
		}
		piece := word[ends[start]:ends[end]]
		if end == last {
			return lines, piece
		}
		lines = append(lines, piece)
		start = end
	}
	return lines, ""
}

func (l measuredLabel) draw(d *scene.Drawing, x, top float64, anchor string, style scene.Style) {
	if l.rich != nil {
		l.rich.Draw(d, x, top, anchor, style)
	} else if l.text != "" {
		d.Label(x, top+l.size, l.text, l.size, anchor, style)
	}
}
