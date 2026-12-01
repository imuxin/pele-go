// Package preset provides Pele's read-only built-in appearances.
package preset

import (
	"strings"

	"github.com/imuxin/pele-go/token"
)

var dark = token.Theme{
	ID: "pele-dark", Name: "Pele Dark", Group: "pele", Mode: token.ModeDark,
	Colors: token.Palette{
		Background: token.MustHex("#100f0f"), Foreground: token.MustHex("#cecdc3"), Muted: token.MustHex("#a2a09a"),
		Line: token.MustHex("#cecdc3"), Surface: token.MustHex("#1c1b1a"), SurfaceAlt: token.MustHex("#282726"),
		Border: token.MustHex("#66635d"), Accent: token.MustHex("#74a9e0"), Critical: token.MustHex("#f28582"),
		Series: [8]token.Color{
			token.MustHex("#79a8d5"), token.MustHex("#ff9b49"), token.MustHex("#82c477"), token.MustHex("#f28582"),
			token.MustHex("#8fd2cd"), token.MustHex("#f3d568"), token.MustHex("#d797c7"), token.MustHex("#c59b82"),
		},
	},
	Controls: token.ControlColors{
		SurfaceHover: token.MustHex("#2b2a28"), SurfacePressed: token.MustHex("#343230"),
		AccentHover: token.MustHex("#8ab7e8"), AccentPressed: token.MustHex("#6198ce"), AccentText: token.MustHex("#101722"),
		Selection: token.RGBA(116, 169, 224, .40), Warning: token.MustHex("#f1b56d"), Success: token.MustHex("#8bcf9e"),
	},
	FocusRing: token.FocusRing{Color: token.OKLCHA(.78, .14, 240, .9), InvalidColor: token.MustHex("#ff9090"), Width: 2, Offset: 1},
	Metrics:   token.Metrics{Radius: 4, Spacing: 4, FontSize: 14},
	Diagram:   token.DiagramStyle{Radius: 4, EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterTinted},
}

// Light returns Pele's read-only light preset.
func Light() *token.Theme { return token.Default() }

// Dark returns Pele's read-only dark preset.
func Dark() *token.Theme { return &dark }

// All returns all built-in read-only presets in group order (light before dark).
// Each call returns a fresh slice.
func All() []*token.Theme { return []*token.Theme{Light(), Dark(), AgyLight(), AgyDark()} }

// ByID looks up a built-in read-only preset by its canonical ID
// ("pele-light", "pele-dark", "agy-light", "agy-dark"). Surrounding whitespace
// is trimmed and matching is case-insensitive.
func ByID(id string) (*token.Theme, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		return nil, false
	}
	for _, t := range All() {
		if t.ID == key {
			return t, true
		}
	}
	return nil, false
}

// Registry returns a fresh token.Registry pre-populated with all built-in
// presets from All. Callers may safely register additional themes without
// sharing mutable state across calls.
func Registry() *token.Registry {
	r := new(token.Registry)
	for _, t := range All() {
		if err := r.Register(t); err != nil {
			panic(err)
		}
	}
	return r
}
