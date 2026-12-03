package raster

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// pathScanner is a rasterx.Scanner that rasterizes each path only over its
// bounding box. rasterx's ScannerGV composites the whole canvas on every draw,
// which makes a diagram with hundreds of elements quadratic in its area.
type pathScanner struct {
	dst                    *image.RGBA
	src                    image.Uniform
	ops                    []pathOp
	minX, minY, maxX, maxY float32
	r                      vector.Rasterizer
}

type pathOp struct {
	move bool
	x, y float32
}

func newPathScanner(dst *image.RGBA) *pathScanner {
	s := &pathScanner{dst: dst, src: image.Uniform{C: color.Transparent}}
	s.Clear()
	return s
}

func (s *pathScanner) Start(a fixed.Point26_6) { s.add(true, a) }
func (s *pathScanner) Line(b fixed.Point26_6)  { s.add(false, b) }

func (s *pathScanner) add(move bool, p fixed.Point26_6) {
	x, y := float32(p.X)/64, float32(p.Y)/64
	s.ops = append(s.ops, pathOp{move, x, y})
	s.minX, s.minY = min(s.minX, x), min(s.minY, y)
	s.maxX, s.maxY = max(s.maxX, x), max(s.maxY, y)
}

// Draw composites the accumulated path over the destination with the
// current color, using the nonzero winding rule of the vector rasterizer.
func (s *pathScanner) Draw() {
	if len(s.ops) == 0 {
		return
	}
	box := image.Rect(
		int(math.Floor(float64(s.minX))), int(math.Floor(float64(s.minY))),
		int(math.Ceil(float64(s.maxX)))+1, int(math.Ceil(float64(s.maxY)))+1,
	).Intersect(s.dst.Bounds())
	if box.Empty() {
		return
	}
	s.r.Reset(box.Dx(), box.Dy())
	s.r.DrawOp = draw.Over
	// Moves must not close the previous subpath: rasterx strokes emit
	// disjoint edges whose signed areas only add up across subpaths, and
	// rasterx closes filled outlines itself.
	ox, oy := float32(box.Min.X), float32(box.Min.Y)
	for _, op := range s.ops {
		if op.move {
			s.r.MoveTo(op.x-ox, op.y-oy)
		} else {
			s.r.LineTo(op.x-ox, op.y-oy)
		}
	}
	s.r.Draw(s.dst, box, &s.src, image.Point{})
}

func (s *pathScanner) GetPathExtent() fixed.Rectangle26_6 {
	return fixed.Rectangle26_6{
		Min: fixed.Point26_6{X: fixed.Int26_6(s.minX * 64), Y: fixed.Int26_6(s.minY * 64)},
		Max: fixed.Point26_6{X: fixed.Int26_6(s.maxX * 64), Y: fixed.Int26_6(s.maxY * 64)},
	}
}

func (s *pathScanner) Clear() {
	s.ops = s.ops[:0]
	s.minX, s.minY = math.MaxFloat32, math.MaxFloat32
	s.maxX, s.maxY = -math.MaxFloat32, -math.MaxFloat32
}

func (s *pathScanner) SetColor(c any) {
	if c, ok := c.(color.Color); ok {
		s.src.C = c
	}
}

// The canvas bounds the paths and the vector rasterizer is nonzero only.
func (s *pathScanner) SetBounds(int, int)      {}
func (s *pathScanner) SetWinding(bool)         {}
func (s *pathScanner) SetClip(image.Rectangle) {}
