package scene_test

import (
	"math"
	"slices"
	"testing"

	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

func TestMeasure(t *testing.T) {
	o := scene.Options{FontSize: 20}
	for _, tc := range []struct {
		text string
		want float64
	}{
		{"", 0},
		{"iW", 23.32},
		{"猫🙂\u200d", 40},
		{"e\u0301", 11.12},
		{"A\r\n猫🙂<BR />短\\ni", 40},
		{"#65;&Omega;", 24.94},
	} {
		if got := o.Measure(tc.text); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("Measure(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}

	var measured []string
	o = scene.Options{FontSize: math.Inf(1), Measurer: func(line string, size float64) float64 {
		if size != 16 {
			t.Errorf("measurer fontsize = %v, want 16", size)
		}
		measured = append(measured, line)
		if line == "甲" {
			return math.NaN()
		}
		return size / 2
	}}
	if got := o.Measure("甲<br>&amp;"); got != 16 || !slices.Equal(measured, []string{"甲", "&"}) {
		t.Errorf("custom measurement = %v, lines = %q", got, measured)
	}
}

func TestSafeHref(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{" HTTPS://example.test/路径?file=A%26B&amp;n=2 ", "HTTPS://example.test/路径?file=A%26B&n=2"},
		{"https://example.test/?discount=%25", "https://example.test/?discount=%25"},
		{"mailto:a@example.test", "mailto:a@example.test"},
		{"tel:+15550100", "tel:+15550100"},
		{"./read me#intro", "./read me#intro"},
		{"#intro", "#intro"},
		{"other?url=https://example.test", "other?url=https://example.test"},
		{"", ""},
		{"javascript:example", ""},
		{"data:text/html,example", ""},
		{"FILE:///tmp/example", ""},
		{"ftp://example.test", ""},
		{"java\tscript:example", ""},
		{"java&NewLine;script:example", ""},
		{"#106;avascript&colon;example", ""},
		{"jav&#x61;script:example", ""},
		{"javascript%253Aexample", ""},
		{"java%26%23x09%3bscript%3aexample", ""},
		{"https:///example.test", ""},
		{"//example.test", ""},
		{"%2f%2fexample.test", ""},
		{`/\example.test`, ""},
		{"\xffhttps://example.test", ""},
	} {
		if got := scene.SafeHref(tc.input); got != tc.want {
			t.Errorf("SafeHref(%q) = %q, want %q", tc.input, got, tc.want)
		} else if scene.SafeHref(got) != got {
			t.Errorf("SafeHref(%q) did not preserve its own result %q", tc.input, got)
		}
	}
}

func TestOptionsDiagramStyle(t *testing.T) {
	for _, tc := range []struct {
		name       string
		diagram    token.DiagramStyle
		wantEdge   string
		wantHeader bool
	}{
		{"zero", token.DiagramStyle{}, "smooth", false},
		{"orthogonal header", token.DiagramStyle{EdgeStyle: " ORTHOGONAL ", ClusterStyle: "HEADER"}, "orthogonal", true},
		{"step tinted", token.DiagramStyle{EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterTinted}, "step", false},
		{"linear unknown cluster", token.DiagramStyle{EdgeStyle: token.EdgeLinear, ClusterStyle: "unknown"}, "linear", false},
		{"unknown edge header", token.DiagramStyle{EdgeStyle: "invalid", ClusterStyle: " header "}, "smooth", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := scene.Options{Diagram: tc.diagram}
			if got := o.DefaultEdgeStyle(); got != tc.wantEdge {
				t.Errorf("DefaultEdgeStyle() = %q, want %q", got, tc.wantEdge)
			}
			if got := o.HeaderClusters(); got != tc.wantHeader {
				t.Errorf("HeaderClusters() = %t, want %t", got, tc.wantHeader)
			}
		})
	}
}

func TestElementTranslate(t *testing.T) {
	var nilEl *scene.Element
	nilEl.Translate(10, 20)

	points := []scene.Point{{X: 1, Y: 2}, {X: 3, Y: 4}}
	cmds := []scene.PathCmd{
		{Op: scene.PathMove, X: 1, Y: 2},
		{Op: scene.PathLine, X: 3, Y: 4},
		{Op: scene.PathQuad, X1: 5, Y1: 6, X: 7, Y: 8},
		{Op: scene.PathCube, X1: 9, Y1: 10, X2: 11, Y2: 12, X: 13, Y: 14},
		{Op: scene.PathClose},
	}
	origPoints := slices.Clone(points)
	origCmds := slices.Clone(cmds)

	el := scene.Element{Kind: "path", X: 2, Y: 5, Points: points, Path: cmds}
	el.Translate(10, -3)

	if el.X != 12 || el.Y != 2 {
		t.Fatalf("X, Y = (%v, %v), want (12, 2)", el.X, el.Y)
	}
	wantPoints := []scene.Point{{X: 11, Y: -1}, {X: 13, Y: 1}}
	if !slices.Equal(el.Points, wantPoints) {
		t.Fatalf("Points = %+v, want %+v", el.Points, wantPoints)
	}
	wantCmds := []scene.PathCmd{
		{Op: scene.PathMove, X: 11, Y: -1},
		{Op: scene.PathLine, X: 13, Y: 1},
		{Op: scene.PathQuad, X1: 15, Y1: 3, X: 17, Y: 5},
		{Op: scene.PathCube, X1: 19, Y1: 7, X2: 21, Y2: 9, X: 23, Y: 11},
		{Op: scene.PathClose},
	}
	if !slices.Equal(el.Path, wantCmds) {
		t.Fatalf("Path = %+v, want %+v", el.Path, wantCmds)
	}
	if !slices.Equal(points, origPoints) {
		t.Errorf("original Points mutated: %+v", points)
	}
	if !slices.Equal(cmds, origCmds) {
		t.Errorf("original Path mutated: %+v", cmds)
	}

	plain := scene.Element{Kind: "rect", X: 1, Y: 2}
	plain.Translate(3, 4)
	if plain.X != 4 || plain.Y != 6 || plain.Points != nil || plain.Path != nil {
		t.Fatalf("unexpected plain element after Translate: %+v", plain)
	}
}
