package quadrant

import (
	"math"
	"strconv"
	"strings"
)

type settings struct {
	width, height                                    float64
	padding, titlePadding, quadrantTextPadding       float64
	xPadding, yPadding, pointPadding, radius         float64
	titleSize, quadrantSize, xSize, ySize, pointSize float64
	xBelow, yRight                                   bool
	quadrantFill, quadrantText                       [4]string
	titleColor, xColor, yColor                       string
	pointColor, pointText, borderColor               string
}

func readSettings(config map[string]any) settings {
	view, _ := config["quadrantChart"].(map[string]any)
	colors, _ := config["themeVariables"].(map[string]any)
	s := settings{
		width:               math.Round(max(100, length(view, "chartWidth", 500, 4000))),
		height:              max(100, length(view, "chartHeight", 500, 4000)),
		padding:             length(view, "quadrantPadding", -1, 200),
		titlePadding:        length(view, "titlePadding", 10, 200),
		quadrantTextPadding: length(view, "quadrantTextTopPadding", 5, 200),
		xPadding:            length(view, "xAxisLabelPadding", 5, 200),
		yPadding:            length(view, "yAxisLabelPadding", 5, 200),
		pointPadding:        length(view, "pointTextPadding", 5, 200),
		radius:              length(view, "pointRadius", 5, 200),
		titleSize:           fontSize(view, "titleFontSize"),
		quadrantSize:        fontSize(view, "quadrantLabelFontSize"),
		xSize:               fontSize(view, "xAxisLabelFontSize"),
		ySize:               fontSize(view, "yAxisLabelFontSize"),
		pointSize:           fontSize(view, "pointLabelFontSize"),
		xBelow:              view["xAxisPosition"] == "bottom",
		yRight:              view["yAxisPosition"] == "right",
		titleColor:          color(colors, "quadrantTitleFill", "fg"),
		xColor:              color(colors, "quadrantXAxisTextFill", "muted"),
		yColor:              color(colors, "quadrantYAxisTextFill", "muted"),
		pointColor:          color(colors, "quadrantPointFill", "series-1"),
		pointText:           color(colors, "quadrantPointTextFill", "fg"),
		borderColor:         color(colors, "quadrantExternalBorderStrokeFill", "border"),
	}
	for i := range s.quadrantFill {
		key := "quadrant" + strconv.Itoa(i+1)
		s.quadrantFill[i] = color(colors, key+"Fill", "surface")
		s.quadrantText[i] = color(colors, key+"TextFill", "fg")
	}
	return s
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

func length(config map[string]any, key string, fallback, maximum float64) float64 {
	if value := configNumber(config[key]); value >= 0 && !math.IsInf(value, 0) {
		return min(value, maximum)
	}
	return fallback
}

func fontSize(config map[string]any, key string) float64 {
	n := configNumber(config[key])
	if math.IsInf(n, 0) || math.IsNaN(n) {
		return 0
	}
	return min(72, max(4, n))
}

func color(config map[string]any, key, fallback string) string {
	value, _ := config[key].(string)
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	if hexCode.MatchString(value) {
		return "#" + strings.TrimPrefix(value, "#")
	}
	return value
}
