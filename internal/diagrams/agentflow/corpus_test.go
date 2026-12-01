package agentflow

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestDocumentationCorpus(t *testing.T) {
	var sources []string
	readCorpus(t, "agentflow-docs.json", &sources)
	if len(sources) != 12 {
		t.Fatalf("documentation cases = %d, want 12", len(sources))
	}
	for i, source := range sources {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			m := mustParse(t, source)
			if len(m.graph.Nodes) == 0 {
				t.Fatal("documentation example has no visible steps")
			}
			drawAndCheck(t, m)
		})
	}
}

func TestReferenceCorpus(t *testing.T) {
	var cases []struct {
		Src, Error string
		Model      *referenceModel
	}
	readCorpus(t, "agentflow-reference.json", &cases)
	if len(cases) != 239 {
		t.Fatalf("reference cases = %d, want 239", len(cases))
	}
	for i, test := range cases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			m, err := parseText(test.Src, 0)
			if test.Model == nil {
				var positioned *syntax.Error
				if !errors.As(err, &positioned) || positioned.Line < 1 || positioned.Column < 1 {
					t.Fatalf("want an error with a source position for %s, got %v", test.Error, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			compareModel(t, m, test.Model)
			compareProjection(t, m, test.Model)
			drawAndCheck(t, m)
		})
	}
}

func readCorpus(t *testing.T, name string, dst any) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "pele", "tests", "corpus", name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("reference checkout missing %s", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatal(err)
	}
}

type referenceModel struct {
	Direction, AccTitle, AccDescr, DefaultInterpolate string
	DefaultStyle                                      []string
	Vertices                                          []struct {
		ID, Text, Type, LabelType, Link, LinkTarget string
		Props                                       map[string]string
		Metadata                                    map[string]any
		Styles, Classes                             []string
		IsConnector                                 bool
	}
	Edges []struct {
		ID, Start, End, Text, LabelType, Type, Stroke, EdgeSemantic, Interpolate string
		Length                                                                   int
		IsUserDefinedID                                                          bool
		Metadata                                                                 map[string]any
		Style, Classes                                                           []string
	}
	SubGraphs []struct {
		ID, Title, LabelType, Dir string
		Nodes, Classes            []string
		Metadata                  map[string]any
	}
	Classes []struct {
		ID     string
		Styles []string
	}
	Diagnostics []struct {
		ID, Severity, Message, NodeID string
		Position                      struct{ StartLine, StartColumn int }
	}
	Nodes []struct {
		ID, Label, Shape, ParentID, CSSClasses string
		IsGroup                                bool
	}
	LayoutEdges []struct {
		ID, Start, End, Label, ArrowTypeEnd string
		MinLen                              int
	}
	Semantic struct {
		Vertices []struct{ ID, VertexKind string }
	}
}

func compareModel(t *testing.T, m *model, ref *referenceModel) {
	t.Helper()
	equal(t, "direction", m.direction, ref.Direction)
	equal(t, "accessible title", m.accTitle, ref.AccTitle)
	equal(t, "accessible description", m.accDescr, ref.AccDescr)
	equal(t, "default edge style", m.defaultEdgeStyle, ref.DefaultStyle)
	equal(t, "default curve", m.defaultCurve, ref.DefaultInterpolate)
	if equalCount(t, "vertices", len(m.vertices), len(ref.Vertices)) {
		kinds := make(map[string]string)
		for _, v := range ref.Semantic.Vertices {
			kinds[v.ID] = v.VertexKind
		}
		for i, want := range ref.Vertices {
			got, what := m.vertices[i], "vertex "+want.ID
			equal(t, what, got.id, want.ID)
			equal(t, what+" label", got.label, label{want.Text, want.LabelType})
			equal(t, what+" shape", got.shape, want.Type)
			equal(t, what+" connector", got.connector, want.IsConnector)
			equal(t, what+" metadata", got.metadata, want.Metadata)
			equal(t, what+" class", got.classes, want.Classes)
			equal(t, what+" style", got.styles, want.Styles)
			if !maps.Equal(got.props, want.Props) {
				t.Errorf("%s properties = %v, want %v", what, got.props, want.Props)
			}
			equal(t, what+" link", got.href, want.Link)
			equal(t, what+" target", got.linkTarget, want.LinkTarget)
			if kind, ok := kinds[want.ID]; ok {
				equal(t, what+" kind", got.kind(), kind)
			}
		}
	}
	if equalCount(t, "edges", len(m.edges), len(ref.Edges)) {
		for i, want := range ref.Edges {
			got, what := m.edges[i], "edge "+want.ID
			equal(t, what, [3]string{got.id, got.from, got.to}, [3]string{want.ID, want.Start, want.End})
			equal(t, what+" link", got.link, link{want.Type, want.Stroke, want.EdgeSemantic, label{want.Text, want.LabelType}, want.Length})
			equal(t, what+" user ID", got.userDefinedID, want.IsUserDefinedID)
			equal(t, what+" metadata", got.metadata, want.Metadata)
			equal(t, what+" classes", got.classes, want.Classes)
			equal(t, what+" style", got.styles, want.Style)
			equal(t, what+" curve", got.curve, want.Interpolate)
		}
	}
	if equalCount(t, "flows", len(m.flows), len(ref.SubGraphs)) {
		for i, want := range ref.SubGraphs {
			got, what := m.flows[i], "flow "+want.ID
			equal(t, what, got.id, want.ID)
			equal(t, what+" title", got.title, label{want.Title, want.LabelType})
			equal(t, what+" members", got.members, want.Nodes)
			equal(t, what+" metadata", got.metadata, want.Metadata)
			equal(t, what+" direction", got.direction, want.Dir)
			equal(t, what+" classes", got.classes, want.Classes)
		}
	}
	if equalCount(t, "classes", len(m.classes), len(ref.Classes)) {
		for _, want := range ref.Classes {
			equal(t, "class "+want.ID, m.classes[want.ID], want.Styles)
		}
	}
	if equalCount(t, "diagnostics", len(m.diagnostics), len(ref.Diagnostics)) {
		for i, want := range ref.Diagnostics {
			got := m.diagnostics[i]
			equal(t, "diagnostic", got, diagnostic{want.ID, want.Severity, want.Message, want.NodeID, location{want.Position.StartLine, want.Position.StartColumn + 1}})
		}
	}
}

