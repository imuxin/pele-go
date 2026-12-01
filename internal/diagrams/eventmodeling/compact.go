package eventmodeling

import (
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

const (
	railGap   = 8.0
	frameGap  = 28.0
	arrowRoom = 20.0
)

type railRun struct{ from, to int }

func (m model) drawDown(opts scene.Options) scene.Drawing {
	pad := opts.Padding
	small := max(1, math.Round(opts.FontSize*.875))
	dataSize := max(1, math.Round(opts.FontSize*.75))
	rails, railCount, adjacent := m.rails()
	gutter := 24 + railGap*float64(max(0, railCount-1))
	idRoom := max(36, 2.5*dataSize)
	room := max(160, math.Floor(opts.MaxWidth-2*pad))
	cardW := max(120, small+idRoom+2*boxInsetX, room-gutter)
	textRoom := cardW - 2*boxInsetX
	title := fitLabel(opts, m.title, opts.FontSize, room)
	d, y := m.startDrawing(pad, title)
	bottom := y
	var width float64
	placed := make([]placedFrame, len(m.frames))
	headings := make([]label, len(m.frames))
	payloadLabels := make(map[string]label)
	for i, f := range m.frames {
		laneRoom := textRoom
		if adjacent[i] {
			laneRoom -= arrowRoom
		}
		headings[i] = fitLabel(opts, m.lanes[f.lane].label, small, laneRoom)
		name := fitLabel(opts, f.name, small, textRoom-idRoom)
		data, ok := payloadLabels[f.data]
		if !ok {
			data = fitLiteral(opts, f.data, dataSize, textRoom, 48)
			payloadLabels[f.data] = data
		}
		p := placedFrame{
			rect: rect{x: pad, y: y + headings[i].h + laneInset, w: cardW, h: frameHeight(name, data)},
			name: name, data: data,
		}
		placed[i] = p
		bottom, y = p.bottom(), p.bottom()+frameGap
	}
	if len(placed) > 0 {
		width = cardW + gutter
	}
	for _, r := range m.relations {
		if r.source == r.target {
			continue
		}
		s, t := placed[r.source], placed[r.target]
		var points []scene.Point
		if r.target-r.source == 1 {
			x := pad + max(cardW/2, boxInsetX+headings[r.target].w+16)
			points = []scene.Point{{X: x, Y: s.bottom()}, {X: x, Y: t.y}}
		} else {
			rail := pad + cardW + 12 + railGap*float64(rails[r.target])
			from, to := s.midY()-5, t.midY()+5
			points = []scene.Point{{X: s.right(), Y: from}, {X: rail, Y: from}, {X: rail, Y: to}, {X: t.right(), Y: to}}
		}
		drawRelation(&d, m.relationID(r), points)
	}
	for i, p := range placed {
		f := m.frames[i]
		heading := headings[i]
		heading.draw(&d, pad+boxInsetX, p.y-heading.h-laneInset, heading.h, "start", scene.Style{Class: "pele-cluster-label pele-em-lane", ID: m.lanes[f.lane].label, Fill: "muted"})
		drawFrame(&d, f, p, dataSize)
	}
	if notesW, notesBottom := m.drawAnnotations(&d, opts, pad, bottom, cardW, textRoom, small); notesW > 0 {
		width, bottom = max(width, notesW), notesBottom
	}
	finishDrawing(&d, pad, width, bottom, title)
	return d
}

// Relations that skip cards share a rail only when they converge on one
// target or their vertical intervals do not overlap.
func (m model) rails() ([]int, int, []bool) {
	adjacent := make([]bool, len(m.frames))
	starts := make([]int, len(m.frames))
	for i := range starts {
		starts[i] = i
	}
	for _, r := range m.relations {
		switch {
		case r.target-r.source == 1:
			adjacent[r.target] = true
		case r.target-r.source > 1:
			starts[r.target] = min(starts[r.target], r.source)
		}
	}
	var runs []railRun
	for to, from := range starts {
		if from < to {
			runs = append(runs, railRun{from: from, to: to})
		}
	}
	slices.SortStableFunc(runs, func(a, b railRun) int { return a.from - b.from })
	railOf := make([]int, len(m.frames))
	var railEnds []int
	for _, run := range runs {
		i := 0
		for i < len(railEnds) && railEnds[i] >= run.from {
			i++
		}
		if i == len(railEnds) {
			railEnds = append(railEnds, run.to)
		} else {
			railEnds[i] = run.to
		}
		railOf[run.to] = i
	}
	return railOf, len(railEnds), adjacent
}
