package usecase

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type paint struct {
	style scene.Style
	text  string
}

type namedID struct {
	id string
	at int
}

type assignment struct {
	targets []namedID
	classes []string
	paint   paint
}

func (p *parser) styleStatement(keyword string) error {
	names, err := p.namedIDs()
	if err != nil {
		return err
	}
	if keyword == "class" {
		classes, err := p.ids()
		if err != nil {
			return err
		}
		p.assignments = append(p.assignments, assignment{targets: names, classes: classes})
		return p.endLine()
	}
	if keyword == "style" && len(names) > 1 {
		return p.at(names[1].at, "style takes one target")
	}
	p.space()
	at := p.mark()
	style, bad := parsePaint(p.readLine())
	if bad >= 0 {
		return p.at(at+bad, "expected style properties in key:value form")
	}
	if keyword == "classDef" {
		for _, name := range names {
			p.classDefs[name.id] = style
		}
	} else {
		p.assignments = append(p.assignments, assignment{targets: names, paint: style})
	}
	return p.endLine()
}

func (p *parser) namedIDs() ([]namedID, error) {
	var ids []namedID
	for {
		p.space()
		at := p.mark()
		id, err := p.identifier("an identifier")
		if err != nil {
			return nil, err
		}
		ids = append(ids, namedID{id, at})
		if !p.take(",") {
			return ids, nil
		}
	}
}

func (p *parser) ids() ([]string, error) {
	names, err := p.namedIDs()
	if err != nil {
		return nil, err
	}
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = name.id
	}
	return out, nil
}

func (r *resolver) applyStyles() error {
	for _, assignment := range r.assignments {
		for _, name := range assignment.targets {
			target := r.symbols[name.id]
			if target == nil {
				return r.semantic(name.at, fmt.Sprintf("unresolved class or style target %q", name.id))
			}
			a := target.style()
			a.classes = append(a.classes, assignment.classes...)
			a.paint.apply(assignment.paint)
		}
	}
	for _, target := range r.symbols {
		a := target.style()
		style := r.classDefs["default"]
		seen := make(map[string]bool, len(a.classes))
		classes := a.classes[:0]
		for _, name := range a.classes {
			if !seen[name] {
				classes = append(classes, name)
				style.apply(r.classDefs[name])
				seen[name] = true
			}
		}
		style.apply(a.paint)
		a.classes, a.paint = classes, style
	}
	return nil
}

func parsePaint(raw string) (paint, int) {
	var result paint
	for at := 0; ; {
		length := styleValueEnd(raw[at:])
		key, value, ok := strings.Cut(raw[at:at+length], ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			return paint{}, at
		}
		value = strings.ReplaceAll(value, `\,`, ",")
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
		case "stroke-dasharray":
			result.style.Dash = dashArray(value)
		}
		if at+length == len(raw) {
			return result, -1
		}
		at += length + 1
	}
}

func styleValueEnd(raw string) int {
	var depth int
	var quote byte
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '\\' && i+1 < len(raw) {
			i++
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
	}
	return len(raw)
}

func dashArray(value string) []float64 {
	if value == "none" {
		return []float64{}
	}
	var segments []float64
	for _, field := range strings.Fields(strings.ReplaceAll(value, ",", " ")) {
		n, err := strconv.ParseFloat(field, 64)
		if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil
		}
		segments = append(segments, n)
	}
	return segments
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
	if other.style.Dash != nil {
		p.style.Dash = other.style.Dash
	}
	if other.text != "" {
		p.text = other.text
	}
}
