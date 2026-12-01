package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
)

func TestDiagramSubtreeThemesAndMetadata(t *testing.T) {
	parsed := parseDiagram(t, `pie title Sales
accTitle: Sales &amp; costs
accDescr {
    Domestic revenue
    Overseas costs
}
"Revenue": 1
"Costs": 1`, pele.Options{Config: map[string]any{"pie": map[string]any{"legendPosition": "none", "donutHole": 0.5}}})
	drawing, err := parsed.Layout()
	if err != nil {
		t.Fatal(err)
	}
	left, right := token.Default().Clone(), token.Default().Clone()
	left.Colors.Series[0] = token.RGB(19, 110, 140)
	left.Colors.Series[1] = token.RGB(170, 50, 30)
	right.Colors.Series[0] = token.RGB(130, 60, 185)
	right.Colors.Series[1] = token.RGB(10, 125, 45)
	tt := mygo.NewTester(func(c *mygo.Context) {
		mygo.Row(c).Gap(18).Padding(8).AlignItems(mygo.Start).Children(func() {
			theme.Scoped(c, left).Padding(6).Children(func() { Diagram(c, parsed) })
			theme.Scoped(c, right).Padding(6).Children(func() {
				Diagram(c, parsed, DiagramProps{Drawing: &drawing, Width: 128, Label: "Compact sales", Description: "Two equal slices"})
			})
		})
	}, 460, 340)

	img := tt.Image()
	for _, pane := range []struct {
		label, description string
		width              float32
		tokens             *token.Theme
	}{
		{"Sales & costs", "Domestic revenue\nOverseas costs", 256, left},
		{"Compact sales", "Two equal slices", 128, right},
	} {
		info := diagramAccess(t, tt, mygo.RoleImage, pane.label)
		if info.Description != pane.description || info.Bounds.W != pane.width || info.Focusable {
			t.Fatalf("unexpected diagram semantics for %q: %+v", pane.label, info)
		}
		y := int(info.Bounds.Y + .65*info.Bounds.H)
		for i, horizontal := range []float32{.8, .2} {
			x := int(info.Bounds.X + horizontal*info.Bounds.W)
			assertPixel(t, img, pane.label, x, y, rgba(pane.tokens.Colors.Series[i]))
		}
		x := int(info.Bounds.X + info.Bounds.W/2)
		assertPixel(t, img, "donut hole", x, y, rgba(pane.tokens.Colors.Background))
	}
}

