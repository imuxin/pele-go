package graph

import (
	"cmp"
	"slices"

	"github.com/imuxin/pele-go/scene"
)

type labelObstacle struct {
	box   frame
	label int // one-based index for the locations of end labels still being placed
}

func (l *layout) labelObstacles(edges []scene.Element, clusterTitles []frame) []labelObstacle {
	var obstacles []labelObstacle
	add := func(box frame) { obstacles = append(obstacles, labelObstacle{box: box}) }
	for _, edge := range edges {
		if edge.Style.Class == edgeCasingClass {
			continue
		}
		stroke := edge.Style.Width / 2
		if edge.Style.Stroke == "none" {
			if edge.Style.Fill == "none" {
				continue
			}
			stroke = 0
		}
		switch edge.Kind {
		case "polyline":
			for i := 0; i+1 < len(edge.Points); i++ {
				add(betweenPoints(edge.Points[i], edge.Points[i+1]).outset(stroke))
			}
		case "path":
			pts := samplePath(edge.Path)
			for i := 0; i+1 < len(pts); i++ {
				add(betweenPoints(pts[i], pts[i+1]).outset(stroke))
			}
		case "polygon":
			if len(edge.Points) == 0 {
				continue
			}
			box := betweenPoints(edge.Points[0], edge.Points[0])
			for _, p := range edge.Points[1:] {
				box = box.union(betweenPoints(p, p))
			}
			add(box.outset(stroke))
		case "ellipse":
			add(frame{x: edge.X - edge.W, y: edge.Y - edge.H, w: 2 * edge.W, h: 2 * edge.H}.outset(stroke))
		}
	}
	for _, v := range l.vertices[len(l.levels):] {
		if v.laneEndpoint == 0 {
			add(v.frame.outset(v.style.Width / 2))
		}
	}
	for _, titleBox := range clusterTitles {
		add(titleBox)
	}
	return obstacles
}

// This spatial index bounds collision queries to nearby geometry. Each pending
// label reserves an index entry that encloses all its possible locations.
type labelSpace struct {
	box         frame
	left, right *labelSpace
	items       []labelObstacle
}

func indexLabelSpace(items []labelObstacle) *labelSpace {
	if len(items) == 0 {
		return nil
	}
	space := &labelSpace{box: items[0].box}
	center := items[0].box.center()
	centers := betweenPoints(center, center)
	for _, item := range items[1:] {
		space.box = space.box.union(item.box)
		p := item.box.center()
		centers = centers.union(betweenPoints(p, p))
	}
	if len(items) <= 8 {
		space.items = items
		return space
	}
	slices.SortFunc(items, func(a, b labelObstacle) int {
		x, y := a.box.center(), b.box.center()
		if centers.w >= centers.h {
			return cmp.Compare(x.X, y.X)
		}
		return cmp.Compare(x.Y, y.Y)
	})
	middle := len(items) / 2
	space.left, space.right = indexLabelSpace(items[:middle]), indexLabelSpace(items[middle:])
	return space
}

func (s *labelSpace) overlaps(box frame, labels []frame) bool {
	if s == nil || !s.box.intersects(box) {
		return false
	}
	for _, item := range s.items {
		area := item.box
		if item.label > 0 {
			area = labels[item.label-1]
			if area.h == 0 {
				continue
			}
		}
		if area.intersects(box) {
			return true
		}
	}
	return s.left.overlaps(box, labels) || s.right.overlaps(box, labels)
}

func betweenPoints(a, b scene.Point) frame {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return frame{x: x, y: y, w: max(a.X, b.X) - x, h: max(a.Y, b.Y) - y}
}

func (b frame) outset(n float64) frame {
	return frame{x: b.x - n, y: b.y - n, w: b.w + 2*n, h: b.h + 2*n}
}

func (b frame) union(other frame) frame {
	x, y := min(b.x, other.x), min(b.y, other.y)
	return frame{x: x, y: y, w: max(b.x+b.w, other.x+other.w) - x, h: max(b.y+b.h, other.y+other.h) - y}
}

func (b frame) intersects(other frame) bool {
	return b.x < other.x+other.w && other.x < b.x+b.w && b.y < other.y+other.h && other.y < b.y+b.h
}
