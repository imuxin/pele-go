package wardley_test

import (
	"encoding/xml"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/diagrams/wardley"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestMapGeometry(t *testing.T) {
	t.Parallel()
	source := `---
title: Fallback
config:
  wardley-beta:
    showGrid: true
---
wardley-beta title Value Chain
accTitle: Value    map
accDescr {
  A map of services
  and their dependencies
}
size [800, 600]
evolution Genesis@0.2 / Discovery -> Custom@0.6 -> Utility@1.0
anchor Business [0.95, 0.45]
component real-time processing [0.25, 0.2] label [-40, 20] (buy) inertia
component High [0.8, 0.7]
component Percent [80.0, 70.0]
component Store [0.45, 0.57]
pipeline Store {
  component Raw queue [0.35]
  component Fast database [0.53]
}
Business->High
real-time processing -.-> High; dependency
real-time processing +'cash'<> High; unused
High -> Fast database
Raw queue -> Store
High -> Missing
High -> High
evolve real-time processing 0.65
evolve real-time processing 0.80
evolve Missing 200.0
annotation 2,[0.5, 0.7] "Second"
annotation 1,[0.6, 0.65] "First"
note "Check %% dependencies" [0.25, 0.4] %% trailing
accelerator "AI adoption" [0.55, 0.25]
deaccelerator Legacy [0.15, 0.75]`
	d := layout(t, parse(t, source), scene.Options{})
	if d.Title != "Value map" || d.Description != "A map of services\nand their dependencies" {
		t.Errorf("accessible text = %q / %q", d.Title, d.Description)
	}
	text(t, d, "Value Chain")
	for _, label := range []string{"Genesis / Discovery", "Custom", "Utility", "Evolution", "Visibility", "Business", "dependency", "cash", "Check %% dependencies", "AI adoption", "Legacy"} {
		text(t, d, label)
	}
	for _, absent := range []string{"Fallback", "unused", "Missing"} {
		if slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Text == absent }) {
			t.Errorf("unexpected text %q", absent)
		}
	}

	axis := element(t, d, "pele-wardley-axis", "").Points
	w, h := axis[2].X-axis[0].X, axis[1].Y-axis[0].Y
	near(t, w, 704)
	near(t, h, 504)
	stages := elements(d, "pele-wardley-stage")
	if len(stages) != 2 || len(elements(d, "pele-wardley-grid")) != 6 {
		t.Fatalf("stage dividers or grid missing")
	}
	near(t, stages[0].Points[0].X-axis[0].X, 0.2*w)
	near(t, stages[1].Points[0].X-axis[0].X, 0.6*w)
	high := element(t, d, "pele-wardley-component", "High")
	pct := element(t, d, "pele-wardley-component", "Percent")
	low := element(t, d, "pele-wardley-component", "real-time processing")
	near(t, high.X, pct.X)
	near(t, high.Y, pct.Y)
	near(t, high.X-axis[0].X, 0.7*w)
	near(t, high.Y-axis[0].Y, 0.2*h)
	if high.X <= low.X || high.Y >= low.Y {
		t.Fatalf("higher visibility and evolution should be above and to the right: low %+v, high %+v", low, high)
	}
	offset := text(t, d, "real-time processing")
	near(t, offset.X-low.X, -40)
	near(t, offset.Y-low.Y, 20)
	rounded := element(t, d, "pele-wardley-buy", "")
	near(t, rounded.W, 2*low.W)
	inertia := element(t, d, "pele-wardley-inertia", "")
	if inertia.X <= low.X || inertia.W != 4 {
		t.Errorf("inertia geometry = %+v", inertia)
	}

	box := element(t, d, "pele-wardley-pipeline", "Store")
	parent := element(t, d, "pele-wardley-pipeline-parent", "Store")
	a := element(t, d, "pele-wardley-pipeline-component", "Store_Raw queue")
	b := element(t, d, "pele-wardley-pipeline-component", "Store_Fast database")
	near(t, a.Y, b.Y)
	near(t, b.X-a.X, (0.53-0.35)*w)
	near(t, parent.X+parent.W/2, (a.X+b.X)/2)
	if !(box.X < a.X && b.X < box.X+box.W && parent.Y < box.Y && parent.Y+parent.H > box.Y) {
		t.Errorf("pipeline geometry has misplaced parent or members")
	}

	if got := len(elements(d, "pele-edge")); got != 4 {
		t.Fatalf("drawn relationships = %d, want 4", got)
	}
	edge := element(t, d, "pele-edge", "High-Store_Fast database")
	end := edge.Points[len(edge.Points)-1]
	near(t, math.Hypot(end.X-b.X, end.Y-b.Y), b.W)
	if dash := element(t, d, "pele-wardley-dashed", "").Style.Dash; !slices.Equal(dash, []float64{6, 6}) {
		t.Errorf("dashed edge pattern = %v", dash)
	}
	if got := len(elements(d, "pele-marker")); got != 3 {
		t.Errorf("flow and evolution arrowheads = %d, want 3", got)
	}
	trend := element(t, d, "pele-wardley-trend", "real-time processing")
	near(t, trend.X-axis[0].X, 0.8*w)
	near(t, trend.Y, low.Y)
	if trend.Style.Fill != "bg" || len(elements(d, "pele-wardley-trend")) != 1 {
		t.Errorf("evolution target = %+v", trend)
	}
	if text(t, d, "1. First").Y >= text(t, d, "2. Second").Y || element(t, d, "pele-wardley-annotations", "").Y <= axis[1].Y {
		t.Error("annotation list should be ordered under the plot")
	}
	fast := element(t, d, "pele-wardley-accelerator", "AI adoption")
	slow := element(t, d, "pele-wardley-deaccelerator", "Legacy")
	if fast.Points[3].X <= fast.Points[0].X || slow.Points[3].X >= slow.Points[0].X {
		t.Error("forces should point right and left respectively")
	}
}

