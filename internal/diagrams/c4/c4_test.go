package c4

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestC4Headers(t *testing.T) {
	for _, header := range []string{"C4Context", "C4Container", "C4Component", "C4Dynamic", "C4Deployment"} {
		t.Run(header, func(t *testing.T) {
			m := parseSource(t, header+"\nSystem(s, \"System\")").(*model)
			if m.header != header || len(m.elements) != 2 {
				t.Fatalf("parse %s: %#v", header, m)
			}
		})
	}
}

func TestC4BoundariesRelationsAndLinks(t *testing.T) {
	source := `C4Dynamic
UpdateLayoutConfig($c4ShapeInRow="1", $c4BoundaryInRow="1")
Person(p, "Operator", $link="https://example.com/person")
SystemQueue_Ext(q, "Event queue")
Deployment_Node(site, "Primary site", "node", $link="https://example.com/site") {
  Container_Boundary(app, "Payments") {
    ComponentDb(db, "Ledger", "SQL", $link="javascript:alert(1)")
  }
}
BiRel(p, db, "Posts", "HTTPS", $link="/relations/post")
Rel_Back(q, p, "Reads")
UpdateElementStyle(p, $fontColor="red", $bgColor="grey")
UpdateRelStyle(p, db, $lineColor="blue", $offsetX="15")`
	m := parseSource(t, source).(*model)
	d, err := m.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	p, q, g, b, db := sceneElement(t, d, "p"), sceneElement(t, d, "q"), sceneElement(t, d, "site"), sceneElement(t, d, "app"), sceneElement(t, d, "db")
	qx, qy := math.Inf(1), math.Inf(1)
	for _, point := range q.Points {
		qx, qy = min(qx, point.X), min(qy, point.Y)
	}
	if math.Abs(p.X-qx) > .01 || p.Y >= qy || p.Style.Fill != "grey" {
		t.Fatalf("row declaration or style was lost: %v %v", p, q)
	}
	if !contains(g, b) {
		t.Fatalf("deployment node does not enclose the container boundary: %v %v", g, b)
	}
	for _, point := range db.Points {
		if point.X < b.X || point.Y < b.Y || point.X > b.X+b.W || point.Y > b.Y+b.H {
			t.Fatalf("database outline escapes the container boundary: %v", point)
		}
	}
	edge := sceneElement(t, d, "p-db")
	if edge.Kind != "polyline" || len(edge.Points) < 2 || edge.Style.Stroke != "blue" {
		t.Fatalf("relation geometry: %v", edge)
	}
	var markers int
	texts := make(map[string]bool)
	gotLinks := make(map[string]string)
	for _, e := range d.Elements {
		if e.Style.Class == "pele-marker" {
			markers++
		}
		if e.Style.Href != "" {
			gotLinks[e.Style.ID] = e.Style.Href
		}
		texts[e.Text] = true
	}
	if markers != 3 || !texts["1: Posts"] || !texts["2: Reads"] || !texts["[SQL]"] || !texts["[HTTPS]"] {
		t.Fatalf("markers = %d, labels = %v", markers, texts)
	}
	wantLinks := map[string]string{"p": "https://example.com/person", "site": "https://example.com/site", "p-db": "/relations/post"}
	if !reflect.DeepEqual(gotLinks, wantLinks) {
		t.Fatalf("scene links = %v, want %v", gotLinks, wantLinks)
	}
	svg := checkDrawing(t, d)
	var svgLinks int
	decoder := xml.NewDecoder(strings.NewReader(svg))
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "a" {
			svgLinks++
		}
	}
	if svgLinks != 3 || strings.Contains(svg, "javascript:") {
		t.Fatalf("SVG links = %d; contains unsafe URL = %t", svgLinks, strings.Contains(svg, "javascript:"))
	}
}

func TestC4PolicyKeepsRelationGeometry(t *testing.T) {
	const source = `C4Context
System(a, "A")
System(b, "B")
Rel(a, b, "", $link="notes://manual")`
	m := parseSource(t, source)
	allowed, err := m.Layout(scene.Options{Resources: scene.ResourcePolicy{LinkSchemes: []string{"notes"}}})
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := m.Layout(scene.Options{Resources: scene.ResourcePolicy{DisableLinks: true}})
	if err != nil {
		t.Fatal(err)
	}
	if allowed.Width != blocked.Width || allowed.Height != blocked.Height ||
		!reflect.DeepEqual(sceneElement(t, allowed, "a-b").Points, sceneElement(t, blocked, "a-b").Points) {
		t.Fatal("link policy changed C4 dimensions or routing")
	}
	links := 0
	for _, e := range allowed.Elements {
		if e.Style.Href == "notes://manual" {
			links++
		}
	}
	for _, e := range blocked.Elements {
		if e.Style.Href != "" {
			t.Fatalf("disabled C4 drawing retained %q", e.Style.Href)
		}
	}
	if links != 1 {
		t.Fatalf("custom relation has %d hit areas, want 1", links)
	}
}

