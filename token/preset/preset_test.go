package preset_test

import (
	"math"
	"slices"
	"testing"

	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func TestAllPresets(t *testing.T) {
	want := []*token.Theme{preset.Light(), preset.Dark(), preset.AgyLight(), preset.AgyDark()}
	got := preset.All()
	if !slices.Equal(got, want) {
		t.Fatalf("All() = %v, want %v", got, want)
	}
	// Mutating the returned slice must not affect subsequent calls.
	got[0] = nil
	if fresh := preset.All(); !slices.Equal(fresh, want) {
		t.Fatalf("mutating All() affected subsequent call: %v", fresh)
	}
	// Built-in accessors return stable package-level pointers.
	if preset.AgyLight() != preset.AgyLight() || preset.AgyDark() != preset.AgyDark() {
		t.Fatal("preset accessors did not return stable read-only pointers")
	}
}

func TestByID(t *testing.T) {
	for _, tc := range []struct {
		id   string
		want *token.Theme
	}{
		{"pele-light", preset.Light()},
		{"pele-dark", preset.Dark()},
		{"agy-light", preset.AgyLight()},
		{"agy-dark", preset.AgyDark()},
		{"  AGY-LIGHT\t", preset.AgyLight()},
		{" Agy-Dark\n", preset.AgyDark()},
		{"PELE-LIGHT", preset.Light()},
		{" Pele-Dark ", preset.Dark()},
	} {
		got, ok := preset.ByID(tc.id)
		if !ok || got != tc.want {
			t.Errorf("ByID(%q) = (%v, %t), want (%v, true)", tc.id, got, ok, tc.want)
		}
	}
	for _, invalid := range []string{"", "   ", "agy", "pele", "light", "dark", "agy_light", "unknown"} {
		if got, ok := preset.ByID(invalid); ok || got != nil {
			t.Errorf("ByID(%q) = (%v, %t), want (nil, false)", invalid, got, ok)
		}
	}
}

func TestRegistry(t *testing.T) {
	r1 := preset.Registry()
	r2 := preset.Registry()
	if r1 == r2 {
		t.Fatal("Registry() returned a shared singleton instance")
	}
	if !slices.Equal(r1.List(), preset.All()) {
		t.Fatalf("Registry().List() = %v, want %v", r1.List(), preset.All())
	}

	for _, want := range preset.All() {
		if got, ok := r1.Get(want.ID); !ok || got != want {
			t.Errorf("Get(%q) = (%v, %t), want (%v, true)", want.ID, got, ok, want)
		}
	}

	for _, tc := range []struct {
		group string
		mode  token.Mode
		want  *token.Theme
	}{
		{"pele", token.ModeLight, preset.Light()},
		{"pele", "", preset.Light()},
		{"pele", token.ModeDark, preset.Dark()},
		{"agy", token.ModeLight, preset.AgyLight()},
		{"agy", "", preset.AgyLight()},
		{"agy", token.ModeDark, preset.AgyDark()},
	} {
		if got, ok := r1.ByGroupMode(tc.group, tc.mode); !ok || got != tc.want {
			t.Errorf("ByGroupMode(%q, %q) = (%v, %t), want (%v, true)", tc.group, tc.mode, got, ok, tc.want)
		}
	}

	// Registering on one registry must not leak to another instance or future calls.
	custom := preset.AgyLight().Clone()
	custom.ID = "custom-agy"
	custom.Group = "custom"
	if err := r1.Register(custom); err != nil {
		t.Fatalf("Register(custom): %v", err)
	}
	if got, ok := r1.Get(custom.ID); !ok || got != custom {
		t.Fatalf("r1 missing registered custom theme: (%v, %t)", got, ok)
	}
	if got, ok := r2.Get(custom.ID); ok || got != nil {
		t.Fatalf("r2 observed theme registered on r1: (%v, %t)", got, ok)
	}
	if got, ok := preset.Registry().Get(custom.ID); ok || got != nil {
		t.Fatalf("fresh Registry() observed theme registered on r1: (%v, %t)", got, ok)
	}
}

func TestAgyPresetsValues(t *testing.T) {
	cases := []struct {
		theme     *token.Theme
		id        string
		name      string
		group     string
		mode      token.Mode
		roles     map[string]string
		controls  token.ControlColors
		focusRing token.FocusRing
		metrics   token.Metrics
		diagram   token.DiagramStyle
	}{
		{
			theme: preset.AgyLight(),
			id:    "agy-light", name: "Agy Light", group: "agy", mode: token.ModeLight,
			roles: map[string]string{
				"bg": "#ffffff", "fg": "#1e293b", "muted": "#475569", "line": "#64748b",
				"surface": "#f8fafc", "surface-alt": "#f4f4f5", "border": "#cbd5e1",
				"accent": "#3279f9", "critical": "#e11d48",
				"series-1": "#3279f9", "series-2": "#0ea5e9", "series-3": "#10b981", "series-4": "#f59e0b",
				"series-5": "#8b5cf6", "series-6": "#ec4899", "series-7": "#14b8a6", "series-8": "#64748b",
			},
			controls: token.ControlColors{
				SurfaceHover: token.MustHex("#f1f5f9"), SurfacePressed: token.MustHex("#e2e8f0"),
				AccentHover: token.MustHex("#2563eb"), AccentPressed: token.MustHex("#1d4ed8"), AccentText: token.MustHex("#ffffff"),
				Selection: token.RGBA(50, 121, 249, .18), Warning: token.MustHex("#d97706"), Success: token.MustHex("#059669"),
			},
			focusRing: token.FocusRing{Color: token.OKLCHA(.60, .20, 260, .92), InvalidColor: token.MustHex("#e11d48"), Width: 2, Offset: 1},
			metrics:   token.Metrics{Radius: 2, Spacing: 4, FontSize: 14},
			diagram:   token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeOrthogonal, ClusterStyle: token.ClusterHeader},
		},
		{
			theme: preset.AgyDark(),
			id:    "agy-dark", name: "Agy Dark", group: "agy", mode: token.ModeDark,
			roles: map[string]string{
				"bg": "#0f172a", "fg": "#f1f5f9", "muted": "#94a3b8", "line": "#94a3b8",
				"surface": "#1e293b", "surface-alt": "#27272a", "border": "#475569",
				"accent": "#60a5fa", "critical": "#fb7185",
				"series-1": "#60a5fa", "series-2": "#38bdf8", "series-3": "#34d399", "series-4": "#fbbf24",
				"series-5": "#a78bfa", "series-6": "#f472b6", "series-7": "#2dd4bf", "series-8": "#94a3b8",
			},
			controls: token.ControlColors{
				SurfaceHover: token.MustHex("#293548"), SurfacePressed: token.MustHex("#334155"),
				AccentHover: token.MustHex("#93c5fd"), AccentPressed: token.MustHex("#3b82f6"), AccentText: token.MustHex("#0f172a"),
				Selection: token.RGBA(96, 165, 250, .32), Warning: token.MustHex("#fbbf24"), Success: token.MustHex("#34d399"),
			},
			focusRing: token.FocusRing{Color: token.OKLCHA(.76, .15, 255, .92), InvalidColor: token.MustHex("#fb7185"), Width: 2, Offset: 1},
			metrics:   token.Metrics{Radius: 2, Spacing: 4, FontSize: 14},
			diagram:   token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeOrthogonal, ClusterStyle: token.ClusterHeader},
		},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			th := tc.theme
			if th.ID != tc.id || th.Name != tc.name || th.Group != tc.group || th.Mode != tc.mode {
				t.Fatalf("metadata = (%q, %q, %q, %q), want (%q, %q, %q, %q)",
					th.ID, th.Name, th.Group, th.Mode, tc.id, tc.name, tc.group, tc.mode)
			}
			for role, wantCSS := range tc.roles {
				if got := th.CSS(role); got != wantCSS {
					t.Errorf("role %s = %q, want %q", role, got, wantCSS)
				}
			}
			if th.Controls != tc.controls {
				t.Errorf("Controls = %+v, want %+v", th.Controls, tc.controls)
			}
			if th.FocusRing != tc.focusRing {
				t.Errorf("FocusRing = %+v, want %+v", th.FocusRing, tc.focusRing)
			}
			if th.Metrics != tc.metrics {
				t.Errorf("Metrics = %+v, want %+v", th.Metrics, tc.metrics)
			}
			if th.Diagram != tc.diagram {
				t.Errorf("Diagram = %+v, want %+v", th.Diagram, tc.diagram)
			}
		})
	}
}

