package architecture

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

func TestArchitecturePortsAndGroups(t *testing.T) {
	source := `architecture-beta title Platform
accTitle: Service topology
accDescr {
  A source and an output
}
a{group}:R <-[data]-> L:join{group}
group producer(cloud)[Producer]
group consumer[Consumer]
service a(database)[Primary] in producer
service b(internet)[Secondary] in producer
junction join in consumer
service out "S3"[Output] in consumer
join:B --> T:out
align row a b`
	d := layout(t, source, scene.Options{})
	if d.Title != "Service topology" || d.Description != "A source and an output" {
		t.Fatalf("metadata = %q, %q", d.Title, d.Description)
	}
	producer := element(t, d, "producer")
	consumer := element(t, d, "consumer")
	a, b, out := element(t, d, "a"), element(t, d, "b"), element(t, d, "out")
	join := element(t, d, "join")
	if a.Y != b.Y || a.X >= b.X || a.X < producer.X || b.X+b.W > producer.X+producer.W {
		t.Fatalf("services do not align inside their group: %v, %v, %v", a, b, producer)
	}
	if join.Kind != "ellipse" || join.X != out.X+out.W/2 || join.Y >= out.Y || out.Y+out.H > consumer.Y+consumer.H {
		t.Fatalf("junction does not sit above the output inside its group: %v, %v, %v", join, out, consumer)
	}
	edge := element(t, d, "a-join")
	if len(edge.Points) < 2 || edge.Points[0].X != producer.X+producer.W || edge.Points[len(edge.Points)-1].X != join.X {
		t.Fatalf("group-to-junction edge does not join the boundary and junction: %v", edge.Points)
	}
	for i, point := range edge.Points[1:] {
		previous := edge.Points[i]
		if point.X != previous.X && point.Y != previous.Y {
			t.Fatalf("non-orthogonal edge: %v", edge.Points)
		}
	}
	markers := 0
	visible := make(map[string]bool)
	for _, e := range d.Elements {
		if e.Style.Class == "pele-marker" && e.Kind == "polygon" {
			markers++
		}
		visible[e.Text] = true
	}
	if markers != 3 || !visible["S3"] || !visible["data"] || !visible["Platform"] {
		t.Fatalf("markers = %d, visible = %v", markers, visible)
	}
	if got := element(t, d, "a-icon-database"); got.Style.Class != "pele-icon" {
		t.Fatalf("database icon slot: %v", got)
	}
}

func TestTextIconWithQuotedAttribute(t *testing.T) {
	m := parseSource(t, `architecture-beta
service a "<span title="status">Ready</span>"`).(*model)
	if got := m.items[1].iconText; got != "<span title='status'>Ready</span>" {
		t.Fatalf("text icon = %q", got)
	}
}

func TestArchitectureDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		source, code string
		line, column int
	}{
		{"architecture\nservice a", syntax.CodeSyntax, 1, 1},
		{"architecture-beta\n  service Lambda", syntax.CodeSyntax, 2, 11},
		{"architecture-beta\n  service a[图] stray", syntax.CodeSyntax, 2, 16},
		{"---\ntitle: A\n---\narchitecture-beta\n%% comment\n\tservice a in missing", syntax.CodeSemantic, 6, 15},
		{"architecture-beta\nservice a\n  service a", syntax.CodeSemantic, 3, 11},
		{"architecture-beta\nservice a\na:R -- L:ghost", syntax.CodeSemantic, 3, 10},
		{"architecture-beta\nservice a\nalign column a a", syntax.CodeSemantic, 3, 16},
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
	data, err := os.ReadFile("../../compat/testdata/corpus/architecture-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	if err := json.Unmarshal(data, &sources); err != nil || len(sources) != 6 {
		t.Fatalf("architecture corpus has %d sources: %v", len(sources), err)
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

func layout(t *testing.T, source string, opts scene.Options) scene.Drawing {
	t.Helper()
	d, err := parseSource(t, source).Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func element(t *testing.T, d scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Style.ID == id {
			return e
		}
	}
	t.Fatalf("drawing has no %q", id)
	return scene.Element{}
}

func checkDrawing(t *testing.T, d scene.Drawing) {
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
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "architecture"})
	var document struct{ XMLName xml.Name }
	if err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal([]byte(svg), &document); err != nil || document.XMLName.Local != "svg" {
		t.Fatalf("invalid SVG: %v", err)
	}
}