func TestDiagramRebuildAndLayoutReuse(t *testing.T) {
	pie := parseDiagram(t, "pie title Distribution\n\"North\": 3\n\"South\": 2")
	info := parseDiagram(t, "info\naccTitle: Engine version\naccDescr: Current Pele version")
	invalid := new(pele.Diagram)
	badDrawing := scene.Drawing{Width: math.NaN(), Height: 80}
	tokens := token.Default().Clone()
	tokens.Colors.Background = token.RGB(239, 244, 247)
	var step int
	var elements []diagramElement
	tt := mygo.NewTester(func(c *mygo.Context) {
		theme.Apply(c, tokens)
		if mygo.ButtonBase(c).Size(90, 26).Label("Next").Clicked() {
			step++
		}
		var parsed *pele.Diagram
		var props DiagramProps
		switch step {
		case 1:
			parsed = invalid
		case 2:
			parsed = pie
		case 3:
			parsed, props.Height = pie, 180
		case 4:
			parsed, props.LayoutWidth = pie, 180
		case 5:
			parsed = info
		case 6:
			parsed, props.Drawing = info, &badDrawing
		}
		e := Diagram(c.Key("drawing"), parsed, props)
		elements = mygo.Local(e, diagramStateKey{}, func() diagramState { return diagramState{} }).drawing.elements
	}, 450, 520)
	advance := func() {
		t.Helper()
		if err := tt.Click("Next"); err != nil {
			t.Fatal(err)
		}
	}

	if Diagram(nil, nil).Valid() {
		t.Fatal("invalid context returned a live element")
	}
	diagramAccess(t, tt, mygo.RoleStatus, "No diagram")
	if !tt.HasText("No diagram") {
		t.Fatal("empty state is missing visible text")
	}
	advance()
	alert := diagramAccess(t, tt, mygo.RoleAlert, "Diagram unavailable")
	if !strings.Contains(alert.Description, "Diagram has not been parsed.") || !tt.HasText("Diagram has not been parsed.") {
		t.Fatalf("layout diagnostic is missing: %+v", alert)
	}

	advance()
	full := diagramAccess(t, tt, mygo.RoleImage, "Distribution").Bounds
	initialElements := elements
	advance()
	resized := diagramAccess(t, tt, mygo.RoleImage, "Distribution").Bounds
	if resized.H != 180 || math.Abs(float64(resized.W/resized.H-full.W/full.H)) > .01 || &elements[0] != &initialElements[0] {
		t.Fatalf("one-axis sizing or layout reuse failed: full %v, resized %v", full, resized)
	}
	advance()
	compact := diagramAccess(t, tt, mygo.RoleImage, "Distribution").Bounds
	if compact.W >= full.W || &elements[0] == &initialElements[0] {
		t.Fatalf("layout width did not rebuild the geometry: full %v, compact %v", full, compact)
	}

	advance()
	version := diagramAccess(t, tt, mygo.RoleImage, "Engine version")
	if _, ok := tt.Access("Distribution"); ok || version.Description != "Current Pele version" {
		t.Fatalf("old diagram semantics survived replacement: %+v", version)
	}
	r := version.Bounds
	if pixels := inkBounds(tt.Image(), image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)), rgba(tokens.Colors.Background)); pixels.Empty() {
		t.Fatal("the replacement info diagram painted no version label")
	}
	advance()
	alert = diagramAccess(t, tt, mygo.RoleAlert, "Diagram unavailable")
	if !strings.Contains(alert.Description, "drawing does not have usable dimensions") {
		t.Fatalf("invalid drawing did not surface a diagnostic: %+v", alert)
	}
}

