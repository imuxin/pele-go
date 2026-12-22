package ui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/internal/uitest"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
)

func TestDiagramImageResolverFitsAndFallsBack(t *testing.T) {
	drawing := scene.Drawing{Width: 176, Height: 40, Title: "Picture fits"}
	drawing.Image(8, 8, 24, 24, "https://example.test/strip.png?one=1&amp;two=2", "meet", scene.Style{})
	drawing.Image(42, 8, 24, 24, "assets:strip", "slice", scene.Style{})
	drawing.Image(76, 8, 24, 24, "./strip.png", "fill", scene.Style{})
	drawing.Image(110, 8, 24, 24, "data:image/png;base64,AA==", "fill", scene.Style{})
	drawing.Image(144, 8, 24, 24, "./missing.png", "fill", scene.Style{})
	bitmap := stripedBitmap()
	tokens := token.Default().Clone()
	tokens.Colors.Background = token.RGB(240, 244, 246)
	tokens.Colors.Surface = token.RGB(184, 204, 222)
	parsed := parseDiagram(t, "info")
	var sources []string
	tt := uitest.New(t, func() {
		theme.Apply(tokens)
		Diagram(parsed, DiagramProps{
			Drawing:   &drawing,
			Resources: scene.ResourcePolicy{ImageSchemes: []string{"https", "assets", "data"}},
			ResolveImage: func(source string) mygo.ImageSource {
				sources = append(sources, source)
				if source == "./missing.png" {
					return (*mygo.Bitmap)(nil)
				}
				return bitmap
			},
		})
	}, 180, 45)
	diagramAccess(t, tt, mygo.RoleImage, "Picture fits")
	slices.Sort(sources)
	wantSources := []string{"./missing.png", "./strip.png", "assets:strip", "https://example.test/strip.png?one=1&two=2"}
	if got := slices.Compact(sources); !slices.Equal(got, wantSources) {
		t.Fatalf("resolver sources = %q, want %q", got, wantSources)
	}

	red, green, blue := token.RGB(222, 55, 61), token.RGB(49, 163, 93), token.RGB(42, 84, 201)
	img := tt.Image()
	for _, sample := range []struct {
		name string
		x, y int
		want token.Color
	}{
		{"contain letterbox", 10, 10, tokens.Colors.Background},
		{"contain left stripe", 11, 20, red},
		{"contain right stripe", 29, 20, blue},
		{"cover crops left stripe", 48, 11, green},
		{"cover crops right stripe", 59, 28, green},
		{"fill stretches top", 79, 10, red},
		{"fill stretches bottom", 96, 28, blue},
		{"refused source placeholder", 115, 12, tokens.Colors.Surface},
		{"missing source placeholder", 149, 12, tokens.Colors.Surface},
	} {
		assertPixel(t, img, sample.name, sample.x, sample.y, rgba(sample.want))
	}
}

