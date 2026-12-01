package ui

import (
	"math"
	"strings"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
)

type diagramDrawing struct {
	width, height      float64
	title, description string
	summary            string
	series             [8]string
	elements           []diagramElement
	images             []int
	links              []diagramLinkSource
}

func (d diagramDrawing) resolveTheme(tokens *token.Theme) *token.Theme {
	return scene.Drawing{Series: d.series}.ResolveTheme(tokens)
}

type diagramElement struct {
	scene.Element
	lines []labelLine
}

func (d diagramDrawing) viewportSize(width, height float32) (float32, float32) {
	switch {
	case width > 0 && height > 0:
		return width, height
	case width > 0:
		return width, positiveSize(float64(width) * d.height / d.width)
	case height > 0:
		return positiveSize(float64(height) * d.width / d.height), height
	default:
		return float32(d.width), float32(d.height)
	}
}

type diagramViewport struct {
	box   mygo.Rect
	scale float64
}

func (d diagramDrawing) viewport(bounds mygo.Rect) diagramViewport {
	scale := min(float64(bounds.W)/d.width, float64(bounds.H)/d.height)
	if positiveSize(scale) == 0 {
		return diagramViewport{}
	}
	width, height := float32(d.width*scale), float32(d.height*scale)
	return diagramViewport{box: mygo.Rect{
		X: bounds.X + (bounds.W-width)/2,
		Y: bounds.Y + (bounds.H-height)/2,
		W: width,
		H: height,
	}, scale: scale}
}

func (d diagramDrawing) paint(p *mygo.Painter, viewport diagramViewport, tokens *token.Theme, images map[int]mygo.ImageSource) {
	if viewport.scale == 0 {
		return
	}
	paint := diagramPainter{p: p, tokens: d.resolveTheme(tokens), diagramViewport: viewport, images: images}
	p.Clip(viewport.box, 0, func() {
		for i, element := range d.elements {
			paint.draw(i, element)
		}
	})
}

type diagramPainter struct {
	p      *mygo.Painter
	tokens *token.Theme
	images map[int]mygo.ImageSource
	diagramViewport
}

func (a diagramPainter) draw(index int, e diagramElement) {
	switch e.Kind {
	case "image":
		a.drawImage(e.Element, a.images[index])
	case "text":
		a.drawText(e, a.fillColor("text", e.Style, "fg"))
	case "polyline", "polygon":
		a.drawPoints(e.Element)
	case "path":
		a.drawPath(e.Element)
	case "rect", "ellipse":
		a.drawShape(e.Element)
	}
}

func (a diagramPainter) drawText(e diagramElement, fill mygo.Color) {
	if fill.A == 0 || len(e.lines) == 0 {
		return
	}
	x, y := a.point(e.X, e.Y)
	scale := float32(a.scale)
	// The scene's y is a baseline. Each shaped line carries its actual
	// top and left offsets, including the fallback fonts used for its text.
	a.p.Transform(mygo.Scaling(scale, scale), x, y, func() {
		for _, line := range e.lines {
			a.p.TextLayout(line.layout, x+line.left, y+line.top, fill)
		}
	})
}

func (a diagramPainter) drawPoints(e scene.Element) {
	if len(e.Points) < 2 {
		return
	}
	fillRole, strokeRole := "none", "line"
	if e.Kind == "polygon" {
		fillRole, strokeRole = "surface", "border"
	}
	fill, stroke := a.fillColor(e.Kind, e.Style, fillRole), a.color(e.Style.Stroke, strokeRole)
	dash := a.dashes(e.Style.Dash)
	if e.Kind == "polyline" && len(dash) == 0 {
		if fill.A != 0 {
			a.fillPath(a.pointsPath(e.Points, false), fill)
		}
		if stroke.A != 0 {
			points := make([][2]float32, 0, len(e.Points))
			for _, point := range e.Points {
				x, y := a.point(point.X, point.Y)
				points = append(points, [2]float32{x, y})
			}
			a.p.StrokePolyline(points, a.strokeWidth(e.Style.Width), stroke)
		}
		return
	}
	path := a.pointsPath(e.Points, e.Kind == "polygon")
	a.fillPath(path, fill)
	a.strokePath(path, stroke, e.Style.Width, dash, e.Style.RoundCap)
}

