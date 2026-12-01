package kanban

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	columnGap = 12
	columnPad = 8
	cardGap   = 8
	cardPad   = 10
	metaGap   = 4
	iconGap   = 5
)

type columnLayout struct {
	title                  textBlock
	tasks                  []cardLayout
	bodyHeight, countWidth float64
}

type cardLayout struct {
	label, ticket, assigned textBlock
	metaHeight, height      float64
}

func (b *board) Layout(opts scene.Options) (scene.Drawing, error) {
	font, pad := opts.FontSize, opts.Padding
	if font <= 0 || math.IsNaN(font) || math.IsInf(font, 0) {
		font = 16
	}
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	opts.FontSize, pad = min(font, 256), min(pad, 2000)
	room := 0.0
	if opts.MaxWidth > 0 && !math.IsInf(opts.MaxWidth, 0) {
		room = max(80, opts.MaxWidth-2*pad)
	}
	cardOpts := opts
	cardOpts.FontSize = opts.FontSize * .875
	columns, columnW := b.boardWidth(room, b.labelWidth(opts, cardOpts))
	cardW := columnW - 2*columnPad
	boardW := 0.0
	if len(b.columns) > 0 {
		boardW = float64(columns)*(columnW+columnGap) - columnGap
	}
	titleWidth := 480.0
	if room > 0 {
		titleWidth = min(titleWidth, room)
	}
	title := fitLiteralText(opts, b.title, titleWidth)
	width := max(boardW, title.width)
	d := scene.Drawing{Title: b.title, Width: math.Ceil(width + 2*pad)}
	y := pad
	if title.text != "" {
		title.draw(&d, d.Width/2, y, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
		y += title.height + 12
	}
	layouts, headerH := b.measureColumns(opts, cardOpts, cardW)
	for start := 0; start < len(layouts); start += columns {
		if start > 0 {
			y += columnGap
		}
		end := min(start+columns, len(layouts))
		bodyH := float64(cardGap)
		for _, c := range layouts[start:end] {
			bodyH = max(bodyH, c.bodyHeight)
		}
		for index := start; index < end; index++ {
			x := pad + (width-boardW)/2 + float64(index-start)*(columnW+columnGap)
			b.drawColumn(&d, index, layouts[index], x, y, columnW, headerH, bodyH, cardOpts)
		}
		y += headerH + bodyH
	}
	d.Height = math.Ceil(y + pad)
	return d, nil
}

func (b *board) boardWidth(room, widestAtom float64) (perRow int, width float64) {
	columns := max(1, len(b.columns))
	width = max(b.columnWidth, widestAtom)
	if room <= 0 || float64(columns)*(width+columnGap)-columnGap <= room {
		return columns, width
	}
	perRow = max(1, int((room+columnGap)/(width+columnGap)))
	return perRow, max(widestAtom, min(2*width, (room+columnGap)/float64(perRow)-columnGap))
}

func (b *board) labelWidth(opts, cardOpts scene.Options) float64 {
	var widest float64
	hold := func(text string, opts scene.Options, reserved float64) {
		if !strings.Contains(text, "$$") {
			return
		}
		if label, ok := opts.LayoutText(text, 0, 0, true); ok && label.AtomWidth > 0 {
			widest = max(widest, label.AtomWidth+reserved)
		}
	}
	for _, col := range b.columns {
		count := cardOpts.Measure(strconv.Itoa(len(col.tasks)))
		hold(col.label, opts, 2*columnPad+count+14+iconSpace(col.card, cardOpts))
		for _, item := range col.tasks {
			const padding = 2 * (columnPad + cardPad)
			hold(item.label, cardOpts, padding+iconSpace(item, cardOpts))
			hold(item.ticket, cardOpts, padding)
			hold(item.assigned, cardOpts, padding)
		}
	}
	return widest
}

func (b *board) measureColumns(opts, cardOpts scene.Options, cardW float64) ([]columnLayout, float64) {
	layouts := make([]columnLayout, len(b.columns))
	headerH := opts.FontSize * 1.4
	textWidth := cardW - 2*cardPad
	for i, col := range b.columns {
		count := strconv.Itoa(len(col.tasks))
		layout := &layouts[i]
		layout.countWidth = min(cardOpts.Measure(count), cardW/2)
		reserved := layout.countWidth + 14 + iconSpace(col.card, cardOpts)
		layout.title = fitText(opts, col.label, max(12, cardW-reserved))
		headerH = max(headerH, layout.title.height)
		for _, item := range col.tasks {
			label := fitText(cardOpts, item.label, max(12, textWidth-iconSpace(item, cardOpts)))
			ticket := fitText(cardOpts, item.ticket, textWidth)
			assigned := fitText(cardOpts, item.assigned, textWidth)
			metaH := max(ticket.height, assigned.height)
			if ticket.text != "" && assigned.text != "" && ticket.width+assigned.width+8 > textWidth {
				metaH = ticket.height + assigned.height
			}
			h := 2*cardPad + max(label.height, cardOpts.FontSize*1.4)
			if metaH > 0 {
				h += metaGap + metaH
			}
			layout.tasks = append(layout.tasks, cardLayout{label: label, ticket: ticket, assigned: assigned, metaHeight: metaH, height: h})
			layout.bodyHeight += h + cardGap
		}
	}
	return layouts, headerH + 2*columnPad
}

func (b *board) drawColumn(d *scene.Drawing, index int, layout columnLayout, x, y, w, headerH, bodyH float64, opts scene.Options) {
	small := opts.FontSize
	col := b.columns[index]
	columnClass := withClasses("pele-cluster pele-column", col.classes)
	d.Rect(x, y, w, headerH+bodyH, 6, scene.Style{Fill: "surface", Stroke: "border", Width: 1, Class: columnClass, ID: col.id})
	layout.title.draw(d, x+columnPad+4, y+columnPad, "start", scene.Style{Fill: "fg", Class: "pele-cluster-label"})
	d.Label(x+w-columnPad-4, y+columnPad+small, strconv.Itoa(len(col.tasks)), small, "end", scene.Style{Fill: "muted", Class: "pele-count"})
	iconX := x + w - columnPad - 4 - layout.countWidth - iconGap - small
	if col.icon != "none" {
		opts.DrawIcon(d, col.icon, iconX, y+columnPad+small*.15, small, small, scene.Style{Fill: "accent"})
	}
	top := y + headerH
	for i, item := range col.tasks {
		b.drawCard(d, item, layout.tasks[i], x+columnPad, top, w-2*columnPad, opts)
		top += layout.tasks[i].height + cardGap
	}
}

func (b *board) drawCard(d *scene.Drawing, item card, layout cardLayout, x, y, w float64, opts scene.Options) {
	size := opts.FontSize
	class := "pele-node pele-card"
	stroke, weight := priorityMark(item.priority)
	if item.priority != "" && (weight > 0 || item.priority == "medium") {
		class += " pele-priority-" + strings.ReplaceAll(item.priority, " ", "-")
	}
	d.Rect(x, y, w, layout.height, 5, scene.Style{Fill: "bg", Stroke: "border", Width: 1, Class: withClasses(class, item.classes), ID: item.id})
	if weight > 0 {
		d.Polyline([]scene.Point{{X: x + 3, Y: y + 5}, {X: x + 3, Y: y + layout.height - 5}},
			scene.Style{Stroke: stroke, Width: weight, Class: "pele-priority"})
	}
	layout.label.draw(d, x+cardPad, y+cardPad, "start", scene.Style{Fill: "fg", Class: "pele-label"})
	if item.icon != "none" {
		opts.DrawIcon(d, item.icon, x+w-cardPad-size, y+cardPad+size*.15, size, size, scene.Style{Fill: "accent"})
	}
	bottom := y + layout.height - cardPad
	if layout.ticket.text != "" {
		style := scene.Style{Fill: "muted", Class: "pele-ticket"}
		if b.ticketURL != "" {
			style.Href = opts.Resources.Link(strings.Replace(b.ticketURL, "#TICKET#", item.ticket, 1))
			if style.Href != "" {
				style.Fill, style.ID, style.Target = "accent", item.id, "_blank"
			}
		}
		layout.ticket.draw(d, x+cardPad, bottom-layout.metaHeight, "start", style)
	}
	layout.assigned.draw(d, x+w-cardPad, bottom-layout.assigned.height, "end", scene.Style{Fill: "muted", Class: "pele-assigned"})
}

func priorityMark(priority string) (stroke string, width float64) {
	switch priority {
	case "very high":
		return "critical", 4
	case "high":
		return "critical", 2.4
	case "low":
		return "muted", 2.4
	case "very low":
		return "muted", 4
	}
	return "", 0
}

func withClasses(base, classes string) string {
	if classes != "" {
		return base + " " + classes
	}
	return base
}

func iconSpace(item card, opts scene.Options) float64 {
	if item.icon != "none" && opts.HasIcon(item.icon) {
		return opts.FontSize + iconGap
	}
	return 0
}

type textBlock struct {
	text                string
	width, height, size float64
	rich                *scene.TextLayout
}

func (t textBlock) draw(d *scene.Drawing, x, top float64, anchor string, style scene.Style) {
	if t.rich != nil {
		t.rich.Draw(d, x, top, anchor, style)
	} else if t.text != "" {
		d.Label(x, top+t.size, t.text, t.size, anchor, style)
	}
}

var lineBreak = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?|\n`)
var labelAtom = regexp.MustCompile(`(?:&#[xX][0-9A-Fa-f]+|[&]?#(?:[0-9]+|[A-Za-z][A-Za-z0-9]*)|&[A-Za-z][A-Za-z0-9]*);|.\p{M}*`)

func fitText(opts scene.Options, text string, width float64) textBlock {
	if rich, ok := opts.LayoutText(text, width, max(opts.FontSize, math.Round(opts.FontSize*1.3)), true); ok {
		return textBlock{text: text, width: rich.Width, height: rich.Height, size: opts.FontSize, rich: &rich}
	} else {
		text = rich.PlainText(text)
	}
	return fitLiteralText(opts, text, width)
}

func fitLiteralText(opts scene.Options, text string, width float64) textBlock {
	if text == "" {
		return textBlock{}
	}
	var lines []string
	for _, line := range lineBreak.Split(text, -1) {
		if opts.Measure(line) <= width || strings.TrimSpace(line) == "" {
			lines = append(lines, line)
			continue
		}
		var current string
		for word := range strings.FieldsSeq(line) {
			if current != "" {
				if next := current + " " + word; opts.Measure(next) <= width {
					current = next
					continue
				}
				lines = append(lines, current)
			}
			if opts.Measure(word) > width {
				var pieces []string
				pieces, word = splitWord(opts, word, width)
				lines = append(lines, pieces...)
			}
			current = word
		}
		lines = append(lines, current)
	}
	label := strings.Join(lines, "\n")
	lineHeight := max(opts.FontSize, math.Round(opts.FontSize*1.3))
	return textBlock{text: label, width: min(opts.Measure(label), 1e6), height: lineHeight * float64(len(lines)), size: opts.FontSize}
}

func splitWord(opts scene.Options, word string, width float64) ([]string, string) {
	var lines []string
	var used float64
	start := 0
	for _, next := range labelAtom.FindAllStringIndex(word, -1) {
		w := opts.Measure(word[next[0]:next[1]])
		if next[0] > start && used+w > width {
			lines = append(lines, word[start:next[0]])
			start, used = next[0], 0
		}
		used += w
	}
	return lines, word[start:]
}
