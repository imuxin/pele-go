package scene_test

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/diagrams/architecture"
	"github.com/imuxin/pele-go/internal/diagrams/block"
	"github.com/imuxin/pele-go/internal/diagrams/class"
	"github.com/imuxin/pele-go/internal/diagrams/er"
	"github.com/imuxin/pele-go/internal/diagrams/flowchart"
	"github.com/imuxin/pele-go/internal/diagrams/kanban"
	"github.com/imuxin/pele-go/internal/diagrams/mindmap"
	"github.com/imuxin/pele-go/internal/diagrams/requirement"
	"github.com/imuxin/pele-go/internal/diagrams/sequence"
	"github.com/imuxin/pele-go/internal/diagrams/state"
	"github.com/imuxin/pele-go/internal/diagrams/usecase"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestConfiguredFormulaKeepsItsWholeBox(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		parse        parseDiagram
		shapeID      string
	}{
		{"flow", "---\nconfig:\n  flowchart:\n    wrappingWidth: 75\n---\nflowchart TB\nA[\"before $$large$$ after\"]", flowchart.Parse, "A"},
		{"board", "---\nconfig:\n  kanban:\n    sectionWidth: 118\n---\nkanban\ntodo[Todo]\n  A[\"before $$large$$ after\"]", kanban.Parse, "A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := parseLabelModel(t, tc.parse, tc.source)
			opts := (scene.Options{MaxWidth: 180}).WithResolvers(nil, func(string, float64) (scene.Drawing, bool) {
				return visual(280, 42, "wide-formula"), true
			})
			d := layoutLabelModel(t, m, opts)
			var shape, before, formula, after scene.Element
			for _, e := range d.Elements {
				switch {
				case e.Style.ID == tc.shapeID:
					shape = e
				case e.Style.ID == "wide-formula":
					formula = e
				case strings.TrimSpace(e.Text) == "before":
					before = e
				case strings.TrimSpace(e.Text) == "after":
					after = e
				}
			}
			if formula.W != 280 || shape.X > formula.X || shape.X+shape.W < formula.X+formula.W ||
				before.Kind != "text" || after.Kind != "text" || before.Y >= formula.Y || formula.Y+formula.H >= after.Y {
				t.Fatalf("wide formula was clipped or wrapped incorrectly: %v, %v, %v, %v", shape, before, formula, after)
			}
		})
	}
}

type parseDiagram func(syntax.Input) (scene.Model, error)

func TestFormulaLayoutAcrossDiagrams(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		parse        parseDiagram
		want         []string
	}{
		{"flowchart", "flowchart LR\nA[\"$$a$$<br/>below\"] -->|\"$$b$$\"| B", flowchart.Parse, []string{"a", "b"}},
		{"swimlane", "swimlane-beta LR\nsubgraph L[\"$$a$$\"]\nA[\"$$b$$\"]\nend", flowchart.Parse, []string{"a", "b"}},
		{"sequence", "sequenceDiagram\nparticipant A as $$a$$\nA->>B: $$b$$<br/>below\nNote over A: $$c$$", sequence.Parse, []string{"a", "b", "c"}},
		{"block", "block-beta\na[\"$$a$$\"] b[\"$$b$$\"]\na -- \"$$c$$\" --> b", block.Parse, []string{"a", "b", "c"}},
		{"class", "classDiagram\nclass A {\n<<$$a$$>>\n+$$literal$$ int\n}\nnote for A \"$$b$$\"\nA \"$$c$$\" --> \"1\" B : $$d$$\nclass C[\"$$e$$\"]", class.Parse, []string{"a", "b", "c", "d", "e"}},
		{"er", "erDiagram\np[\"$$a$$\"] {\nstring name \"$$b$$<br/>below\"\n}\np ||--o{ q : \"$$c$$\"", er.Parse, []string{"a", "b", "c"}},
		{"state", "stateDiagram-v2\nstate \"$$a$$\" as s1\ns1 : $$b$$\n[*] --> s1 : $$c$$\nnote right of s1 : $$d$$\nstate \"$$e$$\" as C {\nx --> y\n}", state.Parse, []string{"a", "b", "c", "d", "e"}},
		{"mindmap", "mindmap\nroot((\"$$a$$\"))\n  child[\"$$b$$<br/>below\"]", mindmap.Parse, []string{"a", "b"}},
		{"kanban", "kanban\ntodo[\"$$a$$\"]\n  t1[\"$$b$$<br/>below\"]", kanban.Parse, []string{"a", "b"}},
		{"requirement", "requirementDiagram\nrequirement \"$$a$$\" {\nid: \"$$b$$\"\ntext: \"$$c$$<br/>below\"\n}\nelement e1 {\ntype: \"$$d$$\"\ndocref: \"$$e$$\"\n}", requirement.Parse, []string{"a", "b", "c", "d", "e"}},
		{"usecase", "usecase-beta\nactor C(\"$$a$$\")\nsystemBoundary \"$$b$$\"\nU(\"`$$c$$\nbelow`\")\nend\nC --> U\njson Payload@{\"$$d$$\":1,\"other\":2}", usecase.Parse, []string{"a", "b", "c", "d"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := parseLabelModel(t, tc.parse, "---\ntitle: $$title$$\n---\n"+tc.source)
			var calls []string
			opts := (scene.Options{}).WithResolvers(nil, func(tex string, _ float64) (scene.Drawing, bool) {
				calls = append(calls, tex)
				return visual(44, 58, "formula-"+tex), true
			})
			d := layoutLabelModel(t, m, opts)
			slices.Sort(calls)
			if got := slices.Compact(calls); !slices.Equal(got, tc.want) {
				t.Fatalf("resolver calls = %v, want %v", got, tc.want)
			}
			for _, tex := range tc.want {
				if !slices.ContainsFunc(d.Elements, func(e scene.Element) bool {
					return e.Style.ID == "formula-"+tex && e.Kind == "rect" && e.W == 44 && e.H == 58 &&
						e.X >= 0 && e.Y >= 0 && e.X+e.W <= d.Width+1 && e.Y+e.H <= d.Height+1
				}) {
					t.Errorf("formula %q is missing or falls outside %g × %g", tex, d.Width, d.Height)
				}
			}
			if strings.Contains(tc.source, "below") {
				below := slices.IndexFunc(d.Elements, func(e scene.Element) bool { return strings.TrimSpace(e.Text) == "below" })
				if below < 0 || !slices.ContainsFunc(d.Elements[:below], func(e scene.Element) bool {
					return strings.Contains(e.Style.Class, "pele-math") && e.Y+e.H < d.Elements[below].Y
				}) {
					t.Error("the line after a tall formula overlaps or is missing")
				}
			}
			root := parseSVG(t, render(t, d, scene.SVGOptions{Type: tc.name}))
			if root.attr("role") == "" {
				t.Fatal("rendering the published drawing must still produce an SVG document")
			}
		})
	}
}