func TestC4ArgumentCompatibility(t *testing.T) {
	m := parseSource(t, `C4Container
title
System(a, "First", $descr="retained")
System(b, "B")
Boundary(g, "G")
{Person(a, "Second", $tags="member")
}
RelIndex(9, a, b, $techn="HTTP")
Rel(a, "a")`).(*model)
	if len(m.elements) != 4 || m.elements[1].kind != "Person" || m.elements[1].parent != 3 ||
		m.elements[1].fields["descr"] != "retained" || m.elements[1].fields["tags"] != "member" {
		t.Fatalf("repeated aliases and named arguments: %#v", m.elements)
	}
	if len(m.relations) != 1 || m.relations[0].fields["techn"] != "HTTP" {
		t.Fatalf("relationships: %#v", m.relations)
	}
	m = parseSource(t, "C4Context\nPerson(a, plain label)\nSystem(b, \"B\")").(*model)
	if len(m.elements) != 2 || m.elements[1].fields["label"] != "plain label)\nSystem(b" {
		t.Fatalf("unquoted argument did not end at the next comma: %#v", m.elements)
	}
}

func TestC4MetadataAndQuotedAttributes(t *testing.T) {
	m := parseSource(t, `C4Context
title Section #35;1
Person(a, "<span title="owner">Owner</span>")
accDescription
The system owner`).(*model)
	if m.title != "Section #35;1" || m.description != "The system owner" || m.elements[1].fields["label"] != "<span title='owner'>Owner</span>" {
		t.Fatalf("metadata and label: %q %q %q", m.title, m.description, m.elements[1].fields["label"])
	}
}

func TestC4Diagnostics(t *testing.T) {
	for _, tc := range []struct {
		source, code string
		line, column int
	}{
		{"C4ContextSuffix\nSystem(a, \"A\")", syntax.CodeSyntax, 1, 1},
		{"C4Context\n  Unknown(a, \"A\")", syntax.CodeSyntax, 2, 3},
		{"C4Context\n\tSystem (a, \"A\")", syntax.CodeSyntax, 2, 8},
		{"C4Context\nSystem(a, \"A\")\n\tRel(a, missing, \"x\")", syntax.CodeSemantic, 3, 9},
		{"C4Context\nBoundary(g, \"G\") {\n}", syntax.CodeSyntax, 3, 1},
		{"C4Context\naccDescr {}\nSystem(a, \"A\")", syntax.CodeSyntax, 2, 11},
		{"C4Context\nBoundary(g, \"G\")\n\tSystem(a, \"A\")", syntax.CodeSyntax, 3, 2},
		{"C4Context\n  System(a, \"财\")  unknown", syntax.CodeSyntax, 2, 19},
	} {
		in, err := syntax.Prepare(tc.source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(in)
		var diagnostic *syntax.Error
		if !errors.As(err, &diagnostic) || diagnostic.Code != tc.code || diagnostic.Line != tc.line || diagnostic.Column != tc.column || !strings.HasSuffix(diagnostic.Snippet, "^") {
			t.Errorf("%q: %v, expected %s at %d:%d", tc.source, err, tc.code, tc.line, tc.column)
		}
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/c4-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	if err := json.Unmarshal(data, &sources); err != nil || len(sources) != 6 {
		t.Fatalf("C4 corpus has %d sources: %v", len(sources), err)
	}
	for i, source := range sources {
		t.Run(fmt.Sprintf("example-%02d", i+1), func(t *testing.T) {
			m := parseSource(t, source)
			var first scene.Drawing
			for k, width := range []float64{0, 320, 500, 0} {
				d, err := m.Layout(scene.Options{MaxWidth: width})
				if err != nil {
					t.Fatal(err)
				}
				checkDrawing(t, d)
				if k == 0 {
					first = d
				} else if width == 0 && !reflect.DeepEqual(d, first) || width > 0 && d.Width > first.Width {
					t.Fatalf("inconsistent layout at width %g: natural %g, got %g", width, first.Width, d.Width)
				}
			}
		})
	}
}

func parseSource(t *testing.T, source string) scene.Model {
	t.Helper()
	input, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func sceneElement(t *testing.T, d scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Style.ID == id {
			return e
		}
	}
	t.Fatalf("drawing has no %q", id)
	return scene.Element{}
}

func contains(a, b scene.Element) bool {
	return b.X >= a.X && b.Y >= a.Y && b.X+b.W <= a.X+a.W && b.Y+b.H <= a.Y+a.H
}

func checkDrawing(t *testing.T, d scene.Drawing) string {
	t.Helper()
	check := func(nums ...float64) {
		for _, n := range nums {
			if math.IsNaN(n) || math.IsInf(n, 0) {
				t.Fatalf("non-finite geometry: %v", nums)
			}
		}
	}
	if d.Width <= 0 || d.Height <= 0 || len(d.Elements) == 0 {
		t.Fatalf("empty drawing: %gx%g", d.Width, d.Height)
	}
	check(d.Width, d.Height)
	for _, e := range d.Elements {
		check(e.X, e.Y, e.W, e.H, e.R, e.Size)
		for _, p := range e.Points {
			check(p.X, p.Y)
		}
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "c4"})
	var document struct{ XMLName xml.Name }
	if err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal([]byte(svg), &document); err != nil || document.XMLName.Local != "svg" {
		t.Fatalf("invalid SVG: %v", err)
	}
	return svg
}