func compareProjection(t *testing.T, m *model, ref *referenceModel) {
	t.Helper()
	type projected struct{ label, parent, shape, class string }
	visible := make(map[string]projected)
	for _, n := range m.graph.Nodes {
		visible[n.ID] = projected{n.Label, n.Group, n.Shape, n.Style.Class}
	}
	for _, g := range m.graph.Groups {
		visible[g.ID] = projected{g.Label, g.Parent, "flowGroup", g.Style.Class}
	}
	equalCount(t, "visible nodes and groups", len(visible), len(ref.Nodes))
	for _, want := range ref.Nodes {
		got, exists := visible[want.ID]
		if !exists {
			t.Errorf("visible node %q is missing", want.ID)
			continue
		}
		equal(t, "projected node "+want.ID, [3]string{got.label, got.parent, got.shape}, [3]string{want.Label, want.ParentID, want.Shape})
		equal(t, "projected group "+want.ID, got.shape == "flowGroup", want.IsGroup)
		for class := range strings.FieldsSeq(want.CSSClasses) {
			if kind, ok := strings.CutPrefix(class, "af-kind-"); ok && !slices.Contains(strings.Fields(got.class), "pele-kind-"+kind) {
				t.Errorf("projected node %s is missing kind %s", want.ID, kind)
			}
		}
	}
	at := 0
	for _, want := range ref.LayoutEdges {
		if _, from := visible[want.Start]; !from {
			continue
		}
		if _, to := visible[want.End]; !to {
			continue
		}
		if at >= len(m.graph.Edges) {
			t.Errorf("missing projected edge %q", want.ID)
			continue
		}
		got := m.graph.Edges[at]
		at++
		equal(t, "projected edge "+want.ID, [4]string{got.Style.ID, got.From, got.To, got.Label}, [4]string{want.ID, want.Start, want.End, want.Label})
		equal(t, "projected edge length "+want.ID, got.MinLen, want.MinLen)
		marker := map[string]string{"arrow_point": "arrow", "arrow_cross": "cross"}[want.ArrowTypeEnd]
		equal(t, "projected edge marker "+want.ID, got.End, marker)
	}
	equalCount(t, "drawable edges", len(m.graph.Edges), at)
}

func parseText(text string, maxEdges int) (*model, error) {
	in, err := syntax.Prepare(text, 0, maxEdges, nil)
	if err != nil {
		return nil, err
	}
	m, err := Parse(in)
	if err != nil {
		return nil, err
	}
	return m.(*model), nil
}

func mustParse(t *testing.T, text string) *model {
	t.Helper()
	m, err := parseText(text, 0)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func drawAndCheck(t *testing.T, m *model) scene.Drawing {
	t.Helper()
	drawing, err := m.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if drawing.Width <= 0 || drawing.Height <= 0 || !finite(drawing.Width) || !finite(drawing.Height) {
		t.Fatalf("invalid dimensions %g × %g", drawing.Width, drawing.Height)
	}
	shapes, paths := map[string]bool{}, map[string]bool{}
	for _, e := range drawing.Elements {
		if !finite(e.X) || !finite(e.Y) || !finite(e.W) || !finite(e.H) {
			t.Errorf("nonfinite element %v", e)
		}
		for _, p := range e.Points {
			if !finite(p.X) || !finite(p.Y) {
				t.Errorf("nonfinite point %v", p)
			}
		}
		for _, cmd := range e.Path {
			if !finite(cmd.X1) || !finite(cmd.Y1) || !finite(cmd.X2) || !finite(cmd.Y2) || !finite(cmd.X) || !finite(cmd.Y) {
				t.Errorf("nonfinite path command %v", cmd)
			}
		}
		if id := e.Style.ID; id != "" {
			if e.Kind == "polyline" || e.Kind == "path" {
				paths[id] = true
			} else if e.Kind != "text" {
				shapes[id] = true
			}
		}
	}
	for _, n := range m.graph.Nodes {
		if !shapes[n.ID] {
			t.Errorf("drawing has no shape for node %q", n.ID)
		}
	}
	for _, g := range m.graph.Groups {
		if !shapes[g.ID] {
			t.Errorf("drawing has no frame for flow %q", g.ID)
		}
	}
	for _, edge := range m.graph.Edges {
		if !paths[edge.Style.ID] {
			t.Errorf("drawing has no path for edge %q", edge.Style.ID)
		}
	}
	svg, err := scene.SVG(drawing, scene.SVGOptions{Type: "agentflow"})
	if err != nil {
		t.Fatal(err)
	}
	var root struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(svg), &root); err != nil || root.XMLName.Local != "svg" {
		t.Fatalf("invalid SVG root %v: %v", root.XMLName, err)
	}
	return drawing
}

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if a, ok := got.([]string); ok {
		if b, ok := want.([]string); ok && slices.Equal(a, b) {
			return
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func equalCount(t *testing.T, what string, got, want int) bool {
	t.Helper()
	if got == want {
		return true
	}
	t.Errorf("%s count = %d, want %d", what, got, want)
	return false
}
