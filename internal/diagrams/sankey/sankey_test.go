package sankey

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestFlowGeometry(t *testing.T) {
	const source = `---
config:
  sankey:
    showValues: false
    nodeWidth: 15
    nodeColors:
      Hub: '#e15759'
---
sankey-beta
"Source, ""clean""",Hub,9
"Source, ""clean""",Aux,3
Hub,Finish,9
Aux,Finish,3
Hub,Discard,-2
`
	d := drawModel(t, parseSource(t, source), scene.Options{})
	bars, bands := make(map[string]scene.Element), make(map[string]scene.Element)
	for _, e := range d.Elements {
		switch e.Kind {
		case "rect":
			bars[e.Style.ID] = e
		case "polygon":
			bands[e.Style.ID] = e
		}
	}
	if len(bars) != 5 || len(bands) != 5 {
		t.Fatalf("got %d nodes and %d links", len(bars), len(bands))
	}
	const origin = `Source, "clean"`
	hub, aux, finish := bars["Hub"], bars["Aux"], bars["Finish"]
	if hub.Style.Fill != "#e15759" || hub.W != 15 || !(bars[origin].X < hub.X && hub.X < finish.X) {
		t.Fatalf("bad configured hub or column order: %+v", hub)
	}
	main := assertBand(t, bands[origin+" → Hub"], bars[origin], hub)
	side := assertBand(t, bands[origin+" → Aux"], bars[origin], aux)
	if main <= side || !near(main, 3*side) || !near(main+side, bars[origin].H) || !near(hub.H, main) || !near(finish.H, main+side) {
		t.Fatalf("9:3 bands do not conserve widths: widths %g, %g, bars %+v", main, side, bars)
	}
	if got := assertBand(t, bands["Hub → Finish"], hub, finish); !near(got, main) {
		t.Errorf("flow through hub changed thickness from %g to %g", main, got)
	}
	if got := assertBand(t, bands["Hub → Discard"], hub, bars["Discard"]); got != 0 || bars["Discard"].H != 0 {
		t.Errorf("nonpositive flow took up area: %g, %+v", got, bars["Discard"])
	}
}

func assertBand(t *testing.T, e, from, to scene.Element) float64 {
	t.Helper()
	if len(e.Points) < 4 || len(e.Points)%2 != 0 {
		t.Fatalf("missing band between %q and %q", from.Style.ID, to.Style.ID)
	}
	left, right := e.Points[0], e.Points[len(e.Points)/2-1]
	bottomLeft, bottomRight := e.Points[len(e.Points)-1], e.Points[len(e.Points)/2]
	w := bottomLeft.Y - left.Y
	if !near(left.X, from.X+from.W) || !near(right.X, to.X) || !near(w, bottomRight.Y-right.Y) ||
		left.Y < from.Y-1e-7 || bottomLeft.Y > from.Y+from.H+1e-7 || right.Y < to.Y-1e-7 || bottomRight.Y > to.Y+to.H+1e-7 {
		t.Fatalf("band endpoints leave their ports or change thickness: %v and %v", e.Style, e.Points)
	}
	return w
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-7 }

func TestCSVAcrossLinesAndNumericPrefixes(t *testing.T) {
	const source = "sankey\n\t\"Énergie,\n propre\", B, 2e1 kWh\nB,C,5%\n"
	d := drawModel(t, parseSource(t, source), scene.Options{})
	var label, value bool
	for _, e := range d.Elements {
		label = label || e.Text == "Énergie,\n propre"
		value = value || e.Text == "20"
	}
	if !label || !value {
		t.Fatalf("missing multiline CSV name or parsed value: name %t, value %t", label, value)
	}
}

func TestCSVAndCycleDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		row  string
		line int
		col  int
	}{
		{"A,B", 6, 4},
		{"A,B,1,2", 6, 6},
		{"A,,1", 6, 3},
		{"A,B,1e400", 6, 5},
		{"\"A\nB\",Ç,bad", 7, 6},
		{"\"A,B,1", 6, 1},
	} {
		t.Run(tc.row, func(t *testing.T) {
			in, err := syntax.Prepare("---\ntitle: Source\n---\nsankey\n\n"+tc.row, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != syntax.CodeSyntax || diagnostic.Line != tc.line || diagnostic.Column != tc.col {
				t.Fatalf("got %v, want syntax error at %d:%d", err, tc.line, tc.col)
			}
		})
	}
	m := parseSource(t, "---\ntitle: Loop\n---\nsankey\nA,B,2\nB,A,3")
	_, err := m.Layout(scene.Options{})
	var diagnostic *syntax.Error
	if !errors.As(err, &diagnostic) || diagnostic.Code != syntax.CodeSemantic || diagnostic.Line != 5 || !strings.Contains(err.Error(), "circular links") {
		t.Fatalf("got %v, want circular link diagnostic on source line 5", err)
	}
}

func TestExtremeWeightSumsRemainFinite(t *testing.T) {
	d := drawModel(t, parseSource(t, "sankey\nA,B,1.7e308\nA,C,1.7e308\nD,E,5e-324"), scene.Options{})
	for _, e := range d.Elements {
		if strings.Contains(e.Text, "Inf") || !finite(e.H) {
			t.Fatalf("overflowed weight sum: %+v", e)
		}
	}
}

func TestLinkOpacityTooltipsAndShowValues(t *testing.T) {
	const source = `sankey-beta
Online,Paid,80
Online,Refunded,20
Store,Paid,40
Store,Refunded,60
`
	d := drawModel(t, parseSource(t, source), scene.Options{})
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "sankey"})
	if err != nil {
		t.Fatal(err)
	}
	var linkCount int
	for _, e := range d.Elements {
		switch e.Kind {
		case "polygon":
			linkCount++
			if e.Style.FillTransparency != 0.6 || !near(e.Style.FillOpacity(), 0.4) {
				t.Errorf("link %q transparency = %g (opacity %g), want 0.6 (0.4)", e.Style.ID, e.Style.FillTransparency, e.Style.FillOpacity())
			}
		case "rect":
			if e.Style.Tooltip != "" {
				t.Errorf("node %q unexpectedly set tooltip %q", e.Style.ID, e.Style.Tooltip)
			}
		}
	}
	if linkCount != 4 {
		t.Fatalf("got %d links, want 4", linkCount)
	}
	if got := strings.Count(svg, `fill-opacity="0.4"`); got != 4 {
		t.Errorf("got %d fill-opacity=\"0.4\" attributes, want 4", got)
	}
	for _, want := range []string{
		"<title>Online → Paid: 80</title>",
		"<title>Online → Refunded: 20</title>",
		"<title>Store → Paid: 40</title>",
		"<title>Store → Refunded: 60</title>",
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing link tooltip %q", want)
		}
	}

	const configured = `---
config:
  sankey:
    showValues: false
    prefix: '&euro;'
    suffix: ' M'
---
sankey-beta
Online,Paid,1.239
`
	hidden := drawModel(t, parseSource(t, configured), scene.Options{})
	hiddenSVG, err := scene.SVG(hidden, scene.SVGOptions{Type: "sankey"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hiddenSVG, "pele-sankey-value") {
		t.Errorf("showValues: false still rendered node value labels")
	}
	if !strings.Contains(hiddenSVG, "<title>Online → Paid: €1.24 M</title>") {
		t.Errorf("showValues: false missing formatted link tooltip in %s", hiddenSVG)
	}
}