func TestDiagramLinksFollowTransformedDrawingAndKeyboard(t *testing.T) {
	drawing := scene.Drawing{Width: 200, Height: 100, Title: "Clickable drawing", Description: "Link geometry"}
	drawing.Rect(10, 10, 48, 34, 8, scene.Style{ID: "docs", Href: "https://example.test/?a=x%26y&amp;b=z", Tooltip: "View &amp; edit"})
	drawing.Ellipse(80, 26, 14, 12, scene.Style{ID: "note", Href: "Team/Notes", Internal: true})
	drawing.Polygon([]scene.Point{{X: 106, Y: 10}, {X: 148, Y: 10}, {X: 148, Y: 45}, {X: 129, Y: 45}, {X: 129, Y: 26}, {X: 106, Y: 26}},
		scene.Style{ID: "section", Href: "#members", Stroke: "none"})
	drawing.Polyline([]scene.Point{{X: 16, Y: 64}, {X: 56, Y: 94}}, scene.Style{ID: "line", Href: "./line", Width: 3, Dash: []float64{8, 6}})
	drawing.Label(111, 80, "Text link", 16, "middle", scene.Style{ID: "text", Href: "./text"})
	drawing.Image(158, 55, 24, 24, "./strip.png", "meet", scene.Style{ID: "image", Href: "./image"})
	drawing.Rect(163, 9, 23, 27, 0, scene.Style{ID: "unsafe", Href: "javascript&colon;blocked", Tooltip: "Refused", Internal: true})
	tokens := token.Default().Clone()
	tokens.FocusRing = token.FocusRing{Color: token.RGB(217, 20, 174), Width: 3, Offset: 2}
	parsed, bitmap := parseDiagram(t, "info"), stripedBitmap()
	var clicks []pele.LinkInfo
	tt := uitest.New(t, func() {
		theme.Apply(tokens)
		mygo.Column().Style(s.Width(s.Fill), s.Padding(30, 66, 0, 24)).Children(func() {
			Diagram(parsed, DiagramProps{
				Drawing:      &drawing,
				Width:        280,
				Height:       210,
				ResolveImage: func(string) mygo.ImageSource { return bitmap },
				OnLink:       func(link pele.LinkInfo) { clicks = append(clicks, link) },
			}).Style(s.Width(s.Fill), s.MaxWidth(280), s.Origin(0, 0), s.Scale(1.25), s.X(18), s.Y(12))
		})
	}, 440, 340)
	group := diagramAccess(t, tt, mygo.RoleGroup, "Clickable drawing")
	if group.Description != "Link geometry" || group.Focusable || tt.FrameRequested() {
		t.Fatalf("interactive diagram did not settle with the right semantics: %+v", group)
	}
	if _, ok := tt.AccessByRole(mygo.RoleLink, "Refused"); ok {
		t.Fatal("a refused resource produced a focusable link")
	}

	click := func(x, y, width float32) {
		scale := width / 200
		tt.ClickAt(mygo.Point{X: 42 + 1.25*x*scale, Y: 42 + 1.25*((210-100*scale)/2+y*scale)})
	}
	tt.Key(0, mygo.KeyTab)
	focus := diagramAccess(t, tt, mygo.RoleLink, "View & edit")
	if !focus.Focused || !focus.Focusable {
		t.Fatalf("Tab did not focus the first native link: %+v", focus)
	}
	assertPixel(t, tt.Image(), "native focus ring", int(focus.Bounds.X+focus.Bounds.W/2), int(focus.Bounds.Y)-4, rgba(tokens.FocusRing.Color))
	tt.Key(0, mygo.KeySpace)
	tt.Key(0, mygo.KeyEnter)
	click(11, 11, 280) // rounded corner
	click(32, 22, 280)
	click(67, 15, 280) // ellipse bounding box outside the ellipse
	click(80, 26, 280)
	click(115, 36, 280) // concave polygon notch
	click(139, 37, 280)
	click(23, 89, 280) // inside the bounding box, away from the diagonal
	click(24, 70, 280) // first gap
	click(20, 67, 280)
	click(111, 74, 280)
	click(170, 58, 280) // contain letterbox
	click(170, 67, 280)
	click(170, 22, 280) // refused URL
	before := tt.Stats()
	tt.Resize(320, 340)
	resized := diagramAccess(t, tt, mygo.RoleLink, "View & edit").Bounds
	if delta := math.Abs(float64(resized.W - focus.Bounds.W*230/280)); delta > .01 {
		t.Fatalf("first resize frame has stale links: %v -> %v", focus.Bounds, resized)
	}
	if after := tt.Stats(); after.Made != before.Made || after.Shaped != before.Shaped {
		t.Fatalf("resize recreated nodes or shaped labels: %+v -> %+v", before, after)
	}
	click(32, 22, 230)
	// The tester may request a follow-up paint after a window resize.
	// Hit testing already used the new geometry on the first frame.
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("resized interactive diagram did not settle")
	}
	docs := pele.LinkInfo{ID: "docs", Href: "https://example.test/?a=x%26y&b=z"}
	want := []pele.LinkInfo{
		docs, docs,
		{ID: "note", Href: "Team/Notes", Internal: true},
		{ID: "section", Href: "#members"},
		{ID: "line", Href: "./line"},
		{ID: "text", Href: "./text"},
		{ID: "image", Href: "./image"},
		docs,
	}
	if !slices.Equal(clicks, want) {
		t.Fatalf("activations = %+v, want %+v", clicks, want)
	}
}

