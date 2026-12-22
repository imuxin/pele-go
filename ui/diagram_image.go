package ui

import (
	"math"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/scene"
)

func (d diagramDrawing) resolveImages(policy scene.ResourcePolicy, resolve func(string) mygo.ImageSource) map[int]mygo.ImageSource {
	if resolve == nil || policy.DisableImages {
		return nil
	}
	var images map[int]mygo.ImageSource
	for _, i := range d.images {
		e := d.elements[i]
		if positiveSize(e.W) == 0 || positiveSize(e.H) == 0 {
			continue
		}
		source := policy.Image(e.Source)
		if source == "" {
			continue
		}
		image := resolve(source)
		if !paintableImage(image) {
			continue
		}
		if images == nil {
			images = make(map[int]mygo.ImageSource)
		}
		images[i] = image
	}
	return images
}

func paintableImage(src mygo.ImageSource) bool {
	// Painter.Image supports bitmaps and SVGs. ImageSize also handles typed nils.
	switch src.(type) {
	case *mygo.Bitmap, *mygo.SVG:
		w, h := mygo.ImageSize(src)
		return positiveSize(float64(w)) > 0 && positiveSize(float64(h)) > 0
	default:
		return false
	}
}

func (a diagramPainter) drawImage(e scene.Element, image mygo.ImageSource) {
	box := a.rect(e.X, e.Y, e.W, e.H)
	if box.W == 0 || box.H == 0 {
		return
	}
	if image != nil {
		if svg, ok := image.(*mygo.SVG); ok {
			a.drawSVGImage(svg, box, imageFit(e.ImageFit))
			return
		}
		a.p.Image(image, box, imageFit(e.ImageFit))
		return
	}

	// Use the same frame, mountain and sun as the graph's image placeholder.
	a.drawShape(e)
	pen := &e.Style
	line := scene.Style{Fill: "none", Stroke: pen.Stroke, Width: pen.Width, Dash: pen.Dash}
	point := func(x, y float64) scene.Point { return scene.Point{X: e.X + x*e.W, Y: e.Y + y*e.H} }
	a.drawPoints(scene.Element{Kind: "polyline", Style: line, Points: []scene.Point{
		point(.1, .8), point(.36, .5), point(.56, .7), point(.73, .57), point(.9, .8),
	}})
	sun, radius := point(.7, .3), min(e.W, e.H)*.09
	a.drawShape(scene.Element{Kind: "ellipse", Style: line, X: sun.X, Y: sun.Y, W: radius, H: radius})
}

func imageFit(fit string) mygo.Fit {
	switch fit {
	case "slice":
		return mygo.Cover
	case "fill":
		return mygo.FillBox
	default:
		return mygo.Contain
	}
}

func diagramImageBounds(box mygo.Rect, fit string, image mygo.ImageSource) mygo.Rect {
	if image != nil && imageFit(fit) == mygo.Contain {
		w, h := mygo.ImageSize(image)
		scale := min(box.W/w, box.H/h)
		w, h = w*scale, h*scale
		box = mygo.Rect{X: box.X + (box.W-w)/2, Y: box.Y + (box.H-h)/2, W: w, H: h}
	}
	return box
}

const (
	// MyGo's Painter.drawSVG drops any SVG whose snapped raster size exceeds
	// 4096px on either axis. Leave a small margin for edge rounding in snap.
	maxSVGRasterPixels    = 4096
	targetSVGRasterPixels = 4092
)

func (a diagramPainter) drawSVGImage(svg *mygo.SVG, box mygo.Rect, fit mygo.Fit) {
	sw, sh := svg.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	dpi := a.p.Scale()
	if dpi <= 0 || math.IsNaN(float64(dpi)) || math.IsInf(float64(dpi), 0) {
		dpi = 1
	}
	dst := svgFitRect(box, sw, sh, fit)
	pw, ph := snappedSpan(dst.X, dst.W, dpi), snappedSpan(dst.Y, dst.H, dpi)
	if pw <= 0 || ph <= 0 {
		return
	}
	if pw <= maxSVGRasterPixels && ph <= maxSVGRasterPixels {
		a.p.Image(svg, box, fit)
		return
	}
	factor := min(
		float64(targetSVGRasterPixels)/(float64(dst.W)*float64(dpi)),
		float64(targetSVGRasterPixels)/(float64(dst.H)*float64(dpi)),
	)
	if !(factor > 0 && factor < 1) {
		return
	}
	target := box
	if fit == mygo.Contain {
		target = dst
	}
	smallW := max(1, int(math.Floor(float64(target.W)*factor*float64(dpi))))
	smallH := max(1, int(math.Floor(float64(target.H)*factor*float64(dpi))))
	cx, cy := target.X+target.W/2, target.Y+target.H/2
	x0Px := math.Round(float64(cx*dpi) - float64(smallW)/2)
	y0Px := math.Round(float64(cy*dpi) - float64(smallH)/2)
	smallBox := mygo.Rect{
		X: float32(x0Px) / dpi,
		Y: float32(y0Px) / dpi,
		W: float32(smallW) / dpi,
		H: float32(smallH) / dpi,
	}
	smallDst := svgFitRect(smallBox, sw, sh, fit)
	sdw, sdh := snappedSpan(smallDst.X, smallDst.W, dpi), snappedSpan(smallDst.Y, smallDst.H, dpi)
	if sdw <= 0 || sdh <= 0 || sdw > maxSVGRasterPixels || sdh > maxSVGRasterPixels {
		return
	}
	var zoomX, zoomY float32
	switch fit {
	case mygo.Contain:
		zoom := dst.W / smallDst.W
		zoomX, zoomY = zoom, zoom
	case mygo.Cover:
		zoom := max(box.W/smallBox.W, box.H/smallBox.H)
		zoomX, zoomY = zoom, zoom
	default: // mygo.FillBox
		zoomX, zoomY = box.W/smallBox.W, box.H/smallBox.H
	}
	if positiveSize(float64(zoomX)) == 0 || positiveSize(float64(zoomY)) == 0 {
		return
	}
	scx, scy := smallBox.X+smallBox.W/2, smallBox.Y+smallBox.H/2
	transform := mygo.Scaling(zoomX, zoomY).Then(mygo.Translation(cx-scx, cy-scy))
	a.p.Clip(box, 0, func() {
		a.p.Transform(transform.Around(scx, scy), func() {
			a.p.Image(svg, smallBox, fit)
		})
	})
}

func svgFitRect(box mygo.Rect, sw, sh float32, fit mygo.Fit) mygo.Rect {
	switch fit {
	case mygo.Contain:
		s := min(box.W/sw, box.H/sh)
		return centerRect(box, sw*s, sh*s)
	case mygo.Cover:
		s := max(box.W/sw, box.H/sh)
		return centerRect(box, sw*s, sh*s)
	default:
		return box
	}
}

func centerRect(box mygo.Rect, w, h float32) mygo.Rect {
	return mygo.Rect{X: box.X + (box.W-w)/2, Y: box.Y + (box.H-h)/2, W: w, H: h}
}

func snappedSpan(start, length, scale float32) int {
	x0 := math.Round(float64(start * scale))
	x1 := math.Round(float64((start + length) * scale))
	return int(x1 - x0)
}