func TestPresetsDiagramStyleAndClone(t *testing.T) {
	peleWant := token.DiagramStyle{Radius: 4, EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterTinted}
	agyWant := token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeOrthogonal, ClusterStyle: token.ClusterHeader}

	for _, tc := range []struct {
		theme *token.Theme
		want  token.DiagramStyle
	}{
		{preset.Light(), peleWant},
		{preset.Dark(), peleWant},
		{preset.AgyLight(), agyWant},
		{preset.AgyDark(), agyWant},
	} {
		if tc.theme.Diagram != tc.want {
			t.Errorf("%s Diagram = %+v, want %+v", tc.theme.ID, tc.theme.Diagram, tc.want)
		}
		if tc.theme.Diagram.Normalized() != tc.want {
			t.Errorf("%s Diagram.Normalized() = %+v, want %+v", tc.theme.ID, tc.theme.Diagram.Normalized(), tc.want)
		}
	}

	cloned := preset.AgyLight().Clone()
	cloned.Diagram.EdgeStyle = token.EdgeRoundedStep
	cloned.Diagram.ClusterStyle = token.ClusterTinted
	cloned.Diagram.Radius = 6
	if preset.AgyLight().Diagram != agyWant {
		t.Fatalf("mutating cloned Diagram affected preset.AgyLight(): got %+v", preset.AgyLight().Diagram)
	}
	if cloned.Diagram != (token.DiagramStyle{Radius: 6, EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterTinted}) {
		t.Fatalf("cloned Diagram = %+v", cloned.Diagram)
	}
}

