package sequence

import (
	"cmp"
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

type gapNeed struct {
	first, last int
	width       float64
}

func (l *layout) spaceColumns() {
	gaps := make([]float64, max(0, len(l.visible)-1))
	for rank, i := range l.visible {
		actor := l.model.participants[i]
		if actor.box >= 0 {
			l.addBoxColumn(rank, actor.box)
		}
		if rank == 0 {
			continue
		}
		prev := l.visible[rank-1]
		gaps[rank-1] = (l.columns[i].w+l.columns[prev].w)/2 + l.gap
		// Give short captions a readable lifeline pitch, without adding
		// the same extra space between already wide labels.
		if l.model.settings.document && !finite(l.room) {
			gaps[rank-1] = max(gaps[rank-1], l.actorWidth+20+l.gap)
		}
		otherBox := l.model.participants[prev].box
		if actor.box != otherBox {
			if actor.box >= 0 {
				gaps[rank-1] += l.boxInset
			}
			if otherBox >= 0 {
				gaps[rank-1] += l.boxInset
			}
		}
	}
	needs := l.measureRows()
	slices.SortStableFunc(needs, func(a, b gapNeed) int {
		return cmp.Compare(a.last-a.first, b.last-b.first)
	})
	// First satisfy nearby constraints. A longer span shares the remaining space over its gaps.
	for _, need := range needs {
		span := gaps[need.first:need.last]
		var width float64
		for _, gap := range span {
			width += gap
		}
		if short := need.width - width; short > 0 {
			share := short / float64(len(span))
			for i := range span {
				span[i] += share
			}
		}
	}
	l.placeColumns(gaps)
	for i := range l.boxes {
		box := &l.boxes[i]
		box.grow = max(0, (box.label.width+2*l.boxInset-l.boxInterval(*box).width())/2)
		if box.first > 0 {
			gaps[box.first-1] += box.grow
		}
		if box.last < len(gaps) {
			gaps[box.last] += box.grow
		}
	}
	l.placeColumns(gaps)
	for i := range l.boxes {
		box := &l.boxes[i]
		box.span = l.boxInterval(*box)
		l.bounds.include(box.span)
	}
	for _, i := range l.visible {
		l.bounds.include(l.columns[i].bounds())
	}
}

func (c column) bounds() interval { return interval{c.x - c.w/2, c.x + c.w/2} }

func (l *layout) addBoxColumn(rank, box int) {
	if n := len(l.boxes); n > 0 {
		run := &l.boxes[n-1]
		if run.last == rank-1 && l.model.participants[l.visible[run.last]].box == box {
			run.last = rank
			return
		}
	}
	group := l.model.boxes[box]
	l.boxes = append(l.boxes, boxLayout{first: rank, last: rank, label: l.measure(group.label, l.small, 0), fill: group.fill})
}

func (l *layout) placeColumns(gaps []float64) {
	var x float64
	for rank, i := range l.visible {
		if rank > 0 {
			x += gaps[rank-1]
		}
		l.columns[i].x = x
	}
}

func (l *layout) boxInterval(box boxLayout) interval {
	a, b := l.columns[l.visible[box.first]], l.columns[l.visible[box.last]]
	return interval{a.x - a.w/2 - l.boxInset - box.grow, b.x + b.w/2 + l.boxInset + box.grow}
}

func (l *layout) measureRows() []gapNeed {
	depth := make([]int, len(l.columns))
	var needs []gapNeed
	for i, e := range l.model.events {
		r := &l.rows[i]
		switch e.kind {
		case messageEvent:
			a, b := l.columns[e.from].rank, l.columns[e.to].rank
			r.label = l.measure(e.label, l.small, 0)
			r.numberWidth = l.numberWidth(e.number)
			l.messageOffsets(i, e, r, depth)
			if a == b {
				geometry := messagePath(e, *r, 0, 0)
				needs = l.require(needs, a, a+1, geometry.turn+r.label.width+selfLabelGap+l.selfClearance)
			} else {
				need := r.label.width + 2*l.messageInset + math.Abs(r.fromOffset) + math.Abs(r.toOffset) + r.numberWidth
				needs = l.require(needs, a, b, need)
			}
			l.updateDepth(i, e, depth)
		case noteEvent:
			a, b := l.columns[e.from].rank, l.columns[e.to].rank
			r.label = l.measure(e.label, l.small, 0)
			r.fromOffset = activationEdge(depth[e.from], -1)
			r.toOffset = activationEdge(depth[e.from], 1)
			w, gap := l.noteSize(e, r)
			switch e.placement {
			case noteLeft:
				needs = l.require(needs, a-1, a, w+gap+noteGap-r.fromOffset)
			case noteRight:
				needs = l.require(needs, a, a+1, w+gap+noteGap+r.toOffset)
			case noteOver:
				if a == b {
					needs = l.require(needs, a-1, a, w/2+noteGap)
					needs = l.require(needs, a, a+1, w/2+noteGap)
				} else {
					needs = l.require(needs, a, b, w-2*l.noteOver)
				}
			}
		case activateEvent:
			depth[e.from]++
			l.reserveActivation(i, e.from, depth[e.from], &needs)
		case deactivateEvent:
			depth[e.from]--
		}
		if e.kind == messageEvent && e.marks&activateReceiver != 0 {
			l.reserveActivation(i, e.to, depth[e.to], &needs)
		}
	}
	return needs
}

func (l *layout) require(needs []gapNeed, a, b int, width float64) []gapNeed {
	first, last := min(a, b), max(a, b)
	if first < 0 || last >= len(l.visible) || first == last || width <= 0 {
		return needs
	}
	return append(needs, gapNeed{first, last, width})
}

func (l *layout) numberWidth(number string) float64 {
	if number == "" {
		return 0
	}
	opts := l.opts
	opts.FontSize = l.tiny
	return max(numberHeight, opts.Measure(number)+8)
}

func activationEdge(depth int, direction float64) float64 {
	if depth <= 0 {
		return 0
	}
	if direction < 0 {
		return -activationWidth / 2
	}
	return activationWidth/2 + float64(depth-1)*activationStep
}

func (l *layout) reserveActivation(i, participant, depth int, needs *[]gapNeed) {
	if l.model.participants[participant].destroyedAt == i {
		return
	}
	c := l.columns[participant]
	width := activationEdge(depth, 1)
	l.rows[i].activationRight = width
	*needs = l.require(*needs, c.rank, c.rank+1, width+noteGap+activationWidth/2)
}

func (l *layout) messageOffsets(i int, e event, r *eventLayout, depth []int) {
	a, b := l.columns[e.from], l.columns[e.to]
	direction, arrival := 1.0, -1.0
	if a.rank > b.rank {
		direction, arrival = -1, 1
	}
	if e.from == e.to {
		arrival = 1
	}
	r.fromOffset = activationEdge(depth[e.from], direction)
	toDepth := depth[e.to]
	if e.marks&activateReceiver != 0 {
		toDepth++
	}
	r.toOffset = activationEdge(toDepth, arrival)
	if e.marks&connectSender != 0 {
		r.fromOffset = direction * centralRadius
	}
	if e.marks&connectReceiver != 0 {
		r.toOffset = arrival * centralRadius
	}
	if actor := l.model.participants[e.to]; actor.createdAt == i {
		r.toOffset = arrival * participantSide(actor.kind, b.w, arrival)
		if e.marks&connectReceiver != 0 {
			r.toOffset += arrival * 2 * centralRadius
		}
	}
}

func (l *layout) updateDepth(i int, e event, depth []int) {
	if e.marks&activateReceiver != 0 {
		depth[e.to]++
	}
	if e.marks&deactivateSender != 0 {
		depth[e.from]--
	}
	if l.model.participants[e.from].destroyedAt == i {
		depth[e.from] = 0
	}
	if l.model.participants[e.to].destroyedAt == i {
		depth[e.to] = 0
	}
}

func (l *layout) placeRows() {
	var open []int
	base := l.bounds
	for i, e := range l.model.events {
		r := &l.rows[i]
		switch e.kind {
		case messageEvent:
			l.placeMessage(i, e, r)
		case noteEvent:
			l.placeNote(e, r)
		case activateEvent:
			x := l.columns[e.from].x
			r.span = interval{x - activationWidth/2, x + r.activationRight}
		case deactivateEvent:
			continue
		case openEvent:
			l.openFrame(e, r)
			open = append(open, i)
			continue
		case branchEvent:
			frame := &l.rows[e.opening]
			r.label = l.frameCaption(e.label)
			frame.minFrameWidth = max(frame.minFrameWidth, r.label.width+16)
			continue
		case closeEvent:
			open = open[:len(open)-1]
			frame := &l.rows[e.opening]
			if frame.span.left > frame.span.right {
				frame.span = base.inset(-l.frameInset)
				if base.left > base.right {
					frame.span = interval{0, 80}
				}
			}
			extra := max(0, frame.minFrameWidth-frame.span.width()) / 2
			frame.span = frame.span.inset(-extra)
			r.span = frame.span
		}
		l.bounds.include(r.span)
		if len(open) > 0 {
			parent := &l.rows[open[len(open)-1]]
			span, pad := r.span, l.frameInset
			if e.kind == closeEvent {
				pad = l.frameNest
			} else if l.model.settings.document {
				// A fragment includes participant headers as well as any notes
				// or self messages that reach past the column boundaries.
				span.include(l.columns[e.from].bounds())
				if e.kind != activateEvent {
					span.include(l.columns[e.to].bounds())
				}
			}
			parent.span.include(span.inset(-pad))
		}
	}
}

func (l *layout) openFrame(e event, r *eventLayout) {
	r.span = emptyInterval()
	if e.block != "rect" {
		if l.model.settings.document {
			title := e.label
			if title.text != "" {
				title.text = " [" + title.text + "]"
			}
			title.text = e.block + title.text
			r.tabLabel = l.measure(title, l.small, 240)
			r.minFrameWidth = r.documentTabWidth()
			return
		}
		opts := l.opts
		opts.FontSize = l.tiny
		r.tabLabel = measureLabel(e.block, opts, math.Inf(1))
		r.label = l.frameCaption(e.label)
		r.minFrameWidth = r.tabLabel.width + 14
		if r.label.text != "" {
			r.minFrameWidth += r.label.width + 16
		}
	}
}

func (l *layout) frameCaption(c caption) measuredLabel {
	if c.text != "" {
		c.text = "[" + c.text + "]"
	}
	return l.measure(c, l.small, 240)
}

func (l *layout) placeMessage(i int, e event, r *eventLayout) {
	a, b := l.columns[e.from], l.columns[e.to]
	geometry := messagePath(e, *r, a.x, b.x)
	span := between(a.x, b.x)
	if e.from == e.to {
		span.right = geometry.turn + selfLabelGap + r.label.width
		if l.model.settings.document {
			span.right += l.messageInset + 4
		}
	} else {
		if e.label.wrap || finite(l.room) {
			r.label = l.reflow(e.label, max(1, math.Abs(geometry.to-geometry.from)-2*l.messageInset))
		}
		if l.model.participants[e.to].createdAt == i {
			span.include(b.bounds())
		}
	}
	if r.numberWidth > 0 {
		span.include(interval{geometry.number - r.numberWidth/2, geometry.number + r.numberWidth/2})
	}
	if e.marks&activateReceiver != 0 {
		span.right = max(span.right, b.x+r.activationRight)
	}
	r.span = span.inset(-2)
}

// Reserve exactly the same space that the side note will occupy.
func (l *layout) noteSize(e event, r *eventLayout) (width, gap float64) {
	width, gap = max(12, r.label.width+2*l.noteInset), noteGap
	if l.model.settings.document && e.placement != noteOver {
		gap += l.columns[e.from].w / 2
		width += 12
	}
	return width, gap
}

func (l *layout) placeNote(e event, r *eventLayout) {
	a, b := l.columns[e.from], l.columns[e.to]
	width, gap := l.noteSize(e, r)
	switch e.placement {
	case noteLeft:
		right := a.x + r.fromOffset - gap
		r.span = interval{right - width, right}
	case noteRight:
		left := a.x + r.toOffset + gap
		r.span = interval{left, left + width}
	case noteOver:
		if e.from == e.to {
			r.span = interval{a.x - width/2, a.x + width/2}
			return
		}
		span := between(a.x, b.x).inset(-l.noteOver)
		if e.label.wrap || finite(l.room) {
			r.label = l.reflow(e.label, max(1, span.width()-2*l.noteInset))
		}
		width = r.label.width + 2*l.noteInset
		if l.model.settings.document {
			width = max(12, width)
		} else {
			width = max(span.width(), width)
		}
		r.span = interval{span.center() - width/2, span.center() + width/2}
	}
}

func (l *layout) reflow(text caption, width float64) measuredLabel {
	opts := l.opts
	opts.FontSize = l.small
	return measureLabel(text.text, opts, width)
}

func stroke(class, color string) scene.Style {
	return scene.Style{Class: class, Fill: "none", Stroke: color, Width: 1.5}
}