func TestDiagramPaintsSceneGeometry(t *testing.T) {
	drawing := scene.Drawing{Width: 160, Height: 120, Title: "Shapes"}
	drawing.Rect(0, 0, 160, 120, 0, scene.Style{Fill: "bg", Stroke: "none"})
	drawing.Rect(8, 8, 36, 26, 10, scene.Style{Fill: "#e94f37", Stroke: "none"})
	drawing.Ellipse(66, 22, 18, 9, scene.Style{Fill: "currentColor", Stroke: "border", Width: 2})
	drawing.Polygon([]scene.Point{{X: 96, Y: 8}, {X: 142, Y: 8}, {X: 142, Y: 45}, {X: 120, Y: 45}, {X: 120, Y: 24}, {X: 96, Y: 24}}, scene.Style{Fill: "rgb(40, 170, 70)", Stroke: "none"})
	drawing.Polyline([]scene.Point{{X: 8, Y: 51}, {X: 40, Y: 83}, {X: 58, Y: 65}}, scene.Style{Width: 3})
	drawing.Polyline([]scene.Point{{X: 70, Y: 52}, {X: 110, Y: 92}}, scene.Style{Stroke: "rebeccapurple", Width: 3, Dash: []float64{8, 6}})
	drawing.Rect(112, 66, 32, 22, 0, scene.Style{Fill: "none", Stroke: "accent", Width: 3, Dash: []float64{8, 7}})
	drawing.Rect(-9, 97, 15, 30, 0, scene.Style{Fill: "accent", Stroke: "none"})

	tokens := token.Default().Clone()
	tokens.Colors.Background = token.RGB(240, 243, 245)
	tokens.Colors.Foreground = token.RGB(34, 55, 81)
	tokens.Colors.SurfaceAlt = token.RGB(216, 225, 230)
	tokens.Colors.Border = token.RGB(21, 124, 110)
	tokens.Colors.Line = token.RGB(18, 71, 145)
	tokens.Colors.Accent = token.RGB(175, 60, 103)
	parsed := parseDiagram(t, "info")
	tt := mygo.NewTester(func(c *mygo.Context) {
		theme.Apply(c, tokens)
		mygo.Column(c).Padding(17, 0, 0, 13).Background(theme.Color(tokens.Colors.SurfaceAlt)).Size(275, 250).Children(func() {
			Diagram(c, parsed, DiagramProps{Drawing: &drawing, Width: 240, Height: 220})
		})
	}, 275, 250)
	bounds := diagramAccess(t, tt, mygo.RoleImage, "Shapes").Bounds
	if bounds != (mygo.Rect{X: 13, Y: 17, W: 240, H: 220}) {
		t.Fatalf("diagram bounds = %v", bounds)
	}
	img := tt.Image()
	bg, gutter := tokens.Colors.Background, tokens.Colors.SurfaceAlt
	for _, sample := range []struct {
		name string
		x, y float64
		want token.Color
	}{
		{"rounded fill", 24, 19, token.RGB(233, 79, 55)},
		{"round corner", 9, 9, bg},
		{"ellipse radius", 80, 22, tokens.Colors.Foreground},
		{"ellipse stroke", 66, 13, tokens.Colors.Border},
		{"ellipse exterior", 66, 34, bg},
		{"concave polygon fill", 134, 35, token.RGB(40, 170, 70)},
		{"polygon notch", 109, 35, bg},
		{"first diagonal", 24, 67, tokens.Colors.Line},
		{"second diagonal", 48, 75, tokens.Colors.Line},
		{"diagonal exterior", 24, 54, bg},
		{"first dash", 73, 55, token.RGB(102, 51, 153)},
		{"dash gap", 78, 60, bg},
		{"second dash", 82, 64, token.RGB(102, 51, 153)},
		{"rectangle dash", 116, 66, tokens.Colors.Accent},
		{"rectangle dash gap", 123, 66, bg},
		{"left edge fill", 2, 105, tokens.Colors.Accent},
		{"left clip", -2, 105, gutter},
		{"bottom clip", 3, 123, gutter},
		{"top letterbox", 80, -5, gutter},
	} {
		// The 160×120 drawing fits the 240×220 box at 1.5× with a 20 DIP inset vertically.
		x := int(math.Floor(float64(bounds.X) + 1.5*sample.x))
		y := int(math.Floor(float64(bounds.Y) + 20 + 1.5*sample.y))
		assertPixel(t, img, sample.name, x, y, rgba(sample.want))
	}
}

func TestDiagramPaintsBaselinesAndAnchors(t *testing.T) {
	drawing := scene.Drawing{Width: 260, Height: 148}
	drawing.Label(120, 26, "H<br />中\\n<br>#937;", 18, "middle", scene.Style{})
	drawing.Label(16, 124, "HH", 18, "start", scene.Style{})
	drawing.Label(239, 124, "HH", 18, "end", scene.Style{})
	parsed := parseDiagram(t, "info")
	tokens := token.Default().Clone()
	tt := mygo.NewTester(func(c *mygo.Context) {
		theme.Apply(c, tokens)
		Diagram(c, parsed, DiagramProps{Drawing: &drawing})
	}, 265, 150)
	diagramAccess(t, tt, mygo.RoleImage, "Info diagram")
	img, bg := tt.Image(), rgba(tokens.Colors.Background)
	first := inkBounds(img, image.Rect(94, 4, 146, 31), bg)
	cjk := inkBounds(img, image.Rect(94, 32, 146, 55), bg)
	blank := inkBounds(img, image.Rect(94, 56, 146, 77), bg)
	entity := inkBounds(img, image.Rect(94, 78, 146, 101), bg)
	for i, row := range []image.Rectangle{first, cjk, entity} {
		if row.Empty() || math.Abs(float64(row.Min.X+row.Max.X)/2-120) > 2.5 || row.Dx() > 20 {
			t.Errorf("center-anchored row %d has ink at %v", i+1, row)
		}
	}
	if first.Max.Y < 24 || first.Max.Y > 27 || entity.Max.Y < 93 || entity.Max.Y > 97 || !blank.Empty() {
		t.Errorf("first, empty, and last lines do not follow SVG baselines: %v, %v, %v", first, blank, entity)
	}
	start := inkBounds(img, image.Rect(0, 103, 80, 134), bg)
	end := inkBounds(img, image.Rect(180, 103, 260, 134), bg)
	if start.Empty() || start.Min.X < 15 || start.Min.X > 19 || end.Empty() || end.Max.X < 236 || end.Max.X > 240 {
		t.Errorf("start and end anchors paint at %v and %v", start, end)
	}
}

