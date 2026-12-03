package scene

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/token"
)

// FillPaint returns the fill paint of an element of kind: Style.Fill, or for
// text without a fill, the readable ink against Style.InkAgainst. The result is
// a theme role, a CSS color, or empty; renderers resolve it with fallback.
func (s Style) FillPaint(kind string, theme *token.Theme, fallback string) string {
	if kind != "text" || strings.TrimSpace(s.Fill) != "" {
		return s.Fill
	}
	against := strings.TrimSpace(s.InkAgainst)
	if against == "" {
		return s.Fill
	}
	resolved := against
	if strings.EqualFold(against, "currentcolor") {
		resolved = theme.CSS("fg")
	} else if css := theme.CSS(against); css != "" {
		resolved = css
	}
	return InkOn(resolved, fallback)
}

// CornerRadius returns the corner radius of a rect: the theme's diagram radius
// clamped to the rect for ThemeRadius rects, otherwise R. A nil theme uses the
// default theme.
func (e Element) CornerRadius(theme *token.Theme) float64 {
	if e.ThemeRadius {
		if theme == nil {
			theme = token.Default()
		}
		w, h := max(0, coordinate(e.W)), max(0, coordinate(e.H))
		return min(float64(theme.Diagram.Normalized().Radius), w/2, h/2)
	}
	if e.R > 0 && finite(e.R) {
		return e.R
	}
	return 0
}

// PaintColor resolves a paint to a color: "none" is transparent, currentColor is
// the foreground, and a theme role or CSS color literal is looked up in theme.
// Any other paint uses the fallback role.
func PaintColor(theme *token.Theme, paint, fallback string) token.Color {
	paint = strings.TrimSpace(paint)
	switch {
	case strings.EqualFold(paint, "none"):
		return token.Color{}
	case strings.EqualFold(paint, "currentColor"):
		color, _ := theme.Color("fg")
		return color
	case paint != "":
		if color, ok := theme.Color(paint); ok {
			return color
		}
		if color, err := token.ParseColor(paint); err == nil {
			return color
		}
	}
	color, _ := theme.Color(fallback)
	return color
}

// ValidColor reports whether raw is a CSS color literal supported by the renderer.
// Semantic theme roles and context-dependent CSS paint values are resolved separately.
func ValidColor(raw string) bool {
	_, err := token.ParseColor(raw)
	return err == nil
}

// InkOn returns white or dark gray based on the contrast against fill. It
// returns fallback when fill is unknown or has less than 50% opacity.
func InkOn(fill, fallback string) string {
	if fill == "" {
		return fallback
	}
	color, err := token.ParseColor(fill)
	if err != nil || color.A < 0.5 {
		return fallback
	}
	r, g, b, _ := color.ToSRGB()
	luminance := 0.2126*linearLight(r) + 0.7152*linearLight(g) + 0.0722*linearLight(b)
	// White and #1f1f1f have equal contrast at sqrt(1.05*(linearLight(31)+0.05)) - 0.05.
	const equalContrast = 0.20862557336747306
	if luminance > equalContrast {
		return "#1f1f1f"
	}
	return "#fff"
}

func linearLight(channel uint8) float64 {
	value := float64(channel) / 255
	if value <= 0.04045 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}
