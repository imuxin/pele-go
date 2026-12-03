// Package raster draws laid-out Pele diagrams into images, for hosts that
// display bitmaps rather than SVG, such as terminal graphics protocols.
package raster

import (
	"errors"
	"image"
	"image/color"
	"math"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/math/fixed"
)

// maxPixels bounds the canvas so a huge drawing or scale cannot exhaust memory.
const maxPixels = 1 << 26

// ErrTooLarge is returned when the image would exceed the pixel limit.
var ErrTooLarge = errors.New("raster: image exceeds the pixel limit")

// Options controls rasterization.
type Options struct {
	// Theme resolves the drawing's semantic colors. Nil uses token.Default.
	Theme *token.Theme
	// Scale is the number of pixels per drawing unit. Nonpositive means 1.
	Scale float64
	// Fonts draws the text. Nil uses DefaultFonts. Lay the drawing out with
	// the same fonts' Measure so labels fit their boxes.
	Fonts *Fonts
}

// Render draws a laid-out drawing, such as the result of pele.Diagram.Layout,
// on a transparent canvas, the way the SVG renderer would display it.
// Image elements are drawn as the placeholder boxes SVG uses for unresolved
// sources.
func Render(d scene.Drawing, o Options) (*image.RGBA, error) {
	scale := o.Scale
	if !(scale > 0) || math.IsInf(scale, 0) {
		scale = 1
	}
	w, h := math.Ceil(positive(d.Width)*scale), math.Ceil(positive(d.Height)*scale)
	if !(w*h <= maxPixels) {
		return nil, ErrTooLarge
	}
	fonts := o.Fonts
	if fonts == nil {
		fonts = DefaultFonts()
	}
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	scanner := newPathScanner(img)
	p := painter{
		theme:  d.ResolveTheme(o.Theme),
		scale:  scale,
		fonts:  fonts,
		filler: rasterx.NewFiller(int(w), int(h), scanner),
		dasher: rasterx.NewDasher(int(w), int(h), scanner),
	}
	for _, e := range d.Elements {
		p.draw(e)
	}
	return img, nil
}

func positive(v float64) float64 {
	if v > 0 && !math.IsInf(v, 0) {
		return v
	}
	return 1
}

type painter struct {
	theme  *token.Theme
	scale  float64
	fonts  *Fonts
	filler *rasterx.Filler
	dasher *rasterx.Dasher
}

// outline emits a closed or open geometry, in drawing units, to an adder.
type outline func(p painter, a rasterx.Adder)

// The fill and stroke roles of each kind follow the SVG renderer's defaults.
func (p painter) draw(e scene.Element) {
	switch e.Kind {
	case "text":
		p.text(e)
	case "polyline", "polygon":
		if len(e.Points) < 2 {
			return
		}
		fill, stroke := "none", "line"
		if e.Kind == "polygon" {
			fill, stroke = "surface", "border"
		}
		p.shape(e, pointsOutline(e.Points, e.Kind == "polygon"), fill, stroke, e.Style.RoundCap)
	case "path":
		p.shape(e, pathOutline(e.Path), "none", "line", e.Style.RoundCap)
	case "rect", "image":
		if e.W > 0 && e.H > 0 {
			p.shape(e, rectOutline(e.X, e.Y, e.W, e.H, e.CornerRadius(p.theme)), "surface", "border", false)
		}
	case "ellipse":
		if e.W > 0 && e.H > 0 {
			p.shape(e, func(p painter, a rasterx.Adder) {
				rasterx.AddEllipse(e.X*p.scale, e.Y*p.scale, e.W*p.scale, e.H*p.scale, 0, a)
			}, "surface", "border", false)
		}
	}
}

func (p painter) shape(e scene.Element, geometry outline, fillRole, strokeRole string, round bool) {
	if fill, ok := p.color(e.Style.FillPaint(e.Kind, p.theme, fillRole), fillRole, e.Style.FillOpacity()); ok {
		geometry(p, p.filler)
		p.filler.SetColor(fill)
		p.filler.Draw()
		p.filler.Clear()
	}
	stroke, ok := p.color(e.Style.Stroke, strokeRole, 1)
	if !ok {
		return
	}
	width := e.Style.Width
	if !(width > 0) || math.IsInf(width, 0) {
		width = 1
	}
	capStyle, gap, join := rasterx.ButtCap, rasterx.FlatGap, rasterx.Miter
	if round {
		capStyle, gap, join = rasterx.RoundCap, rasterx.RoundGap, rasterx.Round
	}
	p.dasher.SetStroke(fixedUnit(width*p.scale), fixedUnit(4), capStyle, nil, gap, join, p.dashes(e.Style.Dash), 0)
	geometry(p, p.dasher)
	p.dasher.SetColor(stroke)
	p.dasher.Draw()
	p.dasher.Clear()
}

// dashes scales a valid SVG dash array. Like SVG, an invalid or all-zero
// array draws a solid line and an odd-length one repeats.
func (p painter) dashes(pattern []float64) []float64 {
	var hasLength bool
	for _, length := range pattern {
		if !(length >= 0) || math.IsInf(length, 0) {
			return nil
		}
		hasLength = hasLength || length > 0
	}
	if !hasLength {
		return nil
	}
	scaled := make([]float64, 0, 2*len(pattern))
	for _, length := range pattern {
		scaled = append(scaled, length*p.scale)
	}
	if len(scaled)%2 == 1 {
		scaled = append(scaled, scaled...)
	}
	return scaled
}

