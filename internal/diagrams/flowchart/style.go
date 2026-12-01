package flowchart

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type appearance struct {
	shape scene.Style
	color string
}

func (a *appearance) apply(b appearance) {
	if b.shape.Fill != "" {
		a.shape.Fill = b.shape.Fill
	}
	if b.shape.Stroke != "" {
		a.shape.Stroke = b.shape.Stroke
	}
	if b.shape.Width != 0 {
		a.shape.Width = b.shape.Width
	}
	if b.shape.Dash != nil {
		a.shape.Dash = b.shape.Dash
	}
	if b.color != "" {
		a.color = b.color
	}
}

func (a appearance) style(class string) scene.Style {
	s := a.shape
	s.Class = class
	if s.Width < 0 {
		s.Stroke, s.Width = "none", 0
	}
	return s
}

type declaration struct {
	text string
	at   int
}

func (p *parser) readAppearance() (appearance, error) {
	p.horizontal()
	parts, err := p.styleParts()
	if err != nil {
		return appearance{}, err
	}
	var result appearance
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		name, value, found := strings.Cut(part.text, ":")
		if !found {
			// The legacy style grammar also accepts a bare style token.
			if len(parts) == 1 && len(strings.Fields(name)) == 1 {
				break
			}
			return appearance{}, p.fail(part.at, "Expected a style declaration in the form name:value.")
		}
		name, value = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value)
		if name == "" || value == "" || strings.ContainsAny(name, " \t") {
			return appearance{}, p.fail(part.at, "Expected a style declaration in the form name:value.")
		}
		if name == "stroke-dasharray" {
			// Accept escaped commas as well as ordinary CSS numeric lists.
			var list strings.Builder
			list.WriteString(value)
			for i+1 < len(parts) && parseDash(parts[i+1].text) != nil {
				i++
				list.WriteByte(',')
				list.WriteString(parts[i].text)
			}
			value = list.String()
		}
		result.set(name, value)
	}
	return result, nil
}

func (p *parser) styleParts() ([]declaration, error) {
	start := p.pos
	var parts []declaration
	depth := 0
	addPart := func() {
		parts = append(parts, declaration{text: strings.TrimSpace(p.text[start:p.pos]), at: start})
	}
	for p.pos < len(p.text) {
		c := p.text[p.pos]
		if depth == 0 {
			if p.statementEnd() {
				break
			}
			if c == ',' {
				addPart()
				p.pos++
				start = p.pos
				continue
			}
		}
		switch {
		case c == '\\' && p.pos+1 < len(p.text) && p.text[p.pos+1] == ',':
			p.pos += 2
			continue
		case c == '"' || c == '\'':
			end, err := p.quotedEnd(p.pos)
			if err != nil {
				return nil, err
			}
			p.pos = end
			continue
		case c == '(':
			depth++
		case c == ')':
			if depth == 0 {
				return nil, p.fail(p.pos, "Unexpected ')' in style declaration.")
			}
			depth--
		}
		p.pos++
	}
	if depth != 0 {
		return nil, p.fail(start, "Unterminated parentheses in style declaration.")
	}
	addPart()
	return parts, nil
}

func (a *appearance) set(name, value string) {
	switch name {
	case "fill", "background", "background-color":
		a.shape.Fill = value
	case "stroke", "border-color":
		a.shape.Stroke = value
	case "stroke-width", "border-width":
		if width, ok := length(value); ok {
			a.shape.Width = width
			if width == 0 {
				a.shape.Width = -1
			}
		}
	case "stroke-dasharray":
		if value == "none" {
			a.shape.Dash = []float64{}
		} else if dash := parseDash(value); dash != nil {
			a.shape.Dash = dash
		}
	case "color":
		a.color = value
	case "border":
		if fields := strings.Fields(value); len(fields) >= 3 {
			a.set("border-width", fields[0])
			a.set("border-color", strings.Join(fields[2:], " "))
		}
	}
}

func length(value string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(value, "px")), 64)
	return n, err == nil && n >= 0 && !math.IsInf(n, 0)
}

func parseDash(value string) []float64 {
	value = strings.ReplaceAll(value, `\,`, ",")
	var dash []float64
	for field := range strings.FieldsSeq(strings.ReplaceAll(value, ",", " ")) {
		segment, ok := length(field)
		if !ok {
			return nil
		}
		dash = append(dash, segment)
	}
	return dash
}