func TestThinPositiveAndNonPositiveFlows(t *testing.T) {
	t.Run("thin positive flow floored to 1px", func(t *testing.T) {
		const source = "sankey-beta\nIntake,Accepted,100000\nIntake,Rejected,1\n"
		d := drawModel(t, parseSource(t, source), scene.Options{})
		bars, bands := make(map[string]scene.Element), make(map[string]scene.Element)
		for _, e := range d.Elements {
			switch e.Kind {
			case "rect":
				bars[e.Style.ID] = e
			case "polygon":
				bands[e.Style.ID] = e
			}
		}
		if !near(bars["Rejected"].H, 1) {
			t.Errorf("thin positive node height = %g, want 1", bars["Rejected"].H)
		}
		if got := assertBand(t, bands["Intake → Rejected"], bars["Intake"], bars["Rejected"]); !near(got, 1) {
			t.Errorf("thin positive link width = %g, want 1", got)
		}
		if got := assertBand(t, bands["Intake → Accepted"], bars["Intake"], bars["Accepted"]); !near(got, bars["Accepted"].H) || got <= 300 {
			t.Errorf("major link width = %g (bar height %g), want preserved proportional width", got, bars["Accepted"].H)
		}
		if bands["Intake → Rejected"].Style.Tooltip != "Intake → Rejected: 1" {
			t.Errorf("thin link tooltip = %q", bands["Intake → Rejected"].Style.Tooltip)
		}
	})

	t.Run("zero and negative flows keep zero area", func(t *testing.T) {
		const source = "sankey-beta\nIntake,Accepted,100\nIntake,Zeroed,0\nIntake,Negative,-5\n"
		d := drawModel(t, parseSource(t, source), scene.Options{})
		bars, bands := make(map[string]scene.Element), make(map[string]scene.Element)
		for _, e := range d.Elements {
			switch e.Kind {
			case "rect":
				bars[e.Style.ID] = e
			case "polygon":
				bands[e.Style.ID] = e
			}
		}
		for _, name := range []string{"Zeroed", "Negative"} {
			if bars[name].H != 0 {
				t.Errorf("%s bar height = %g, want 0", name, bars[name].H)
			}
			linkID := "Intake → " + name
			if got := assertBand(t, bands[linkID], bars["Intake"], bars[name]); got != 0 {
				t.Errorf("%s link width = %g, want 0", linkID, got)
			}
			if want := linkID + ": 0"; bands[linkID].Style.Tooltip != want {
				t.Errorf("%s tooltip = %q, want %q", linkID, bands[linkID].Style.Tooltip, want)
			}
		}
	})
}

func TestParallelEdgesBetweenSameNodes(t *testing.T) {
	const source = "sankey-beta\nRetail,Queue,4\nRetail,Queue,6\nQueue,Shipped,10\n"
	d := drawModel(t, parseSource(t, source), scene.Options{})
	bars := make(map[string]scene.Element)
	var parallel []scene.Element
	var queueAnchor string
	for _, e := range d.Elements {
		switch e.Kind {
		case "rect":
			bars[e.Style.ID] = e
		case "polygon":
			if e.Style.ID == "Retail → Queue" {
				parallel = append(parallel, e)
			}
		case "text":
			if e.Text == "Queue" {
				queueAnchor = e.Anchor
			}
		}
	}
	if len(parallel) != 2 {
		t.Fatalf("got %d parallel Retail → Queue links, want 2", len(parallel))
	}
	first := assertBand(t, parallel[0], bars["Retail"], bars["Queue"])
	second := assertBand(t, parallel[1], bars["Retail"], bars["Queue"])
	if !near(first*6, second*4) || !near(first+second, bars["Retail"].H) || !near(parallel[0].Points[len(parallel[0].Points)-1].Y, parallel[1].Points[0].Y) {
		t.Fatalf("parallel bands did not stack cleanly in 4:6 ratio: %g, %g (bar H=%g)", first, second, bars["Retail"].H)
	}
	if parallel[0].Style.Tooltip != "Retail → Queue: 4" || parallel[1].Style.Tooltip != "Retail → Queue: 6" {
		t.Errorf("parallel tooltips = %q, %q", parallel[0].Style.Tooltip, parallel[1].Style.Tooltip)
	}
	if queueAnchor != "start" {
		t.Errorf("middle column Queue anchor = %q, want start", queueAnchor)
	}
}
