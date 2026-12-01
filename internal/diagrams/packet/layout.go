package packet

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

func (m diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	font := layoutSize(opts.FontSize, 16, 512)
	pad := layoutSize(opts.Padding, 8, 2000)
	if opts.MaxWidth > 0 {
		pad = min(pad, opts.MaxWidth/4)
	}
	bitsPerRow, bitWidth := m.grid(opts.MaxWidth, pad)
	gap := min(m.gapX, bitWidth-1)
	var width, height float64
	if len(m.fields) > 0 {
		width = float64(bitsPerRow)*bitWidth - gap
	}
	titleSize := font
	opts.FontSize = font
	titleWidth := opts.Measure(m.title)
	if opts.MaxWidth > 0 && opts.MaxWidth < math.Inf(1) {
		room := max(4, opts.MaxWidth-2*pad)
		titleSize = fit(m.title, font, room, opts)
		titleWidth = min(titleWidth, room)
	}
	// Bound measurements so a custom measurer cannot overflow the drawing.
	titleWidth = min(titleWidth, 100000)
	d := scene.Drawing{Width: math.Ceil(max(1, width, titleWidth) + 2*pad), Title: m.title, Description: m.description}
	if m.accTitle != "" {
		d.Title = m.accTitle
	}

	numberSize := font * 0.625
	numberRoom := 0.0
	if m.showBits {
		numberRoom = numberSize + 4
	}
	left := (d.Width - width) / 2
	rowPitch := numberRoom + m.rowHeight + m.gapY
	for _, field := range m.fields {
		for first := field.start; first < field.end; {
			row := first / bitsPerRow
			last := min(field.end, (row+1)*bitsPerRow)
			column, count := first%bitsPerRow, last-first
			if m.descending {
				column = bitsPerRow - column - count
			}
			x := left + float64(column)*bitWidth
			y := pad + float64(row)*rowPitch + numberRoom
			w := float64(count)*bitWidth - gap
			m.drawField(&d, field.label, first, last-1, x, y, w, font, opts)
			if m.showBits {
				m.drawBits(&d, first, last-1, x, y-3, w, numberSize, opts)
			}
			height = y + m.rowHeight - pad
			first = last
		}
	}
	if m.title != "" {
		if height > 0 {
			height += 12
		}
		d.Label(d.Width/2, pad+height+titleSize, m.title, titleSize, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
		height += titleSize * (1.3*float64(lineCount(m.title)-1) + 1.25)
	}
	d.Height = math.Ceil(max(1, height) + 2*pad)
	return d, nil
}

func (m diagram) grid(maxWidth, pad float64) (int, float64) {
	bits, bitWidth := m.bitsPerRow, m.bitWidth
	if maxWidth <= 0 || math.IsNaN(maxWidth) || maxWidth >= float64(bits)*bitWidth+2*pad {
		return bits, bitWidth
	}
	room := max(1, maxWidth-2*pad)
	if len(m.fields) > 0 {
		// Keep rows byte-aligned when narrowing a diagram for a small viewport.
		minBits := min(bits, 8)
		for bits/2 >= minBits && float64(bits)*min(18, bitWidth) > room {
			bits /= 2
		}
		if m.fields[len(m.fields)-1].end > bits*maxRows {
			bits = m.bitsPerRow
		}
	}
	return bits, min(bitWidth, max(1, room/float64(bits)))
}

func (m diagram) drawField(d *scene.Drawing, label string, first, last int, x, y, width, font float64, opts scene.Options) {
	id := strconv.Itoa(first) + "-" + strconv.Itoa(last)
	style := scene.Style{Fill: m.fieldFill, Stroke: m.fieldStroke, Class: "pele-node pele-packet-field", ID: id}
	d.Rect(x, y, width, m.rowHeight, min(4, width/4, m.rowHeight/4), style)
	if label == "" {
		return
	}
	lines := float64(lineCount(label))
	lineUnits := 1.3*(lines-1) + 1
	size := min(font*0.875, m.rowHeight/lineUnits)
	size = fit(label, size, max(width/2, width-6), opts)
	baseline := y + m.rowHeight/2 + size*(0.35-0.65*(lines-1))
	d.Label(x+width/2, baseline, label, size, "middle", scene.Style{Fill: "fg", Class: "pele-packet-label"})
}

func (m diagram) drawBits(d *scene.Drawing, first, last int, x, y, width, size float64, opts scene.Options) {
	style := scene.Style{Fill: m.startColor, Class: "pele-packet-bit"}
	if first == last {
		label := strconv.Itoa(first)
		d.Label(x+width/2, y, label, fit(label, size, width, opts), "middle", style)
		return
	}
	leading, trailing := first, last
	leadColor, trailColor := m.startColor, m.endColor
	if m.descending {
		leading, trailing = trailing, leading
		leadColor, trailColor = trailColor, leadColor
	}
	left, right := strconv.Itoa(leading), strconv.Itoa(trailing)
	style.Fill = leadColor
	d.Label(x, y, left, fit(left, size, width*0.48, opts), "start", style)
	style.Fill = trailColor
	d.Label(x+width, y, right, fit(right, size, width*0.48, opts), "end", style)
}

func lineCount(text string) int {
	return 1 + strings.Count(text, "\n") + strings.Count(text, "\r") - strings.Count(text, "\r\n") + strings.Count(text, `\n`)
}

func layoutSize(n, fallback, limit float64) float64 {
	if n <= 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return max(1, min(n, limit))
}

func fit(text string, size, width float64, opts scene.Options) float64 {
	opts.FontSize = size
	if measured := opts.Measure(text); measured > width {
		size *= width / measured
	}
	return max(0.01, size)
}
