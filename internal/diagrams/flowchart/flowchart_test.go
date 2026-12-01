package flowchart

import (
	"encoding/xml"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func parseForTest(t *testing.T, source string) model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(model)
}

func renderForTest(t *testing.T, m scene.Model, options scene.Options) scene.Drawing {
	t.Helper()
	drawing, err := m.Layout(options)
	if err != nil {
		t.Fatal(err)
	}
	return drawing
}

func TestParallelEndpointsAndChains(t *testing.T) {
	m := parseForTest(t, `graph >; 甲[Ready; review & wait]&check-2(Review) yes@-->|"pick: [OK]; left | right"| ok{Ready?}&hold[Hold];
ok <== "in both directions" ==> done(((Done))); hold x-. wait .-x done
 done ~~~ audit --> audit-end`)
	if m.graph.Direction != "LR" {
		t.Fatalf("direction = %q", m.graph.Direction)
	}
	var pairs, ids [][2]string
	for _, e := range m.graph.Edges {
		pairs = append(pairs, [2]string{e.From, e.To})
		ids = append(ids, [2]string{e.Style.ID, e.Label})
	}
	want := [][2]string{{"甲", "ok"}, {"甲", "hold"}, {"check-2", "ok"}, {"check-2", "hold"}, {"ok", "done"}, {"hold", "done"}, {"done", "audit"}, {"audit", "audit-end"}}
	if !slices.Equal(pairs, want) || ids[2] != [2]string{"yes", "pick: [OK]; left | right"} {
		t.Fatalf("edges = %v, IDs and labels = %v", pairs, ids)
	}
	e := m.graph.Edges
	if e[4].Start != "arrow" || e[4].End != "arrow" || e[4].Style.Width != 2.5 || e[4].Label != "in both directions" {
		t.Fatalf("thick double edge = %+v", e[4])
	}
	if e[5].Start != "cross" || e[5].End != "cross" || !slices.Equal(e[5].Style.Dash, []float64{3, 4}) || e[5].Label != "wait" {
		t.Fatalf("dotted double edge = %+v", e[5])
	}
	drawing := renderForTest(t, m, scene.Options{})
	if slices.ContainsFunc(drawing.Elements, func(el scene.Element) bool { return el.Style.ID == e[6].Style.ID }) {
		t.Fatal("invisible link was painted")
	}
	if finish, audit := centerOf(findElement(t, drawing, "done")), centerOf(findElement(t, drawing, "audit")); audit.X <= finish.X {
		t.Fatalf("invisible link did not affect ranks: done %v, audit %v", finish, audit)
	}
}

func TestLabelsStylesAndLinks(t *testing.T) {
	source := "---\ntitle: Release Gate\n---\n" + `flowchart-elk TB
  accTitle: Review and release
  accDescr {
    Choose a result.
    Record it.
  }
  %% Ignore X-->Y
  A["Angles <T>; #quot; #9829; &lcub;x&rcub;<br/>x #amp;lt;"]:::hot -->|"Review #verbar; confirm"| B["` + "`This **is** _Markdown_\n    Next`" + `"]
  B e2@--> C@{
    shape: document
    label: |
      First line
      Second; line
    extra: {note: 'a } b'}
  }
  C --> D[Other]
  classDef default fill:#eee
  classDef hot fill:#fd0,stroke:#333,stroke-width:4px,color:navy
  classDef annotated stroke:#f00
  class e2 annotated
  style A stroke-dasharray:6\, 3
  linkStyle default stroke:#222
  linkStyle 0,1 stroke:#0a0,stroke-width:3px,color:purple
  click A href "https://example.test/open?x=1&y=2" "Open in a new tab" _blank
  click B call callback("arg; one", nested("arg two")) "Tooltip"
  click C "javascript:alert(1)"
`
	m := parseForTest(t, source)
	d := renderForTest(t, m, scene.Options{})
	if d.Title != "Review and release" || d.Description != "Choose a result.\nRecord it." {
		t.Fatalf("accessibility metadata = %q, %q", d.Title, d.Description)
	}
	shape := findElement(t, d, "A")
	if shape.Style.Fill != "#fd0" || shape.Style.Stroke != "#333" || shape.Style.Width != 4 || !slices.Equal(shape.Style.Dash, []float64{6, 3}) {
		t.Fatalf("styled node = %+v", shape.Style)
	}
	if e := findElement(t, d, "e2"); e.Style.Stroke != "#0a0" || e.Style.Width != 3 || !strings.Contains(e.Style.Class, "annotated") {
		t.Fatalf("styled edge = %+v", e.Style)
	}
	if e := findElement(t, d, "B"); e.Style.Fill != "#eee" || !strings.Contains(e.Style.Class, "clickable") || e.Style.Href != "" {
		t.Fatalf("callback and default class = %+v", e.Style)
	}
	if !slices.ContainsFunc(d.Elements, func(el scene.Element) bool {
		return el.Kind == "text" && strings.HasPrefix(el.Text, "Angles") && el.Style.Fill == "navy"
	}) || !slices.ContainsFunc(d.Elements, func(el scene.Element) bool {
		return el.Kind == "text" && strings.HasPrefix(el.Text, "Review #verbar;") && el.Style.Fill == "purple"
	}) {
		t.Fatal("label colors were not applied")
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "flowchart"})
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		XMLName xml.Name `xml:"svg"`
		Labels  []struct {
			Text   string `xml:",chardata"`
			Weight string `xml:"font-weight,attr"`
			Style  string `xml:"font-style,attr"`
		} `xml:"text"`
		Links []struct {
			Href string `xml:"href,attr"`
		} `xml:"a"`
	}
	if err := xml.Unmarshal([]byte(svg), &root); err != nil {
		t.Fatal(err)
	}
	if len(root.Links) != 1 || root.Links[0].Href != "https://example.test/open?x=1&y=2" {
		t.Fatalf("SVG links = %+v", root.Links)
	}
	var bold, italic bool
	for _, label := range root.Labels {
		bold = bold || label.Text == "is" && label.Weight != ""
		italic = italic || label.Text == "Markdown" && label.Style == "italic"
	}
	if !bold || !italic || !strings.Contains(svg, ">This </text>") {
		t.Fatal("the Markdown label lost text or emphasis")
	}
	for _, want := range []string{"Release Gate", "Angles &lt;T&gt;; &quot; ♥ {x}", "x &amp;lt;", "Review | confirm", "Next", "First line", "Second; line", "Choose a result."} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG is missing %q", want)
		}
	}
	for _, forbidden := range []string{"Ignore X", "javascript:", "callback(", "**is**", "#9829;", "<marker"} {
		if strings.Contains(svg, forbidden) {
			t.Errorf("SVG contains %q", forbidden)
		}
	}
}

