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

func appendEndLabel(labels []relationLabel, route []scene.Point, text textBlock, mark marker, width float64, start, loop bool) []relationLabel {
	if text.h == 0 {
		return labels
	}
	i, step := 0, 1
	side := 1.0
	if !start {
		i, step, side = len(route)-1, -1, -1
	}
	tip, next := route[i], route[i+step]
	length := distance(tip, next)
	if !positive(length) {
		return labels
	}
	end := labelEnd{
		tangent: scene.Point{X: (next.X - tip.X) / length, Y: (next.Y - tip.Y) / length},
		length:  length, side: side, reach: mark.reach(), gap: max(labelLineGap, width/2+1), straight: true,
	}
	for j := i + 2*step; j >= 0 && j < len(route); j += step {
		prev, p := route[j-step], route[j]
		dx, dy := p.X-prev.X, p.Y-prev.Y
		turn := end.tangent.X*dy - end.tangent.Y*dx
		if math.Abs(turn) > 1e-6 {
			end.side = math.Copysign(1, turn)
			if loop {
				// The two legs of a loop face one another on the inside.
				end.side = -end.side
			}
			end.straight = false
			break
		}
		forward := end.tangent.X*dx + end.tangent.Y*dy
		if forward <= 0 {
			end.straight = false
			break
		}
		end.length += forward
	}
	return append(labels, relationLabel{text: text, at: tip, end: end})
}

func (b textBlock) endLabelRoom(reach float64) scene.Point {
	if b.h == 0 {
		return scene.Point{}
	}
	return scene.Point{X: reach + b.w + 14, Y: reach + b.h + 14}
}

func (b textBlock) labelBox(center scene.Point) frame {
	return frame{x: center.X - b.w/2 - labelPad, y: center.Y - b.h/2 - 2, w: b.w + 2*labelPad, h: b.h + 4}
}

func (b textBlock) drawRelationLabel(d *scene.Drawing, box frame, background bool) {
	if background {
		d.Rect(box.x, box.y, box.w, box.h, 3, scene.Style{Fill: "bg", Stroke: "none"})
	}
	center := box.center()
	b.draw(d, center.X, center.Y-b.h/2, "middle", scene.Style{Fill: "fg"})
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

func (l *layout) drawRelationLabels(d *scene.Drawing, labels []relationLabel, edges []scene.Element) {
	if !slices.ContainsFunc(labels, func(label relationLabel) bool { return label.end.length > 0 }) {
		for _, label := range labels {
			label.text.drawRelationLabel(d, label.text.labelBox(label.at), true)
		}
		return
	}
	occupied := l.labelObstacles(edges)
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
