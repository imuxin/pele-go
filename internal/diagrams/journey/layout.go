package journey

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/scene"
)

const (
	cardInset   = 10.0
	cardInsetY  = 8.0
	cardGap     = 12.0
	bandInset   = 6.0
	gutter      = 24.0
	levelHeight = 26.0
	faceRadius  = 11.0
	dotRadius   = 5.0
)

type stage struct {
	name       string
	start, end int
}

type legendEntry struct {
	label   label
	color   string
	x, y, h float64
}

func (m journey) Layout(opts scene.Options) (scene.Drawing, error) {
	opts = layoutOptions(opts)
	names, colors := m.actors()
	stages := m.stages()
	d := m.drawAcross(opts, stages, names, colors)
	if opts.MaxWidth > 0 && opts.MaxWidth < 640 && d.Width > opts.MaxWidth {
		if down := m.drawDown(opts, stages, colors); down.Width < d.Width {
			d = down
		}
	}
	return d, nil
}

func (m journey) stages() []stage {
	var stages []stage
	for start := 0; start < len(m.tasks); {
		name := m.tasks[start].section
		end := start + 1
		for end < len(m.tasks) && m.tasks[end].section == name {
			end++
		}
		stages = append(stages, stage{name: name, start: start, end: end})
		start = end
	}
	return stages
}

func (m journey) actors() ([]string, map[string]string) {
	var names []string
	colors := make(map[string]string)
	for _, t := range m.tasks {
		for _, name := range t.people {
			if _, seen := colors[name]; name != "" && !seen {
				names = append(names, name)
				colors[name] = ""
			}
		}
	}
	slices.SortFunc(names, compareActors)
	for i, name := range names {
		colors[name] = "series-" + strconv.Itoa(i%8+1)
	}
	return names, colors
}

func compareActors(a, b string) int {
	// Supplementary characters start with a high surrogate in Mermaid's
	// UTF-16 order, before the last block of BMP characters.
	order := func(r rune) rune {
		if r >= 0xe000 && r <= 0xffff {
			return r + 0x110000
		}
		return r
	}
	for a != "" && b != "" {
		x, nx := utf8.DecodeRuneInString(a)
		y, ny := utf8.DecodeRuneInString(b)
		if x != y {
			return int(order(x) - order(y))
		}
		a, b = a[nx:], b[ny:]
	}
	return len(a) - len(b)
}