func TestDiagramSeriesTransparencyAndInkAgainst(t *testing.T) {
	drawing := scene.Drawing{Width: 220, Height: 120, Title: "Color features"}
	drawing.Series[0] = "#102030" // dark series override
	drawing.Series[1] = "#f5f5dc" // light series override
	drawing.Rect(8, 8, 44, 44, 0, scene.Style{Fill: "series-1", Stroke: "none"})
	drawing.Rect(64, 8, 44, 44, 0, scene.Style{Fill: "#ff0000", FillTransparency: 0.5, Stroke: "#0000ff", Width: 6})
	drawing.Rect(120, 8, 44, 44, 0, scene.Style{Fill: "series-1", Stroke: "none"})
	drawing.Label(142, 38, "██", 22, "middle", scene.Style{InkAgainst: "series-1"})
	drawing.Rect(172, 8, 44, 44, 0, scene.Style{Fill: "series-2", Stroke: "none"})
	drawing.Label(194, 38, "██", 22, "middle", scene.Style{InkAgainst: "series-2"})
	drawing.Label(30, 96, "██", 22, "middle", scene.Style{InkAgainst: "rgb(0 0 0 / 25%)"})

	tokens := token.Default().Clone()
	tokens.Colors.Background = token.RGB(255, 255, 255)
	tokens.Colors.Foreground = token.RGB(20, 145, 70)
	origSeries0 := tokens.Colors.Series[0]
	origSeries1 := tokens.Colors.Series[1]
	parsed := parseDiagram(t, "info")
	tt := mygo.NewTester(func(c *mygo.Context) {
		theme.Apply(c, tokens)
		Diagram(c, parsed, DiagramProps{Drawing: &drawing})
	}, 224, 124)
	if tokens.Colors.Series[0] != origSeries0 || tokens.Colors.Series[1] != origSeries1 {
		t.Fatal("Diagram mutated caller theme")
	}

	img := tt.Image()
	assertPixel(t, img, "series-1 override", 30, 30, color.RGBA{0x10, 0x20, 0x30, 255})
	assertPixel(t, img, "opaque stroke", 64, 30, color.RGBA{0, 0, 255, 255})
	semi := img.RGBAAt(86, 30)
	if semi.R != 255 || semi.G < 115 || semi.G > 140 || semi.B < 115 || semi.B > 140 {
		t.Fatalf("translucent red over white = %v, want ~rgba(255,128,128,255)", semi)
	}
	assertHasColor(t, img, image.Rect(124, 12, 160, 48), color.RGBA{255, 255, 255, 255}, "white ink on dark series")
	assertHasColor(t, img, image.Rect(176, 12, 212, 48), color.RGBA{0x1f, 0x1f, 0x1f, 255}, "dark ink on light series")
	assertHasColor(t, img, image.Rect(8, 66, 60, 108), rgba(tokens.Colors.Foreground), "fg fallback on translucent InkAgainst")
}

