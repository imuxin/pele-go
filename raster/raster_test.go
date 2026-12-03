package raster_test

import (
	"image"
	"math"
	"testing"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/raster"
	"github.com/imuxin/pele-go/scene"
)

// Go fonts only, so the test does not depend on the host's installed fonts.
var goFonts = raster.NewFonts(false)

func TestRenderDrawsStrokesShapesAndText(t *testing.T) {
	d := scene.Drawing{Width: 100, Height: 60, Elements: []scene.Element{
		{Kind: "polyline", Points: []scene.Point{{X: 10, Y: 10}, {X: 90, Y: 10}}, Style: scene.Style{Width: 2}},
		{Kind: "rect", X: 10, Y: 20, W: 30, H: 10, Style: scene.Style{Fill: "none", Dash: []float64{4}}},
		{Kind: "text", X: 70, Y: 50, Text: "Hi", Anchor: "middle", Size: 14},
	}}
	img, err := raster.Render(d, raster.Options{Scale: 2, Fonts: goFonts})
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds(); got != image.Rect(0, 0, 200, 120) {
		t.Fatalf("bounds = %v, want 200x120", got)
	}
	alpha := func(x, y int) uint8 { return img.RGBAAt(x, y).A }
	if alpha(100, 20) == 0 {
		t.Error("open polyline stroke was not drawn")
	}
	if alpha(20, 40) == 0 {
		t.Error("dashed rect border was not drawn at its first dash")
	}
	if alpha(50, 50) != 0 {
		t.Error("unfilled rect interior was painted")
	}
	if !painted(img, image.Rect(120, 70, 160, 102)) {
		t.Error("text label was not drawn around its anchor")
	}
}

func TestRenderLaidOutDiagram(t *testing.T) {
	diagram, err := pele.Parse("flowchart LR\n  A[Start] --> B{Ready?}\n  B -- yes --> C((Done))")
	if err != nil {
		t.Fatal(err)
	}
	drawing, err := diagram.Layout(pele.Options{Measurer: goFonts.Measure})
	if err != nil {
		t.Fatal(err)
	}
	img, err := raster.Render(drawing, raster.Options{Scale: 1.5, Fonts: goFonts})
	if err != nil {
		t.Fatal(err)
	}
	want := image.Pt(int(math.Ceil(drawing.Width*1.5)), int(math.Ceil(drawing.Height*1.5)))
	if img.Bounds().Size() != want || !painted(img, img.Bounds()) {
		t.Fatalf("bounds = %v, want %v with visible content", img.Bounds(), want)
	}
	if _, err := raster.Render(drawing, raster.Options{Scale: 1e6, Fonts: goFonts}); err != raster.ErrTooLarge {
		t.Errorf("huge scale error = %v, want ErrTooLarge", err)
	}
}

func painted(img *image.RGBA, box image.Rectangle) bool {
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if img.RGBAAt(x, y).A != 0 {
				return true
			}
		}
	}
	return false
}
