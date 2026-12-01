package block

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/scene"
)

type appearance struct {
	shape scene.Style
	text  string
	font  float64
}

func (m *model) style(n block, font float64) appearance {
	shape := n.shape
	if shape == "" {
		shape = "rect"
	}
	style := scene.Style{ID: n.id, Class: "pele-node pele-shape-" + shape, Fill: "surface", Stroke: "border", Width: 1.4}
	if shape == "composite" {
		style.Class, style.Fill = "pele-cluster", "surface-alt"
	}
	a := appearance{shape: style, text: "fg", font: font}
	if len(n.classes) == 0 {
		a.apply(m.classes["default"])
	}
	for _, class := range n.classes {
		a.apply(m.classes[class])
	}
	a.apply(n.style)
	return a
}

func (a *appearance) apply(declarations string) {
	var depth int
	start := 0
	for i, ch := range declarations {
		switch ch {
		case '(':
			depth++
		case ')':
			depth = max(0, depth-1)
		case ',', ';':
			if depth == 0 {
				a.declaration(declarations[start:i])
				start = i + 1
			}
		}
	}
	a.declaration(declarations[start:])
}

func (a *appearance) declaration(raw string) {
	name, value, ok := strings.Cut(strings.TrimSpace(raw), ":")
	value = strings.TrimSpace(value)
	if !ok || value == "" {
		return
	}
	switch strings.TrimSpace(name) {
	case "fill":
		a.shape.Fill = value
	case "stroke":
		a.shape.Stroke = value
	case "color":
		a.text = value
	case "stroke-width":
		if n := positiveNumber(value); n > 0 {
			a.shape.Width = min(100, n)
		}
	case "font-size":
		if n := positiveNumber(value); n > 0 {
			a.font = min(256, n)
		}
	case "stroke-dasharray":
		if value == "none" {
			a.shape.Dash = nil
			return
		}
		var dash []float64
		for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
			n := positiveNumber(part)
			if n == 0 {
				return
			}
			dash = append(dash, n)
		}
		a.shape.Dash = dash
	}
}

func positiveNumber(value string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0
	}
	return n
}