func TestDiagramAccessibleDefaultsAndSummary(t *testing.T) {
	flow := parseDiagram(t, `flowchart TD
  A[Receive &amp; triage] --> B[Verify fix]
  B --> C[Receive &amp; triage]`)
	seq := parseDiagram(t, `sequenceDiagram
  Alice->>Bob: Ping`)
	explicit := parseDiagram(t, `flowchart TD
  accTitle: Explicit flow
  accDescr: Explicit accDescr
  A[Ignored for description] --> B[Done]`)

	longDrawing := scene.Drawing{Width: 200, Height: 100}
	longDrawing.Label(10, 20, "---", 12, "start", scene.Style{})
	longDrawing.Label(10, 30, "   ", 12, "start", scene.Style{})
	for i := range 15 {
		longDrawing.Label(10, float64(40+i*4), "Segment "+strings.Repeat("x", 12)+string(rune('A'+i)), 12, "start", scene.Style{})
	}
	untyped := new(pele.Diagram)

	tt := mygo.NewTester(func(c *mygo.Context) {
		mygo.Column(c).Children(func() {
			Diagram(c.Key("flow"), flow)
			Diagram(c.Key("seq"), seq)
			Diagram(c.Key("explicit-acc"), explicit)
			Diagram(c.Key("explicit-props"), explicit, DiagramProps{Label: "Props title", Description: "Props description"})
			Diagram(c.Key("untyped"), untyped, DiagramProps{Drawing: &longDrawing})
			Diagram(c.Key("empty-props"), nil, DiagramProps{Label: "Empty title", Description: "Empty description"})
			Diagram(c.Key("empty-label-only"), nil, DiagramProps{Label: "Empty label only"})
		})
	}, 400, 900)

	flowInfo := diagramAccess(t, tt, mygo.RoleImage, "Flowchart diagram")
	if !strings.Contains(flowInfo.Description, "Receive & triage") || !strings.Contains(flowInfo.Description, "Verify fix") {
		t.Fatalf("unexpected flowchart summary: %q", flowInfo.Description)
	}
	if strings.Count(flowInfo.Description, "Receive & triage") != 1 {
		t.Fatalf("flowchart summary did not deduplicate labels: %q", flowInfo.Description)
	}

	seqInfo := diagramAccess(t, tt, mygo.RoleImage, "Sequence diagram")
	if !strings.Contains(seqInfo.Description, "Alice") || !strings.Contains(seqInfo.Description, "Ping") {
		t.Fatalf("unexpected sequence summary: %q", seqInfo.Description)
	}

	accInfo := diagramAccess(t, tt, mygo.RoleImage, "Explicit flow")
	if accInfo.Description != "Explicit accDescr" {
		t.Fatalf("accDescr was not preferred: %q", accInfo.Description)
	}

	propsInfo := diagramAccess(t, tt, mygo.RoleImage, "Props title")
	if propsInfo.Description != "Props description" {
		t.Fatalf("props description was not preferred: %q", propsInfo.Description)
	}

	untypedInfo := diagramAccess(t, tt, mygo.RoleImage, "Diagram")
	if untypedInfo.Description == "" || strings.Contains(untypedInfo.Description, "---") {
		t.Fatalf("unexpected untyped summary: %q", untypedInfo.Description)
	}
	if got := utf8.RuneCountInString(untypedInfo.Description); got > maxDiagramSummaryRunes {
		t.Fatalf("summary length = %d runes, want <= %d (%q)", got, maxDiagramSummaryRunes, untypedInfo.Description)
	}
	if !strings.HasSuffix(untypedInfo.Description, "…") {
		t.Fatalf("truncated summary should end with ellipsis: %q", untypedInfo.Description)
	}

	emptyPropsInfo := diagramAccess(t, tt, mygo.RoleStatus, "Empty title")
	if emptyPropsInfo.Description != "Empty description" {
		t.Fatalf("empty diagram props description = %q, want %q", emptyPropsInfo.Description, "Empty description")
	}
	emptyLabelInfo := diagramAccess(t, tt, mygo.RoleStatus, "Empty label only")
	if emptyLabelInfo.Description != "No diagram" {
		t.Fatalf("empty diagram fallback description = %q, want %q", emptyLabelInfo.Description, "No diagram")
	}
}

