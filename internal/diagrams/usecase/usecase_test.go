package usecase

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const usecaseSource = `usecase-beta
accTitle: Checkout use cases
accDescr {
  The customer signs in and checks out.
  The service records the transaction.
}
Customer starts@-- "opens checkout" ---> Checkout
actor Customer("Online customer")
actor Support@{ type: hollow } <<Staff>>
systemBoundary Store["Ordering system"]@{ type: package }:::system
  Checkout("Place order")@{ business: true } <<Core>>
  Pay("Pay #quot;now#quot;")
  Review[Review order]
end
Checkout ..> : include Pay
Review ..> : extend Checkout
Support --|> Customer
Checkout <-- Support
Customer --o Review
Customer --x Review
note for Pay "` + "`" + `Requires an **active session**` + "`" + `"
json Payload@{
  "2": "first",
  "1": "second",
  "items": [{"name": "Book"}],
  "active": true,
  "empty": {}
}
Checkout --> Payload
classDef system stroke:#467
style starts stroke:#06c,stroke-width:4px
starts@{ animation: fast }
`

func TestParseNativeUsecase(t *testing.T) {
	d := parseUsecaseTest(t, usecaseSource)
	if d.direction != "LR" || len(d.relations) != 8 || len(d.notes) != 1 {
		t.Fatalf("unexpected direction, relationships or notes: %+v", d)
	}
	byID := map[string]*node{}
	for _, n := range d.nodes {
		byID[n.id] = n
	}
	customer, checkout, store := byID["Customer"], byID["Checkout"], byID["Store"]
	if customer.kind != "actor" || customer.label.text != "Online customer" || customer.group != "" || checkout.group != "Store" || !checkout.business || checkout.stereotype != "Core" || store.shape != "package" {
		t.Fatal("failed to resolve the actor forward reference and package membership")
	}
	first := d.relations[0]
	if first.id != "starts" || first.minLen != 2 || first.end != "arrow" || first.animation != "fast" || first.paint.style.Width != 4 || first.label.text != "opens checkout" {
		t.Fatalf("unexpected explicit edge: %+v", first)
	}
	if d.relations[1].kind != "include" || d.relations[2].kind != "extend" || d.relations[3].end != "extension" || d.relations[4].start != "arrow" || d.relations[5].end != "arrow-circle" || d.relations[6].end != "cross" {
		t.Fatal("relationship type or marker direction was lost")
	}
	wantRows := []jsonRow{{"2", "first"}, {"1", "second"}, {"items[0].name", "Book"}, {"active", "true"}, {"empty", "{}"}}
	if !slices.Equal(byID["Payload"].rows, wantRows) {
		t.Fatalf("JSON row order or values changed: %+v", byID["Payload"].rows)
	}
}

