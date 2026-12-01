package venn

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type paint struct {
	fill, stroke, ink string
	line, font        float64
	fillOpacity       float64
	hasFillOpacity    bool
}

func (r statement) paint() (paint, error) {
	var style paint
	for {
		r.space()
		key := bareID.FindString(r.rest())
		if key == "" {
			return paint{}, r.error(syntax.CodeSyntax, "Expected a Venn style property.")
		}
		r.at += len(key)
		r.space()
		if !r.take(":") {
			return paint{}, r.error(syntax.CodeSyntax, "Expected ':' after Venn style property.")
		}
		r.space()
		value := strings.TrimSpace(r.styleValue())
		if value == "" {
			return paint{}, r.error(syntax.CodeSyntax, "Expected a Venn style value.")
		}
		style.apply(key, unquote(value))
		r.space()
		if !r.take(",") {
			return style, r.finish()
		}
	}
}

func (r *statement) styleValue() string {
	text := r.rest()
	depth := 0
	quoted := false
	for i, c := range text {
		if c == '"' {
			quoted = !quoted
		}
		if quoted {
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',', '%':
			if depth == 0 && (c == ',' || strings.HasPrefix(text[i:], "%%")) {
				r.at += i
				return text[:i]
			}
		}
	}
	if depth != 0 || quoted {
		return ""
	}
	r.at += len(text)
	return text
}

func (p *paint) apply(key, raw string) {
	switch strings.ToLower(key) {
	case "fill", "stroke", "color":
		if !scene.ValidColor(raw) && raw != "none" {
			return
		}
		switch strings.ToLower(key) {
		case "fill":
			p.fill = raw
		case "stroke":
			p.stroke = raw
		case "color":
			p.ink = raw
		}
	case "stroke-width", "font-size":
		size, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(raw, "px")), 64)
		if err != nil || size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
			return
		}
		if strings.EqualFold(key, "stroke-width") {
			p.line = min(size, 20)
		} else {
			p.font = min(size, 512)
		}
	case "fill-opacity":
		scale := 1.0
		if strings.HasSuffix(raw, "%") {
			raw = strings.TrimSpace(strings.TrimSuffix(raw, "%"))
			scale = 100
		}
		opacity, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(opacity) || math.IsInf(opacity, 0) {
			return
		}
		p.fillOpacity = max(0, min(1, opacity/scale))
		p.hasFillOpacity = true
	}
}

func (p *paint) merge(next paint) {
	if next.fill != "" {
		p.fill = next.fill
	}
	if next.stroke != "" {
		p.stroke = next.stroke
	}
	if next.ink != "" {
		p.ink = next.ink
	}
	if next.line > 0 {
		p.line = next.line
	}
	if next.font > 0 {
		p.font = next.font
	}
	if next.hasFillOpacity {
		p.fillOpacity = next.fillOpacity
		p.hasFillOpacity = true
	}
}
