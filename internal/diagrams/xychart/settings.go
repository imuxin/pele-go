package xychart

import (
	"math"
	"strconv"
	"strings"
)

type settings struct {
	document                                      bool
	width, height                                 float64
	horizontal, showTitle, showLegend, showValues bool
	x, y                                          axisSettings
	titleColor, background                        string
	palette                                       [8]string
}

type axisSettings struct {
	showTitle, showLabel, showTick, showLine     bool
	tickLength, tickWidth, lineWidth             float64
	titleColor, labelColor, tickColor, lineColor string
}

func readSettings(config map[string]any, orientation string) settings {
	view, _ := config["xyChart"].(map[string]any)
	if orientation == "" {
		orientation, _ = view["chartOrientation"].(string)
	}
	vars, _ := config["themeVariables"].(map[string]any)
	colors, _ := vars["xyChart"].(map[string]any)
	return settings{
		document:   view["style"] == "document",
		width:      dimension(view["width"], 700),
		height:     dimension(view["height"], 500),
		horizontal: orientation == "horizontal",
		showTitle:  toggle(view, "showTitle", true),
		showLegend: toggle(view, "showLegend", true),
		showValues: toggle(view, "showDataLabel", false),
		x:          readAxisSettings(view, colors, "xAxis"),
		y:          readAxisSettings(view, colors, "yAxis"),
		titleColor: color(colors, "titleColor", "fg"),
		background: color(colors, "backgroundColor", ""),
		palette:    plotPalette(color(colors, "plotColorPalette", "")),
	}
}

func readAxisSettings(view, colors map[string]any, axis string) axisSettings {
	options, _ := view[axis].(map[string]any)
	return axisSettings{
		showTitle:  toggle(options, "showTitle", true),
		showLabel:  toggle(options, "showLabel", true),
		showTick:   toggle(options, "showTick", true),
		showLine:   toggle(options, "showAxisLine", true),
		tickLength: length(options["tickLength"], 4, 30),
		tickWidth:  length(options["tickWidth"], 1, 20),
		lineWidth:  length(options["axisLineWidth"], 1, 20),
		titleColor: color(colors, axis+"TitleColor", "fg"),
		labelColor: color(colors, axis+"LabelColor", "muted"),
		tickColor:  color(colors, axis+"TickColor", "border"),
		lineColor:  color(colors, axis+"LineColor", "border"),
	}
}

func toggle(config map[string]any, key string, fallback bool) bool {
	if value, ok := config[key].(bool); ok {
		return value
	}
	return fallback
}

func color(config map[string]any, key, fallback string) string {
	if value, _ := config[key].(string); strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

func configNumber(raw any) float64 {
	switch n := raw.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	default:
		return math.NaN()
	}
}

func dimension(raw any, fallback float64) float64 {
	if n := configNumber(raw); n > 0 && !math.IsInf(n, 0) {
		return math.Round(min(4000, max(100, n)))
	}
	return fallback
}

func length(raw any, fallback, maxLength float64) float64 {
	if n := configNumber(raw); n >= 0 && !math.IsInf(n, 0) {
		return min(maxLength, n)
	}
	return fallback
}

func plotPalette(text string) (palette [8]string) {
	if text == "" {
		return palette
	}
	var colors []string
	start, depth := 0, 0
	for i, c := range text {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				colors = append(colors, strings.TrimSpace(text[start:i]))
				start = i + 1
			}
		}
	}
	colors = append(colors, strings.TrimSpace(text[start:]))
	for i := range palette {
		palette[i] = colors[i%len(colors)]
	}
	return palette
}

func (s settings) seriesColor(index int) string {
	slot := index % len(s.palette)
	if s.palette[slot] != "" {
		return s.palette[slot]
	}
	return "series-" + strconv.Itoa(slot+1)
}
