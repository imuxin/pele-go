package scene_test

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/imuxin/pele-go/scene"
)

func TestInlineLayoutExpandsMeasuredGeometry(t *testing.T) {
	calls := map[string]int{}
	base := scene.Options{FontSize: 16, Measurer: func(s string, _ float64) float64 { return float64(utf8.RuneCountInString(s)) * 5 }}
	opts := base.WithResolvers(func(name string) (scene.Drawing, bool) {
		calls[name]++
		return visual(10, 20, "icon-glyph"), name == "fa:fa-car"
	}, func(tex string, size float64) (scene.Drawing, bool) {
		calls[tex]++
		if size != 16 {
			t.Fatalf("formula size = %v", size)
		}
		if tex == "broken" {
			return visual(math.NaN(), 1, "broken"), true
		}
		return visual(40, 62, "math-glyph"), tex == `a \neq b_1 < c * d`
	})
	const mixed = "`**Total** $$a \\neq b_1 < c * d$$ *items*<br/>fa:fa-car <u>car</u>`"
	layout, ok := opts.LayoutText(mixed, 120, 20, false)
	if !ok || layout.Width != 100 || layout.Height < 85 || layout.AtomWidth != 40 {
		t.Fatalf("label has incorrect measured bounds: %+v", layout)
	}
	d := scene.Drawing{Width: 300, Height: 200}
	d.Rect(0, 0, 2, 2, 0, scene.Style{ID: "prefix"})
	layout.Draw(&d, 110, 12, "middle", scene.Style{Fill: "#246"})
	out := opts.ExpandLabels(d)
	if len(out.Elements) == 0 || out.Elements[0].Style.ID != "prefix" || !reflect.DeepEqual(out, opts.ExpandLabels(out)) {
		t.Fatalf("expand did not preserve order or was not idempotent: %+v", out.Elements)
	}
	var left, formula, right, icon, underlined scene.Element
	for _, e := range out.Elements {
		switch {
		case e.Text == "Total":
			left = e
		case e.Style.ID == "math-glyph":
			formula = e
		case e.Text == "items":
			right = e
		case e.Style.ID == "icon-glyph":
			icon = e
		case e.Text == "car":
			underlined = e
		}
	}
	if left.X != 60 || !left.Style.Bold || left.Text != "Total" || formula.X != left.X+30 || formula.W != 40 || formula.H != 62 ||
		formula.Style.Fill != "#246" || !right.Style.Italic || right.Y != left.Y || right.X != formula.X+45 || math.Abs(left.Y-16*.35-formula.Y-31) > 1e-8 {
		t.Fatalf("incorrect centering or baseline: %v, %v, %v", left, formula, right)
	}
	if icon.Style.Icon != "fa:fa-car" || icon.H <= icon.W || !underlined.Style.Underline || underlined.Y <= formula.Y+formula.H {
		t.Fatalf("incorrect icon aspect or second-line baseline: %v, %v", icon, underlined)
	}
	for range 2 {
		opts.LayoutText(mixed, 60, 20, false)
		opts.LayoutText("$$missing$$<br/>$$broken$$ fa:fa-unknown", 200, 20, false)
	}
	if !reflect.DeepEqual(calls, map[string]int{`a \neq b_1 < c * d`: 1, "fa:fa-car": 1, "missing": 1, "broken": 1, "fa:fa-unknown": 1}) {
		t.Fatalf("callbacks were not cached by key, including misses: %v", calls)
	}
	if plain, rich := opts.LayoutText("fa:fa-unknown Unknown fa:fa-unknown", 0, 20, false); rich || plain.PlainText("") != "Unknown" {
		t.Fatal("missing icons left text or space")
	}
}

func TestInlineWrappingAndLiteralText(t *testing.T) {
	var calls []string
	opts := (scene.Options{FontSize: 14}).WithResolvers(nil, func(tex string, _ float64) (scene.Drawing, bool) {
		calls = append(calls, tex)
		return visual(240, 45, "wide"), tex == "a<br/>b"
	})
	layout, found := opts.LayoutText("`before $$a<br/>b$$ after<br/>~~strike~~ <code>$$code$$ &#38;lt; \\neq</code> $$miss$$`", 105, 18, false)
	if !found || layout.Width != 240 || layout.Height <= 90 {
		t.Fatalf("the indivisible formula did not reserve its width and a line: %+v", layout)
	}
	d := scene.Drawing{Width: 300, Height: 180}
	layout.Draw(&d, 140, 6, "middle", scene.Style{})
	out := opts.ExpandLabels(d)
	svg := render(t, out, scene.SVGOptions{})
	node := parseSVG(t, svg)
	var plain, mono strings.Builder
	for _, el := range node.Children {
		plain.WriteString(el.Text)
		if el.attr("font-family") == "var(--_fm)" {
			mono.WriteString(el.Text)
		}
	}
	if !reflect.DeepEqual(calls, []string{"a<br/>b", "miss"}) || !strings.Contains(plain.String(), "$$miss$$") ||
		!strings.Contains(mono.String(), "$$code$$") || !strings.Contains(mono.String(), "&lt;") ||
		!strings.Contains(mono.String(), `\neq`) || !strings.Contains(svg, `text-decoration="line-through"`) {
		t.Fatalf("formula or SVG literal behavior changed: calls %v, ordinary %q, code %q", calls, plain.String(), mono.String())
	}
	if viaScene := render(t, d, scene.SVGOptions{}); viaScene != svg {
		t.Fatal("SVG expansion disagrees with the published drawing")
	}
}

func TestResolvedGeometryIsSnapshotted(t *testing.T) {
	supplied := scene.Drawing{Width: 20, Height: 10}
	supplied.Polyline([]scene.Point{{X: 1, Y: 2}, {X: 19, Y: 8}}, scene.Style{Stroke: "currentColor", Dash: []float64{1, 2}})
	requests := 0
	opts := (scene.Options{}).WithResolvers(func(string) (scene.Drawing, bool) {
		requests++
		return supplied, true
	}, nil)
	if !opts.HasIcon("symbol") {
		t.Fatal("expected a resolved icon")
	}
	supplied.Elements[0].Points[0].X = 100
	supplied.Elements[0].Style.Dash[0] = 30
	var output scene.Drawing
	if !opts.DrawIcon(&output, "symbol", 10, 20, 40, 30, scene.Style{Fill: "accent"}) || requests != 1 {
		t.Fatal("drawing the icon repeated resolution")
	}
	shape := output.Elements[0]
	if shape.Points[0] != (scene.Point{X: 12, Y: 29}) || !reflect.DeepEqual(shape.Style.Dash, []float64{2, 4}) || shape.Style.Stroke != "accent" {
		t.Fatalf("cached geometry was mutated or scaled incorrectly: %+v", shape)
	}
}

func visual(width, height float64, id string) scene.Drawing {
	d := scene.Drawing{Width: width, Height: height}
	d.Rect(0, 0, width, height, 0, scene.Style{Fill: "currentColor", ID: id})
	return d
}