func TestAgyPresetsWCAGContrast(t *testing.T) {
	check := func(t *testing.T, label string, fg, bg token.Color, minRatio float64) {
		t.Helper()
		ratio := contrastRatio(fg, bg)
		if ratio < minRatio {
			t.Errorf("%s contrast = %.2f:1, want >= %.1f:1 (%s on %s)", label, ratio, minRatio, fg.CSSString(), bg.CSSString())
		}
	}

	for _, tc := range []struct {
		theme         *token.Theme
		accentTextMin float64
		accentOnBgMin float64
	}{
		{preset.AgyLight(), 3.0, 3.0},
		{preset.AgyDark(), 4.5, 4.5},
	} {
		th := tc.theme
		t.Run(th.ID, func(t *testing.T) {
			c, ctrl := th.Colors, th.Controls
			// Primary text: WCAG AAA (>= 7.0:1) on Background, Surface, SurfaceAlt.
			check(t, "fg/bg", c.Foreground, c.Background, 7.0)
			check(t, "fg/surface", c.Foreground, c.Surface, 7.0)
			check(t, "fg/surface-alt", c.Foreground, c.SurfaceAlt, 7.0)
			// Muted and critical text: WCAG AA normal text (>= 4.5:1).
			check(t, "muted/bg", c.Muted, c.Background, 4.5)
			check(t, "muted/surface", c.Muted, c.Surface, 4.5)
			check(t, "critical/bg", c.Critical, c.Background, 4.5)
			// Diagram connectors and UI accents: WCAG AA non-text (>= 3.0:1) or higher.
			check(t, "line/bg", c.Line, c.Background, 3.0)
			check(t, "accent/bg", c.Accent, c.Background, tc.accentOnBgMin)
			check(t, "accent-text/accent", ctrl.AccentText, c.Accent, tc.accentTextMin)
			check(t, "accent-text/accent-hover", ctrl.AccentText, ctrl.AccentHover, 4.5)
			check(t, "accent-text/accent-pressed", ctrl.AccentText, ctrl.AccentPressed, 4.5)
			// Focus indicators: WCAG non-text contrast (>= 3.0:1).
			check(t, "focus-ring/bg", th.FocusRing.Color, c.Background, 3.0)
			check(t, "focus-ring-invalid/bg", th.FocusRing.InvalidColor, c.Background, 4.5)
		})
	}
}

// contrastRatio computes the WCAG 2.x contrast ratio of fg over opaque bg,
// alpha-compositing translucent fg onto bg in sRGB first.
func contrastRatio(fg, bg token.Color) float64 {
	fr, fgC, fb, fa := fg.ToSRGB()
	br, bgC, bb, _ := bg.ToSRGB()
	alpha := float64(fa) / 255
	r := (float64(fr)/255)*alpha + (float64(br)/255)*(1-alpha)
	g := (float64(fgC)/255)*alpha + (float64(bgC)/255)*(1-alpha)
	b := (float64(fb)/255)*alpha + (float64(bb)/255)*(1-alpha)
	l1 := relativeLuminance(r, g, b)
	l2 := relativeLuminance(float64(br)/255, float64(bgC)/255, float64(bb)/255)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func relativeLuminance(r, g, b float64) float64 {
	linear := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}