func TestLabelPlacementAndNarrowMap(t *testing.T) {
	t.Parallel()
	const nodes = "wardley-beta\ncomponent A [0.5, 0.5]\ncomponent B [0.8, 0.8]\ncomponent C [0.2, 0.8]\n"
	base := layout(t, parse(t, nodes), scene.Options{})
	busy := layout(t, parse(t, nodes+"A -> B\nA -> C"), scene.Options{})
	x := func(d scene.Drawing) float64 {
		return text(t, d, "A").X - element(t, d, "pele-wardley-component", "A").X
	}
	if x(base) <= 0 || x(busy) >= 0 {
		t.Errorf("label offsets with free and busy corners = %g, %g", x(base), x(busy))
	}
	const caption = "A descriptive component label at the edge of the map"
	m := parse(t, "wardley-beta\ncomponent \""+caption+"\" [0.5, 1.0]")
	natural := layout(t, m, scene.Options{})
	narrow := layout(t, m, scene.Options{MaxWidth: 320})
	if narrow.Width >= natural.Width || !slices.ContainsFunc(narrow.Elements, func(e scene.Element) bool {
		return strings.Join(strings.Fields(e.Text), " ") == caption && strings.ContainsRune(e.Text, '\n')
	}) {
		t.Errorf("narrow layout did not wrap %q or reduce width: %g → %g", caption, natural.Width, narrow.Width)
	}
	if again := layout(t, m, scene.Options{}); !reflect.DeepEqual(natural, again) {
		t.Error("narrow layout changed the parsed map")
	}
	for _, d := range []scene.Drawing{natural, narrow} {
		for _, e := range d.Elements {
			if e.Kind == "text" && strings.Contains(e.Text, "component label") && e.X+(scene.Options{FontSize: e.Size}).Measure(e.Text) > d.Width {
				t.Errorf("label at the right edge exceeds the canvas: %+v", e)
			}
		}
	}
}

func TestOriginalDiagnostics(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, source, at, message, code string
		line                            int
	}{
		{"coordinate range", "---\ntitle: Test\n---\nwardley-beta\n%% comment\n\tcomponent \"雪🙂\" [150.5, 0.5]", "150.5", `Component "雪🙂" visibility must be between 0-1 (decimal) or 0-100 (percentage). Received: 150.5`, syntax.CodeSemantic, 6},
		{"pipeline parent", "wardley-beta\npipeline Missing {\n component A [0.5]\n}", "Missing", `Pipeline "Missing" must reference an existing component with coordinates.`, syntax.CodeSemantic, 2},
		{"decimal required", "wardley-beta\ncomponent A [1, 2]", "1", "token of type 'WARDLEY_NUMBER'", syntax.CodeSyntax, 2},
		{"reserved name", "wardley-beta\ncomponent market [0.1, 0.2]", "market", "a name", syntax.CodeSyntax, 2},
		{"unquoted note", "wardley-beta\nnote note text [0.5, 0.2]", "note text", "token of type 'STRING'", syntax.CodeSyntax, 2},
		{"malformed coordinate", "wardley-beta\ncomponent A [.5, 0.2]", ".5", "Unrecognized text", syntax.CodeSyntax, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, err := syntax.Prepare(tc.source, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			m, err := wardley.Parse(in)
			var p *syntax.Error
			if m != nil || !errors.As(err, &p) {
				t.Fatalf("Parse model = %v, error = %v", m, err)
			}
			raw := strings.Split(tc.source, "\n")[tc.line-1]
			column := utf8.RuneCountInString(raw[:strings.Index(raw, tc.at)]) + 1
			if p.Code != tc.code || p.Line != tc.line || p.Column != column || !strings.Contains(p.Message, tc.message) || !strings.HasPrefix(p.Snippet, raw+"\n") {
				t.Errorf("diagnostic = %+v (%s), want %s at %d:%d containing %q", p, p.Snippet, tc.code, tc.line, column, tc.message)
			}
		})
	}
}