func (p painter) color(paint, fallback string, opacity float64) (color.NRGBA, bool) {
	r, g, b, a := scene.PaintColor(p.theme, paint, fallback).ToSRGB()
	a = uint8(math.Round(float64(a) * opacity))
	return color.NRGBA{R: r, G: g, B: b, A: a}, a != 0
}

func (p painter) point(x, y float64) fixed.Point26_6 {
	return rasterx.ToFixedP(x*p.scale, y*p.scale)
}

func fixedUnit(v float64) fixed.Int26_6 { return fixed.Int26_6(math.Round(v * 64)) }

func pointsOutline(points []scene.Point, closed bool) outline {
	return func(p painter, a rasterx.Adder) {
		a.Start(p.point(points[0].X, points[0].Y))
		for _, pt := range points[1:] {
			a.Line(p.point(pt.X, pt.Y))
		}
		a.Stop(closed)
	}
}

func pathOutline(cmds []scene.PathCmd) outline {
	return func(p painter, a rasterx.Adder) {
		open := false
		for _, cmd := range cmds {
			switch cmd.Op {
			case scene.PathMove:
				if open {
					a.Stop(false)
				}
				a.Start(p.point(cmd.X, cmd.Y))
				open = true
			case scene.PathLine:
				if open {
					a.Line(p.point(cmd.X, cmd.Y))
				}
			case scene.PathQuad:
				if open {
					a.QuadBezier(p.point(cmd.X1, cmd.Y1), p.point(cmd.X, cmd.Y))
				}
			case scene.PathCube:
				if open {
					a.CubeBezier(p.point(cmd.X1, cmd.Y1), p.point(cmd.X2, cmd.Y2), p.point(cmd.X, cmd.Y))
				}
			case scene.PathClose:
				if open {
					a.Stop(true)
					open = false
				}
			}
		}
		if open {
			a.Stop(false)
		}
	}
}

func rectOutline(x, y, w, h, radius float64) outline {
	return func(p painter, a rasterx.Adder) {
		s := p.scale
		rasterx.AddRoundRect(x*s, y*s, (x+w)*s, (y+h)*s, radius*s, radius*s, 0, rasterx.RoundGap, a)
	}
}

// text draws each line from its baseline, aligned at the element's anchor,
// with the decorations SVG's text-decoration would add.
func (p painter) text(e scene.Element) {
	fill, ok := p.color(e.Style.FillPaint("text", p.theme, "fg"), "fg", e.Style.FillOpacity())
	if !ok {
		return
	}
	size := e.Size
	if !(size > 0) || math.IsInf(size, 0) {
		size = 16
	}
	face := textFace{bold: e.Style.Bold, italic: e.Style.Italic, mono: e.Style.Mono}
	var anchor float64
	switch e.Anchor {
	case "middle":
		anchor = 0.5
	case "end":
		anchor = 1
	}
	p.filler.SetColor(fill)
	for i, text := range e.TextLines() {
		line := p.fonts.shapeLine(text, size, face)
		if len(line.runs) == 0 {
			continue
		}
		x, y := e.X-anchor*line.width, e.Y+float64(i)*e.LineHeight()
		p.glyphs(line, x, y)
		thickness := size / 16
		if e.Style.Underline {
			rectOutline(x, y+size*0.1, line.width, thickness, 0)(p, p.filler)
		}
		if e.Style.Strike {
			rectOutline(x, y-size*0.3, line.width, thickness, 0)(p, p.filler)
		}
		p.filler.Draw()
		p.filler.Clear()
	}
}

// glyphs adds the outlines of a shaped line at its baseline to the filler.
// Bitmap and color glyphs, such as emoji, have no outline and are skipped.
func (p painter) glyphs(line shapedLine, x, baseline float64) {
	for _, run := range line.runs {
		k := float64(run.Size) / 64 / float64(run.Face.Upem())
		for _, g := range run.Glyphs {
			gx, gy := x+float64(g.XOffset)/64, baseline-float64(g.YOffset)/64
			if glyph, ok := run.Face.GlyphData(g.GlyphID).(font.GlyphOutline); ok {
				p.outline(glyph, gx, gy, k)
			}
			x += float64(g.XAdvance) / 64
		}
	}
}

func (p painter) outline(glyph font.GlyphOutline, x, y, k float64) {
	at := func(pt ot.SegmentPoint) fixed.Point26_6 {
		return p.point(x+float64(pt.X)*k, y-float64(pt.Y)*k)
	}
	open := false
	for _, seg := range glyph.Segments {
		switch seg.Op {
		case ot.SegmentOpMoveTo:
			if open {
				p.filler.Stop(true)
			}
			p.filler.Start(at(seg.Args[0]))
			open = true
		case ot.SegmentOpLineTo:
			p.filler.Line(at(seg.Args[0]))
		case ot.SegmentOpQuadTo:
			p.filler.QuadBezier(at(seg.Args[0]), at(seg.Args[1]))
		case ot.SegmentOpCubeTo:
			p.filler.CubeBezier(at(seg.Args[0]), at(seg.Args[1]), at(seg.Args[2]))
		}
	}
	if open {
		p.filler.Stop(true)
	}
}
