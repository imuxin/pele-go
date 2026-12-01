package er

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestERAttributeCompartment(t *testing.T) {
	drawing := draw(t, `erDiagram
  accTitle: Orders
  accDescr {
    Who places them
    and how they are stored
  }
  p ||--o{ ORDERS : places
  p["**Customer** record"] {
    int id PK, FK "key"
    List~T~ `+"`a b`"+` UK
    real? cost
  }
  p { str(10) mail FK }
`)
	box := element(t, drawing, "p")
	name := label(t, drawing, "Customer record")
	types := []scene.Element{
		label(t, drawing, "int"), label(t, drawing, "List<T>"),
		label(t, drawing, "real?"), label(t, drawing, "str(10)"),
	}
	names := []scene.Element{
		label(t, drawing, "id"), label(t, drawing, "a b"),
		label(t, drawing, "cost"), label(t, drawing, "mail"),
	}
	keys, otherKey, comment := label(t, drawing, "PK, FK"), label(t, drawing, "UK"), label(t, drawing, "key")
	var divider float64
	for _, e := range drawing.Elements {
		if e.Kind == "polyline" && len(e.Points) == 2 && e.Points[0].Y == e.Points[1].Y && e.Points[0].X == box.X && closeTo(e.Points[1].X, box.X+box.W) {
			divider = e.Points[0].Y
		}
	}
	if divider == 0 || name.Anchor != "middle" || !(box.Y < name.Y && name.Y < divider) {
		t.Fatal("alias should be centered above the attribute divider")
	}
	prior := divider
	for i, row := range types {
		if row.Anchor != "start" || row.X != types[0].X || names[i].X != names[0].X || row.Y != names[i].Y || !(prior < row.Y && row.Y < box.Y+box.H) {
			t.Fatalf("attribute row is outside its compartment or misaligned: %+v", row)
		}
		prior = row.Y
	}
	if !(types[0].X < names[0].X && names[0].X < keys.X && keys.X < comment.X) || keys.X != otherKey.X || keys.Y != comment.Y {
		t.Fatal("type, name, keys and comment should have distinct aligned columns")
	}
	if drawing.Title != "Orders" || drawing.Description != "Who places them\nand how they are stored" {
		t.Fatalf("missing accessibility metadata: %q %q", drawing.Title, drawing.Description)
	}
}

func TestERRelationMarkers(t *testing.T) {
	drawing := draw(t, "erDiagram\n direction RL\n A }|.-o| B : \"belongs to\"\n")
	a, b := element(t, drawing, "A"), element(t, drawing, "B")
	path := element(t, drawing, "id_A_B_0")
	if a.X <= b.X+b.W || path.Points[0].X != a.X || !closeTo(path.Points[len(path.Points)-1].X, b.X+b.W) || !slices.Equal(path.Style.Dash, []float64{6, 4}) {
		t.Fatalf("non-identifying line must run from the right box to the left box: %+v", path)
	}
	var fork, ring, bars int
	for _, e := range drawing.Elements {
		if e.Style.Class != "pele-edge pele-er-relation" || e.Style.ID != "" {
			continue
		}
		switch {
		case e.Kind == "ellipse":
			ring++
			if !closeTo(e.X, b.X+b.W+13) {
				t.Fatalf("optional circle is not at the second end: %+v", e)
			}
		case len(e.Points) == 3:
			fork++
			if !closeTo(e.Points[0].X, a.X) || !closeTo(e.Points[2].X, a.X) {
				t.Fatalf("crow's foot is not at the first end: %+v", e)
			}
		case len(e.Points) == 2:
			bars++
		}
	}
	if fork != 1 || ring != 1 || bars != 2 {
		t.Fatalf("expected one-or-more at A and zero-or-one at B, found %d forks, %d rings and %d bars", fork, ring, bars)
	}
	label(t, drawing, "belongs to")
}

func TestERCardinalitySyntax(t *testing.T) {
	for _, tc := range []struct {
		source, start, end, target string
		dashed                     bool
	}{
		{"a||--o{b : hits", "only_one", "zero_or_more", "b", false},
		{"a one or zero to one or many b : hits", "zero_or_one", "one_or_more", "b", false},
		{"a many(0) optionally to 1+ b : hits", "zero_or_more", "one_or_more", "b", true},
		{"a 1-.one or more b : hits", "only_one", "one_or_more", "b", true},
		{"a 0+ to 1 12 : hits", "zero_or_more", "only_one", "12", false},
		{"a u..|| b : hits", "md_parent", "only_one", "b", true},
	} {
		t.Run(tc.source, func(t *testing.T) {
			model := parse(t, "erDiagram\n"+tc.source)
			edges := model.(diagram).graph.Edges
			if len(edges) != 1 {
				t.Fatalf("expected one relation, got %d", len(edges))
			}
			edge := edges[0]
			if edge.From != "a" || edge.To != tc.target || edge.Start != tc.start || edge.End != tc.end || (len(edge.Style.Dash) != 0) != tc.dashed {
				t.Fatalf("incorrect cardinality or identification: %+v", edge)
			}
		})
	}
}

