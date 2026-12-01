package class

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestClassCompartments(t *testing.T) {
	drawing := draw(t, "classDiagram-v2\n"+
		"accTitle: Class model\naccDescr {\n  Type details\n  and its members\n}\n"+
		"class `Box type`~T~[\"Value box\"] {\n"+
		"  <<service>>\n  +List~T~ values$\n  -run()*\n  +get(T x) Map~K, V~\n}\n"+
		"`Box type` : #count : int\n", nil)
	box := element(t, drawing, "Box type")
	annotation := label(t, drawing, "«service»")
	title := label(t, drawing, "Value box<T>")
	values := label(t, drawing, "+List<T> values")
	count := label(t, drawing, "#count : int")
	run := label(t, drawing, "-run()")
	get := label(t, drawing, "+get(T x) : Map<K, V>")
	var dividers []float64
	var underline bool
	for _, e := range drawing.Elements {
		if e.Kind != "polyline" {
			continue
		}
		switch e.Style.Class {
		case "pele-divider":
			if len(e.Points) != 2 || e.Points[0].Y != e.Points[1].Y || e.Points[0].X != box.X || e.Points[1].X != box.X+box.W {
				t.Fatalf("divider does not span the class box: %+v", e)
			}
			dividers = append(dividers, e.Points[0].Y)
		case "pele-static":
			underline = e.Points[0].Y > values.Y && e.Points[0].Y < count.Y
		}
	}
	if len(dividers) != 2 || !(box.Y < annotation.Y && annotation.Y < title.Y && title.Y < dividers[0] &&
		dividers[0] < values.Y && values.Y < count.Y && count.Y < dividers[1] && dividers[1] < run.Y && run.Y < get.Y && get.Y < box.Y+box.H) {
		t.Fatalf("title, annotations, attributes, and methods do not occupy distinct compartments: %v", dividers)
	}
	if values.Anchor != "start" || get.Anchor != "start" || title.Anchor != "middle" || !underline || !hasClass(run, "pele-abstract") {
		t.Fatal("incorrect member alignment or classifier")
	}
	if drawing.Title != "Class model" || drawing.Description != "Type details\nand its members" {
		t.Fatalf("unexpected accessibility metadata: %q, %q", drawing.Title, drawing.Description)
	}
}

func TestClassRelationEnds(t *testing.T) {
	drawing := draw(t, "classDiagram\ndirection LR\nA \"one\" *..|> \"many\" B : owns", nil)
	a, b := element(t, drawing, "A"), element(t, drawing, "B")
	path := element(t, drawing, "id_A_B_1")
	if a.X+a.W >= b.X || !slices.Equal(path.Style.Dash, []float64{6, 4}) {
		t.Fatalf("expected a dashed left-to-right relation: %+v", path)
	}
	var markers []scene.Element
	for _, el := range drawing.Elements {
		if el.Kind == "polygon" && hasClass(el, "pele-relation") {
			markers = append(markers, el)
		}
	}
	if len(markers) != 2 || len(markers[0].Points) != 4 || markers[0].Style.Fill != path.Style.Stroke ||
		len(markers[1].Points) != 3 || markers[1].Style.Fill != "bg" {
		t.Fatalf("expected a filled diamond at the start and a hollow triangle at the end: %+v", markers)
	}
	if !closeTo(markers[0].Points[0].X, a.X+a.W) || !closeTo(markers[1].Points[0].X, b.X) {
		t.Fatalf("markers touch the wrong class: %+v", markers)
	}
	one, many := label(t, drawing, "one"), label(t, drawing, "many")
	if !(one.X < many.X && one.X > a.X && many.X < b.X+b.W) || label(t, drawing, "owns").Anchor != "middle" {
		t.Fatal("central label or cardinalities are misplaced")
	}
}

func TestClassNamespacesAndNotes(t *testing.T) {
	source := "classDiagram\nnamespace App.API[\"Services\"] {\n" +
		" namespace Local { class C }\n class D\n note for C \"a note<br>next line\"\n}\n" +
		"Provided ()-- C\n"
	drawing := draw(t, source, nil)
	outer := element(t, drawing, "App")
	services := element(t, drawing, "App.API")
	local := element(t, drawing, "App.API.Local")
	if !contains(outer, services) || !contains(services, local) || !contains(local, element(t, drawing, "C")) ||
		!contains(local, element(t, drawing, "interface0")) || !contains(services, element(t, drawing, "D")) {
		t.Fatal("namespace hierarchy does not enclose its classes and interface")
	}
	label(t, drawing, "Services")
	label(t, drawing, "Provided")
	label(t, drawing, "a note")
	label(t, drawing, "next line")
	note := element(t, drawing, "note0")
	noteEdge := element(t, drawing, "edgeNote0")
	if note.Kind != "polygon" || !slices.Equal(noteEdge.Style.Dash, []float64{2, 4}) {
		t.Fatalf("expected a folded note with a dotted connector: %+v %+v", note, noteEdge)
	}
	compact := draw(t, source, map[string]any{"hierarchicalNamespaces": false, "hideEmptyMembersBox": true})
	for _, e := range compact.Elements {
		if e.Style.ID == "App" || hasClass(e, "pele-divider") {
			t.Fatalf("implicit namespace or empty compartment is visible: %+v", e)
		}
	}
	if contains(element(t, compact, "App.API"), element(t, compact, "App.API.Local")) {
		t.Fatal("compact namespaces should be drawn independently")
	}
	label(t, compact, "App.API.Local")
}