func TestSourceDiagnostics(t *testing.T) {
	for _, test := range []struct {
		name, source, code, snippet string
		line, column, limit         int
	}{
		{"front matter and Unicode", "---\ntitle: T\n---\n%% comment\nflowchart TB\n  甲[File #35;] --> --> next", syntax.CodeSyntax, "  甲[File #35;] --> --> next", 6, 20, 0},
		{"missing target", "flowchart LR\n  A -->\n%% trailing comment\n\n", syntax.CodeSyntax, "  A -->", 2, 8, 0},
		{"unknown statement", "flowchart TD\n  unsupported thing", syntax.CodeSyntax, "  unsupported thing", 2, 15, 0},
		{"unquoted brackets", "graph TD; A[This is a () in text];", syntax.CodeSyntax, "graph TD; A[This is a () in text];", 1, 23, 0},
		{"unterminated group", "swimlane-beta TB\nsubgraph Team\n  A", syntax.CodeSyntax, "subgraph Team", 2, 1, 0},
		{"unknown shape", "flowchart LR\nA@{ shape: not-a-shape }", syntax.CodeSemantic, "A@{ shape: not-a-shape }", 2, 12, 0},
		{"linkStyle index", "flowchart TB\n  A --> B\n  linkStyle 1 stroke:red", syntax.CodeSemantic, "  linkStyle 1 stroke:red", 3, 13, 0},
		{"edge budget", "flowchart LR\nA-->B; C&D --> E&F", syntax.CodeLimit, "A-->B; C&D --> E&F", 2, 12, 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			in, err := syntax.Prepare(test.source, 0, test.limit, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != test.code || diagnostic.Line != test.line || diagnostic.Column != test.column ||
				diagnostic.Snippet != test.snippet+"\n"+strings.Repeat("-", test.column-1)+"^" {
				t.Fatalf("diagnostic = %#v (%v)", diagnostic, err)
			}
		})
	}
}

func TestEdgeBudgetDoesNotPartiallyExpand(t *testing.T) {
	from := make([]string, 1200)
	to := make([]string, 1200)
	for i := range from {
		from[i], to[i] = "A", "B"
	}
	source := "flowchart TB\n" + strings.Join(from, "&") + "-->" + strings.Join(to, "&")
	in, err := syntax.Prepare(source, 0, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(in); err == nil {
		t.Fatal("oversized Cartesian product was accepted")
	}
	in, err = syntax.Prepare("graph LR; A&B-->C&D", 0, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil || len(m.(model).graph.Edges) != 4 {
		t.Fatalf("product at the limit = %v, %v", m, err)
	}
}

func TestFlowchartRepeatableLayout(t *testing.T) {
	m := parseForTest(t, `flowchart LR
A[Start] --> B@{ icon: "demo:user", h: 64, pos: t, form: circle, label: "Example user" }
B --> C{Review?}
C -->|Keep| D[Accept]
C -->|Retry| B`)
	options := scene.Options{Measurer: func(s string, size float64) float64 { return size * .5 * float64(len([]rune(s))) }}
	base := renderForTest(t, m, options)
	if icon := findElement(t, base, "B"); icon.Kind != "ellipse" || icon.W != 32 || icon.H != 32 {
		t.Fatalf("icon frame = %+v", icon)
	}
	for i := range 6 {
		t.Run(string(rune('a'+i)), func(t *testing.T) {
			t.Parallel()
			narrow := options
			narrow.MaxWidth = 230
			if d := renderForTest(t, m, narrow); d.Width >= base.Width {
				t.Fatalf("narrow diagram width %v, wide %v", d.Width, base.Width)
			}
			if d := renderForTest(t, m, options); !reflect.DeepEqual(d, base) {
				t.Fatal("parallel layouts yielded different drawing elements")
			}
		})
	}
}

func findElement(t *testing.T, drawing scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range drawing.Elements {
		if e.Style.ID == id {
			return e
		}
	}
	t.Fatalf("element %q is missing", id)
	return scene.Element{}
}

func centerOf(e scene.Element) scene.Point { return elementBox(e).point(.5, .5) }
