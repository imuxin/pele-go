package cynefin_test

import (
	"encoding/xml"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/diagrams/cynefin"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestDomainsAndTransitions(t *testing.T) {
	t.Parallel()
	source := `---
title: Fallback
config:
  cynefin:
    width: 900
    height: 680
---
cynefin-beta: complex "discarded" clear "Checklist"
title Team practices
accTitle: Cynefin  for teams
accDescr {
  Five domains
  and directed movements
}
complex "Hypothesis" 'Small experiment' %% inline comment
complicated "Expert review" 'Study\nand compare'
chaotic "Immediate action"
confusion "Unknown" "Unclear" "Unsorted" "Extra" "Also extra"
complex --> complicated : "Pattern found"
complicated --> complex : 'A new complication'
complex --> clear : "Decision codified"
confusion --> chaotic
clear --> clear : "ignored"`
	d := layout(t, parse(t, source, nil), scene.Options{})
	if d.Title != "Cynefin for teams" || d.Description != "Five domains\nand directed movements" {
		t.Errorf("accessible text = %q / %q", d.Title, d.Description)
	}
	for _, text := range []string{"Team practices", "Probe → Sense → Respond", "Disorder", "Hypothesis", "Small experiment", "Checklist", "Study\nand compare", "+2 more"} {
		label(t, d, text)
	}
	for _, absent := range []string{"Fallback", "discarded", "Extra", "Also extra", "ignored"} {
		if slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Text == absent }) {
			t.Errorf("unexpected label %q", absent)
		}
	}
	if len(elements(d, "pele-cynefin-region")) != 5 || len(elements(d, "pele-cynefin-domain")) != 5 || len(elements(d, "pele-cynefin-overflow")) != 1 {
		t.Fatal("expected five regions and headings, with one overflow badge")
	}
	oval := element(t, d, "pele-cynefin-region", "confusion")
	if oval.Kind != "ellipse" || oval.W < 88 || oval.H < 64 {
		t.Errorf("confusion oval = %+v", oval)
	}
	complex := label(t, d, "Complex")
	complicated := label(t, d, "Complicated")
	chaotic := label(t, d, "Chaotic")
	clear := label(t, d, "Clear")
	if !(complex.X < oval.X && chaotic.X < oval.X && oval.X < complicated.X && oval.X < clear.X &&
		complex.Y < oval.Y && complicated.Y < oval.Y && oval.Y < chaotic.Y && oval.Y < clear.Y) {
		t.Error("domain headings do not occupy the original quadrants")
	}
	if x := label(t, d, "Hypothesis").X; x != complex.X {
		t.Errorf("complex item at %g should share domain center %g", x, complex.X)
	}
	boundaries := elements(d, "pele-cynefin-boundary")
	if len(boundaries) != 3 {
		t.Fatalf("got %d fold and horizon traces", len(boundaries))
	}
	center := scene.Point{X: oval.X, Y: oval.Y}
	cliff := element(t, d, "pele-cynefin-cliff", "").Points
	for _, p := range []scene.Point{boundaries[0].Points[len(boundaries[0].Points)-1], boundaries[1].Points[len(boundaries[1].Points)-1], boundaries[2].Points[0], cliff[0]} {
		if p != center {
			t.Errorf("boundary junction at %+v, want %+v", p, center)
		}
	}
	if cliff[len(cliff)-1].X != center.X || !slices.ContainsFunc(cliff, func(p scene.Point) bool { return math.Abs(p.X-center.X) > 1 }) {
		t.Error("cliff should bend and return to the center column")
	}

	edges, heads := elements(d, "pele-edge"), elements(d, "pele-marker")
	if len(edges) != 4 || len(heads) != 4 {
		t.Fatalf("got %d transitions and %d arrowheads, want 4 each", len(edges), len(heads))
	}
	for i, e := range edges {
		tip, shaft := heads[i].Points[0], e.Points[len(e.Points)-1]
		if distance := math.Hypot(tip.X-shaft.X, tip.Y-shaft.Y); math.Abs(distance-7) > 1e-8 {
			t.Errorf("transition %s has marker clearance %g, want 7", e.Style.ID, distance)
		}
	}
	first, second := edges[0].Points, edges[1].Points
	firstMid, secondMid := first[len(first)/2], second[len(second)/2]
	if first[0].X <= complex.X || heads[0].Points[0].X >= complicated.X || secondMid.Y >= firstMid.Y || label(t, d, "Pattern found").Y >= firstMid.Y {
		t.Error("movement routing or label placement should stay outside blocks and fan outward")
	}
	for _, p := range edges[2].Points {
		if math.Hypot((p.X-oval.X)/oval.W, (p.Y-oval.Y)/oval.H) < 1 {
			t.Errorf("diagonal transition enters confusion at %+v", p)
			break
		}
	}
	start := edges[3].Points[0]
	if scaled := math.Hypot((start.X-oval.X)/(oval.W+4), (start.Y-oval.Y)/(oval.H+4)); math.Abs(scaled-1) > 1e-5 {
		t.Errorf("transition from confusion begins at scaled radius %g, want 1", scaled)
	}
}