func TestClassStylesAndLinks(t *testing.T) {
	drawing := draw(t, `classDiagram
class A:::hot
class B
class C
class D
class E
classDef default stroke:#333
style A fill:#000,stroke-width:4px,stroke-dasharray:5 3
style C fill:rgba(0, 0, 0, 0.499)
style E fill:hsl(240 100% 20%)
classDef hot fill:#fdd,color:#900
cssClass "B,D" hot
link A "https://example.test/a b?q=A%26B" "details" _blank
click B href "#members" _self
link C "&#106;avascript:blocked"
click D call app.open('data', "argument") "callback"
link E "https://example.test"
`, nil)
	a, b := element(t, drawing, "A"), element(t, drawing, "B")
	if a.Style.Fill != "#fdd" || a.Style.Stroke != "#333" || a.Style.Width != 4 || !slices.Equal(a.Style.Dash, []float64{5, 3}) ||
		label(t, drawing, "A").Style.Fill != "#900" || !hasClass(b, "hot") {
		t.Fatalf("incorrect class style cascade: %+v %+v", a.Style, b.Style)
	}
	if element(t, drawing, "C").Style.Fill != "rgba(0, 0, 0, 0.499)" || label(t, drawing, "C").Style.Fill != "fg" ||
		element(t, drawing, "E").Style.Fill != "hsl(240 100% 20%)" || label(t, drawing, "E").Style.Fill != "#fff" {
		t.Fatal("expected literal fills with fallback ink below half opacity and white ink on the dark fill")
	}
	if a.Style.Href != "https://example.test/a%20b?q=A%26B" || a.Style.Tooltip != "details" || a.Style.Target != "_blank" ||
		b.Style.Href != "#members" || b.Style.Target != "_self" || b.Style.Internal ||
		element(t, drawing, "C").Style.Href != "" || element(t, drawing, "D").Style.Href != "" ||
		element(t, drawing, "E").Style.Href != "https://example.test/" {
		t.Fatal("valid links, encoded forbidden link, or inert callback handled incorrectly")
	}
	svg, err := scene.SVG(drawing, scene.SVGOptions{Type: "class"})
	if err != nil || strings.Count(svg, "<a href=") != 3 || strings.Contains(svg, "app.open") {
		t.Fatalf("unexpected SVG interaction: %v", err)
	}
}

func TestClassSyntaxDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		body, code string
		line       int
	}{
		{"  類 --|>\n", syntax.CodeSyntax, 3},
		{"class A {\n+name\n", syntax.CodeSyntax, 3},
		{"namespace A {\n}\n", syntax.CodeSyntax, 4},
		{"unexpected declaration\n", syntax.CodeSyntax, 3},
		{"class A\nclick A href \"#x\" _wrong", syntax.CodeSyntax, 4},
		{"A --> B\nB --> C", syntax.CodeLimit, 4},
	} {
		t.Run(tc.body, func(t *testing.T) {
			input, err := syntax.Prepare("%% heading\nclassDiagram\n"+tc.body, 0, 1, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(input)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != tc.code || diagnostic.Line != tc.line || diagnostic.Column <= 0 || !strings.HasSuffix(diagnostic.Snippet, "^") {
				t.Fatalf("expected a positioned %s error on line %d, got %v", tc.code, tc.line, err)
			}
		})
	}
}

func draw(t *testing.T, text string, settings map[string]any) scene.Drawing {
	t.Helper()
	input, err := syntax.Prepare(text, 0, 0, map[string]any{"class": settings})
	if err != nil || input.Type != "class" {
		t.Fatalf("prepare class: %q %v", input.Type, err)
	}
	model, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	drawing, err := model.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return drawing
}

func element(t *testing.T, drawing scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range drawing.Elements {
		if e.Style.ID == id {
			return e
		}
	}
	t.Fatalf("element %q is missing", id)
	return scene.Element{}
}

func label(t *testing.T, drawing scene.Drawing, text string) scene.Element {
	t.Helper()
	for _, e := range drawing.Elements {
		if e.Kind == "text" && e.Text == text {
			return e
		}
	}
	t.Fatalf("label %q is missing", text)
	return scene.Element{}
}

func hasClass(element scene.Element, name string) bool {
	return slices.Contains(strings.Fields(element.Style.Class), name)
}

func contains(outer, inner scene.Element) bool {
	return outer.X < inner.X && inner.X+inner.W < outer.X+outer.W && outer.Y < inner.Y && inner.Y+inner.H < outer.Y+outer.H
}

func closeTo(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
