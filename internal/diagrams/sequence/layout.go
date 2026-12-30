package sequence

import (
	"fmt"
	"math"

	"github.com/imuxin/pele-go/scene"
)

const (
	actorGlyphHeight = 34.0
	actorGlyphGap    = 4.0
	activationWidth  = 10.0
	activationStep   = 4.0
	activationMin    = 12.0
	selfWidth        = 30.0
	selfLabelGap     = 8.0
	noteGap          = 10.0
	centralRadius    = 4.0
	numberHeight     = 16.0
	fragmentTab      = 20.0
)

func (m diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	opts.FontSize = positive(opts.FontSize, 16)
	opts.Padding = positive(opts.Padding, 8)
	l := planLayout(&m, opts, false, math.Inf(1))
	if maxWidth := positive(opts.MaxWidth, 0); maxWidth > 0 && l.width() > maxWidth {
		l = fitLayout(&m, opts, maxWidth)
	}
	if !finite(l.width()) {
		return scene.Drawing{}, fmt.Errorf("sequence diagram width exceeds the supported range")
	}
	d := l.draw()
	if !finite(d.Height) {
		return scene.Drawing{}, fmt.Errorf("sequence diagram height exceeds the supported range")
	}
	return d, nil
}

func fitLayout(m *diagram, opts scene.Options, maxWidth float64) *layout {
	high := max(24, maxWidth-2*opts.Padding)
	wide := planLayout(m, opts, true, high)
	if wide.width() <= maxWidth {
		return wide
	}
	low := 24.0
	best := planLayout(m, opts, true, low)
	if best.width() > maxWidth {
		return best
	}
	// Fit the largest label budget the columns, notes and frame extents can share.
	for range 8 {
		if high-low < 1 {
			break
		}
		mid := low + (high-low)/2
		candidate := planLayout(m, opts, true, mid)
		if candidate.width() <= maxWidth {
			best, low = candidate, mid
		} else {
			high = mid
		}
	}
	return best
}

type layout struct {
	model                                   *diagram
	opts                                    scene.Options
	columns                                 []column
	visible                                 []int
	rows                                    []eventLayout
	boxes                                   []boxLayout
	bounds                                  interval
	title                                   measuredLabel
	room, small, tiny                       float64
	gap, actorWidth, actorInset             float64
	noteInset, boxInset, noteOver           float64
	frameInset, frameNest                   float64
	messageInset, selfHeight, selfClearance float64
	messageInk                              string
	frameRadius, lineWidth                  float64
}

type column struct {
	label         measuredLabel
	x, w, h       float64
	top, lifeline float64
	death         float64
	bars          []activationBar
	rank          int
}

type activationBar struct {
	top   float64
	level int
}

type eventLayout struct {
	label                measuredLabel
	span                 interval
	fromOffset, toOffset float64
	numberWidth          float64
	activationRight      float64
	tabLabel             measuredLabel
	minFrameWidth        float64
}

type boxLayout struct {
	first, last int
	span        interval
	label       measuredLabel
	grow        float64
	fill        string
}

type interval struct{ left, right float64 }

func between(a, b float64) interval { return interval{min(a, b), max(a, b)} }

func (i interval) width() float64 { return i.right - i.left }

func (i interval) center() float64 { return i.left + i.width()/2 }

func (i interval) inset(pad float64) interval { return interval{i.left + pad, i.right - pad} }

func (i *interval) include(other interval) {
	i.left = min(i.left, other.left)
	i.right = max(i.right, other.right)
}

func emptyInterval() interval { return interval{math.Inf(1), math.Inf(-1)} }

func planLayout(m *diagram, opts scene.Options, compact bool, room float64) *layout {
	s := m.settings
	l := &layout{
		model: m, opts: opts, room: room, small: max(1, math.Round(opts.FontSize*0.875)), tiny: max(1, math.Round(opts.FontSize*0.75)),
		gap: s.actorMargin, actorWidth: max(24, s.actorWidth), actorInset: 16,
		noteInset: s.noteMargin, boxInset: s.boxMargin, noteOver: 16, frameInset: 20, frameNest: 10, messageInset: 12,
		selfHeight: 22, selfClearance: noteGap, messageInk: "fg", frameRadius: 4, lineWidth: 1.5,
		columns: make([]column, len(m.participants)), rows: make([]eventLayout, len(m.events)), bounds: emptyInterval(),
	}
	if s.document {
		l.messageInset, l.frameInset = 6, 10
		l.selfHeight, l.selfClearance = 20, selfWidth
		l.messageInk, l.frameRadius, l.lineWidth = "muted", 0, 1
	}
	if compact {
		l.gap, l.actorWidth, l.actorInset = min(8, l.gap), min(48, l.actorWidth), 8
		l.noteInset, l.boxInset, l.noteOver = min(6, l.noteInset), min(6, l.boxInset), 8
		l.frameInset, l.frameNest = min(l.frameInset, 12), 6
	}
	titleRoom := l.room
	if m.title.wrap {
		titleRoom = min(titleRoom, max(24, m.settings.wrapWidth))
	}
	l.title = measureLiteralLabel(m.title.text, opts, titleRoom)
	l.measureColumns()
	l.spaceColumns()
	l.placeRows()
	if len(l.visible) == 0 {
		l.bounds.include(interval{0, 40})
	}
	if l.title.width > l.bounds.width() {
		l.bounds.include(interval{l.bounds.center() - l.title.width/2, l.bounds.center() + l.title.width/2})
	}
	return l
}

func (l *layout) width() float64 { return math.Ceil(l.bounds.width() + 2*l.opts.Padding) }

func (l *layout) measure(c caption, size, softRoom float64) measuredLabel {
	room := l.room
	if c.wrap {
		if softRoom == 0 {
			softRoom = max(24, l.model.settings.wrapWidth)
		}
		room = min(room, softRoom)
	}
	opts := l.opts
	opts.FontSize = size
	return measureLabel(c.text, opts, room)
}

func (l *layout) measureColumns() {
	for i, actor := range l.model.participants {
		if l.model.settings.hideUnused && !actor.used {
			continue
		}
		c := &l.columns[i]
		c.rank = len(l.visible)
		l.visible = append(l.visible, i)
		c.label = l.measure(actor.label, l.opts.FontSize, 0)
		c.w = max(l.actorWidth, c.label.width+2*l.actorInset)
		if actor.kind == "collections" {
			c.w += 5
		}
		if actor.kind == "queue" {
			c.w += 8
		}
		c.h = positive(l.model.settings.actorHeight, l.opts.FontSize*1.5+20)
		c.h = max(c.h, c.label.height+16)
		if figure(actor.kind) {
			c.w = max(c.w, 40)
			c.h = max(c.h, actorGlyphHeight+actorGlyphGap+c.label.height+4)
		}
		c.death = -1
	}
}

func positive(value, fallback float64) float64 {
	if value > 0 && finite(value) {
		return value
	}
	return fallback
}

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
