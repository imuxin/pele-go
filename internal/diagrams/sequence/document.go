package sequence

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

// Reserve vertical space between events in one place. Labels, branch
// captions and participant creation add their measured height separately.
func (l *layout) eventGap(index int, e event) float64 {
	s := l.model.settings
	if !s.document {
		switch e.kind {
		case messageEvent:
			return s.messageGap
		case noteEvent, openEvent, branchEvent:
			return 10
		case closeEvent:
			return 12
		}
		return 0
	}
	var previous *event
	if index > 0 {
		previous = &l.model.events[index-1]
	}
	switch e.kind {
	case noteEvent:
		if previous != nil && previous.kind == noteEvent {
			return 4
		}
		return 8
	case openEvent:
		if previous != nil && previous.kind == messageEvent {
			return 28
		}
		return 12
	case branchEvent:
		return 22
	case closeEvent:
		return 20
	case messageEvent:
		// A self call has its label alongside the loop instead of above it.
		if e.from == e.to {
			if previous == nil {
				return 20
			}
			return s.messageGap + 18
		}
		if previous == nil {
			return 2
		}
		switch previous.kind {
		case openEvent, closeEvent:
			return 2
		case noteEvent, branchEvent:
			return 6
		case messageEvent:
			if previous.from == previous.to {
				return s.messageGap + 10
			}
		}
		return s.messageGap
	}
	return 0
}

func (l *layout) dashes() []float64 {
	if l.model.settings.document {
		return []float64{6, 4}
	}
	return []float64{4, 4}
}

func (l *layout) guide(class string, width float64) scene.Style {
	ink := "border"
	if l.model.settings.document {
		ink, width = "line", .8
	}
	return scene.Style{Class: class, Fill: "none", Stroke: ink, Width: width, Dash: l.dashes()}
}

// Keep the folded corner inside the note so it cannot expand the drawing.
func (p *timeline) documentNote(index int, row eventLayout) {
	left, right := row.span.left, row.span.right
	top := p.y
	height := max(23, row.label.height+8)
	bottom := top + height
	fold := min(6, row.span.width()/2)
	id := eventID(index)
	p.foreground.Polygon([]scene.Point{{X: left, Y: top}, {X: right - fold, Y: top}, {X: right, Y: top + fold}, {X: right, Y: bottom}, {X: left, Y: bottom}},
		scene.Style{Fill: "bg", Stroke: "border", Width: 1, Class: "pele-note", ID: id})
	p.foreground.Polygon([]scene.Point{{X: right - fold, Y: top}, {X: right, Y: top + fold}, {X: right - fold, Y: top + fold}},
		scene.Style{Fill: "border", Stroke: "none", Class: "pele-note-fold"})
	row.label.draw(&p.foreground, row.span.center(), top+(height-row.label.height)/2, "middle", scene.Style{Fill: "muted", Class: "pele-note-label", ID: id + "-label"})
	p.y = bottom
}

// The host measures regular text. Reserve the additional advance of a
// bold caption, independently of wider branch labels in the same frame.
func (row eventLayout) documentTabWidth() float64 {
	return math.Ceil(row.tabLabel.width*1.06) + 16
}

func (p *timeline) documentTab(row eventLayout, top float64) {
	height := row.frameTabHeight()
	width := row.documentTabWidth()
	p.frames.Rect(row.span.left, top, width, height, 0, scene.Style{Fill: "surface-alt", Stroke: "border", Class: "pele-frame-tab"})
	row.tabLabel.draw(&p.frames, row.span.left+8, top+(height-row.tabLabel.height)/2, "start", scene.Style{Fill: "muted", Bold: true, Class: "pele-frame-label"})
}

// A note already ends at its bottom edge. A self call needs a little
// extra lifeline below the return arrow.
func (l *layout) footerGap() float64 {
	if !l.model.settings.document {
		return 20
	}
	if n := len(l.model.events); n > 0 {
		last := l.model.events[n-1]
		if last.kind == noteEvent {
			return 24
		}
		if last.kind == messageEvent && last.from == last.to {
			return 50
		}
	}
	return 40
}
