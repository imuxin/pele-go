package scene

import "github.com/imuxin/pele-go/token"

// ResolveTheme applies the drawing's literal series colors to the base theme.
// It returns the read-only base (or the default) when there are no valid overrides.
func (d Drawing) ResolveTheme(base *token.Theme) *token.Theme {
	if base == nil {
		base = token.Default()
	}
	theme := base
	for i, raw := range d.Series {
		if raw == "" {
			continue
		}
		color, err := token.ParseColor(raw)
		if err != nil || theme.Colors.Series[i] == color {
			continue
		}
		if theme == base {
			theme = base.Clone()
		}
		theme.Colors.Series[i] = color
	}
	return theme
}
