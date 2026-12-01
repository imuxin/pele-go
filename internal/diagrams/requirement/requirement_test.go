package requirement

import (
	"errors"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const requirementSource = `requirementDiagram
direction LR
accTitle: Payment verification
accDescr {
  Payment service verifies its interface.
  The parent requirement contains the interface.
}
FunctionalRequirement "Payment rules":::critical {
  ID: "REQ-1"
  id: ignored
  text: "Handle **cards**."
  RISK: HIGH
  verifyMethod: Analysis
}
interfaceRequirement Interface {
}
element Service {
  type: payment service
  docRef: specs/verification
}
"Payment rules" - contains -> Interface
"Payment rules" <- satisfies - Service
Interface - traces -> Undeclared
classDef critical fill:#ffa,stroke-width:3px
style "Payment rules" stroke:#333
`

func TestParseRequirementsAndRelationships(t *testing.T) {
	d := parseRequirementTest(t, requirementSource)
	if d.direction != "LR" || len(d.boxes) != 3 || len(d.relations) != 3 {
		t.Fatalf("unexpected diagram: %+v", d)
	}
	b := d.boxes[0]
	if b.kind != "Functional Requirement" || b.name != "Payment rules" || b.fields["id"] != "REQ-1" || b.fields["risk"] != "high" || b.fields["verifymethod"] != "analysis" {
		t.Fatalf("unexpected typed requirement: %+v", b)
	}
	if got := d.boxes[2]; got.kind != "Element" || got.fields["type"] != "payment service" || got.fields["docref"] != "specs/verification" {
		t.Fatalf("unexpected element: %+v", got)
	}
	if got := d.relations[1]; got != (relation{from: "Service", to: "Payment rules", kind: "satisfies"}) {
		t.Fatalf("left arrow didn't normalize endpoints: %+v", got)
	}
}

func TestLayoutRequirementCardsAndMarkers(t *testing.T) {
	d := parseRequirementTest(t, requirementSource)
	out, err := d.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Title != "Payment verification" || !strings.Contains(out.Description, "\nThe parent requirement") {
		t.Fatalf("missing accessible metadata: %q / %q", out.Title, out.Description)
	}
	shapes, labels := map[string]scene.Element{}, map[string]bool{}
	var containsRing, plusStrokes, satisfiesPaths, satisfiesArrows int
	for _, e := range out.Elements {
		if e.Style.ID != "" {
			shapes[e.Style.ID] = e
		}
		if e.Kind == "text" {
			labels[e.Text] = true
		}
		switch e.Style.Class {
		case "requirement-contains":
			if len(e.Style.Dash) > 0 {
				t.Fatal("contains should be solid")
			}
			if e.Kind == "ellipse" {
				containsRing++
			}
		case "requirement-contains-plus":
			plusStrokes++
		case "requirement-satisfies":
			if e.Kind == "polyline" && len(e.Style.Dash) == 2 {
				satisfiesPaths++
			}
			if e.Kind == "polygon" {
				satisfiesArrows++
			}
		case "requirement-traces":
			t.Fatal("unresolved requirements must not add phantom nodes or links")
		}
	}
	for _, text := range []string{"«Functional Requirement»", "«Element»", "ID: REQ-1", "Text: Handle cards.", "Risk: high", "Verification: analysis", "Type: payment service", "Doc Ref: specs/verification", "«contains»", "«satisfies»"} {
		if !labels[text] {
			t.Errorf("missing drawn label %q", text)
		}
	}
	rules, child, service := shapes["Payment rules"], shapes["Interface"], shapes["Service"]
	if rules.Kind != "rect" || rules.H <= child.H || child.X <= rules.X || rules.X <= service.X {
		t.Fatal("requirements should use compartmented cards ranked along the semantic direction")
	}
	if rules.Style.Fill != "#ffa" || rules.Style.Stroke != "#333" || rules.Style.Width != 3 {
		t.Fatalf("missing compiled requirement style: %+v", rules.Style)
	}
	if containsRing != 1 || plusStrokes != 2 || satisfiesPaths != 1 || satisfiesArrows != 1 {
		t.Fatal("wrong containment or directed relationship geometry")
	}
}

func TestRequirementDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		source       string
		line, column int
	}{
		{"---\ntitle: Audit\n---\nrequirementDiagram\n  %% ignored\n  requirement Audit {\n    rating: high\n  }", 7, 5},
		{"requirementDiagram\n  \"支付\" - tests -> Audit", 2, 10},
		{"requirementDiagram\n  element Service {\n    type: component", 2, 19},
	} {
		in, err := syntax.Prepare(tt.source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(in)
		var d *syntax.Error
		if !errors.As(err, &d) || d.Line != tt.line || d.Column != tt.column || d.Code != syntax.CodeSyntax || d.Snippet == "" {
			t.Errorf("expected a syntax diagnostic at %d:%d, got %+v", tt.line, tt.column, err)
		}
	}
}

func parseRequirementTest(t *testing.T, src string) *diagram {
	t.Helper()
	in, err := syntax.Prepare(src, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*diagram)
}
