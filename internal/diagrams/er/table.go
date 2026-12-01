package er

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const columnGap = 8.0

type attributeTable struct {
	rows    map[string]attributeRow
	columns [4]float64
	width   float64
	rich    bool
}

func (m diagram) measureTables(opts scene.Options) (map[string]attributeTable, scene.Options) {
	tables := make(map[string]attributeTable)
	rowWidths := make(map[string]float64)
	// Compartments use the graph's label width and may be narrower on a small canvas.
	limit := 200.0
	if opts.MaxWidth > 0 && !math.IsInf(opts.MaxWidth, 0) {
		padding := opts.Padding
		if padding <= 0 || math.IsNaN(padding) || math.IsInf(padding, 0) {
			padding = 12
		}
		limit = min(limit, max(32, opts.MaxWidth-2*padding-34))
	}
	for key, view := range m.appearance {
		if len(view.rows) == 0 {
			continue
		}
		table := measureTable(view.rows, opts)
		tables[key] = table
		if !table.rich && table.width <= limit {
			for row := range table.rows {
				rowWidths[row] = max(rowWidths[row], table.width)
			}
		}
	}
	if len(tables) == 0 {
		return tables, opts
	}
	measure := opts.Measurer
	opts.Measurer = func(text string, size float64) float64 {
		if width, ok := rowWidths[text]; ok {
			return width
		}
		if strings.ContainsRune(text, '\t') {
			spaced := strings.ReplaceAll(text, "\t", " ")
			return (scene.Options{Measurer: measure, FontSize: size}).Measure(spaced)
		}
		if measure != nil {
			return measure(text, size)
		}
		return -1
	}
	return tables, opts
}

func measureTable(rows []attributeRow, opts scene.Options) attributeTable {
	table := attributeTable{rows: make(map[string]attributeRow, len(rows))}
	var widths [4]float64
	for _, row := range rows {
		table.rows[row.label()] = row
		for i, cell := range row {
			if _, marked := opts.LayoutText(cell, 0, 0, true); marked {
				table.rich = true
			}
			widths[i] = max(widths[i], opts.Measure(cell))
		}
	}
	for i, width := range widths {
		if width == 0 {
			continue
		}
		if table.width > 0 {
			table.width += columnGap
		}
		table.columns[i] = table.width
		table.width += width
	}
	return table
}

func (t attributeTable) appendCells(elements []scene.Element, label, box scene.Element) []scene.Element {
	label.Style.Class += " pele-er-attribute"
	innerWidth := box.W - 2*(label.X-box.X)
	row, complete := t.rows[label.Text]
	if t.rich || !complete || t.width > innerWidth+1e-6 {
		label.Text = strings.ReplaceAll(label.Text, "\t", " ")
		return append(elements, label)
	}
	classes := [...]string{"pele-er-type", "pele-er-name", "pele-er-keys", "pele-er-comment"}
	for i, text := range row {
		if text == "" {
			continue
		}
		cell := label
		cell.X += t.columns[i]
		cell.Text = text
		cell.Style.Class += " " + classes[i]
		elements = append(elements, cell)
	}
	return elements
}