func (a diagramPainter) drawPath(e scene.Element) {
	path := a.vectorPath(e.Path)
	if path == nil {
		return
	}
	fill := a.fillColor(e.Kind, e.Style, "none")
	stroke := a.color(e.Style.Stroke, "line")
	a.fillPath(path, fill)
	a.strokePath(path, stroke, e.Style.Width, a.dashes(e.Style.Dash), e.Style.RoundCap)
}

func (v diagramViewport) vectorPath(cmds []scene.PathCmd) *mygo.Path {
	if len(cmds) == 0 {
		return nil
	}
	var path *mygo.Path
	ensure := func() *mygo.Path {
		if path == nil {
			path = new(mygo.Path)
		}
		return path
	}
	for _, cmd := range cmds {
		switch cmd.Op {
		case scene.PathMove:
			x, y := v.point(cmd.X, cmd.Y)
			ensure().MoveTo(x, y)
		case scene.PathLine:
			x, y := v.point(cmd.X, cmd.Y)
			ensure().LineTo(x, y)
		case scene.PathQuad:
			x1, y1 := v.point(cmd.X1, cmd.Y1)
			x, y := v.point(cmd.X, cmd.Y)
			ensure().QuadTo(x1, y1, x, y)
		case scene.PathCube:
			x1, y1 := v.point(cmd.X1, cmd.Y1)
			x2, y2 := v.point(cmd.X2, cmd.Y2)
			x, y := v.point(cmd.X, cmd.Y)
			ensure().CubeTo(x1, y1, x2, y2, x, y)
		case scene.PathClose:
			if path != nil {
				path.Close()
			}
		}
	}
	return path
}