func (m journey) drawAcross(opts scene.Options, stages []stage, names []string, colors map[string]string) scene.Drawing {
	pad := opts.Padding
	small := max(1, math.Round(opts.FontSize*.875))
	textOpts := opts
	textOpts.FontSize = small
	textWidth := 124.0
	for _, t := range m.tasks {
		textWidth = max(textWidth, longestWord(textOpts, t.text, 200))
		if textWidth >= 200 {
			break
		}
	}
	cardW := math.Ceil(textWidth) + 2*cardInset
	pitch := cardW + cardGap
	plotW := max(0, float64(len(m.tasks))*pitch-cardGap)
	legend, legendW, legendH := placeLegend(opts, names, colors, small, max(plotW, 240))
	bodyW := 0.0
	if len(m.tasks) > 0 {
		bodyW = max(gutter+plotW, legendW)
	}
	title := fitLabel(opts, m.title, opts.FontSize, max(bodyW, 320))
	d, top := m.startDrawing(pad, bodyW, title)
	if len(m.tasks) == 0 {
		d.Height = math.Ceil(top + pad)
		return d
	}
	left := (d.Width-plotW-gutter)/2 + gutter
	bands := make([]label, len(stages))
	var bandH float64
	for i, stage := range stages {
		w := float64(stage.end-stage.start)*pitch - cardGap
		bands[i] = fitLabel(opts, stage.name, small, w-2*cardInset)
		if bands[i].h > 0 {
			bandH = max(bandH, bands[i].h+2*bandInset)
		}
	}
	cardsY := top
	if bandH > 0 {
		cardsY += bandH + bandInset
	}
	labels := make([]label, len(m.tasks))
	textH := lineHeight(small)
	for i, t := range m.tasks {
		labels[i] = fitLabel(opts, t.text, small, textWidth)
		textH = max(textH, labels[i].h)
	}
	cardH := textH + 2*cardInsetY
	if len(names) > 0 {
		cardH += 2*dotRadius + 6
	}
	chartTop := cardsY + cardH + faceRadius + 16
	chartBottom := chartTop + 4*levelHeight
	drawScale(&d, left, left+plotW, chartTop, max(1, math.Round(opts.FontSize*.75)))
	scores := make([]scene.Point, len(m.tasks))
	for i, t := range m.tasks {
		x := left + float64(i)*pitch + cardW/2
		y := chartTop + (5-scoreLevel(t.score))*levelHeight
		scores[i] = scene.Point{X: x, Y: y}
		d.Polyline([]scene.Point{{X: x, Y: cardsY + cardH}, {X: x, Y: y - faceRadius}}, scene.Style{Class: "pele-stems", Stroke: "border", Dash: []float64{2, 3}})
	}
	if len(scores) > 1 {
		d.Polyline(scores, scene.Style{Class: "pele-edge", Stroke: "line"})
	}
	for i, s := range stages {
		if bands[i].h > 0 {
			x := left + float64(s.start)*pitch
			w := float64(s.end-s.start)*pitch - cardGap
			drawStage(&d, bands[i], s.name, x, top, w, bandH)
		}
		for j := s.start; j < s.end; j++ {
			x := left + float64(j)*pitch
			t := m.tasks[j]
			d.Rect(x, cardsY, cardW, cardH, 5, scene.Style{Class: "pele-node pele-task", ID: strings.TrimSpace(t.text), Fill: "surface", Stroke: "border"})
			labels[j].draw(&d, x+cardW/2, cardsY+cardInsetY, textH, "middle", scene.Style{Class: "pele-task-label"})
			drawPeople(&d, t.people, colors, x+cardW/2, cardsY+cardH-cardInsetY-dotRadius, cardW)
			drawFace(&d, scores[j].X, scores[j].Y, t.score)
		}
	}
	bottom := chartBottom + faceRadius
	if len(legend) > 0 {
		x, y := (d.Width-legendW)/2, bottom+16
		for _, entry := range legend {
			d.Ellipse(x+entry.x+dotRadius, y+entry.y+entry.h/2, dotRadius, dotRadius, scene.Style{Class: "pele-legend-item", Fill: entry.color, Stroke: "none"})
			entry.label.draw(&d, x+entry.x+2*dotRadius+6, y+entry.y, entry.h, "start", scene.Style{Class: "pele-legend-label"})
		}
		bottom = y + legendH
	}
	d.Height = math.Ceil(bottom + pad)
	return d
}

func placeLegend(opts scene.Options, names []string, colors map[string]string, size, room float64) ([]legendEntry, float64, float64) {
	entries := make([]legendEntry, 0, len(names))
	var x, y, rowH, width float64
	for _, name := range names {
		text := fitLabel(opts, name, size, room-2*dotRadius-6)
		w := text.w + 2*dotRadius + 6
		if x > 0 && x+w > room {
			x, y, rowH = 0, y+rowH+4, 0
		}
		h := max(2*dotRadius, text.h)
		entries = append(entries, legendEntry{label: text, color: colors[name], x: x, y: y, h: h})
		width = max(width, x+w)
		rowH = max(rowH, h)
		x += w + 20
	}
	return entries, width, y + rowH
}

func (m journey) drawDown(opts scene.Options, stages []stage, colors map[string]string) scene.Drawing {
	pad := opts.Padding
	room := max(140, opts.FontSize+72, math.Floor(opts.MaxWidth-2*pad))
	small := max(1, math.Round(opts.FontSize*.875))
	title := fitLabel(opts, m.title, opts.FontSize, room)
	d, y := m.startDrawing(pad, room, title)
	const stepGap = 16.0
	for _, s := range stages {
		if heading := fitLabel(opts, s.name, opts.FontSize, room-2*cardInset); heading.h > 0 {
			h := heading.h + 2*bandInset
			drawStage(&d, heading, s.name, pad, y, room, h)
			y += h + bandInset
		}
		for i := s.start; i < s.end; i++ {
			t := m.tasks[i]
			name := fitLabel(opts, t.text, small, room-72)
			textH := max(name.h, 2*faceRadius+lineHeight(small)+3)
			h := 2*cardInsetY + textH
			var people []legendEntry
			for _, person := range t.people {
				if color, ok := colors[person]; ok {
					text := fitLabel(opts, person, small, room-44)
					ph := max(2*dotRadius, text.h)
					people = append(people, legendEntry{label: text, color: color, h: ph, y: h - cardInsetY + 4})
					h += ph + 4
				}
			}
			d.Rect(pad, y, room, h, 5, scene.Style{Class: "pele-node pele-journey-step", ID: strconv.Itoa(i), Fill: "surface", Stroke: "border"})
			name.draw(&d, pad+cardInset, y+cardInsetY, name.h, "start", scene.Style{Class: "pele-task-label"})
			x := pad + room - 28
			drawFace(&d, x, y+cardInsetY+faceRadius, t.score)
			value := math.Round(scoreLevel(t.score)*100) / 100
			d.Label(x, y+cardInsetY+2*faceRadius+small+2, strconv.FormatFloat(value, 'f', -1, 64), small, "middle", scene.Style{Class: "pele-journey-score"})
			for _, person := range people {
				d.Ellipse(pad+16, y+person.y+person.h/2, dotRadius, dotRadius, scene.Style{Class: "pele-actor", Fill: person.color, Stroke: "none"})
				person.label.draw(&d, pad+28, y+person.y, person.h, "start", scene.Style{Class: "pele-journey-actor"})
			}
			y += h
			if i+1 < len(m.tasks) {
				mid := pad + room/2
				d.Polyline([]scene.Point{{X: mid, Y: y}, {X: mid, Y: y + stepGap}}, scene.Style{Class: "pele-edge", Stroke: "line"})
				y += stepGap
			}
		}
	}
	d.Height = math.Ceil(y + pad)
	return d
}