func TestBoundariesAndIntrinsicLayout(t *testing.T) {
	t.Parallel()
	const empty = "cynefin-beta"
	base := layout(t, parse(t, empty, nil), scene.Options{})
	if len(elements(base, "pele-cynefin-region")) != 5 || len(elements(base, "pele-node")) != 0 {
		t.Error("empty framework should still draw the five domains")
	}
	settings := func(cfg map[string]any) scene.Model {
		return parse(t, empty, map[string]any{"cynefin": cfg})
	}
	straight := layout(t, settings(map[string]any{"boundaryAmplitude": 0, "showDomainDescriptions": false}), scene.Options{})
	if len(elements(straight, "pele-cynefin-subtitle")) != 0 {
		t.Error("showDomainDescriptions=false left subtitles")
	}
	fold := elements(straight, "pele-cynefin-boundary")[0].Points
	for _, p := range fold {
		if math.Abs(p.X-fold[0].X) > 1e-10 {
			t.Error("zero amplitude did not straighten the fold")
			break
		}
	}
	seeded := func(seed int) scene.Drawing {
		return layout(t, settings(map[string]any{"seed": seed}), scene.Options{})
	}
	if !reflect.DeepEqual(seeded(5), seeded(5)) || reflect.DeepEqual(elements(seeded(5), "pele-cynefin-boundary"), elements(seeded(6), "pele-cynefin-boundary")) {
		t.Error("boundary positions must be deterministic and vary by seed")
	}
	invalid := settings(map[string]any{"width": math.Inf(1), "height": math.NaN(), "seed": math.Inf(-1), "boundaryAmplitude": math.NaN()})
	if d := layout(t, invalid, scene.Options{FontSize: math.Inf(1), Padding: math.NaN()}); !reflect.DeepEqual(base, d) {
		t.Error("non-finite options should fall back to the default canvas and boundaries")
	}
	wide := layout(t, settings(map[string]any{"width": 1200, "height": 900}), scene.Options{})
	if wide.Width <= base.Width || wide.Height <= base.Height {
		t.Errorf("configured size %g × %g did not grow default %g × %g", wide.Width, wide.Height, base.Width, base.Height)
	}

	long := strings.TrimSpace(strings.Repeat("a longer label ", 20))
	m := parse(t, empty+"\ncomplex\n\""+long+"\"\n"+strings.Repeat("\"item\"\n", 20), nil)
	natural := layout(t, m, scene.Options{})
	narrow := layout(t, m, scene.Options{MaxWidth: 320})
	if !reflect.DeepEqual(natural, narrow) || natural.Height <= base.Height {
		t.Errorf("long items should grow the intrinsic diagram, got %g × %g at phone width", narrow.Width, narrow.Height)
	}
	if !slices.ContainsFunc(natural.Elements, func(e scene.Element) bool {
		return strings.Join(strings.Fields(e.Text), " ") == long && strings.ContainsRune(e.Text, '\n')
	}) {
		t.Error("long item is missing or did not wrap within its badge")
	}
}

func TestDiagnostics(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, source, at, message string
		line                      int
	}{
		{"unknown domain", "---\ntitle: Test\n---\ncynefin-beta\n%% comment\n\tcomplexity", "ity", "Unrecognized text", 6},
		{"orphan item", "cynefin-beta\n  \"orphan\"", `"orphan"`, "a domain, a transition, a title", 2},
		{"unknown destination", "cynefin-beta\n complex --> nowhere", "nowhere", "Unrecognized text", 2},
		{"missing quote", "cynefin-beta\n complex --> clear : \"unfinished", `"unfinished`, "Unrecognized text", 2},
		{"trailing domain", "cynefin-beta\n complex --> clear clear", "clear", "a line break or the end of input", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, err := syntax.Prepare(tc.source, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			m, err := cynefin.Parse(in)
			var p *syntax.Error
			if m != nil || !errors.As(err, &p) {
				t.Fatalf("Parse model = %v, error = %v", m, err)
			}
			raw := strings.Split(tc.source, "\n")[tc.line-1]
			column := strings.LastIndex(raw, tc.at) + 1
			if p.Code != syntax.CodeSyntax || p.Line != tc.line || p.Column != column || !strings.Contains(p.Message, tc.message) || !strings.HasPrefix(p.Snippet, raw+"\n") {
				t.Errorf("diagnostic = %+v (%s), want syntax at %d:%d containing %q", p, p.Snippet, tc.line, column, tc.message)
			}
		})
	}
}

func TestSVGAccessibleText(t *testing.T) {
	t.Parallel()
	src := "cynefin-beta\naccTitle: Team & context\naccDescr: Context #35;1\nclear\n\"A \\\"quoted\\\" <script>label</script>\""
	d := layout(t, parse(t, src, nil), scene.Options{})
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "cynefin"})
	if err != nil {
		t.Fatal(err)
	}
	var output struct {
		XMLName xml.Name
		Title   string `xml:"title"`
		Desc    string `xml:"desc"`
	}
	if err := xml.Unmarshal([]byte(svg), &output); err != nil || output.XMLName.Local != "svg" || strings.Contains(svg, "<script>") {
		t.Fatalf("invalid SVG or active markup: %v", err)
	}
	if output.Title != "Team & context" || output.Desc != "Context #1" || !strings.Contains(svg, "A &quot;quoted&quot;") {
		t.Errorf("accessible output is %+v", output)
	}
}

func parse(t *testing.T, source string, config map[string]any) scene.Model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, config)
	if err != nil {
		t.Fatal(err)
	}
	m, err := cynefin.Parse(in)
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
				t.Fatalf("non-finite point: %+v", p)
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

func label(t *testing.T, d scene.Drawing, value string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Kind == "text" && e.Text == value {
			return e
		}
	}
	t.Fatalf("missing label %q", value)
	return scene.Element{}
}