func TestDiagramPathThemeRadiusAndStyleRelayout(t *testing.T) {
	parsed := parseDiagram(t, "flowchart TD\n  A[Start] --> B[End]")

	// 1. Vector path rendering (PathCube + RoundCap + FillOpacity) and curved link hit-testing.
	pathDrawing := scene.Drawing{Width: 120, Height: 100, Title: "Vector paths"}
	pathDrawing.Path([]scene.PathCmd{
		{Op: scene.PathMove, X: 10, Y: 60},
		{Op: scene.PathCube, X1: 10, Y1: 10, X2: 90, Y2: 10, X: 90, Y: 60},
	}, scene.Style{ID: "arch", Stroke: "#cc3322", Width: 6, RoundCap: true, Href: "#arch", Tooltip: "Curve link"})
	pathDrawing.Path([]scene.PathCmd{
		{Op: scene.PathMove, X: 25, Y: 80},
		{Op: scene.PathLine, X: 60, Y: 80},
	}, scene.Style{Stroke: "#1144aa", Width: 10, RoundCap: true})
	pathDrawing.Path([]scene.PathCmd{
		{Op: scene.PathMove, X: 25, Y: 92},
		{Op: scene.PathLine, X: 60, Y: 92},
	}, scene.Style{Stroke: "#1144aa", Width: 10, RoundCap: false})
	pathDrawing.Path([]scene.PathCmd{
		{Op: scene.PathMove, X: 95, Y: 70},
		{Op: scene.PathLine, X: 115, Y: 70},
		{Op: scene.PathLine, X: 115, Y: 90},
		{Op: scene.PathLine, X: 95, Y: 90},
		{Op: scene.PathClose},
	}, scene.Style{Fill: "#00aa00", FillTransparency: 0.5, Stroke: "none"})

	tokens := token.Default().Clone()
	tokens.Colors.Background = token.RGB(255, 255, 255)
	var clicks []pele.LinkInfo
	ttPath := mygo.NewTester(func(c *mygo.Context) {
		theme.Apply(c, tokens)
		Diagram(c, parsed, DiagramProps{
			Drawing: &pathDrawing,
			OnLink:  func(info pele.LinkInfo) { clicks = append(clicks, info) },
		})
	}, 120, 100)

	img := ttPath.Image()
	bg := rgba(tokens.Colors.Background)
	assertPixel(t, img, "cubic arch apex", 50, 22, color.RGBA{0xcc, 0x33, 0x22, 0xff})
	assertPixel(t, img, "below arch hollow", 50, 50, bg)
	assertPixel(t, img, "round cap extends past start", 22, 80, color.RGBA{0x11, 0x44, 0xaa, 0xff})
	assertPixel(t, img, "butt cap stops at start", 22, 92, bg)
	if got := img.RGBAAt(105, 80); got == bg || got == (color.RGBA{0x00, 0xaa, 0x00, 0xff}) {
		t.Fatalf("translucent path fill = %v, want blended green", got)
	}
	ttPath.ClickAt(50, 50) // inside bounds, off the curve
	if len(clicks) != 0 {
		t.Fatalf("off-curve click triggered link: %+v", clicks)
	}
	ttPath.ClickAt(50, 22) // on the cubic Bézier curve
	if len(clicks) != 1 || clicks[0] != (pele.LinkInfo{ID: "arch", Href: "#arch"}) {
		t.Fatalf("on-curve click = %+v, want #arch", clicks)
	}

	// 2. ThemeRadius rect updates corner pixels with tokens.Diagram.Radius (4 vs 0).
	rectDrawing := scene.Drawing{Width: 60, Height: 60, Title: "Themed rect"}
	rectDrawing.Elements = append(rectDrawing.Elements, scene.Element{
		Kind: "rect", X: 10, Y: 10, W: 40, H: 40, ThemeRadius: true,
		Style: scene.Style{Fill: "#2255cc", Stroke: "none"},
	})
	radiusTheme := token.Default().Clone()
	radiusTheme.Colors.Background = token.RGB(255, 255, 255)
	radiusTheme.Diagram.Radius = 4
	ttRect := mygo.NewTester(func(c *mygo.Context) {
		theme.Apply(c, radiusTheme)
		Diagram(c, parsed, DiagramProps{Drawing: &rectDrawing})
	}, 60, 60)
	assertPixel(t, ttRect.Image(), "rounded corner outside radius=4", 10, 10, bg)
	assertPixel(t, ttRect.Image(), "rect center", 30, 30, color.RGBA{0x22, 0x55, 0xcc, 0xff})

	sharpTheme := radiusTheme.Clone()
	sharpTheme.Diagram.Radius = 0
	ttSharp := mygo.NewTester(func(c *mygo.Context) {
		theme.Apply(c, sharpTheme)
		Diagram(c, parsed, DiagramProps{Drawing: &rectDrawing})
	}, 60, 60)
	assertPixel(t, ttSharp.Image(), "sharp corner radius=0", 10, 10, color.RGBA{0x22, 0x55, 0xcc, 0xff})

	// 3. Changing colors alone reuses layout; changing Diagram.EdgeStyle triggers re-layout.
	var phase int
	var elements []diagramElement
	baseTheme := token.Default().Clone()
	recolored := baseTheme.Clone()
	recolored.Colors.Accent = token.RGB(200, 40, 40)
	orthogonal := recolored.Clone()
	orthogonal.Diagram.EdgeStyle = token.EdgeOrthogonal
	ttStyle := mygo.NewTester(func(c *mygo.Context) {
		active := baseTheme
		switch phase {
		case 1:
			active = recolored
		case 2:
			active = orthogonal
		}
		theme.Apply(c, active)
		if mygo.ButtonBase(c).Size(80, 24).Label("Step").Clicked() {
			phase++
		}
		e := Diagram(c.Key("flow"), parsed)
		elements = mygo.Local(e, diagramStateKey{}, func() diagramState { return diagramState{} }).drawing.elements
	}, 320, 320)

	initial := elements
	if err := ttStyle.Click("Step"); err != nil {
		t.Fatal(err)
	}
	if &elements[0] != &initial[0] {
		t.Fatal("color-only theme change triggered unexpected re-layout")
	}
	if err := ttStyle.Click("Step"); err != nil {
		t.Fatal(err)
	}
	if &elements[0] == &initial[0] {
		t.Fatal("changing Diagram.EdgeStyle did not trigger re-layout")
	}
}