func TestStructuredIconsAndLocalResolvers(t *testing.T) {
	for _, tc := range []struct {
		name, icon, source string
		parse              parseDiagram
	}{
		{"flowchart", "fa:user#", "flowchart LR\nA@{icon:\"fa:user#35;\",label:\"Person\",form:circle}\nA --> B", flowchart.Parse},
		{"mindmap", "fa fa-book", "mindmap\nroot\n  child\n  ::icon(fa fa-book)", mindmap.Parse},
		{"kanban", "phone", "kanban\ntodo[Todo]\n  a[Call]@{ icon: phone }", kanban.Parse},
		{"architecture", "custom:chip", "architecture-beta\nservice a(custom:chip)[Machine]", architecture.Parse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := parseLabelModel(t, tc.parse, tc.source)
			for range 2 {
				t.Run("layout", func(t *testing.T) {
					t.Parallel()
					count := 0
					opts := scene.Options{}.WithResolvers(func(name string) (scene.Drawing, bool) {
						count++
						if name != tc.icon {
							t.Fatalf("icon name = %q, want %q", name, tc.icon)
						}
						return visual(20, 10, "external-icon"), true
					}, nil)
					d := layoutLabelModel(t, m, opts)
					i := slices.IndexFunc(d.Elements, func(e scene.Element) bool { return e.Style.ID == "external-icon" })
					if count != 1 || i < 0 || d.Elements[i].Style.Icon != tc.icon || math.Abs(d.Elements[i].W-2*d.Elements[i].H) > 1e-8 {
						t.Fatal("the layout did not use its own host icon exactly once")
					}
				})
			}
		})
	}
	t.Run("nested", func(t *testing.T) {
		m := parseLabelModel(t, flowchart.Parse, "flowchart LR\nA[\"$$x$$\"] --> B[\"$$x$$ fa:fa-book\"]")
		inner := parseLabelModel(t, flowchart.Parse, "flowchart LR\nC[\"fa:fa-car $$y$$\"]")
		var calls []string
		opts := scene.Options{}.WithResolvers(func(name string) (scene.Drawing, bool) {
			calls = append(calls, name)
			return visual(10, 10, "outer-icon"), true
		}, func(tex string, _ float64) (scene.Drawing, bool) {
			calls = append(calls, tex)
			inside := scene.Options{}.WithResolvers(func(name string) (scene.Drawing, bool) {
				calls = append(calls, name)
				return visual(10, 10, "inner-icon"), true
			}, nil)
			layoutLabelModel(t, inner, inside)
			return visual(20, 20, "outer-math"), true
		})
		d := layoutLabelModel(t, m, opts)
		if !reflect.DeepEqual(calls, []string{"x", "fa:fa-car", "fa:fa-book"}) || slices.ContainsFunc(d.Elements, func(e scene.Element) bool { return e.Style.ID == "inner-icon" }) {
			t.Fatalf("nested resolution changed the outer cache: %v", calls)
		}
	})
}

func parseLabelModel(t *testing.T, parse parseDiagram, source string) scene.Model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func layoutLabelModel(t *testing.T, m scene.Model, opts scene.Options) scene.Drawing {
	t.Helper()
	d, err := m.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	return opts.ExpandLabels(d)
}
