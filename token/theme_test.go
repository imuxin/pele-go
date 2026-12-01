package token_test

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func TestDiagramRolesAndClone(t *testing.T) {
	want := map[string]string{
		"bg": "#ffffff", "fg": "#1f1f1f", "muted": "#6e6e6e", "line": "#1f1f1f",
		"surface": "#f3f3f3", "surface-alt": "#e6e6e6", "border": "#8a8a8a", "accent": "#5b7bd5",
		"critical": "#e45756", "series-1": "#4c78a8", "series-2": "#f58518", "series-3": "#54a24b",
		"series-4": "#e45756", "series-5": "#72b7b2", "series-6": "#eeca3b", "series-7": "#b279a2", "series-8": "#9d755d",
	}
	for role, css := range want {
		if got := token.Default().CSS(role); got != css {
			t.Errorf("light %s = %q, want %q", role, got, css)
		}
		if c, ok := preset.Dark().Color(role); !ok || c.A != 1 {
			t.Errorf("dark %s = %+v, found = %v", role, c, ok)
		}
	}
	if token.Default() != preset.Light() || preset.Dark().Mode != token.ModeDark {
		t.Fatal("preset identity or dark mode differs")
	}
	custom := token.Default().Clone()
	custom.Colors.Series[0] = token.Color{}
	if c, ok := custom.Color("series-1"); !ok || c.A != 0 || token.Default().CSS("series-1") != want["series-1"] {
		t.Fatal("a transparent clone edit changed the preset or lost the role")
	}
	for _, role := range []string{"series-0", "series-9", "series-10", "#ff0000", "none"} {
		if _, ok := custom.Color(role); ok || custom.CSS(role) != "" {
			t.Errorf("unexpected semantic role %q", role)
		}
	}
	var absent *token.Theme
	if absent.Clone() != nil || absent.CSS("bg") != want["bg"] {
		t.Fatal("nil theme does not use light for color resolution")
	}
}

func TestNativeColorCSSRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  token.Color
	}{
		{"transparent", token.Color{}},
		{"#1238", token.RGBA(17, 34, 51, 136.0/255)},
		{"rgba(17 34 51 / 0.63)", token.RGBA(17, 34, 51, .63)},
		{"color(srgb .1234567 0.8 1 / 0.37)", token.SRGB(.1234567, .8, 1, .37)},
		{"oklch(72% 0.28 -42deg / 74%)", token.OKLCHA(.72, .28, 318, .74)},
		{"hsl(0.5turn, 100%, 50%)", token.RGB(0, 255, 255)},
		{"rebeccapurple", token.RGB(102, 51, 153)},
	} {
		t.Run(tc.input, func(t *testing.T) {
			c, err := token.ParseColor(tc.input)
			if err != nil || c != tc.want {
				t.Fatalf("ParseColor = %+v, %v, want %+v", c, err, tc.want)
			}
			if roundTrip, err := token.ParseColor(c.CSSString()); err != nil || roundTrip != c {
				t.Errorf("CSS round trip = %+v, %v, from %q", roundTrip, err, c.CSSString())
			}
		})
	}
	if got := (token.Color{}).WithAlpha(.5); got != token.SRGB(0, 0, 0, .5) {
		t.Fatalf("zero color with alpha = %+v", got)
	}
	wide := token.OKLCHA(.72, .3, 35, .5)
	if wide.Alpha(.5).A != .25 || wide.WithAlpha(.25).Space != token.SpaceOKLCH || !strings.HasPrefix(wide.CSSString(), "oklch(") {
		t.Fatal("changing alpha lost the native color")
	}
	for _, input := range []string{"rgb(NaN 0 0)", "rgb(0 0 0 / )", "color(display-p3 1 0 0)", "#aaffz0", "currentColor"} {
		if _, err := token.ParseColor(input); err == nil {
			t.Errorf("ParseColor accepted %q", input)
		}
	}
}

func TestZeroRegistryConcurrentVariants(t *testing.T) {
	var r token.Registry
	const count = 32
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			appearance := token.ModeLight
			if i%2 == 1 {
				appearance = token.ModeDark
			}
			theme := &token.Theme{ID: fmt.Sprintf("theme-%d", i), Group: fmt.Sprintf("group-%d", i/2), Mode: appearance}
			if err := r.Register(theme); err != nil {
				t.Error(err)
				return
			}
			if byID, ok := r.Get(theme.ID); !ok || byID != theme {
				t.Errorf("missing theme ID %q", theme.ID)
			}
			if byGroup, ok := r.ByGroupMode(theme.Group, theme.Mode); !ok || byGroup != theme {
				t.Errorf("missing group variant %s %s", theme.Group, theme.Mode)
			}
		})
	}
	wg.Wait()
	list := r.List()
	if len(list) != count {
		t.Fatalf("registry contains %d themes, want %d", len(list), count)
	}
	first := list[0]
	list[0] = nil
	if r.List()[0] != first {
		t.Fatal("editing the snapshot changed the registry")
	}
	duplicate := first.Clone()
	duplicate.ID = "duplicate-variant"
	if err := r.Register(duplicate); err == nil {
		t.Fatal("registry accepted a duplicate group and mode")
	}
	if _, ok := r.Get(duplicate.ID); ok || len(r.List()) != count {
		t.Fatal("a failed registration updated an index")
	}
	duplicate.ID, duplicate.Group = first.ID, "another-group"
	if err := r.Register(duplicate); err == nil {
		t.Fatal("registry accepted a duplicate ID")
	}
	if _, ok := r.ByGroupMode(duplicate.Group, duplicate.Mode); ok {
		t.Fatal("a failed registration updated the group index")
	}
}