func TestERSubgraphsAndStyles(t *testing.T) {
	drawing := draw(t, `erDiagram
  root ||--|| X : "early edge"
  subgraph root [Outer title]
    subgraph inbox [Inbox]
      direction LR
      A:::hot ||--|| B : inside
    end
  end
  classDef hot fill:#fdd,color:#900
  classDef default stroke-width:3px
  style A stroke-dasharray:5 5
  style B fill:#000
  style root fill:#0007
  style inbox fill:#ffe
  class inbox hot
`)
	root, inbox := element(t, drawing, "root"), element(t, drawing, "inbox")
	a, b := element(t, drawing, "A"), element(t, drawing, "B")
	if !contains(root, inbox) || !contains(inbox, a) || !contains(inbox, b) || a.X+a.W >= b.X || a.Y != b.Y {
		t.Fatal("nested cluster layout or local direction was lost")
	}
	if inbox.Style.Fill != "#ffe" || a.Style.Fill != "#fdd" || a.Style.Width != 3 || !slices.Equal(a.Style.Dash, []float64{5, 5}) || label(t, drawing, "A").Style.Fill != "#900" {
		t.Fatalf("styles were not applied to both an entity and a group: %+v %+v", a.Style, inbox.Style)
	}
	edge := element(t, drawing, "id_root_X_0")
	if !closeTo(edge.Points[0].Y, root.Y+root.H) {
		t.Fatalf("early edge is not attached to its eventual subgraph: %+v", edge)
	}
	if b.Style.Fill != "#000" || label(t, drawing, "B").Style.Fill != "#fff" ||
		root.Style.Fill != "#0007" || label(t, drawing, "Outer title").Style.Fill != "fg" || label(t, drawing, "Inbox").Style.Fill != "#900" {
		t.Fatal("expected contrast on the dark entity, fallback on the transparent group, and explicit ink on Inbox")
	}
}

func TestERSafeLinks(t *testing.T) {
	drawing := draw(t, `erDiagram
  p["My page"]:::internal-link
  "javascript:blocked":::internal-link
  plain:::internal-link-like
`)
	if element(t, drawing, "p").Style.Href != "My page" || element(t, drawing, "javascript:blocked").Style.Href != "" ||
		element(t, drawing, "plain").Style.Href != "" {
		t.Fatal("unsafe or untagged link was activated, or safe alias was lost")
	}
	svg, err := scene.SVG(drawing, scene.SVGOptions{Type: "er"})
	if err != nil || strings.Count(svg, "<a href=") != 1 || !strings.Contains(svg, `href="My page"`) {
		t.Fatalf("expected one usable SVG link: %v", err)
	}
}

func TestERSyntaxDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		source, code string
		line         int
	}{
		{"A ||--o{ B", syntax.CodeSyntax, 3},
		{"A ||-- B : missing", syntax.CodeSyntax, 3},
		{"A {\n  int id PK, ZZ\n}", syntax.CodeSyntax, 4},
		{"A { int }", syntax.CodeSyntax, 3},
		{"A {\n int id", syntax.CodeSyntax, 3},
		{"subgraph S\n A", syntax.CodeSyntax, 3},
		{"A[\"\"]", syntax.CodeSyntax, 3},
		{"not an entity statement", syntax.CodeSyntax, 3},
		{"A ||--|| B : works\nA ||--|| C : exceeds", syntax.CodeLimit, 4},
	} {
		t.Run(tc.source, func(t *testing.T) {
			input, err := syntax.Prepare("%% heading\nerDiagram\n"+tc.source, 0, 1, nil)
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

func parse(t *testing.T, text string) scene.Model {
	t.Helper()
	input, err := syntax.Prepare(text, 0, 0, nil)
	if err != nil || input.Type != "er" {
		t.Fatalf("prepare ER: %q %v", input.Type, err)
	}
	model, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func draw(t *testing.T, text string) scene.Drawing {
	t.Helper()
	drawing, err := parse(t, text).Layout(scene.Options{})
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

func contains(outer, inner scene.Element) bool {
	return outer.X < inner.X && inner.X+inner.W < outer.X+outer.W && outer.Y < inner.Y && inner.Y+inner.H < outer.Y+outer.H
}

func closeTo(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