func (m journey) startDrawing(pad, bodyW float64, title label) (scene.Drawing, float64) {
	d := scene.Drawing{Title: m.accTitle, Description: m.description, Width: math.Ceil(max(bodyW, title.w) + 2*pad)}
	if d.Title == "" {
		d.Title = m.title
	}
	y := pad
	if title.h > 0 {
		title.draw(&d, d.Width/2, y, title.h, "middle", scene.Style{Class: "pele-title"})
		y += title.h + 16
	}
	return d, y
}

func drawStage(d *scene.Drawing, text label, name string, x, y, w, h float64) {
	d.Rect(x, y, w, h, 5, scene.Style{Class: "pele-cluster pele-section", ID: strings.TrimSpace(name), Fill: "surface-alt", Stroke: "none"})
	text.draw(d, x+w/2, y, h, "middle", scene.Style{Class: "pele-cluster-label"})
}

func scoreLevel(score float64) float64 {
	if math.IsNaN(score) {
		return 3
	}
	return min(5, max(1, score))
}

func drawScale(d *scene.Drawing, left, right, top, size float64) {
	for score := 5; score >= 1; score-- {
		y := top + float64(5-score)*levelHeight
		d.Polyline([]scene.Point{{X: left - 6, Y: y}, {X: right, Y: y}}, scene.Style{Class: "pele-grid", Stroke: "surface-alt"})
		d.Label(left-12, y+size*.35, strconv.Itoa(score), size, "end", scene.Style{Class: "pele-scale", Fill: "muted"})
	}
}

func drawFace(d *scene.Drawing, x, y, score float64) {
	mood, end, middle := "neutral", 4.5, 4.5
	switch {
	case score > 3:
		mood, end, middle = "happy", 2, 5.5
	case score < 3:
		mood, end, middle = "sad", 6.5, 3
	}
	d.Ellipse(x, y, faceRadius, faceRadius, scene.Style{Class: "pele-face pele-face-" + mood, Fill: "bg", Stroke: "line"})
	for _, dx := range []float64{-3.6, 3.6} {
		d.Ellipse(x+dx, y-2.8, 1.3, 1.3, scene.Style{Class: "pele-eye", Fill: "line", Stroke: "none"})
	}
	d.Polyline([]scene.Point{{X: x - 5, Y: y + end}, {X: x - 2.5, Y: y + (end+middle)/2}, {X: x, Y: y + middle}, {X: x + 2.5, Y: y + (end+middle)/2}, {X: x + 5, Y: y + end}}, scene.Style{Class: "pele-mouth", Stroke: "line"})
}

func drawPeople(d *scene.Drawing, people []string, colors map[string]string, x, y, w float64) {
	var count int
	for _, person := range people {
		if person != "" {
			count++
		}
	}
	step := min(13, (w-2*cardInset-2*dotRadius)/float64(max(count-1, 1)))
	x -= float64(count-1) * step / 2
	for _, person := range people {
		if color, ok := colors[person]; ok {
			d.Ellipse(x, y, dotRadius, dotRadius, scene.Style{Class: "pele-actor", ID: person, Fill: color, Stroke: "surface"})
			x += step
		}
	}
}
