package state

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type paint struct {
	style scene.Style
	text  string
}

func (p *parser) style(c *cursor, keyword string) error {
	ids, err := c.names(keyword != "classDef")
	if err != nil {
		return err
	}
	if keyword == "class" {
		classes, err := c.names(false)
		if err != nil {
			return err
		}
		for _, id := range ids {
			p.classes[id] = append(p.classes[id], classes...)
		}
		return c.end()
	}
	c.space()
	start := c.pos
	style, ok := parsePaint(c.text(true))
	if !ok {
		return c.at(start, "expected style properties in key:value form")
	}
	targets := p.styles
	if keyword == "classDef" {
		targets = p.classDefs
	}
	for _, id := range ids {
		previous := targets[id]
		previous.apply(style)
		targets[id] = previous
	}
	return c.end()
}

func (c *cursor) names(stateID bool) ([]string, error) {
	var names []string
	for {
		c.space()
		at := c.pos
		name := c.identifier(stateID)
		if name == "" {
			return nil, c.at(at, "expected an identifier")
		}
		names = append(names, name)
		if !c.take(",") {
			return names, nil
		}
	}
}

func parsePaint(raw string) (paint, bool) {
	var result paint
	for _, part := range strings.Split(raw, ",") {
		key, value, ok := strings.Cut(part, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			return paint{}, false
		}
		switch key {
		case "fill":
			result.style.Fill = value
		case "stroke":
			result.style.Stroke = value
		case "color":
			result.text = value
		case "stroke-width":
			if n, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64); err == nil && n > 0 && !math.IsInf(n, 0) {
				result.style.Width = n
			}
		}
	}
	return result, true
}

func (p *paint) apply(other paint) {
	if other.style.Fill != "" {
		p.style.Fill = other.style.Fill
	}
	if other.style.Stroke != "" {
		p.style.Stroke = other.style.Stroke
	}
	if other.style.Width != 0 {
		p.style.Width = other.style.Width
	}
	if other.text != "" {
		p.text = other.text
	}
}
