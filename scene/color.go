package scene

import (
	"math"

	"github.com/imuxin/pele-go/token"
)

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
