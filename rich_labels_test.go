package pele_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
)

func TestFlowchartRichLabelResolvers(t *testing.T) {
	const source = `flowchart LR
  A["fa:fa-star $$x^2$$"] --> B[Next]
`
	diagram, err := pele.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := diagram.Layout()
	if err != nil || !slices.ContainsFunc(plain.Elements, func(e scene.Element) bool { return strings.Contains(e.Text, "$$x^2$$") }) {
		t.Fatalf("layout without resolvers should keep the formula as text: %v", err)
	}

	for _, tc := range []struct {
		name, iconClass string
		size, widthInEm float64
	}{
		{"first callback", "first-star", 14, 6},
		{"different callback", "second-star", 14, 10},
		{"larger font", "second-star", 22, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type mathCall struct {
				tex  string
				size float64
			}
			var icons []string
			var calls []mathCall
			opts := pele.Options{
				FontSize: tc.size,
				Icons: func(name string) (scene.Drawing, bool) {
					icons = append(icons, name)
					glyph := scene.Drawing{Width: 10, Height: 8}
					glyph.Ellipse(5, 4, 4, 3, scene.Style{Class: tc.iconClass})
					return glyph, true
				},
				Math: func(tex string, size float64) (scene.Drawing, bool) {
					calls = append(calls, mathCall{tex, size})
					glyph := scene.Drawing{Width: size * tc.widthInEm, Height: size}
					glyph.Rect(0, 0, glyph.Width, glyph.Height, 0, scene.Style{Class: "formula-box"})
					return glyph, true
				},
			}
			drawing, err := diagram.Layout(opts)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(icons, []string{"fa:fa-star"}) || len(calls) != 1 || calls[0].tex != "x^2" || calls[0].size != tc.size {
				t.Fatalf("resolver calls: icons %q, math %v", icons, calls)
			}
			var icon, formula, node scene.Element
			for _, e := range drawing.Elements {
				classes := strings.Fields(e.Style.Class)
				switch {
				case slices.Contains(classes, tc.iconClass):
					icon = e
				case slices.Contains(classes, "formula-box"):
					formula = e
				case e.Style.ID == "A" && e.Kind == "rect":
					node = e
				}
				if strings.Contains(e.Text, "$$x^2$$") || strings.Contains(e.Text, "fa:fa-star") {
					t.Errorf("resolved token survived in a text element: %q", e.Text)
				}
			}
			if icon.Kind != "ellipse" || icon.W <= 0 || icon.H <= 0 ||
				formula.Kind != "rect" || formula.W != tc.size*tc.widthInEm || formula.H != tc.size || node.Kind != "rect" {
				t.Fatalf("unexpected rich label geometry: icon %+v, formula %+v, node %+v", icon, formula, node)
			}
			if formula.X < node.X || formula.X+formula.W > node.X+node.W ||
				formula.Y < node.Y || formula.Y+formula.H > node.Y+node.H {
				t.Errorf("the formula does not fit its node: formula %+v, node %+v", formula, node)
			}
			rendered, err := pele.Render(source, opts)
			if err != nil || !strings.Contains(rendered.SVG, tc.iconClass) || !strings.Contains(rendered.SVG, "formula-box") || strings.Contains(rendered.SVG, "$$x^2$$") {
				t.Fatalf("public SVG render did not serialize the resolved geometry: %v", err)
			}
		})
	}

	again, err := diagram.Layout()
	if err != nil || !reflect.DeepEqual(again, plain) {
		t.Fatalf("layout without resolvers changed after rich rendering: %v", err)
	}
}

func TestRichLabelsLeaveDiagramTitlesPlain(t *testing.T) {
	const source = `---
title: "Title $$heading$$ fa:fa-star"
---
flowchart LR
  A["$$body$$"]
`
	var texCalls, icons []string
	rendered, err := pele.Render(source, pele.Options{
		Icons: func(name string) (scene.Drawing, bool) {
			icons = append(icons, name)
			return scene.Drawing{}, false
		},
		Math: func(tex string, size float64) (scene.Drawing, bool) {
			texCalls = append(texCalls, tex)
			glyph := scene.Drawing{Width: size, Height: size}
			glyph.Rect(0, 0, size, size, 0, scene.Style{Class: "title-test-formula"})
			return glyph, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(texCalls, []string{"body"}) || len(icons) != 0 ||
		!strings.Contains(rendered.SVG, ">Title $$heading$$ fa:fa-star</text>") || !strings.Contains(rendered.SVG, "title-test-formula") {
		t.Fatalf("expected a plain title and body-only resolver calls, got math %q and icons %q", texCalls, icons)
	}
}

func TestPieLeavesMathAsText(t *testing.T) {
	const source = `pie
  "$$unchanged$$": 1
`
	plain, err := pele.Render(source)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := pele.Render(source, pele.Options{Math: func(tex string, _ float64) (scene.Drawing, bool) {
		t.Errorf("pie asked to resolve %q", tex)
		return scene.Drawing{}, false
	}})
	if err != nil || rendered.SVG != plain.SVG || !strings.Contains(rendered.SVG, "$$unchanged$$") {
		t.Fatalf("pie should render the text with or without a math resolver: %v", err)
	}
}