func TestRegistryNormalizesLightMode(t *testing.T) {
	for _, first := range []token.Mode{"", token.ModeLight} {
		t.Run(fmt.Sprintf("first=%q", first), func(t *testing.T) {
			var r token.Registry
			original := &token.Theme{ID: "original", Group: "pele", Mode: first}
			if err := r.Register(original); err != nil {
				t.Fatal(err)
			}
			checkLight := func() {
				t.Helper()
				for _, mode := range []token.Mode{"", token.ModeLight} {
					got, ok := r.ByGroupMode(original.Group, mode)
					if !ok || got != original || got.Mode != first {
						t.Errorf("group lookup with %q = %v, found %v", mode, got, ok)
					}
				}
			}
			checkLight()
			got, ok := r.Get(original.ID)
			if !ok || got != original || got.Mode != first {
				t.Errorf("ID lookup changed the stored theme: %v, found %v", got, ok)
			}
			duplicate := &token.Theme{ID: "duplicate", Group: original.Group, Mode: token.ModeLight}
			if first == token.ModeLight {
				duplicate.Mode = ""
			}
			if err := r.Register(duplicate); err == nil {
				t.Errorf("registered %q despite an existing %q variant", duplicate.Mode, first)
			}
			if _, exists := r.Get(duplicate.ID); exists {
				t.Error("duplicate light variant was indexed by ID")
			}
			if list := r.List(); len(list) != 1 || list[0] != original {
				t.Error("duplicate light variant changed the registry's list")
			}
			checkLight()
			dark := &token.Theme{ID: "dark", Group: original.Group, Mode: token.ModeDark}
			if err := r.Register(dark); err != nil {
				t.Fatal(err)
			}
			if got, ok := r.ByGroupMode(dark.Group, token.ModeDark); !ok || got != dark {
				t.Error("dark mode was not indexed independently from light")
			}
		})
	}
}

func TestDiagramStyleParseAndNormalize(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want token.EdgeStyle
	}{
		{"smooth", token.EdgeSmooth},
		{"orthogonal", token.EdgeOrthogonal},
		{"step", token.EdgeRoundedStep},
		{"linear", token.EdgeLinear},
		{"  ORTHOGONAL\t", token.EdgeOrthogonal},
		{" Step\n", token.EdgeRoundedStep},
	} {
		if got, ok := token.ParseEdgeStyle(tc.in); !ok || got != tc.want {
			t.Errorf("ParseEdgeStyle(%q) = (%q, %t), want (%q, true)", tc.in, got, ok, tc.want)
		}
	}
	for _, bad := range []string{"", "   ", "curved", "bezier", "rounded-step"} {
		if got, ok := token.ParseEdgeStyle(bad); ok || got != "" {
			t.Errorf("ParseEdgeStyle(%q) = (%q, %t), want (\"\", false)", bad, got, ok)
		}
	}

	for _, tc := range []struct {
		in   string
		want token.ClusterStyle
	}{
		{"tinted", token.ClusterTinted},
		{"header", token.ClusterHeader},
		{"  HEADER ", token.ClusterHeader},
		{"\tTinted\n", token.ClusterTinted},
	} {
		if got, ok := token.ParseClusterStyle(tc.in); !ok || got != tc.want {
			t.Errorf("ParseClusterStyle(%q) = (%q, %t), want (%q, true)", tc.in, got, ok, tc.want)
		}
	}
	for _, bad := range []string{"", "   ", "filled", "outlined"} {
		if got, ok := token.ParseClusterStyle(bad); ok || got != "" {
			t.Errorf("ParseClusterStyle(%q) = (%q, %t), want (\"\", false)", bad, got, ok)
		}
	}

	negZero := float32(math.Copysign(0, -1))
	for _, tc := range []struct {
		name string
		in   token.DiagramStyle
		want token.DiagramStyle
	}{
		{
			name: "zero",
			in:   token.DiagramStyle{},
			want: token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterTinted},
		},
		{
			name: "negative-radius-and-unknown-styles",
			in:   token.DiagramStyle{Radius: -4, EdgeStyle: "bogus", ClusterStyle: "bogus"},
			want: token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterTinted},
		},
		{
			name: "neg-zero-radius",
			in:   token.DiagramStyle{Radius: negZero, EdgeStyle: " ORTHOGONAL ", ClusterStyle: " HEADER "},
			want: token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeOrthogonal, ClusterStyle: token.ClusterHeader},
		},
		{
			name: "nan-radius",
			in:   token.DiagramStyle{Radius: float32(math.NaN()), EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterHeader},
			want: token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterHeader},
		},
		{
			name: "inf-radius",
			in:   token.DiagramStyle{Radius: float32(math.Inf(1)), EdgeStyle: token.EdgeLinear, ClusterStyle: token.ClusterTinted},
			want: token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeLinear, ClusterStyle: token.ClusterTinted},
		},
		{
			name: "neg-inf-radius",
			in:   token.DiagramStyle{Radius: float32(math.Inf(-1)), EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterHeader},
			want: token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterHeader},
		},
		{
			name: "valid-preserved",
			in:   token.DiagramStyle{Radius: 6, EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterHeader},
			want: token.DiagramStyle{Radius: 6, EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterHeader},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.in.Normalized()
			if got != tc.want {
				t.Errorf("Normalized() = %+v, want %+v", got, tc.want)
			}
			if got.Radius == 0 && math.Signbit(float64(got.Radius)) {
				t.Errorf("Normalized() retained negative zero radius")
			}
		})
	}
}