func assertHasColor(t *testing.T, img *image.RGBA, area image.Rectangle, want color.RGBA, label string) {
	t.Helper()
	area = area.Intersect(img.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if img.RGBAAt(x, y) == want {
				return
			}
		}
	}
	t.Fatalf("%s: no pixel matched %v in %v", label, want, area)
}

func parseDiagram(t *testing.T, source string, opts ...pele.Options) *pele.Diagram {
	t.Helper()
	parsed, err := pele.Parse(source, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func diagramAccess(t *testing.T, tt *mygo.Tester, role mygo.Role, name string) mygo.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing role %v with name %q: %+v", role, name, tt.AccessAll())
	}
	return info
}

func assertPixel(t *testing.T, img *image.RGBA, name string, x, y int, want color.RGBA) {
	t.Helper()
	if got := img.RGBAAt(x, y); got != want {
		t.Errorf("%s at (%d, %d) = %v, want %v", name, x, y, got, want)
	}
}

func rgba(paint token.Color) color.RGBA {
	r, g, b, a := paint.ToSRGB()
	return color.RGBA{R: r, G: g, B: b, A: a}
}

func inkBounds(img *image.RGBA, area image.Rectangle, background color.RGBA) image.Rectangle {
	var ink image.Rectangle
	area = area.Intersect(img.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if img.RGBAAt(x, y) != background {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return ink
}
