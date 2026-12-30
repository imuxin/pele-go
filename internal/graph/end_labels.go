package graph

import (
	"math"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

const labelLineGap = 3.0

type relationLabel struct {
	text textBlock
	at   scene.Point
	end  labelEnd // zero for a label at the middle of a relation
}

type labelEnd struct {
	tangent                  scene.Point
	length, side, reach, gap float64
	straight                 bool
}

func appendEndLabel(labels []relationLabel, ep edgePath, text textBlock, mark marker, width float64, start, loop bool) []relationLabel {
	if text.h == 0 {
		return labels
	}
	var tip, tangent scene.Point
	var length, side float64
	var straight bool
	if start {
		tip = scene.Point{X: ep.sx, Y: ep.sy}
		tangent = scene.Point{X: -ep.sdx, Y: -ep.sdy}
		length, side, straight = ep.startRun, ep.startBendSide, ep.startStraight
	} else {
		tip = scene.Point{X: ep.ex, Y: ep.ey}
		tangent = scene.Point{X: -ep.edx, Y: -ep.edy}
		length, side, straight = ep.endRun, ep.endBendSide, ep.endStraight
	}
	if !positive(length) || (tangent.X == 0 && tangent.Y == 0) {
		return labels
	}
	if loop {
		// The two legs of a loop face one another on the inside.
		side = -side
	}
	end := labelEnd{
		tangent:  tangent,
		length:   length,
		side:     side,
		reach:    mark.reach(),
		gap:      max(labelLineGap, width/2+1),
		straight: straight,
	}
	return append(labels, relationLabel{text: text, at: tip, end: end})
}

func (b textBlock) endLabelRoom(reach float64) scene.Point {
	if b.h == 0 {
		return scene.Point{}
	}
	return scene.Point{X: reach + b.w + 18, Y: reach + b.h + 14}
}

func (b textBlock) labelBox(center scene.Point) frame {
	if b.boxed {
		return frame{x: center.X - b.w/2 - 8, y: center.Y - b.h/2 - 8, w: b.w + 16, h: b.h + 16}
	}
	return frame{x: center.X - b.w/2 - labelPad, y: center.Y - b.h/2 - 2, w: b.w + 2*labelPad, h: b.h + 4}
}

func (b textBlock) drawRelationLabel(d *scene.Drawing, box frame, background bool) {
	ink := "fg"
	if b.boxed {
		ink = "muted"
		if background {
			d.Rect(box.x, box.y, box.w, box.h, 2, scene.Style{Fill: "bg", Stroke: "border", Width: .65, Class: "pele-edge-label-bg"})
		}
	} else if background {
		d.Rect(box.x, box.y, box.w, box.h, 3, scene.Style{Fill: "bg", Stroke: "none"})
	}
	center := box.center()
	b.draw(d, center.X, center.Y-b.h/2, "middle", scene.Style{Fill: ink})
}

func (l relationLabel) candidates() [6]frame {
	e := l.end
	dx, dy := e.tangent.X, e.tangent.Y
	box := l.text.labelBox(scene.Point{})
	along := (math.Abs(dx)*box.w + math.Abs(dy)*box.h) / 2
	across := (math.Abs(dy)*box.w+math.Abs(dx)*box.h)/2 + e.gap
	far := e.length - along - labelLineGap
	if e.straight {
		far = min(far, e.length/2-labelLineGap)
	}
	near := min(e.reach+4+along, max(e.length/2, far))
	far = max(far, near)
	var boxes [6]frame
	for i, side := range [2]float64{e.side, -e.side} {
		for j, advance := range [3]float64{near, (near + far) / 2, far} {
			center := scene.Point{X: l.at.X + dx*advance - dy*across*side, Y: l.at.Y + dy*advance + dx*across*side}
			boxes[i*3+j] = l.text.labelBox(center)
		}
	}
	return boxes
}

func (l *layout) drawRelationLabels(d *scene.Drawing, labels []relationLabel, edges []scene.Element, clusterTitles []frame) {
	if !slices.ContainsFunc(labels, func(label relationLabel) bool { return label.end.length > 0 }) {
		for _, label := range labels {
			label.text.drawRelationLabel(d, label.text.labelBox(label.at), true)
		}
		return
	}
	occupied := l.labelObstacles(edges, clusterTitles)
	choices := make([][6]frame, len(labels))
	for i, label := range labels {
		if label.end.length == 0 {
			occupied = append(occupied, labelObstacle{box: label.text.labelBox(label.at)})
			continue
		}
		choices[i] = label.candidates()
		area := choices[i][0]
		for _, box := range choices[i][1:] {
			area = area.union(box)
		}
		occupied = append(occupied, labelObstacle{box: area, label: i + 1})
	}
	space := indexLabelSpace(occupied)
	placed := make([]frame, len(labels))
	var unbacked []int
	for i, label := range labels {
		if label.end.length == 0 {
			label.text.drawRelationLabel(d, label.text.labelBox(label.at), true)
			continue
		}
		for _, box := range choices[i] {
			if !space.overlaps(box, placed) {
				placed[i] = box
				label.text.drawRelationLabel(d, box, true)
				break
			}
		}
		if placed[i].w != 0 {
			continue
		}
		// With no clear backing, keep the text on top of other backings.
		// Register the smaller text footprint if it fits on either side.
		unbacked = append(unbacked, i)
		textBox := func(box frame) frame {
			return frame{x: box.x + labelPad, y: box.y + 2, w: label.text.w, h: label.text.h}
		}
		placement := textBox(choices[i][0])
		for _, box := range choices[i] {
			area := textBox(box)
			if !space.overlaps(area, placed) {
				placement = area
				break
			}
		}
		placed[i] = placement
	}
	for _, i := range unbacked {
		labels[i].text.drawRelationLabel(d, placed[i], false)
	}
}
