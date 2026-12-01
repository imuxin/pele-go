package scene_test

import (
	"testing"

	"github.com/imuxin/pele-go/scene"
)

func TestInkOn(t *testing.T) {
	// These colors straddle the equal-contrast point in sRGB.
	for _, tc := range []struct{ fill, want string }{
		{"#7e7e7d", "#fff"},
		{"#7e7e7e", "#1f1f1f"},
		{"#0000007f", "muted"},
		{"#00000080", "#fff"},
		{"rgb(0 0 0 / 49.9%)", "muted"},
		{"rgb(0 0 0 / 50%)", "#fff"},
		{"oklch(.9 0 0 / .5)", "#1f1f1f"},
		{"transparent", "muted"},
		{"surface", "muted"},
		{"unrecognized", "muted"},
		{"", "muted"},
	} {
		if got := scene.InkOn(tc.fill, "muted"); got != tc.want {
			t.Errorf("InkOn(%q, muted) = %q, want %q", tc.fill, got, tc.want)
		}
	}
}

func TestValidColor(t *testing.T) {
	for _, color := range []string{
		" transparent ", "Rebeccapurple", "#afd", "#12345678", "rgb(1, 2, 3)",
		"rgba(1 2 3 / 50%)", "hsl(90deg 30% 40%)", "oklch(.4 .1 120)", "color(srgb .1 .2 .3)",
	} {
		if !scene.ValidColor(color) {
			t.Errorf("ValidColor(%q) = false", color)
		}
	}
	for _, color := range []string{"", "surface", "currentColor", "var(--pele-bg)", "url(#fill)", "#12345", "rgb(NaN 0 0)", "red;stroke:blue"} {
		if scene.ValidColor(color) {
			t.Errorf("ValidColor(%q) = true", color)
		}
	}
}
