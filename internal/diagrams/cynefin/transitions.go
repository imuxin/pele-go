package cynefin

import (
	"math"

	"github.com/imuxin/pele-go/scene"
)

func (l *frameworkLayout) drawTransitions(blocks *[domainCount]domainBlock, transitions []transition) {
	seen := make(map[[2]domain]int)
	for _, tx := range transitions {
		pair := [2]domain{min(tx.from, tx.to), max(tx.from, tx.to)}
		repeat := seen[pair]
		seen[pair]++
		l.drawTransition(tx, blocks, repeat)
	}
}

func (l *frameworkLayout) drawTransition(tx transition, blocks *[domainCount]domainBlock, repeat int) {
	from, to := &blocks[tx.from], &blocks[tx.to]
	confusion := &blocks[confusionDomain]
	a, b := from.center, to.center
	dx, dy := b.X-a.X, b.Y-a.Y
	length := math.Hypot(dx, dy)
	mx, my := (a.X+b.X)/2, (a.Y+b.Y)/2
	// Bow away from the center. Diagonals need enough room to pass the oval.
	nx, ny := -dy/length, dx/length
	if -dy*(mx-confusion.center.X)+dx*(my-confusion.center.Y) < 0 {
		nx, ny = -nx, -ny
	}
	bow := length * 0.15
	if tx.from != confusionDomain && tx.to != confusionDomain && math.Abs(dx) > 1 && math.Abs(dy) > 1 {
		bow = 2 * (math.Hypot(confusion.radius.X*nx, confusion.radius.Y*ny) + 16)
	}
	bow += float64(repeat) * 56
	curve := quadratic{start: a, control: scene.Point{X: mx + nx*bow, Y: my + ny*bow}, end: b}
	t0, t1, visible := curve.visible(from, to)
	if !visible {
		return
	}
	shaft := quadratic{start: curve.at(t0), control: curve.between(t0, t1), end: curve.at(t1)}
	tip := shaft.end
	headingX, headingY := tip.X-shaft.control.X, tip.Y-shaft.control.Y
	if distance := math.Hypot(headingX, headingY); distance != 0 {
		headingX, headingY = headingX/distance, headingY/distance
	}
	const arrowLength = 8.0
	shaft.end.X -= headingX * (arrowLength - 1)
	shaft.end.Y -= headingY * (arrowLength - 1)

	const steps = 24
	var points [steps + 1]scene.Point
	for i := range points {
		points[i] = shaft.at(float64(i) / steps)
	}
	l.includePoints(points[:])
	l.drawing.Polyline(points[:], scene.Style{
		Fill: "none", Stroke: "line", Class: "pele-edge", ID: tx.from.name() + "-" + tx.to.name(),
	})
	baseX, baseY := tip.X-headingX*arrowLength, tip.Y-headingY*arrowLength
	const half = arrowLength * 0.42
	head := []scene.Point{
		tip,
		{X: baseX - headingY*half, Y: baseY + headingX*half},
		{X: baseX + headingY*half, Y: baseY - headingX*half},
	}
	l.includePoints(head)
	l.drawing.Polygon(head, scene.Style{Fill: "line", Stroke: "none", Class: "pele-marker"})
	if tx.label != "" {
		caption := measureLabel(l.options, tx.label, l.small, itemRoom)
		mid := curve.at((t0 + t1) / 2)
		away := (math.Abs(nx)*caption.width+math.Abs(ny)*caption.height)/2 + 6
		inset := caption.width/2 + 4
		x := min(max(mid.X+nx*away, inset), max(l.width-inset, inset))
		y := mid.Y + ny*away
		l.grow(x-caption.width/2, y-caption.height/2, x+caption.width/2, y+caption.height/2)
		caption.center(&l.drawing, x, y, scene.Style{Fill: "fg", Class: "pele-edge-label"})
	}
}

func (b *domainBlock) contains(p scene.Point) bool {
	dx, dy := p.X-b.center.X, p.Y-b.center.Y
	if b.radius.X > 0 {
		x, y := dx/(b.radius.X+4), dy/(b.radius.Y+4)
		return x*x+y*y <= 1
	}
	return math.Abs(dx) <= b.w/2+8 && math.Abs(dy) <= b.h/2+8
}

type quadratic struct{ start, control, end scene.Point }

func (q quadratic) at(t float64) scene.Point {
	return q.between(t, t)
}

// between computes the control point of the curve restricted to [a,b].
func (q quadratic) between(a, b float64) scene.Point {
	w0, w1, w2 := (1-a)*(1-b), (1-a)*b+a*(1-b), a*b
	return scene.Point{
		X: w0*q.start.X + w1*q.control.X + w2*q.end.X,
		Y: w0*q.start.Y + w1*q.control.Y + w2*q.end.Y,
	}
}

func (q quadratic) visible(from, to *domainBlock) (float64, float64, bool) {
	const steps = 48
	i := 1
	for i <= steps && from.contains(q.at(float64(i)/steps)) {
		i++
	}
	if i > steps {
		return 0, 0, false
	}
	t0 := q.crossing(from, float64(i-1)/steps, float64(i)/steps, true)
	for i <= steps && !to.contains(q.at(float64(i)/steps)) {
		i++
	}
	t1 := 1.0
	if i <= steps {
		t1 = q.crossing(to, float64(i-1)/steps, float64(i)/steps, false)
	}
	return t0, t1, true
}

func (q quadratic) crossing(b *domainBlock, lo, hi float64, leaving bool) float64 {
	for range 16 {
		mid := (lo + hi) / 2
		if b.contains(q.at(mid)) == leaving {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}
