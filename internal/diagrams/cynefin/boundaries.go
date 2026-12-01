package cynefin

import "github.com/imuxin/pele-go/scene"

func (l *frameworkLayout) drawRegions(confusion domainBlock, seed, amplitude float64) {
	cx, cy := confusion.center.X, confusion.center.Y
	fold := wave(0, cy, cx, seed, amplitude, true, false)
	west := wave(0, cx, cy, seed+100, amplitude, false, false)
	east := wave(cx, l.width, cy, seed+200, amplitude, false, true)
	drop := cliff(cx, cy, l.height, l.width*0.03)

	complex := appendReverse(append([]scene.Point{{}}, fold...), west[:len(west)-1])
	complicated := appendReverse([]scene.Point{fold[0], {X: l.width}}, east)
	complicated = appendReverse(complicated, fold[1:len(fold)-1])
	chaotic := append(append([]scene.Point{}, west...), drop[1:]...)
	chaotic = append(chaotic, scene.Point{Y: l.height})
	clear := append(append([]scene.Point{}, east...), scene.Point{X: l.width, Y: l.height})
	clear = appendReverse(clear, drop[1:])

	for kind, region := range [...][]scene.Point{complex, complicated, chaotic, clear} {
		d := domain(kind)
		l.drawing.Polygon(region, scene.Style{
			Fill: d.details().fill, Stroke: "none", Class: "pele-cynefin-region", ID: d.name(),
		})
	}
	for _, line := range [][]scene.Point{fold, west, east} {
		l.includePoints(line)
		l.drawing.Polyline(line, scene.Style{
			Fill: "none", Stroke: "border", Dash: []float64{6, 3}, Class: "pele-cynefin-boundary",
		})
	}
	l.includePoints(drop)
	l.drawing.Polyline(drop, scene.Style{Fill: "none", Stroke: "line", Width: 2, Class: "pele-cynefin-cliff"})

	rx, ry := confusion.radius.X, confusion.radius.Y
	l.grow(cx-rx, cy-ry, cx+rx, cy+ry)
	l.drawing.Ellipse(cx, cy, rx, ry, scene.Style{Fill: "bg", Stroke: "none"})
	l.drawing.Ellipse(cx, cy, rx, ry, scene.Style{
		Fill: confusionDomain.details().fill, Stroke: "border", Dash: []float64{4, 2},
		Class: "pele-cynefin-region", ID: confusionDomain.name(),
	})
}

func appendReverse(dst, src []scene.Point) []scene.Point {
	for i := len(src) - 1; i >= 0; i-- {
		dst = append(dst, src[i])
	}
	return dst
}

// wave samples the original four cubic segments. Each boundary shares its
// samples with the adjacent filled regions.
func wave(from, to, center, seed, amplitude float64, vertical, pinStart bool) []scene.Point {
	const segments = 4
	pointStep, controlStep, controlShift := 23.0, 37.0, 11.0
	if vertical {
		pointStep, controlStep, controlShift = 17, 31, 7
	}
	point := func(along, across float64) scene.Point {
		if vertical {
			return scene.Point{X: across, Y: along}
		}
		return scene.Point{X: along, Y: across}
	}
	step := (to - from) / segments
	var across [segments + 1]float64
	for i := range across {
		across[i] = center
		if i == 0 && pinStart || i == segments && !pinStart {
			continue
		}
		across[i] += seededRandom(seed+float64(i)*pointStep)*2*amplitude - amplitude
	}
	line := []scene.Point{point(from, across[0])}
	for i := 0; i < segments; i++ {
		mid := from + (float64(i)+0.5)*step
		end := from + float64(i+1)*step
		offset := amplitude * 1.5 * seededRandom(seed+float64(i)*controlStep+controlShift)
		if i%2 != 0 {
			offset = -offset
		}
		line = appendCubic(line, point(mid, across[i]+offset), point(mid, across[i+1]-offset), point(end, across[i+1]))
	}
	return line
}

func seededRandom(seed float64) float64 {
	// One Mulberry32 step with the original JavaScript 32-bit arithmetic.
	t := uint32(int64(seed + 0x6d2b79f5))
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + ((t ^ (t >> 7)) * (t | 61))
	return float64(t^(t>>14)) / 4294967296
}

func cliff(x, top, bottom, amplitude float64) []scene.Point {
	h := bottom - top
	points := []scene.Point{{X: x, Y: top}}
	points = appendCubic(points,
		scene.Point{X: x + amplitude, Y: top + h*0.2},
		scene.Point{X: x - amplitude*1.5, Y: top + h*0.55},
		scene.Point{X: x + amplitude*0.5, Y: top + h*0.75},
	)
	return appendCubic(points,
		scene.Point{X: x - amplitude, Y: top + h*0.85},
		scene.Point{X: x + amplitude*0.3, Y: top + h*0.95},
		scene.Point{X: x, Y: bottom},
	)
}

func appendCubic(points []scene.Point, a, b, end scene.Point) []scene.Point {
	const samples = 8
	start := points[len(points)-1]
	for i := 1; i <= samples; i++ {
		t := float64(i) / samples
		u := 1 - t
		w0, w1, w2, w3 := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		points = append(points, scene.Point{
			X: w0*start.X + w1*a.X + w2*b.X + w3*end.X,
			Y: w0*start.Y + w1*a.Y + w2*b.Y + w3*end.Y,
		})
	}
	return points
}