func TestDiagramParsedResourcesUseCurrentPolicyAndCallbacks(t *testing.T) {
	parsed := parseDiagram(t, `flowchart TB
  accTitle: Resource flow
  Preview@{img: "assets:preview", w: 60, h: 36}
  Notes["Folder/Notes"]:::internal-link
  click Preview "app:open" "Open preview"`)
	policy := scene.ResourcePolicy{ImageSchemes: []string{"assets"}, LinkSchemes: []string{"app"}}
	tokens := token.Default().Clone()
	tokens.Colors.Surface = token.RGB(198, 219, 227)
	red, blue := token.RGB(207, 36, 87), token.RGB(25, 116, 213)
	redImage, blueImage := solidBitmap(red), solidBitmap(blue)
	type activation struct {
		phase int
		link  pele.LinkInfo
	}
	var (
		step     = mygo.NewSignal(0)
		resolves []int
		clicks   []activation
		mounted  *diagramView
	)
	tt := uitest.New(t, func() {
		theme.Apply(tokens)
		mygo.ButtonBase().Style(s.Width(125), s.Height(28)).Label("Change resources").OnClick(func() {
			step.Set(step.Peek() + 1)
			switch step.Peek() {
			case 2:
				policy.ImageSchemes[0], policy.LinkSchemes[0] = "https", "https"
			case 3:
				policy.ImageSchemes[0], policy.LinkSchemes[0] = "assets", "app"
				policy.DisableLinks, policy.DisableImages = true, true
			case 4:
				policy.DisableLinks, policy.DisableImages = false, false
			}
		})
		mounted = mountDiagram(func() (*pele.Diagram, DiagramProps) {
			phase := step.Get()
			props := DiagramProps{Resources: policy}
			if phase != 4 {
				props.ResolveImage = func(source string) mygo.ImageSource {
					if source != "assets:preview" {
						t.Errorf("unexpected image source %q in phase %d", source, phase)
					}
					resolves = append(resolves, phase)
					if phase == 0 {
						return redImage
					}
					return blueImage
				}
				props.OnLink = func(link pele.LinkInfo) { clicks = append(clicks, activation{phase, link}) }
			}
			return parsed, props
		})
	}, 300, 320)
	press := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	opened := diagramAccess(t, tt, mygo.RoleLink, "Open preview").Bounds
	x, y := int(opened.X)+8, int(opened.Y)+5
	assertPixel(t, tt.Image(), "initial resolver", x, y, rgba(red))
	press("Open preview")
	firstLayout := mounted.frame.Peek().drawing.elements
	press("Change resources")
	assertPixel(t, tt.Image(), "updated resolver", x, y, rgba(blue))
	press("Open preview")
	if &firstLayout[0] != &mounted.frame.Peek().drawing.elements[0] {
		t.Fatal("changing callbacks recreated the parsed layout")
	}

	press("Change resources")
	if &firstLayout[0] == &mounted.frame.Peek().drawing.elements[0] {
		t.Fatal("an in-place scheme change reused the previous layout")
	}
	if _, ok := tt.AccessByRole(mygo.RoleLink, "Open preview"); ok {
		t.Fatal("an old link survived removal of its scheme")
	}
	diagramAccess(t, tt, mygo.RoleLink, "Folder/Notes")
	press("Folder/Notes")
	assertPixel(t, tt.Image(), "scheme refused placeholder", x, y, rgba(tokens.Colors.Surface))

	press("Change resources")
	diagramAccess(t, tt, mygo.RoleImage, "Resource flow")
	if _, ok := tt.AccessByRole(mygo.RoleLink, ""); ok {
		t.Fatal("disabling links left a native link in the access tree")
	}
	tt.ClickAt(mygo.Point{X: opened.X + opened.W/2, Y: opened.Y + opened.H/2})
	assertPixel(t, tt.Image(), "disabled images fallback", x, y, rgba(tokens.Colors.Surface))
	press("Change resources")
	diagramAccess(t, tt, mygo.RoleImage, "Resource flow")
	if _, ok := tt.AccessByRole(mygo.RoleLink, ""); ok {
		t.Fatal("static view retained native links after removing the callback")
	}
	assertPixel(t, tt.Image(), "static fallback", x, y, rgba(tokens.Colors.Surface))
	press("Change resources")
	press("Open preview")
	assertPixel(t, tt.Image(), "restored resolver", x, y, rgba(blue))
	for _, phase := range resolves {
		if phase >= 2 && phase <= 4 {
			t.Fatalf("resolver ran in blocked or static phase %d", phase)
		}
	}
	preview := pele.LinkInfo{ID: "Preview", Href: "app:open"}
	want := []activation{{0, preview}, {1, preview}, {2, pele.LinkInfo{ID: "Notes", Href: "Folder/Notes", Internal: true}}, {5, preview}}
	if !slices.Equal(clicks, want) {
		t.Fatalf("callbacks = %+v, want %+v", clicks, want)
	}
}

