package radar

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type settings struct {
	width, height                            float64
	left, right, top, bottom                 float64
	axisScale, labelFactor, tension, opacity float64
	axisColor, gridColor, labelColor         string
	titleColor                               string
	palette                                  [8]string
}

func readSettings(config map[string]any) settings {
	view, _ := config["radar"].(map[string]any)
	variables, _ := config["themeVariables"].(map[string]any)
	colors, _ := variables["radar"].(map[string]any)
	s := settings{
		width:       option(view, "width", 320, 1, 4000),
		height:      option(view, "height", 320, 1, 4000),
		left:        option(view, "marginLeft", 16, 0, 2000),
		right:       option(view, "marginRight", 16, 0, 2000),
		top:         option(view, "marginTop", 16, 0, 2000),
		bottom:      option(view, "marginBottom", 16, 0, 2000),
		axisScale:   option(view, "axisScaleFactor", 1, 0, 10),
		labelFactor: option(view, "axisLabelFactor", 1.05, 0, 10),
		tension:     option(view, "curveTension", 0.17, 0, 1),
		opacity:     option(colors, "curveOpacity", 0.2, 0, 1),
		axisColor:   color(colors, "axisColor", "border"),
		gridColor:   color(colors, "graticuleColor", "surface-alt"),
		labelColor:  color(colors, "axisLabelColor", "fg"),
		titleColor:  color(colors, "titleColor", "fg"),
	}
	for i := range s.palette {
		s.palette[i] = color(variables, "cScale"+strconv.Itoa(i), "")
	}
	return s
}

func option(config map[string]any, key string, fallback, minValue, maxValue float64) float64 {
	var value float64
	switch n := config[key].(type) {
	case float64:
		value = n
	case int:
		value = float64(n)
	default:
		return fallback
	}
	if value >= minValue && !math.IsInf(value, 0) {
		return min(value, maxValue)
	}
	return fallback
}

func color(config map[string]any, key, fallback string) string {
	if value, _ := config[key].(string); strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

func (s settings) seriesColor(index int) string {
	slot := index % len(s.palette)
	if s.palette[slot] != "" {
		return s.palette[slot]
	}
	return "series-" + strconv.Itoa(slot+1)
}

func (s settings) curveFill(index int) string {
	// Scene paints a literal alpha color on both backends. Keep semantic
	// colors on the outline so overlapping series remain visible in any theme.
	opacity := uint8(math.Round(s.opacity * 255))
	if opacity == 0 {
		return "none"
	}
	code, ok := strings.CutPrefix(s.palette[index%len(s.palette)], "#")
	if !ok || (len(code) != 3 && len(code) != 6) {
		return "none"
	}
	value, err := strconv.ParseUint(code, 16, 24)
	if err != nil {
		return "none"
	}
	if len(code) == 3 {
		value = (value>>8)*17<<16 | ((value>>4)&15)*17<<8 | (value&15)*17
	}
	return fmt.Sprintf("#%06x%02x", value, opacity)
}
