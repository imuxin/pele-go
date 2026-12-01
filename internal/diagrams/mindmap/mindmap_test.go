package mindmap

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestBranchesAndShapes(t *testing.T) {
	const source = `mindmap
root((Root))
    a[A]
        b(B)
      c{{C}}
        :::urgent large
        ::icon(fa fa-book)
    d))D((
        e)E(
        Plain`
	m := parseTest(t, source)
	if !slices.Equal(m.nodes[0].children, []int{1, 4}) || !slices.Equal(m.nodes[1].children, []int{2, 3}) || !slices.Equal(m.nodes[4].children, []int{5, 6}) {
		t.Fatalf("wrong parent-child topology: %+v", m.nodes)
	}
	plain := drawTest(t, m, 0)
	withoutIcon := drawTest(t, parseTest(t, strings.Replace(source, "        ::icon(fa fa-book)\n", "", 1)), 0)
	if !reflect.DeepEqual(plain, withoutIcon) {
		t.Fatal("an unavailable icon changed the drawing")
	}
	opts := (scene.Options{}).WithResolvers(func(name string) (scene.Drawing, bool) {
		if name != "fa fa-book" {
			t.Fatalf("unexpected icon request %q", name)
		}
		glyph := scene.Drawing{Width: 10, Height: 10}
		glyph.Polygon([]scene.Point{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 5, Y: 10}}, scene.Style{ID: name})
		return glyph, true
	}, nil)
	d, err := m.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	shapes := make(map[string]scene.Element)
	labels := make(map[string]scene.Element)
	var edges []scene.Element
	for _, e := range d.Elements {
		if strings.Contains(e.Style.Class, "pele-edge") {
			edges = append(edges, e)
		}
		if e.Style.ID != "" {
			shapes[e.Style.ID] = e
		}
		if e.Kind == "text" {
			labels[e.Text] = e
		}
	}
	for id, want := range map[string]string{"root": "ellipse", "a": "rect", "b": "rect", "c": "polygon", "d": "polygon", "e": "polygon", "Plain": "ellipse"} {
		if shape := shapes[id]; shape.Kind != want {
			t.Errorf("node %s has shape %q, want %q", id, shape.Kind, want)
		}
	}
	if shapes["b"].R <= 0 || shapes["a"].R != 0 || len(shapes["c"].Points) != 6 || len(shapes["d"].Points) < 10 || reflect.DeepEqual(shapes["d"].Points, shapes["e"].Points) {
		t.Fatal("rounded, rectangular, hexagon, bang and cloud shapes should have distinct outlines")
	}
	if shapes["root"].Style.Stroke != "border" || shapes["c"].Style.Stroke != "series-1" || shapes["e"].Style.Stroke != "series-2" {
		t.Fatal("descendant shapes must inherit their first-level branch color")
	}
	if !(labels["D"].X < labels["Root"].X && labels["Root"].X < labels["A"].X && labels["A"].X < labels["B"].X) {
		t.Fatalf("branches do not occupy both sides of the root: %+v", labels)
	}
	if shapes["fa fa-book"].Kind != "polygon" || shapes["fa fa-book"].Style.Icon != "fa fa-book" || !strings.Contains(shapes["c"].Style.Class, "urgent large") {
		t.Fatal("the icon and classes did not decorate C")
	}
	if len(edges) != len(m.nodes)-1 {
		t.Fatalf("edge count = %d, want %d", len(edges), len(m.nodes)-1)
	}
	a, b := shapes["a"], shapes["b"]
	if !near(edges[1].Points[0], scene.Point{X: a.X + a.W, Y: a.Y + a.H/2}) || !near(edges[1].Points[len(edges[1].Points)-1], scene.Point{X: b.X, Y: b.Y + b.H/2}) {
		t.Fatalf("B's edge misses its actual parent or child boundary: %+v", edges[1].Points)
	}
}

func TestNarrowLayoutKeepsCircleAndLabel(t *testing.T) {
	label := strings.Repeat("圆圈", 25) + "#35;"
	m := parseTest(t, "mindmap\nroot(("+label+"))")
	natural := drawTest(t, m, 0)
	narrow := drawTest(t, m, 120)
	if narrow.Width > natural.Width || narrow.Elements[0].Kind != "ellipse" {
		t.Fatalf("width constraint enlarged or changed the circle: %g → %g", natural.Width, narrow.Width)
	}
	if got := strings.ReplaceAll(narrow.Elements[1].Text, "\n", ""); got != label {
		t.Errorf("wrapping altered the label: %q", got)
	}
}

func TestDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, body  string
		row, column int
		code        string
	}{
		{"second root", "  Root\n%% skipped comment\n  Other", 7, 3, syntax.CodeSemantic},
		{"unknown decoration", "  Root\n    ::command", 6, 5, syntax.CodeSyntax},
		{"inline unknown decoration", "  Root\n    node ::unknown", 6, 10, syntax.CodeSyntax},
		{"missing close before a new node", "  Root\n    node[open\n    another[child]", 7, 12, syntax.CodeSyntax},
		{"trailing directive", "  Root\n    a[\"one\ntwo\"] ::unknown", 7, 7, syntax.CodeSyntax},
		{"unclosed label", "  Root\n    a[\"one\nsecond line", 6, 7, syntax.CodeSyntax},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "---\ntitle: Plan\n---\nmindmap\n" + tc.body
			in, err := syntax.Prepare(source, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var diag *syntax.Error
			want := strings.Split(source, "\n")[tc.row-1]
			if !errors.As(err, &diag) || diag.Line != tc.row || diag.Column != tc.column || diag.Code != tc.code || !strings.HasPrefix(diag.Snippet, want+"\n") {
				t.Fatalf("expected %s on %d:%d (%q), got %+v", tc.code, tc.row, tc.column, want, err)
			}
		})
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/mindmap-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []string
	if err := json.Unmarshal(data, &examples); err != nil || len(examples) != 13 {
		t.Fatalf("read mindmap corpus: %d examples, %v", len(examples), err)
	}
	labels := []string{"mindmap", "Root", "I am a square", "I am a rounded square", "I am a circle", "I am a bang", "I am a cloud", "I am a hexagon", "I am the default shape", "Root", "Root", "Root", "Unicode works too:"}
	for i, source := range examples {
		t.Run(fmt.Sprintf("example-%03d", i+1), func(t *testing.T) {
			m := parseTest(t, source)
			var natural scene.Drawing
			var original string
			for pass, width := range []float64{0, 320, 500, 0} {
				d := drawTest(t, m, width)
				if len(d.Elements) == 0 || d.Width <= 0 || d.Height <= 0 || math.IsNaN(d.Width+d.Height) || math.IsInf(d.Width+d.Height, 0) {
					t.Fatalf("invalid drawing: %+v", d)
				}
				svg, err := scene.SVG(d, scene.SVGOptions{Type: "mindmap"})
				if err != nil {
					t.Fatal(err)
				}
				type svgLabel struct {
					Content string   `xml:",chardata"`
					Lines   []string `xml:"tspan"`
				}
				var doc struct {
					XMLName xml.Name   `xml:"svg"`
					Text    []svgLabel `xml:"text"`
				}
				if err := xml.Unmarshal([]byte(svg), &doc); err != nil || doc.XMLName.Space != "http://www.w3.org/2000/svg" {
					t.Fatalf("invalid SVG: %v", err)
				}
				if !slices.ContainsFunc(doc.Text, func(label svgLabel) bool {
					return strings.Contains(label.Content+strings.Join(label.Lines, " "), labels[i])
				}) {
					t.Errorf("missing visible label %q at width %g", labels[i], width)
				}
				switch pass {
				case 0:
					natural, original = d, svg
				case 3:
					if !reflect.DeepEqual(natural, d) || original != svg {
						t.Fatal("layout or SVG changed after width-constrained renders")
					}
				default:
					if d.Width > natural.Width {
						t.Errorf("MaxWidth %g grew drawing width from %g to %g", width, natural.Width, d.Width)
					}
				}
			}
		})
	}
}

func TestUpstreamCompatibilityAndEscaping(t *testing.T) {
	t.Run("mismatched and dash shape delimiters match upstream labels and shapes", func(t *testing.T) {
		m := parseTest(t, "mindmap\n  root\n    a[x)\n    b(x]\n    c(-x-)\n    -)x(-")
		var ids, labels, shapes []string
		for _, n := range m.nodes {
			ids = append(ids, n.id)
			labels = append(labels, n.label)
			shapes = append(shapes, n.shape)
		}
		if !slices.Equal(ids, []string{"root", "a", "b", "c", "x"}) {
			t.Fatalf("ids = %v, want [root a b c x]", ids)
		}
		if !slices.Equal(labels, []string{"root", "x", "x", "x-", "x"}) {
			t.Fatalf("labels = %v, want [root x x x- x]", labels)
		}
		if !slices.Equal(shapes, []string{"", "rect", "cloud", "", ""}) {
			t.Fatalf("shapes = %v, want [\"\" rect cloud \"\" \"\"]", shapes)
		}
	})

	t.Run("decorations before the root are ignored", func(t *testing.T) {
		m := parseTest(t, "mindmap\n::icon(fa fa-book)\n:::big\nroot")
		if len(m.nodes) != 1 || m.nodes[0].id != "root" || m.nodes[0].icon != "" || m.nodes[0].classes != "" {
			t.Fatalf("unexpected nodes: %+v", m.nodes)
		}
	})

	t.Run("hostile labels ids icons and classes are escaped in SVG", func(t *testing.T) {
		m := parseTest(t, "mindmap\n  a<b>\"&[<i onload=x>\"&]\n  ::icon(x\" onload=\"y)\n  :::a\"b <c> d=e")
		opts := (scene.Options{}).WithResolvers(func(name string) (scene.Drawing, bool) {
			glyph := scene.Drawing{Width: 10, Height: 10}
			glyph.Rect(0, 0, 10, 10, 0, scene.Style{})
			return glyph, true
		}, nil)
		d, err := m.Layout(opts)
		if err != nil {
			t.Fatal(err)
		}
		svg, err := scene.SVG(d, scene.SVGOptions{Type: "mindmap"})
		if err != nil {
			t.Fatal(err)
		}
		var doc struct{ XMLName xml.Name }
		if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
			t.Fatalf("invalid SVG: %v\n%s", err, svg)
		}
		if !strings.Contains(svg, `data-id="a&lt;b&gt;&quot;&amp;"`) {
			t.Errorf("missing escaped data-id in %s", svg)
		}
		if !strings.Contains(svg, `data-icon="x&quot; onload=&quot;y"`) {
			t.Errorf("missing escaped data-icon in %s", svg)
		}
		if !strings.Contains(svg, `class="pele-node pele-shape-rect pele-root a b c d e"`) {
			t.Errorf("missing sanitized classes in %s", svg)
		}
		if strings.Contains(svg, "<i") || strings.Contains(svg, `onload="y"`) {
			t.Errorf("unescaped markup or attribute injection in %s", svg)
		}
	})
}

func parseTest(t *testing.T, source string) *mindMap {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*mindMap)
}

func drawTest(t *testing.T, m scene.Model, width float64) scene.Drawing {
	t.Helper()
	d, err := m.Layout(scene.Options{MaxWidth: width})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func near(a, b scene.Point) bool { return math.Hypot(a.X-b.X, a.Y-b.Y) < 1e-8 }