func (v diagramViewport) pointsPath(points []scene.Point, closed bool) *mygo.Path {
	path := new(mygo.Path)
	for i, point := range points {
		x, y := v.point(point.X, point.Y)
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	if closed {
		path.Close()
	}
	return path
}

func (a diagramPainter) drawShape(e scene.Element) {
	path := a.shapePath(e, a.tokens)
	if path == nil {
		return
	}
	a.fillPath(path, a.fillColor(e.Kind, e.Style, "surface"))
	a.strokePath(path, a.color(e.Style.Stroke, "border"), e.Style.Width, a.dashes(e.Style.Dash), false)
}

func (v diagramViewport) shapePath(e scene.Element, tokens *token.Theme) *mygo.Path {
	box := v.rect(e.X, e.Y, e.W, e.H)
	if box.W == 0 || box.H == 0 {
		return nil
	}
	path := new(mygo.Path)
	if e.Kind == "ellipse" {
		ellipse(path, box.X, box.Y, box.W, box.H)
	} else {
		r := e.R
		if e.ThemeRadius {
			if tokens == nil {
				tokens = token.Default()
			}
			r = float64(tokens.Diagram.Normalized().Radius)
		}
		radius := positiveSize(min(r, e.W/2, e.H/2) * v.scale)
		roundedRect(path, box.X, box.Y, box.W, box.H, radius)
	}
	return path
}

func (a diagramPainter) fillPath(path *mygo.Path, color mygo.Color) {
	if color.A != 0 {
		// MyGo's default fill rule is nonzero, including concave and ring polygons.
		a.p.FillPath(path, color)
	}
}

func (a diagramPainter) strokePath(path *mygo.Path, color mygo.Color, width float64, dash []float32, roundCap bool) {
	if width := a.strokeWidth(width); color.A != 0 && width > 0 {
		capStyle, joinStyle := mygo.ButtCap, mygo.MiterJoin
		if roundCap {
			capStyle, joinStyle = mygo.RoundCap, mygo.RoundJoin
		}
		path.Cap(capStyle).Join(joinStyle).Dash(0, dash...)
		a.p.StrokePath(path, width, color)
	}
}

func (v diagramViewport) strokeWidth(width float64) float32 {
	if positiveSize(width) == 0 {
		width = 1
	}
	return positiveSize(width * v.scale)
}

func (v diagramViewport) dashes(pattern []float64) []float32 {
	if len(pattern) == 0 {
		return nil
	}
	dash := make([]float32, len(pattern))
	var period float64
	for i, length := range pattern {
		length *= v.scale
		if !(length >= 0 && length <= math.MaxFloat32) {
			return nil
		}
		dash[i] = float32(length)
		period += float64(dash[i])
	}
	if period <= 0 || period*2 > math.MaxFloat32 {
		return nil
	}
	return dash
}

func (v diagramViewport) point(x, y float64) (float32, float32) {
	return position(v.box.X, x*v.scale), position(v.box.Y, y*v.scale)
}

func (v diagramViewport) rect(x, y, w, h float64) mygo.Rect {
	left, top := v.point(x, y)
	return mygo.Rect{X: left, Y: top, W: positiveSize(w * v.scale), H: positiveSize(h * v.scale)}
}

func position(origin float32, offset float64) float32 {
	if value := float64(origin) + offset; math.Abs(value) <= math.MaxFloat32 {
		return float32(value)
	}
	return origin
}

func (a diagramPainter) color(paint, fallback string) mygo.Color {
	return diagramColor(a.tokens, paint, fallback)
}

func (a diagramPainter) fillColor(kind string, style scene.Style, fallback string) mygo.Color {
	paint := style.Fill
	if kind == "text" && strings.TrimSpace(paint) == "" {
		if against := strings.TrimSpace(style.InkAgainst); against != "" {
			resolved := against
			if strings.EqualFold(against, "currentcolor") {
				resolved = a.tokens.CSS("fg")
			} else if css := a.tokens.CSS(against); css != "" {
				resolved = css
			}
			paint = scene.InkOn(resolved, fallback)
		}
	}
	fill := a.color(paint, fallback)
	if opacity := style.FillOpacity(); opacity < 1 && fill.A != 0 {
		fill = fill.Alpha(float32(opacity))
	}
	return fill
}

func diagramColor(tokens *token.Theme, paint, fallback string) mygo.Color {
	paint = strings.TrimSpace(paint)
	if strings.EqualFold(paint, "none") {
		return mygo.Color{}
	}
	if strings.EqualFold(paint, "currentColor") {
		return theme.Color(tokens.Colors.Foreground)
	}
	if paint != "" {
		if color, ok := tokens.Color(paint); ok {
			return theme.Color(color)
		}
		if color, err := token.ParseColor(paint); err == nil {
			return theme.Color(color)
		}
	}
	color, _ := tokens.Color(fallback)
	return theme.Color(color)
}

// One cubic Bézier per quadrant approximates the SVG ellipse or circular corner.
const bezierCircle = 0.5522847498307936

func ellipse(path *mygo.Path, x, y, rx, ry float32) {
	kx, ky := rx*bezierCircle, ry*bezierCircle
	path.MoveTo(x+rx, y).
		CubeTo(x+rx, y+ky, x+kx, y+ry, x, y+ry).
		CubeTo(x-kx, y+ry, x-rx, y+ky, x-rx, y).
		CubeTo(x-rx, y-ky, x-kx, y-ry, x, y-ry).
		CubeTo(x+kx, y-ry, x+rx, y-ky, x+rx, y).Close()
}

func roundedRect(path *mygo.Path, x, y, w, h, radius float32) {
	right, bottom := x+w, y+h
	if radius == 0 {
		path.MoveTo(x, y).LineTo(right, y).LineTo(right, bottom).LineTo(x, bottom).Close()
		return
	}
	r, k := radius, radius*bezierCircle
	path.MoveTo(x+r, y).LineTo(right-r, y).
		CubeTo(right-r+k, y, right, y+r-k, right, y+r).
		LineTo(right, bottom-r).
		CubeTo(right, bottom-r+k, right-r+k, bottom, right-r, bottom).
		LineTo(x+r, bottom).
		CubeTo(x+r-k, bottom, x, bottom-r+k, x, bottom-r).
		LineTo(x, y+r).
		CubeTo(x, y+r-k, x+r-k, y, x+r, y).Close()
}