func TestFiniteGeometryAndEmptyMap(t *testing.T) {
	t.Parallel()
	nines := strings.Repeat("9", 400)
	src := `wardley-beta
size [` + nines + `, 0]
evolution A@` + nines + `.0 -> B@0.0
anchor "" [0.5, 0.1]
component Extreme [0.5, 0.9] label [-` + nines + `, ` + nines + `]
"" -> Extreme
annotation ` + nines + `,[1,100] "<script>literal</script>"`
	d := layout(t, parse(t, src), scene.Options{FontSize: math.Inf(1), Padding: math.NaN(), MaxWidth: 320})
	axis := element(t, d, "pele-wardley-axis", "").Points
	near(t, axis[1].Y-axis[0].Y, 0.75*(200-96))
	near(t, element(t, d, "pele-wardley-stage", "").Points[0].X, axis[2].X)
	element(t, d, "pele-edge", "-Extreme")
	out, err := scene.SVG(d, scene.SVGOptions{Type: "wardley"})
	if err != nil {
		t.Fatal(err)
	}
	var svg struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(out), &svg); err != nil || svg.XMLName.Local != "svg" || strings.Contains(out, "<script>") {
		t.Fatalf("invalid SVG or active markup: %v", err)
	}
	empty := layout(t, parse(t, "wardley-beta"), scene.Options{})
	if len(elements(empty, "pele-wardley-stage")) != 3 || len(elements(empty, "pele-node")) != 0 {
		t.Error("empty Wardley map should have the default frame and stages")
	}
}

func parse(t *testing.T, source string) scene.Model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := wardley.Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func layout(t *testing.T, m scene.Model, opts scene.Options) scene.Drawing {
	t.Helper()
	d, err := m.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	if math.IsNaN(d.Width) || math.IsNaN(d.Height) || math.IsInf(d.Width, 0) || math.IsInf(d.Height, 0) || d.Width <= 0 || d.Height <= 0 {
		t.Fatalf("invalid dimensions %g × %g", d.Width, d.Height)
	}
	for _, e := range d.Elements {
		for _, n := range []float64{e.X, e.Y, e.W, e.H, e.R, e.Size} {
			if math.IsInf(n, 0) || math.IsNaN(n) {
				t.Fatalf("non-finite geometry: %+v", e)
			}
		}
		for _, p := range e.Points {
			if math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) || math.IsNaN(p.X) || math.IsNaN(p.Y) {
				t.Fatalf("non-finite point: %+v", e)
			}
		}
	}
	return d
}

func elements(d scene.Drawing, class string) []scene.Element {
	var found []scene.Element
	for _, e := range d.Elements {
		if slices.Contains(strings.Fields(e.Style.Class), class) {
			found = append(found, e)
		}
	}
	return found
}

func element(t *testing.T, d scene.Drawing, class, id string) scene.Element {
	t.Helper()
	for _, e := range elements(d, class) {
		if id == "" || id == e.Style.ID {
			return e
		}
	}
	t.Fatalf("missing %s with id %q", class, id)
	return scene.Element{}
}

func text(t *testing.T, d scene.Drawing, value string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Kind == "text" && e.Text == value {
			return e
		}
	}
	t.Fatalf("missing label %q", value)
	return scene.Element{}
}

func near(t *testing.T, actual, expected float64) {
	t.Helper()
	if math.Abs(actual-expected) > 1e-8 {
		t.Errorf("got %g, want %g", actual, expected)
	}
}