func TestLayoutUsecaseGeometry(t *testing.T) {
	out, err := parseUsecaseTest(t, usecaseSource).Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Title != "Checkout use cases" || !strings.Contains(out.Description, "\nThe service records") {
		t.Fatalf("missing accessible metadata: %q / %q", out.Title, out.Description)
	}
	byID := map[string]scene.Element{}
	out = (scene.Options{}).ExpandLabels(out)
	labels := map[string]bool{}
	var activeSession []string
	var tab, actorArms, slash, noteLine, extension scene.Element
	for _, e := range out.Elements {
		if e.Style.ID != "" {
			byID[e.Style.ID] = e
		}
		if e.Kind == "text" {
			labels[e.Text] = true
			if e.Style.Bold {
				activeSession = append(activeSession, strings.Fields(e.Text)...)
			}
		}
		switch e.Style.Class {
		case "usecase-package-tab":
			tab = e
		case "usecase-actor usecase-actor-normal":
			if e.Kind == "polyline" && len(e.Points) == 2 && e.Points[0].Y == e.Points[1].Y {
				actorArms = e
			}
		case "usecase-business-slash":
			slash = e
		case "usecase-note-edge":
			noteLine = e
		case "usecase-generalization":
			if e.Kind == "polygon" {
				extension = e
			}
		}
	}
	actor, hollow, boundary, checkout, review := byID["Customer"], byID["Support"], byID["Store"], byID["Checkout"], byID["Review"]
	if actor.Kind != "ellipse" || actor.W > 8 || actorArms.Kind != "polyline" || hollow.Style.Fill != "bg" {
		t.Fatal("actors should render as distinct figures with heads, bodies and arms")
	}
	if boundary.Kind != "rect" || tab.Kind != "rect" || tab.Y+tab.H != boundary.Y || tab.W >= boundary.W || boundary.Style.Stroke != "#467" || checkout.Kind != "ellipse" || review.Kind != "rect" {
		t.Fatal("wrong package or use case shape")
	}
	if actor.X >= boundary.X || checkout.X-checkout.W <= boundary.X || checkout.X+checkout.W >= boundary.X+boundary.W || review.Y+review.H >= boundary.Y+boundary.H {
		t.Fatal("the frame should enclose its use cases with the actors outside")
	}
	if slash.Kind != "polyline" || noteLine.Kind != "polyline" || len(noteLine.Style.Dash) != 2 || extension.Style.Fill != "bg" || len(extension.Points) != 3 {
		t.Fatal("missing business slash, dotted note line or hollow generalization triangle")
	}
	e := byID["starts"]
	if e.Kind != "polyline" || e.Style.Stroke != "#06c" || e.Style.Width != 4 || len(e.Style.Dash) != 2 {
		t.Fatalf("wrong named association geometry: %+v", e)
	}
	if start, arm := e.Points[0], actorArms.Points[1]; math.Hypot(start.X-arm.X, start.Y-arm.Y) > 1e-8 {
		t.Fatalf("association starts at %v, want it attached to the actor's hand at %v", start, arm)
	}
	if !slices.Equal(activeSession, []string{"active", "session"}) || !labels["Requires an "] {
		t.Fatalf("Markdown note lost its ordinary or bold wording: %v, %v", labels, activeSession)
	}
	for _, text := range []string{"«include»", "«extend»", "«Core»", "opens checkout", "items[0].name: Book"} {
		if !labels[text] {
			t.Errorf("missing drawn label %q", text)
		}
	}
}

func TestUsecaseDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		source, code string
		line, col    int
	}{
		{"---\ntitle: Test\n---\nusecase-beta\n%% ignored\n  Entry(\"中文\") ???", syntax.CodeSyntax, 6, 15},
		{"usecase-beta\nactor Human\nHuman ..> : include Task", syntax.CodeSemantic, 3, 7},
		{"usecase-beta\nactor Person@{ type: robot }", syntax.CodeSemantic, 2, 16},
		{"usecase-beta\nsystemBoundary Store\n  Checkout", syntax.CodeSyntax, 2, 16},
	} {
		in, err := syntax.Prepare(tt.source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(in)
		var d *syntax.Error
		if !errors.As(err, &d) || d.Line != tt.line || d.Column != tt.col || d.Code != tt.code || d.Snippet == "" {
			t.Errorf("expected %s diagnostic at %d:%d, got %+v", tt.code, tt.line, tt.col, err)
		}
	}
}

func TestUsecasePlainAndMarkdownLabels(t *testing.T) {
	d := parseUsecaseTest(t, "usecase-beta\nactor Reviewer\nLiteral[**Literal**]\nFormatted(\"`**A**\nsecond line`\")\nReviewer --> Formatted\nReviewer --> Literal\n")
	out, err := d.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]scene.Element{}
	for _, e := range out.Elements {
		if e.Kind == "text" {
			labels[e.Text] = e
		}
	}
	first, second := labels["A"], labels["second line"]
	if labels["**Literal**"].Kind != "text" || first.Kind != "text" || math.Abs(first.X-second.X) > 1e-8 || first.Y >= second.Y {
		t.Fatalf("literal markers or the physical Markdown line break were lost: %+v", labels)
	}
}

func parseUsecaseTest(t *testing.T, src string) *diagram {
	t.Helper()
	in, err := syntax.Prepare(src, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	model, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return model.(*diagram)
}