func TestDiagramHiDPIRetinaSVGImage(t *testing.T) {
	redSVG := mygo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="240" height="20" viewBox="0 0 240 20"><rect width="240" height="20" fill="#d7253c"/></svg>`))
	triSVG := mygo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="240" height="20" viewBox="0 0 240 20"><rect x="0" width="80" height="20" fill="#1144aa"/><rect x="80" width="80" height="20" fill="#22aa44"/><rect x="160" width="80" height="20" fill="#cc3322"/></svg>`))
	parsed := parseDiagram(t, "info")

	var clicks []pele.LinkInfo
	drawing := scene.Drawing{Width: 220, Height: 220, Title: "Retina banner"}
	drawing.Image(10, 10, 200, 200, "logo.svg", "slice", scene.Style{ID: "logo", Href: "#logo"})

	tt := uitest.New(t, func() {
		Diagram(parsed, DiagramProps{
			Drawing:      &drawing,
			ResolveImage: func(string) mygo.ImageSource { return redSVG },
			OnLink:       func(info pele.LinkInfo) { clicks = append(clicks, info) },
		})
	}, 224, 224)

	wantRed := color.RGBA{0xd7, 0x25, 0x3c, 255}
	for i, scale := range []float32{1, 2, 3, 1} {
		tt.SetScale(scale)
		img := tt.Image()
		bg := img.RGBAAt(0, 0)
		var redCount int
		x0, y0 := int(10*scale), int(10*scale)
		x1, y1 := int(210*scale), int(210*scale)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if img.RGBAAt(x, y) == wantRed {
					redCount++
				}
			}
		}
		if wantCount := (x1 - x0) * (y1 - y0); redCount != wantCount {
			t.Fatalf("scale %.0f filled %d/%d red pixels (center=%v)", scale, redCount, wantCount, img.RGBAAt(int(110*scale), int(110*scale)))
		}
		assertPixel(t, img, "outside clip", int(4*scale), int(110*scale), bg)
		tt.ClickAt(mygo.Point{X: 110, Y: 110})
		if len(clicks) != i+1 || clicks[i] != (pele.LinkInfo{ID: "logo", Href: "#logo"}) {
			t.Fatalf("scale %.0f clicks = %+v", scale, clicks)
		}
	}

	// Verify Cover framing keeps the middle third centered under HiDPI downscaling.
	framed := scene.Drawing{Width: 220, Height: 220, Title: "Framed banner"}
	framed.Image(10, 10, 200, 200, "tri.svg", "slice", scene.Style{})
	ttFramed := uitest.New(t, func() {
		Diagram(parsed, DiagramProps{
			Drawing:      &framed,
			ResolveImage: func(string) mygo.ImageSource { return triSVG },
		})
	}, 224, 224)
	ttFramed.SetScale(2)
	assertPixel(t, ttFramed.Image(), "cover center band at 2x", 220, 220, color.RGBA{0x22, 0xaa, 0x44, 255})
}

func stripedBitmap() *mygo.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 12, 4))
	stripes := []color.RGBA{rgba(token.RGB(222, 55, 61)), rgba(token.RGB(49, 163, 93)), rgba(token.RGB(42, 84, 201))}
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			img.SetRGBA(x, y, stripes[x/4])
		}
	}
	return mygo.NewBitmap(img)
}

func solidBitmap(paint token.Color) *mygo.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, rgba(paint))
	return mygo.NewBitmap(img)
}

func TestReactiveImageKeepsLayoutAndResolverScope(t *testing.T) {
	parsed := parseDiagram(t, "info")
	drawing := &scene.Drawing{Width: 100, Height: 100, Title: "Resource"}
	drawing.Image(10, 10, 80, 80, "preview.png", "meet", scene.Style{Href: "#image", Tooltip: "Preview"})
	red, blue := token.RGB(202, 15, 37), token.RGB(31, 71, 206)
	image := mygo.NewSignal(solidBitmap(red))
	calls := 0
	var view *diagramView
	tt := uitest.New(t, func() {
		view = mountDiagram(func() (*pele.Diagram, DiagramProps) {
			return parsed, DiagramProps{Drawing: drawing, OnLink: func(pele.LinkInfo) {}, ResolveImage: func(string) mygo.ImageSource {
				calls++
				return image.Get()
			}}
		})
	}, 120, 120)
	assertPixel(t, tt.Image(), "initial image", 50, 50, rgba(red))
	original := view.frame.Peek().drawing
	before := tt.Stats()
	image.Set(solidBitmap(blue))
	tt.Frame()
	assertPixel(t, tt.Image(), "replacement image", 50, 50, rgba(blue))
	if next := view.frame.Peek(); next.drawing != original || tt.Stats().Made != before.Made || calls != 2 {
		t.Fatalf("replacing one resource rebuilt the layout or links, resolver calls %d", calls)
	}
}
